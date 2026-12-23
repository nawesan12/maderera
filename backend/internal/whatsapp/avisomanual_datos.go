package whatsapp

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
)

// Los datos del botón «Avisar por WhatsApp» (lib/whatsapp/aviso-manual-datos.ts):
// busca lo que el texto necesita y el teléfono del cliente, arma el enlace de
// wa.me y le suma la historia (si ya se avisó a mano, si salió el automático,
// si no salió por el tope). Los papeles no viajan por wa.me: el botón avisa
// que hay que adjuntar el PDF y ofrece descargarlo.

// TiposEntidad son las cosas de las que se avisa.
var TiposEntidad = []string{"order", "cutting_order", "quote", "receipt", "cheque", "customer", "invoice", "delivery"}

// HistoriaDelAviso es lo último de un canal para este aviso.
type HistoriaDelAviso struct {
	Canal    string `json:"canal"`
	Estado   string `json:"estado"`
	Texto    string `json:"texto"`
	Atencion bool   `json:"atencion"`
}

// AvisoManualListo es todo lo que necesita el botón.
type AvisoManualListo struct {
	Evento             string             `json:"evento"`
	EntidadTipo        string             `json:"entidadTipo"`
	EntidadID          string             `json:"entidadId"`
	Titulo             string             `json:"titulo"`
	Texto              string             `json:"texto"`
	Href               *string            `json:"href"`
	Motivo             *string            `json:"motivo"`
	Telefono           *string            `json:"telefono"`
	Para               *string            `json:"para"`
	Referencia         *string            `json:"referencia"`
	PDF                *string            `json:"pdf"`
	Historia           []HistoriaDelAviso `json:"historia"`
	YaAvisado          bool               `json:"yaAvisado"`
	AutomaticoPrendido bool               `json:"automaticoPrendido"`
	CostoAutomatico    string             `json:"costoAutomatico"`
}

type baseAviso struct {
	nombre, telefono *string
	valores          map[string]string
	enlace           *Enlace
	pdf              *string
	// cuerpo, si no es nil, va en lugar del de la plantilla.
	cuerpo *string
}

// Lo que le pasó a un cheque terminado, para el aviso manual: la plantilla de
// cheque_rechazado es la del banco.
const (
	cuerpoChequeNoTomado          = "Hola {{nombre}}, el cheque {{cheque}} por {{importe}} que nos informaste no lo pudimos tomar. Tu cuenta no cambió: el importe sigue pendiente. Escribinos por acá para ver cómo lo resolvemos."
	cuerpoChequeDevuelto          = "Hola {{nombre}}, te devolvimos el cheque {{cheque}} por {{importe}} sin depositarlo. El importe volvió a tu cuenta corriente. Escribinos por acá para ver cómo lo reponés."
	cuerpoChequeDevueltoSinCuenta = "Hola {{nombre}}, te devolvimos el cheque {{cheque}} por {{importe}} sin depositarlo. Tu cuenta no cambió."
)

// CuerpoDelChequeTerminado elige el texto del aviso manual de un cheque
// rechazado según de dónde venía: el informado que no se tomó, el de la
// cartera que se le devolvió (con la cuenta subida o no) o el del banco
// (nil: la plantilla).
func CuerpoDelChequeTerminado(desde string, volvioALaCuenta bool) *string {
	switch desde {
	case "informado":
		return ptr(cuerpoChequeNoTomado)
	case "cartera":
		if volvioALaCuenta {
			return ptr(cuerpoChequeDevuelto)
		}
		return ptr(cuerpoChequeDevueltoSinCuenta)
	}
	return nil
}

func (s *Servicio) urlBase() string { return s.cfg.URLBase }

func encodePath(s string) string { return encodeURIComponent(s) }

// cargarAviso trae el cliente, el texto y el teléfono de cada cosa que se avisa.
func (s *Servicio) cargarAviso(ctx context.Context, evento, tipo, id string) (*baseAviso, error) {
	fila := func(sql string, dst ...any) (bool, error) {
		err := s.pool.QueryRow(ctx, sql, id).Scan(dst...)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	}
	switch tipo {
	case "order":
		var numero, token string
		var cNombre, cTel, clNombre, clTel, suc, slug *string
		ok, err := fila(`select o.numero, o.public_token::text, o.contacto_nombre, o.contacto_telefono, c.nombre, c.telefono, b.name, b.slug
			from orders o left join customers c on c.id = o.customer_id left join branches b on b.id = o.branch_id where o.id = $1`,
			&numero, &token, &cNombre, &cTel, &clNombre, &clTel, &suc, &slug)
		if !ok {
			return nil, err
		}
		v := DatosDeSucursalEn(s.sucursalesDelBot(ctx), suc, slug)
		v["pedido"] = numero
		return &baseAviso{nombre: primero(clNombre, cNombre), telefono: primero(clTel, cTel), valores: v,
			enlace: &Enlace{"Lo seguís acá", s.urlBase() + "/pedido/" + encodePath(numero) + "?t=" + token}}, nil
	case "cutting_order":
		var numero string
		var cNombre, clNombre, clTel, pTel, suc, slug *string
		// El teléfono: el de la ficha, si no el del pedido, si no el que se
		// anotó al tomar el corte.
		ok, err := fila(`select co.numero, co.contacto_nombre, c.nombre, c.telefono, coalesce(o.contacto_telefono, co.contacto_telefono), b.name, b.slug
			from cutting_orders co left join customers c on c.id = co.customer_id left join orders o on o.id = co.order_id
			left join branches b on b.id = co.branch_id where co.id = $1`, &numero, &cNombre, &clNombre, &clTel, &pTel, &suc, &slug)
		if !ok {
			return nil, err
		}
		var pdf *string
		if evento == "documento" {
			pdf = ptr("/api/cortes/" + id + "/pdf")
		}
		return &baseAviso{nombre: primero(clNombre, cNombre), telefono: primero(clTel, pTel),
			valores: map[string]string{"corte": numero, "sucursal": DatosDeSucursalEn(s.sucursalesDelBot(ctx), suc, slug)["sucursal"]}, pdf: pdf}, nil
	case "quote":
		var numero string
		var total float64
		var valido *time.Time
		var cNombre, cTel, clTel *string
		var token string
		ok, err := fila(`select q.numero, q.total::float8, q.valido_hasta, q.contacto_nombre, q.contacto_telefono, c.telefono, q.public_token::text
			from quotes q left join customers c on c.id = q.customer_id where q.id = $1`, &numero, &total, &valido, &cNombre, &cTel, &clTel, &token)
		if !ok {
			return nil, err
		}
		vence := ""
		if valido != nil {
			vence = FechaCorta(*valido)
		}
		return &baseAviso{nombre: cNombre, telefono: primero(cTel, clTel), valores: map[string]string{"presupuesto": numero, "total": formato.Importe(total),
			"vence": vence, "documento": "el presupuesto " + numero}, pdf: ptr("/api/presupuestos/" + id + "/pdf"),
			// El PDF también en el aviso gratis (casos del equipo, 21): el
			// enlace lo autoriza su token, sin pedirle que entre.
			enlace: &Enlace{"El presupuesto en PDF", s.urlBase() + "/api/presupuestos/" + id + "/pdf?t=" + token}}, nil
	case "receipt":
		var numero string
		var total, saldo float64
		var nombre, tel *string
		ok, err := fila(`select r.numero, r.total::float8,
				coalesce((select sum(m.monto) from account_movements m where m.customer_id = r.customer_id
					and m.created_at <= (select created_at from account_movements where id = r.account_movement_id)), 0)::float8,
				c.nombre, c.telefono
			from receipts r join customers c on c.id = r.customer_id where r.id = $1`, &numero, &total, &saldo, &nombre, &tel)
		if !ok {
			return nil, err
		}
		return &baseAviso{nombre: nombre, telefono: tel, valores: map[string]string{"importe": formato.Importe(total), "recibo": numero,
			"saldo": SaldoEnLaPlantilla(saldo), "documento": "el recibo " + numero}, pdf: ptr("/api/recibos/" + id + "/pdf")}, nil
	case "cheque":
		var tipoCheque, numero, desde string
		var banco, motivo, nombre, tel *string
		var importe float64
		var volvio bool
		ok, err := fila(`select ch.tipo::text, ch.numero, ch.banco, ch.importe::float8, ch.motivo_rechazo, c.nombre, c.telefono,
				coalesce((select e.desde::text from cheque_estados e where e.cheque_id = ch.id and e.hacia = 'rechazado' order by e.at desc limit 1), ''),
				exists (select 1 from account_movements m where m.cheque_id = ch.id and m.tipo = 'nota_debito' and m.monto > 0)
			from cheques ch left join customers c on c.id = ch.customer_id where ch.id = $1`,
			&tipoCheque, &numero, &banco, &importe, &motivo, &nombre, &tel, &desde, &volvio)
		if !ok {
			return nil, err
		}
		m := trimJS(oTexto(motivo, ""))
		if m == "" {
			m = "lo rechazó el banco"
		}
		// «el cheque Banco Nación N° …», sin «Cheque» repetido, como el
		// automático (ChequeEnLaPlantilla).
		return &baseAviso{nombre: nombre, telefono: tel, valores: map[string]string{"cheque": ChequeEnLaPlantilla(tipoCheque, banco, numero),
			"importe": formato.Importe(importe), "motivo": m}, cuerpo: CuerpoDelChequeTerminado(desde, volvio)}, nil
	case "customer":
		var nombre string
		var tel *string
		ok, err := fila(`select nombre, telefono from customers where id = $1`, &nombre, &tel)
		if !ok {
			return nil, err
		}
		var pdf *string
		if evento == "documento" {
			pdf = ptr("/api/cuenta/" + id + "/pdf")
		}
		return &baseAviso{nombre: &nombre, telefono: tel, valores: map[string]string{"fecha": FechaCorta(s.ahora()),
			"documento": "el resumen de tu cuenta corriente"}, pdf: pdf}, nil
	case "invoice":
		// Sin ficha, o con la ficha sin teléfono, el del pedido que factura,
		// como «Avisar por WhatsApp» del pedido: la factura de un pedido web
		// sin ficha no se podía mandar aunque el pedido tenía el número
		// (mes simulado, M2S3-043).
		var pv, n int32
		var tipo string
		var nombre, tel, cNombre, cTel *string
		ok, err := fila(`select f.tipo::text, f.punto_venta, f.numero, c.nombre, c.telefono, o.contacto_nombre, o.contacto_telefono
			from invoices f left join customers c on c.id = f.customer_id left join orders o on o.id = f.order_id
			where f.id = $1`, &tipo, &pv, &n, &nombre, &tel, &cNombre, &cTel)
		if !ok {
			return nil, err
		}
		if vacio(tel) {
			tel = cTel
		}
		return &baseAviso{nombre: primero(nombre, cNombre), telefono: tel, valores: map[string]string{"documento": DocumentoDelComprobante(tipo, pv, n)},
			pdf: ptr("/api/comprobantes/" + id + "/pdf")}, nil
	case "delivery":
		var numero string
		var token, cNombre, cTel, clNombre, clTel *string
		var firmado *time.Time
		ok, err := fila(`select d.numero, d.firma_token, d.firmado_at, o.contacto_nombre, o.contacto_telefono, c.nombre, c.telefono
			from deliveries d join orders o on o.id = d.order_id left join customers c on c.id = o.customer_id where d.id = $1`,
			&numero, &token, &firmado, &cNombre, &cTel, &clNombre, &clTel)
		if !ok {
			return nil, err
		}
		b := &baseAviso{nombre: primero(clNombre, cNombre), telefono: primero(clTel, cTel), valores: map[string]string{"documento": "el remito " + numero},
			pdf: ptr("/api/remitos/" + id + "/pdf")}
		// El enlace para firmarlo es público a propósito y lo autoriza su token.
		if !vacio(token) && firmado == nil {
			b.enlace = &Enlace{"Para firmarlo con el dedo", s.urlBase() + "/firmar/" + *token}
		}
		return b, nil
	}
	return nil, nil
}

// NombreDelCheque es nombreDelCheque de lib/cheques/numero.ts.
func NombreDelCheque(tipo string, banco *string, numero string) string {
	clase := "Cheque"
	if tipo == "echeq" {
		clase = "e-Cheq"
	}
	if !vacio(banco) {
		clase += " " + *banco
	}
	return clase + " N° " + numero
}

func (s *Servicio) historiaDelAviso(ctx context.Context, evento, entidadID string) ([]HistoriaDelAviso, bool, error) {
	r, err := s.pool.Query(ctx, `select n.canal::text, n.estado::text, n.error, n.created_at, u.name
		from notifications_log n left join "user" u on u.id = n.usuario_id
		where n.evento = $1 and n.entidad_id = $2 and n.canal in ('whatsapp', 'whatsapp_manual', 'email')
		order by n.created_at desc limit 20`, evento, entidadID)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	type fila struct {
		canal, estado string
		error, quien  *string
		creado        time.Time
	}
	primeras := map[string]fila{}
	manual := false
	for r.Next() {
		var f fila
		if err := r.Scan(&f.canal, &f.estado, &f.error, &f.creado, &f.quien); err != nil {
			return nil, false, err
		}
		if _, ya := primeras[f.canal]; !ya {
			primeras[f.canal] = f
		}
		manual = manual || f.canal == "whatsapp_manual"
	}
	if err := r.Err(); err != nil {
		return nil, false, err
	}
	out := []HistoriaDelAviso{}
	for _, canal := range []string{"whatsapp_manual", "whatsapp", "email"} {
		f, ok := primeras[canal]
		if !ok {
			continue
		}
		cuando := FechaHora(f.creado)
		salio := f.estado == "enviada" || f.estado == "simulada"
		switch canal {
		case "whatsapp_manual":
			t := "Avisado a mano el " + cuando
			if !vacio(f.quien) {
				t += " por " + strings.SplitN(*f.quien, " ", 2)[0]
			}
			out = append(out, HistoriaDelAviso{canal, f.estado, t + ".", false})
		case "whatsapp":
			var t string
			switch {
			case salio:
				t = "El aviso automático salió el " + cuando
				if f.estado == "simulada" {
					t += " (en demostración: no llegó)"
				}
				t += "."
			case oTexto(f.error, "") == MotivoTope:
				t = "El aviso automático no salió (" + cuando + "): se llegó al tope del mes."
			default:
				t = "El aviso automático no salió (" + cuando + "): " + oTexto(f.error, "sin detalle")
			}
			out = append(out, HistoriaDelAviso{canal, f.estado, t, !salio})
		default:
			// Simulado, como en /admin/avisos: «El correo salió» con el
			// correo de demostración hacía creer que había llegado (el mismo
			// problema que M4-056, recorrido 2).
			t := "El correo no salió (" + cuando + ")."
			switch f.estado {
			case "simulada":
				t = "Correo simulado el " + cuando + ": no salió."
			case "enviada":
				t = "El correo salió el " + cuando + "."
			}
			out = append(out, HistoriaDelAviso{canal, f.estado, t, !salio})
		}
	}
	// El papel mandado por WhatsApp con el PDF desde el sistema (la ficha o
	// «Documento» del chat) queda en la bandeja, no en el registro de
	// avisos: también se dice acá, como la línea del correo (M2S1-098,
	// M2S4-067).
	var cuando *time.Time
	if err := s.pool.QueryRow(ctx, `select max(ocurrido_at) from whatsapp_mensajes where direccion = 'saliente'
		and estado <> 'fallido' and datos->'documento'->>'id' = $1`, entidadID).Scan(&cuando); err != nil {
		return nil, false, err
	}
	if cuando != nil {
		out = append(out, HistoriaDelAviso{"whatsapp_pdf", "enviada", "WhatsApp con el PDF: " + FechaHora(*cuando) + ".", false})
	}
	return out, manual, nil
}

// AvisoManual arma el botón para un aviso; nil si la entidad no existe.
// `extra` son valores que la página ya tiene (el saldo de la cuenta).
func (s *Servicio) AvisoManual(ctx context.Context, evento, tipo, id string, extra map[string]string) (*AvisoManualListo, error) {
	if !plataforma.UUIDValido(id) {
		return nil, nil
	}
	if _, ok := AvisosManuales[evento]; !ok || !contiene(TiposEntidad, tipo) {
		return nil, nil
	}
	comun, err := s.comunDelAviso(ctx, evento)
	if err != nil {
		return nil, err
	}
	return s.avisoManualCon(ctx, comun, evento, tipo, id, extra)
}

// comunDelAviso es lo que no depende de la entidad: si el automático está
// prendido y lo que cuesta. Un tablero lo lee una vez y no por tarjeta.
type comunDelAviso struct {
	activo bool
	cfg    ConfigDeGasto
}

func (s *Servicio) comunDelAviso(ctx context.Context, evento string) (comunDelAviso, error) {
	var c comunDelAviso
	if err := s.pool.QueryRow(ctx, `select activo from whatsapp_avisos where evento = $1 limit 1`, evento).Scan(&c.activo); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	cfg, err := s.ConfigDeGasto(ctx)
	if err != nil {
		return c, err
	}
	c.cfg = cfg
	return c, nil
}

func (s *Servicio) avisoManualCon(ctx context.Context, comun comunDelAviso, evento, tipo, id string, extra map[string]string) (*AvisoManualListo, error) {
	if !plataforma.UUIDValido(id) {
		return nil, nil
	}
	am := AvisosManuales[evento]
	datos, err := s.cargarAviso(ctx, evento, tipo, id)
	if err != nil || datos == nil {
		return nil, err
	}
	historia, manual, err := s.historiaDelAviso(ctx, evento, id)
	if err != nil {
		return nil, err
	}
	activo, cfg := comun.activo, comun.cfg
	valores := map[string]string{}
	for k, v := range datos.valores {
		valores[k] = v
	}
	for k, v := range extra {
		valores[k] = v
	}
	a := armarConCuerpo(evento, datos.cuerpo, datos.nombre, datos.telefono, valores, datos.enlace)
	return &AvisoManualListo{
		Evento: evento, EntidadTipo: tipo, EntidadID: id, Titulo: am.Titulo, Texto: a.Texto, Href: a.Href, Motivo: a.Motivo, Telefono: a.Telefono,
		Para: datos.nombre,
		Referencia: primero(textoDeMapa(datos.valores, "pedido"), textoDeMapa(datos.valores, "corte"), textoDeMapa(datos.valores, "presupuesto"),
			textoDeMapa(datos.valores, "recibo"), textoDeMapa(datos.valores, "cheque")),
		PDF: datos.pdf, Historia: historia, YaAvisado: manual,
		// En demostración el automático no cuesta nada: no hay a quién avisarle.
		AutomaticoPrendido: activo && s.prov.ID() != "demo",
		CostoAutomatico:    TarifaLegible(cfg.Tarifas["utility"]),
	}, nil
}

// AvisosManualesDe es para un tablero: los que no existen se descartan.
func (s *Servicio) AvisosManualesDe(ctx context.Context, evento, tipo string, ids []string) (map[string]*AvisoManualListo, error) {
	out := map[string]*AvisoManualListo{}
	if _, ok := AvisosManuales[evento]; !ok || !contiene(TiposEntidad, tipo) || len(ids) == 0 {
		return out, nil
	}
	// Lo común una vez: con 149 cortes terminados eran 298 consultas de más.
	comun, err := s.comunDelAviso(ctx, evento)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		a, err := s.avisoManualCon(ctx, comun, evento, tipo, id, nil)
		if err != nil {
			return nil, err
		}
		if a != nil {
			out[a.EntidadID] = a
		}
	}
	return out, nil
}

// AvisoDelUltimoRecibo es el recibo de los últimos tres días, para avisarle
// desde la ficha del cliente.
func (s *Servicio) AvisoDelUltimoRecibo(ctx context.Context, customerID string) (*AvisoManualListo, error) {
	if !plataforma.UUIDValido(customerID) {
		return nil, nil
	}
	// El último cobro de plata: un certificado de retención no es un «pago»
	// que se avisa (M3S3-030). Y si después rebotó un cheque, lo que hay que
	// avisar es lo que debe, no el recibo.
	var id string
	err := s.pool.QueryRow(ctx, `select r.id from receipts r where r.customer_id = $1 and r.estado = 'emitido' and r.created_at >= $2
		and exists (select 1 from receipt_parts p where p.receipt_id = r.id and p.medio <> 'retencion')
		and not exists (select 1 from account_movements m where m.customer_id = r.customer_id and m.tipo = 'nota_debito'
			and m.cheque_id is not null and m.created_at > r.created_at)
		order by r.created_at desc limit 1`, customerID, s.ahora().Add(-3*24*time.Hour)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.AvisoManual(ctx, "recibo_emitido", "receipt", id, nil)
}

// RegistrarAvisoManual deja constancia de que alguien avisó desde la app del
// teléfono (app/admin/aviso-manual-actions.ts). Un doble clic no deja dos
// filas: lo mismo de la misma persona en dos minutos no se repite.
func (s *Servicio) RegistrarAvisoManual(ctx context.Context, ses *auth.Sesion, evento, entidadTipo, entidadID string, telefono *string) (Resultado, error) {
	am, ok := AvisosManuales[evento]
	if !ok || !contiene(TiposEntidad, entidadTipo) || !plataforma.UUIDValido(entidadID) || (telefono != nil && largoJS(*telefono) > 40) {
		return conError("No se pudo registrar el aviso."), nil
	}
	var hay bool
	if err := s.pool.QueryRow(ctx, `select exists(select 1 from notifications_log where canal = 'whatsapp_manual' and evento = $1
		and entidad_id = $2 and usuario_id = $3 and created_at >= $4)`, evento, entidadID, ses.UserID, s.ahora().Add(-2*time.Minute)).Scan(&hay); err != nil {
		return Resultado{}, err
	}
	if hay {
		return Resultado{Ok: "ok"}, nil
	}
	destinatario := "-"
	if telefono != nil && *telefono != "" {
		if w := AWaId(*telefono); w != "" {
			destinatario = w
		}
	}
	if _, err := s.pool.Exec(ctx, `insert into notifications_log (canal, evento, destinatario, asunto, entidad_tipo, entidad_id, estado, usuario_id)
		values ('whatsapp_manual', $1, $2, $3, $4, $5, 'enviada', $6)`, evento, destinatario, am.Titulo, entidadTipo, entidadID, ses.UserID); err != nil {
		return Resultado{}, err
	}
	// El presupuesto que se le avisó desde el teléfono queda «enviado», como
	// por cualquier otro canal (mes simulado: seguía «pendiente»).
	if evento == "presupuesto_listo" && entidadTipo == "quote" {
		if _, err := s.pool.Exec(ctx, `update quotes set estado = 'enviado', updated_at = now()
			where id = $1 and estado in ('pendiente', 'revision')`, entidadID); err != nil {
			return Resultado{}, err
		}
	}
	return Resultado{Ok: "ok"}, nil
}
