package pagos

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/checkout"
	"mjbj/internal/cobros"
	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/push"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
	"mjbj/internal/ventas/fragmentos"
	"mjbj/internal/zodjs"
)

// Lo que hace falta para las acciones que guardan archivos, frenan y avisan
// al panel.
type Extras struct {
	Lim   *limites.Limitador
	Disco *subidas.Disco
	Push  *push.Avisador
}

// Resultado es el { ok } de una acción (el error va como problema).
type Resultado struct {
	Ok string `json:"ok"`
	// Aviso es lo que hay que hacer aunque salió bien: devolver lo que una
	// transferencia trajo de más, o saber que le quedó a favor al cliente.
	Aviso *string `json:"aviso,omitempty"`
	// Trabajo es el aviso encolado para el TS, si se acreditó algo.
	Trabajo *string `json:"trabajo,omitempty"`
}

// --- app/(public)/pago-actions.ts ---

// PagarPedido abre el checkout de un pedido: el token (o el dueño, o el
// personal) es lo que autoriza.
func (s *Servicio) PagarPedido(ctx context.Context, numero, token string, ses *auth.Sesion) (*CobroAbierto, error) {
	if numero == "" {
		return nil, fallo("Falta el número de pedido.")
	}
	p, err := s.paraPagar(ctx, numero, token, ses)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fallo("No encontramos ese pedido.")
	}
	if p.EstadoPago == "pagado" {
		return nil, fallo("Este pedido ya está pagado.")
	}
	var usuario *string
	if ses != nil {
		usuario = &ses.UserID
	}
	c, err := s.IniciarPagoDePedido(ctx, p.ID, usuario)
	var prob *plataforma.Problema
	if err != nil && !errors.As(err, &prob) {
		s.log.Error("no se pudo abrir el pago", "pedido", numero, "error", err)
		return nil, fallo("No pudimos abrir el pago. Probá de nuevo en un momento o escribinos por WhatsApp.")
	}
	return c, err
}

// TiposDeComprobante son los que se aceptan.
var TiposDeComprobante = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "application/pdf": true}

// Archivo es lo que se subió.
type Archivo struct {
	Datos []byte
	Tipo  string
}

func revisarArchivo(a *Archivo) error {
	if a == nil || len(a.Datos) == 0 {
		return fallo("Adjuntá el comprobante de la transferencia.")
	}
	if !TiposDeComprobante[a.Tipo] {
		return fallo("Subí una imagen o un PDF.")
	}
	// Lo que dice el archivo por dentro, no su nombre: se guarda con el tipo
	// real.
	real := subidas.TipoDeComprobante(a.Datos)
	if real == "" {
		return fallo("Subí una imagen o un PDF.")
	}
	a.Tipo = real
	return nil
}

func (s *Servicio) guardar(x Extras, a *Archivo) (string, error) {
	// En la carpeta privada: el comprobante trae el nombre, el CBU y el
	// banco de quien pagó. Se ve solo por la ruta de la conciliación.
	url, err := x.Disco.GuardarPrivado(a.Datos, a.Tipo, "comprobante")
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return "", fallo(e.Mensaje)
	}
	return url, err
}

// El techo de lo que se informa (revisión de seguridad del 29/12). El
// cliente escribía cuánto transfirió sin tope y la conciliación solo
// aceptaba o rechazaba: transfería $ 100.000, escribía 1.000.000 y, si se
// aprobaba, le quedaban $ 900.000 a favor. Un error de tipeo honesto daba
// lo mismo. Y 1e10 daba 500 (`payments.monto` es numeric(12,2)).
const (
	// DeMasQueSeInforma es lo más que el cliente puede decir que transfirió
	// por encima de lo que falta, desde el portal: el doble de lo que falta
	// o lo que falta más esto, lo que sea menor (TopeDeLoInformado). Lo que
	// pase lo carga la casa, por WhatsApp.
	DeMasQueSeInforma = 500_000.0
	// TechoDeLoQueCargaLaCasa es lo más que una persona del panel puede
	// cargar o acreditar como una transferencia (el comprobante de WhatsApp,
	// lo que entró al banco en la conciliación): frena el tipeo con ceros de
	// más y queda lejos del máximo de numeric(12,2).
	TechoDeLoQueCargaLaCasa = 500_000_000.0
)

// MensajeSinPermisoParaInformar es lo que lee el personal que no cobra (el
// depósito) si intenta informar una transferencia.
const MensajeSinPermisoParaInformar = "Las transferencias las carga quien cobra (el mostrador o la administración): pasale el comprobante."

// MensajeSinSaldoParaPagar es lo que lee el cliente que informa un pago para
// su cuenta corriente sin deberle nada a la casa.
const MensajeSinSaldoParaPagar = "No tenés saldo para pagar."

// TopeDeLoInformado es lo más que el cliente puede informar desde el portal
// para un pedido al que le falta `falta`.
func TopeDeLoInformado(falta float64) float64 {
	return jsmath.Redondear2(math.Min(falta*2, float64(falta+DeMasQueSeInforma)))
}

// MensajeDelTope es lo que lee el cliente que informa más que el tope. El
// portal lo dice antes de mandar, con el texto editable `pago.tope`
// (lib/sitio/editables/compra.ts), y este es el mismo por si llega igual.
func MensajeDelTope(tope float64) string {
	return "Si transferiste más de " + formato.Importe(tope) + ", avisanos por WhatsApp y lo cargamos nosotros."
}

// importeDeLaCasa: un importe que carga una persona del panel. Un NaN o un
// infinito rompían el insert (o guardaban «NaN» en un numeric).
func importeDeLaCasa(v float64) string {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0) || jsmath.Redondear2(v) < 0.01:
		return "Poné el importe de la transferencia."
	case v > TechoDeLoQueCargaLaCasa:
		return "Revisá el importe: no puede pasar de " + formato.Importe(TechoDeLoQueCargaLaCasa) + "."
	}
	return ""
}

// SubirComprobante deja una transferencia de un pedido en revisión: una
// captura no es plata acreditada. Va por lo que falta.
func (s *Servicio) SubirComprobante(ctx context.Context, x Extras, numero, token string, ses *auth.Sesion, a *Archivo) (Resultado, error) {
	return s.SubirComprobantePor(ctx, x, numero, token, "", ses, a)
}

// SubirComprobantePor es SubirComprobante con lo que el cliente dice que
// transfirió (`monto`; vacío, lo que falta). Antes iba siempre por lo que
// faltaba, y si había transferido de más, lo de más no quedaba en ningún
// lado. Por más de lo que falta se informa igual: al acreditarla, lo de más
// le queda a favor o se le devuelve (deMasDeLaTransferencia), hasta
// TopeDeLoInformado; y quien concilia acredita lo que entró al banco
// (ConciliarPor), no lo informado.
func (s *Servicio) SubirComprobantePor(ctx context.Context, x Extras, numero, token, monto string, ses *auth.Sesion, a *Archivo) (Resultado, error) {
	// El personal que informa una transferencia es el que cobra, como el
	// comprobante que llega por WhatsApp (revisión de seguridad del 29/12):
	// `autorizado` deja pasar a todo el que entra a Pedidos, y el depósito
	// informaba transferencias con cualquier monto.
	if ses.EsStaff() && !ses.Tiene(roles.ManejanPlata...) {
		// Con lo que hay que hacer (recorrido del 29/12): «Tu usuario no
		// tiene permiso para esto.» dejaba al depósito con el comprobante en
		// la mano y sin saber a quién dárselo.
		return Resultado{}, plataforma.NuevoProblema(http.StatusForbidden, MensajeSinPermisoParaInformar)
	}
	if err := revisarArchivo(a); err != nil {
		return Resultado{}, err
	}
	informado := 0.0
	if strings.TrimSpace(monto) != "" {
		informado = precios.ParsearImporte(monto)
		if math.IsNaN(informado) || math.IsInf(informado, 0) || informado < 0.01 {
			return Resultado{}, plataforma.Invalido(map[string]string{"monto": "Poné cuánto transferiste."})
		}
		informado = jsmath.Redondear2(informado)
	}
	p, err := s.paraPagar(ctx, numero, token, ses)
	if err != nil {
		return Resultado{}, err
	}
	if p == nil {
		return Resultado{}, fallo("No encontramos ese pedido.")
	}
	// Se cuenta después del token: contado antes, cualquiera que supiera el
	// número (son consecutivos) le gastaba los intentos al dueño del pedido.
	if v := x.Lim.Permitido(ctx, limites.Comprobante, "pedido:"+numero); !v.Permitido {
		return Resultado{}, fallo(limites.AvisoDeEspera(v))
	}
	if p.EstadoPago == "pagado" {
		return Resultado{}, fallo("Este pedido ya está pagado.")
	}
	url, err := s.guardar(x, a)
	if err != nil {
		return Resultado{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// El pedido tomado primero y leído después (revisión del 27/12): el
		// comprobante del portal y el que llega por WhatsApp
		// (CargarComprobanteRecibido) a la vez dejaban dos transferencias
		// «verificando» por el mismo pedido. El segundo ve el primero.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR NO KEY UPDATE`, p.ID); err != nil {
			return err
		}
		var estadoPago string
		var falta float64
		if err := tx.QueryRow(ctx, `SELECT o.estado_pago::text, (`+fragmentos.FaltaPagarPorTransferencia+`)::float8
			FROM orders o WHERE o.id = $1`, p.ID).Scan(&estadoPago, &falta); err != nil {
			return err
		}
		if estadoPago == "pagado" {
			return fallo("Este pedido ya está pagado.")
		}
		if falta < 0.01 {
			return fallo("Ya recibimos un comprobante de este pedido: lo estamos verificando y te confirmamos el pago.")
		}
		// Lo que falta, no el total: una seña cobrada con un recibo ya no
		// se paga otra vez por transferencia. Si dice cuánto transfirió,
		// eso, hasta el tope: lo que pasa lo carga la casa.
		if tope := TopeDeLoInformado(falta); informado > tope+0.005 {
			return plataforma.Invalido(map[string]string{"monto": MensajeDelTope(tope)})
		}
		if informado > 0 {
			falta = informado
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO payments (order_id, customer_id, tipo, proveedor, medio, monto, estado, comprobante_url, persona_user_id)
			VALUES ($1, $2, 'pedido', 'transferencia', 'transferencia', $3::numeric, 'en_revision', $4, `+PersonaSQL("$2", "$5")+`)`,
			p.ID, p.CustomerID, jsmath.Fijo2(falta), url, usuarioDe(ses)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE orders SET estado_pago = 'pendiente', updated_at = now() WHERE id = $1`, p.ID)
		return err
	})
	if err != nil {
		// El archivo ya no lo usa nadie.
		_ = x.Disco.Borrar(url)
		return Resultado{}, err
	}
	return Resultado{Ok: "Recibimos tu comprobante. Lo verificamos y te confirmamos el pago."}, nil
}

type clienteDeLaSesion struct{ id, nombre string }

func (s *Servicio) cliente(ctx context.Context, ses *auth.Sesion) (*clienteDeLaSesion, error) {
	if ses == nil {
		return nil, nil
	}
	// Pagar la deuda o informar cheques: con permiso de pagar en la cuenta
	// para la que actúa (auth/cuenta.go).
	id, err := auth.ClienteDeLaSesion(ctx, s.pool, ses, auth.Pagar)
	if err != nil || id == nil {
		return nil, err
	}
	var c clienteDeLaSesion
	err = s.pool.QueryRow(ctx, `SELECT id, nombre FROM customers WHERE id = $1 AND active`, *id).Scan(&c.id, &c.nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// sinCuentaParaPagar dice por qué la sesión no tiene una cuenta por la que
// informar un pago. A la persona de la cuenta de una empresa sin el permiso
// de pagar le pedía «Iniciá sesión», con la sesión abierta (recorrido de los
// profesionales, 31/12).
func (s *Servicio) sinCuentaParaPagar(ctx context.Context, ses *auth.Sesion) error {
	if ses == nil {
		return fallo("Iniciá sesión para informar un pago.")
	}
	cuenta, err := auth.CuentaDe(ctx, s.pool, ses)
	if err != nil {
		return err
	}
	if cuenta != nil && !cuenta.Permisos.Pagar {
		return auth.ErrSinPermiso
	}
	return fallo("Tu usuario todavía no tiene una cuenta de cliente: escribinos y te la armamos.")
}

// SubirComprobanteDeDeuda: una transferencia o un depósito para la cuenta
// corriente, en revisión hasta que alguien de la casa lo concilie.
//
// Sin `confirmar`, frena el doble aviso: el mismo importe que ya está en
// revisión, o informar en total más de lo que se debe. El doble toque o
// volver a entrar dejaba dos transferencias iguales «verificando» y la
// administración las tenía que encontrar a mano (H385). Con `confirmar` se
// informa igual: puede ser de verdad un segundo pago.
//
// Lo informado tiene el mismo tope que el de un pedido (TopeDeLoInformado),
// sobre lo que debe la cuenta, y el personal que no cobra no informa
// (revisión del 29/12: el tope había quedado solo en el pedido, y por acá se
// seguía pudiendo escribir 1.000.000 por una deuda de 100.000). Sin deuda no
// se informa nada: no hay qué imputar, y lo que el cliente pague de más lo
// carga la casa como un anticipo.
func (s *Servicio) SubirComprobanteDeDeuda(ctx context.Context, x Extras, ses *auth.Sesion, a *Archivo, monto, medio string, confirmar bool) (Resultado, error) {
	if ses.EsStaff() && !ses.Tiene(roles.ManejanPlata...) {
		return Resultado{}, plataforma.NuevoProblema(http.StatusForbidden, MensajeSinPermisoParaInformar)
	}
	c, err := s.cliente(ctx, ses)
	if err != nil {
		return Resultado{}, err
	}
	if c == nil {
		return Resultado{}, s.sinCuentaParaPagar(ctx, ses)
	}
	// El importe y su tope antes que el archivo, como en la pantalla: el que
	// se pasó del tope no tiene que elegir el archivo para enterarse.
	importe := precios.ParsearImporte(monto)
	if math.IsNaN(importe) || math.IsInf(importe, 0) || jsmath.Redondear2(importe) < 0.01 {
		return Resultado{}, plataforma.Invalido(map[string]string{"monto": "Ingresá el importe que pagaste."})
	}
	importe = jsmath.Redondear2(importe)
	var igual bool
	var enRevision, saldo float64
	if err := s.pool.QueryRow(ctx, `SELECT
		  EXISTS (SELECT 1 FROM payments WHERE customer_id = $1 AND tipo = 'deuda' AND estado = 'en_revision' AND monto = $2::numeric),
		  (SELECT coalesce(sum(monto), 0)::float8 FROM payments WHERE customer_id = $1 AND tipo = 'deuda' AND estado = 'en_revision'),
		  (SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = $1)`,
		c.id, jsmath.Fijo2(importe)).Scan(&igual, &enRevision, &saldo); err != nil {
		return Resultado{}, err
	}
	saldo = jsmath.Redondear2(saldo)
	if saldo < 0.01 {
		return Resultado{}, fallo(MensajeSinSaldoParaPagar)
	}
	if tope := TopeDeLoInformado(saldo); importe > tope+0.005 {
		return Resultado{}, plataforma.Invalido(map[string]string{"monto": MensajeDelTope(tope)})
	}
	if err := revisarArchivo(a); err != nil {
		return Resultado{}, err
	}
	if medio != "deposito" {
		medio = "transferencia"
	}
	if !confirmar {
		switch {
		case igual:
			return Resultado{}, plataforma.Invalido(map[string]string{"confirmar": "Ya nos informaste un pago de " +
				formato.Moneda(importe) + " que estamos verificando. ¿Es otro pago?"})
		case jsmath.Redondear2(float64(enRevision+importe)) > jsmath.Redondear2(saldo)+0.005:
			return Resultado{}, plataforma.Invalido(map[string]string{"confirmar": "Con este pago informás " +
				formato.Moneda(float64(enRevision+importe)) + " y tu saldo es de " + formato.Moneda(math.Max(saldo, 0)) + ". ¿Lo informamos igual?"})
		}
	}
	if v := x.Lim.Permitido(ctx, limites.Comprobante, "cliente:"+c.id); !v.Permitido {
		return Resultado{}, fallo(limites.AvisoDeEspera(v))
	}
	url, err := s.guardar(x, a)
	if err != nil {
		return Resultado{}, err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO payments (customer_id, tipo, proveedor, medio, monto, estado, comprobante_url, persona_user_id)
		VALUES ($1, 'deuda', 'transferencia', $2, $3::numeric, 'en_revision', $4, `+PersonaSQL("$1", "$5")+`)`,
		c.id, medio, jsmath.Fijo2(importe), url, usuarioDe(ses)); err != nil {
		return Resultado{}, err
	}
	if x.Push != nil {
		titulo, cuerpo := AvisoDelInformado(medio, c.nombre, importe)
		go x.Push.Avisar(context.WithoutCancel(ctx), push.Aviso{
			Titulo: titulo, Cuerpo: cuerpo, URL: "/admin/pagos", Etiqueta: "pago_informado",
		})
	}
	return Resultado{Ok: "Recibimos tu comprobante. Lo imputamos a tu cuenta al verificarlo y te mandamos el recibo."}, nil
}

// AvisoDelInformado es el push al panel de una transferencia o un depósito
// que informó el cliente, con la concordancia de cada uno: decía «Depósito
// informada» (mes 23).
func AvisoDelInformado(medio, cliente string, importe float64) (titulo, cuerpo string) {
	if medio == "deposito" {
		return "Depósito informado · " + cliente, formato.Importe(importe) + " para su cuenta corriente. Verificalo en Pagos."
	}
	return "Transferencia informada · " + cliente, formato.Importe(importe) + " para su cuenta corriente. Verificala en Pagos."
}

// InformarCheques: los cheques con los que el cliente paga su cuenta nacen
// «informados» y no mueven la cuenta hasta que alguien los acepta.
func (s *Servicio) InformarCheques(ctx context.Context, x Extras, ses *auth.Sesion, partesCrudas string) (Resultado, error) {
	c, err := s.cliente(ctx, ses)
	if err != nil {
		return Resultado{}, err
	}
	if c == nil {
		return Resultado{}, s.sinCuentaParaPagar(ctx, ses)
	}
	partes, msj := cobros.LeerPartes(partesCrudas)
	if msj != "" {
		return Resultado{}, fallo(msj)
	}
	for _, p := range partes {
		if !cobros.EsCheque(p.Medio) || p.Cheque == nil {
			return Resultado{}, fallo("Acá se informan cheques. Las transferencias van en la otra pestaña.")
		}
	}
	if p := cobros.Revisar(partes, ""); p != "" {
		return Resultado{}, fallo(p)
	}
	if v := x.Lim.Permitido(ctx, limites.Comprobante, "cliente:"+c.id); !v.Permitido {
		return Resultado{}, fallo(limites.AvisoDeEspera(v))
	}
	total := 0.0
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, p := range partes {
			numero := cobros.NormalizarNumeroDeCheque(p.Cheque.Numero)
			banco := zodjs.TrimJS(p.Cheque.Banco)
			var hay bool
			if err := tx.QueryRow(ctx, `
				SELECT exists(SELECT 1 FROM cheques WHERE sentido = 'recibido' AND numero = $1
				  AND lower(coalesce(banco, '')) = lower($2) AND estado <> 'anulado' AND estado <> 'rechazado')`, numero, banco).Scan(&hay); err != nil {
				return err
			}
			if hay {
				return fallo("El cheque " + banco + " N° " + numero + " ya lo tenemos registrado. Si es otro, revisá el número.")
			}
			tipo := "fisico"
			if p.Medio == "echeq" {
				tipo = "echeq"
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO cheques (sentido, tipo, numero, banco, librador, fecha_pago, importe, estado, customer_id, notas)
				VALUES ('recibido', $1, $2, $3, $4, $5, $6::numeric, 'informado', $7, 'Informado por el cliente desde Mi cuenta')`,
				tipo, numero, banco, p.Cheque.Librador, p.Cheque.FechaPago, jsmath.Fijo2(p.Importe), c.id); err != nil {
				return err
			}
			total += p.Importe
		}
		return nil
	})
	if err != nil {
		return Resultado{}, err
	}
	n := len(partes)
	if x.Push != nil {
		titulo := "Cheque informado"
		if n != 1 {
			titulo = strconv.Itoa(n) + " cheques informados"
		}
		go x.Push.Avisar(context.WithoutCancel(ctx), push.Aviso{
			Titulo: titulo + " · " + c.nombre,
			Cuerpo: formato.Importe(total) + " para su cuenta corriente. Aceptalos en Cheques cuando los tengas en mano.",
			URL:    "/admin/cheques", Etiqueta: "cheque_informado",
		})
	}
	if n == 1 {
		return Resultado{Ok: "Listo, registramos tu cheque. Cuando lo recibamos te mandamos el recibo y baja tu saldo."}, nil
	}
	return Resultado{Ok: "Listo, registramos tus " + strconv.Itoa(n) + " cheques. Cuando los recibamos te mandamos el recibo y baja tu saldo."}, nil
}

// AvisoDeLoDeMas es lo que dice la conciliación de una transferencia que
// trajo más de lo que faltaba (deMasDeLaTransferencia).
func AvisoDeLoDeMas(r ResultadoAcreditacion, cliente string) *string {
	if r.DeMas <= 0.005 {
		return nil
	}
	var m string
	switch {
	case r.Entera:
		m = "El pedido ya estaba cobrado: los " + formato.Importe(r.DeMas) + " de la transferencia le quedan a favor en la cuenta corriente, con el recibo " + r.ReciboAFavor + "."
	case r.AFavor:
		m = "La transferencia trajo " + formato.Importe(r.DeMas) + " más que lo que faltaba: le quedan a favor en la cuenta corriente, con el recibo " + r.ReciboAFavor + "."
	case cliente != "":
		m = "La transferencia trajo " + formato.Importe(r.DeMas) + " más que lo que faltaba: devolvele " + formato.Importe(r.DeMas) + " a " + cliente + "."
	default:
		m = "La transferencia trajo " + formato.Importe(r.DeMas) + " más que lo que faltaba: devolvele " + formato.Importe(r.DeMas) + " al cliente."
	}
	return &m
}

// --- app/(public)/pago-demo/actions.ts ---

// Simulacion es a dónde vuelve la persona.
type Simulacion struct {
	VolverA string  `json:"volverA"`
	Estado  string  `json:"estado"`
	Trabajo *string `json:"trabajo,omitempty"`
}

// Simular arma el mismo aviso que mandaría Mercado Pago y lo pasa por
// ProcesarAviso. Solo sobre cobros del proveedor demo.
func (s *Servicio) Simular(ctx context.Context, pagoID, decision string) (*Simulacion, error) {
	p, err := s.Simulado(ctx, pagoID)
	if err != nil || p == nil {
		return nil, err
	}
	// «pendiente» es el pago en efectivo en un punto de pago, o el que
	// Mercado Pago deja en revisión: después se aprueba o se rechaza con el
	// mismo cobro, como el aviso tardío (caso 33).
	estado := Rechazado
	switch decision {
	case "aprobar":
		estado = Aprobado
	case "pendiente":
		estado = Pendiente
	}
	cuerpo := []byte(`{"id":"demo-evento-` + pagoID + `-` + estado + `","type":"payment","data":{"id":"` + IDSimulado(pagoID, estado) + `"}}`)
	r, err := s.ProcesarAviso(ctx, CargaAviso{Proveedor: "demo", Cuerpo: cuerpo, URL: "https://demo.local/api/pagos/webhook"})
	if err != nil {
		return nil, err
	}
	return &Simulacion{VolverA: p.VolverA, Estado: estado, Trabajo: r.Trabajo}, nil
}

// --- app/admin/pagos/actions.ts ---

// nombreDelProveedor es el proveedor de un cobro como se lee en el panel.
func nombreDelProveedor(p string) string {
	switch p {
	case "mercado_pago":
		return "Mercado Pago"
	case "demo":
		return "prueba"
	}
	return p
}

// Conciliar acredita o rechaza una transferencia por lo informado.
func (s *Servicio) Conciliar(ctx context.Context, ses *auth.Sesion, pagoID, decision string, motivo *string) (Resultado, error) {
	return s.ConciliarPor(ctx, ses, pagoID, decision, motivo, nil)
}

// ConciliarPor acredita o rechaza una transferencia: la decide una persona,
// queda firmada (conciliado_por) y pasa por Acreditar como cualquier cobro.
//
// `importe` es lo que entró al banco, lo que vio quien concilia en el
// extracto (nil: lo informado). Se acredita eso, no lo que escribió el
// cliente (revisión de seguridad del 29/12): antes solo se aceptaba o se
// rechazaba lo informado, y el que escribía de más (o se equivocaba)
// quedaba con lo de más a favor. Lo de más se calcula con lo que entró; si
// entró menos de lo que falta, el pedido queda debiendo la diferencia.
func (s *Servicio) ConciliarPor(ctx context.Context, ses *auth.Sesion, pagoID, decision string, motivo *string, importe *float64) (Resultado, error) {
	if !plataforma.UUIDValido(pagoID) || (decision != "aprobar" && decision != "rechazar") || (motivo != nil && zodjs.LargoJS(zodjs.TrimJS(*motivo)) > 300) {
		return Resultado{}, fallo("No pudimos registrar la decisión. Si escribiste un motivo, fijate que no pase de 300 letras.")
	}
	if decision != "aprobar" {
		importe = nil
	}
	if importe != nil {
		if m := importeDeLaCasa(*importe); m != "" {
			return Resultado{}, fallo(strings.Replace(m, "el importe de la transferencia", "lo que entró al banco", 1))
		}
		v := jsmath.Redondear2(*importe)
		importe = &v
	}
	if motivo != nil {
		t := zodjs.TrimJS(*motivo)
		motivo = &t
		if t == "" {
			motivo = nil
		}
	}
	var estado, proveedor string
	var informado float64
	var idRemoto, medioGuardado *string
	err := s.pool.QueryRow(ctx, `SELECT estado::text, proveedor::text, monto::float8, proveedor_payment_id, medio FROM payments WHERE id = $1`, pagoID).
		Scan(&estado, &proveedor, &informado, &idRemoto, &medioGuardado)
	if errors.Is(err, pgx.ErrNoRows) {
		return Resultado{}, fallo("El cobro no existe.")
	}
	if err != nil {
		return Resultado{}, err
	}
	if estado == Aprobado {
		return Resultado{}, fallo("Este cobro ya estaba acreditado.")
	}
	if importe != nil && math.Abs(float64(*importe-informado)) < 0.005 {
		importe = nil
	}
	// Lo que cobró Mercado Pago lo dice Mercado Pago.
	if importe != nil && proveedor != "transferencia" {
		return Resultado{}, fallo("Lo que entró se corrige solo en las transferencias: este cobro lo informa Mercado Pago.")
	}
	aprueba := decision == "aprobar"
	medio := "Transferencia"
	remoto := &PagoRemoto{ID: "manual-" + pagoID, Estado: Rechazado, Medio: &medio, Referencia: &pagoID}
	// Un cobro de Mercado Pago en revisión que se acredita a mano conserva
	// su id y su medio (recorrido del 29/12): se pisaban con «manual-…» y
	// «Transferencia», y el aviso que llegara después ya no lo encontraba.
	que := "Transferencia"
	if proveedor != "transferencia" {
		que = "Cobro de " + nombreDelProveedor(proveedor)
		if idRemoto != nil && *idRemoto != "" {
			remoto.ID = *idRemoto
		}
		remoto.Medio = medioGuardado
	}
	if aprueba {
		remoto.Estado = Aprobado
	} else {
		m := "Rechazada en la conciliación"
		if motivo != nil {
			m = *motivo
		}
		remoto.MotivoRechazo = &m
	}
	crudoDe := map[string]any{"conciliadoPor": ses.UserID, "decision": decision}
	if importe != nil {
		crudoDe["informado"], crudoDe["entroAlBanco"] = informado, *importe
	}
	remoto.Crudo, _ = jsonDe(crudoDe)
	remoto.ConciliadoPor = &ses.UserID
	remoto.Conciliado = importe
	r, err := s.Acreditar(ctx, pagoID, remoto)
	if err != nil {
		return Resultado{}, err
	}
	// Un pedido cancelado no se cobra: la plata se devuelve (casos, 37).
	if aprueba && r.Estado == "en_revision" {
		var m string
		_ = s.pool.QueryRow(ctx, `SELECT coalesce(motivo_rechazo, '') FROM payments WHERE id = $1`, pagoID).Scan(&m)
		if m == "" {
			m = "Este cobro no se puede acreditar."
		}
		return Resultado{}, fallo(m)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE payments SET conciliado_por = $2, conciliado_at = now() WHERE id = $1`, pagoID, ses.UserID); err != nil {
		return Resultado{}, err
	}
	// Con el importe, el pedido y el cliente: tres acreditaciones seguidas
	// eran tres renglones iguales (mes simulado, M2S2-038).
	var monto float64
	var pedido, cliente string
	_ = s.pool.QueryRow(ctx, `SELECT p.monto::float8, coalesce(o.numero, ''),
		  coalesce(nullif(c.razon_social, ''), c.nombre, nullif(o.contacto_nombre, ''), '')
		FROM payments p LEFT JOIN orders o ON o.id = p.order_id LEFT JOIN customers c ON c.id = coalesce(p.customer_id, o.customer_id)
		WHERE p.id = $1`, pagoID).Scan(&monto, &pedido, &cliente)
	de := formato.Importe(monto)
	if pedido != "" {
		de += " de " + pedido
	}
	if cliente != "" {
		de += " (" + cliente + ")"
	}
	desc := "Acreditó " + de
	if r.Entera {
		desc = "Acreditó " + formato.Importe(r.DeMas) + " de " + pedido + ", ya cobrado: a favor con el recibo " + r.ReciboAFavor
		if cliente != "" {
			desc += " (" + cliente + ")"
		}
	} else if r.DeMas > 0.005 {
		if r.AFavor {
			desc += " y " + formato.Importe(r.DeMas) + " de más a favor con el recibo " + r.ReciboAFavor
		} else {
			desc += "; vinieron " + formato.Importe(r.DeMas) + " de más para devolver"
		}
	}
	if aprueba && importe != nil {
		desc += "; informó " + formato.Importe(informado) + " y entraron " + formato.Importe(*importe)
	}
	accion := sqlc.AccionAuditoriaCobrar
	if !aprueba {
		accion = sqlc.AccionAuditoriaAnular
		m := "sin motivo"
		if motivo != nil {
			m = *motivo
		}
		desc = "Rechazó la transferencia de " + de + ": " + m
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, accion, "pago", pagoID, desc, nil)
	if aprueba {
		// Qué se acreditó y de qué pedido (glosario: «PED-1234 cancelado.»):
		// «Cobro acreditado.» tres veces seguidas no decía cuál.
		aviso := AvisoDeLoDeMas(r, cliente)
		// Entró menos de lo que falta: el pedido queda debiendo el resto.
		if aviso == nil && pedido != "" && r.QuedaPorCobrar >= 0.005 {
			m := pedido + " queda debiendo " + formato.Importe(r.QuedaPorCobrar) + "."
			aviso = &m
		}
		ok := que + " de " + de + " acreditada."
		if que != "Transferencia" {
			ok = que + " por " + de + " acreditado."
		}
		return Resultado{Ok: ok, Aviso: aviso, Trabajo: r.Trabajo}, nil
	}
	// El rechazo también se avisa, como la acreditación, con el motivo
	// (mes simulado, M2S1-053 y M3S2-014): el panel decía «el cliente lo ve
	// en su pedido» y nadie se lo decía; la persona creía haber pagado. Y el
	// mensaje dice dónde lo ve: decía «en su pedido» de un pago que no tenía
	// pedido.
	var orden, clienteID *string
	var rechazado float64
	if err := s.pool.QueryRow(ctx, `SELECT order_id, customer_id, monto::float8 FROM payments WHERE id = $1`, pagoID).Scan(&orden, &clienteID, &rechazado); err != nil {
		return Resultado{}, err
	}
	if r.Cambio && r.Estado == Rechazado && (orden != nil || clienteID != nil) {
		id, err := cola.Encolar(ctx, sqlc.New(s.pool), TipoResultado, map[string]any{
			"orderId": orden, "customerId": clienteID, "tipo": r.Tipo, "detalle": "rechazado", "pagoId": pagoID, "importe": rechazado,
			"motivo": remoto.MotivoRechazo,
		}, time.Time{})
		if err != nil {
			return Resultado{}, err
		}
		if orden != nil {
			return Resultado{Ok: "Cobro rechazado. Le avisamos al cliente y lo ve en su pedido.", Trabajo: &id}, nil
		}
		return Resultado{Ok: "Cobro rechazado. El cliente lo ve en Movimientos y se le avisó.", Trabajo: &id}, nil
	}
	if orden != nil {
		return Resultado{Ok: "Cobro rechazado. El cliente lo ve en su pedido."}, nil
	}
	return Resultado{Ok: "Cobro rechazado. El cliente lo ve en Movimientos."}, nil
}

// Reconsultar le vuelve a preguntar a Mercado Pago (los webhooks se
// pierden).
func (s *Servicio) Reconsultar(ctx context.Context, ses *auth.Sesion, pagoID string) (Resultado, error) {
	if !plataforma.UUIDValido(pagoID) {
		return Resultado{}, fallo("El cobro no existe.")
	}
	var proveedor string
	var remotoID *string
	err := s.pool.QueryRow(ctx, `SELECT proveedor::text, proveedor_payment_id FROM payments WHERE id = $1`, pagoID).Scan(&proveedor, &remotoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Resultado{}, fallo("El cobro no existe.")
	}
	if err != nil {
		return Resultado{}, err
	}
	nombre := "mercado_pago"
	if proveedor == "demo" {
		nombre = "demo"
	}
	prov := s.porNombre(nombre)
	if prov == nil {
		return Resultado{}, fallo("Mercado Pago todavía no está conectado.")
	}
	sinPagar := fallo("Todavía no hay un pago del lado de Mercado Pago: la persona no llegó a pagar.")
	var remoto *PagoRemoto
	switch b, busca := prov.(buscador); {
	case remotoID != nil && *remotoID != "":
		remoto, err = prov.ConsultarPago(ctx, *remotoID)
	case busca:
		// Sin aviso no hay id de Mercado Pago: se busca el pago por nuestra
		// referencia (recorrido de la compra web, 31/12/2026). Antes decía
		// «no llegó a pagar» a un pago aprobado cuyo aviso se perdió.
		if remoto, err = b.BuscarPorReferencia(ctx, pagoID); err == nil && remoto == nil {
			return Resultado{}, sinPagar
		}
	default:
		return Resultado{}, sinPagar
	}
	if err != nil {
		return Resultado{}, fallo(err.Error())
	}
	if remoto == nil {
		return Resultado{}, fallo("Mercado Pago no reconoce ese pago.")
	}
	r, err := s.Acreditar(ctx, pagoID, remoto)
	if err != nil {
		return Resultado{}, fallo(err.Error())
	}
	if r.Cambio {
		bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "pago", pagoID,
			"Reconsultó un cobro a Mercado Pago y quedó "+palabraDelEstado(r.Estado), nil)
		return Resultado{Ok: "Actualizado: el cobro quedó " + palabraDelEstado(r.Estado) + ".", Trabajo: r.Trabajo}, nil
	}
	return Resultado{Ok: "Sin cambios: sigue " + palabraDelEstado(r.Estado) + "."}, nil
}

// palabraDelEstado es el estado de un cobro como lo dice la pantalla: el
// mensaje decía «sigue en_revision».
func palabraDelEstado(e string) string {
	switch e {
	case Aprobado:
		return "acreditado"
	case "en_revision":
		return "a verificar"
	case Reintegrado:
		return "reintegrado"
	case "iniciado":
		return "sin pagar"
	}
	return e
}

// GuardarDatosBancarios: una sola fila, editable.
func (s *Servicio) GuardarDatosBancarios(ctx context.Context, ses *auth.Sesion, m map[string]any) (Resultado, error) {
	if c, ok := m["cbu"].(string); ok {
		m["cbu"] = strings.Join(strings.FieldsFunc(c, zodjs.EspacioJS), "")
	}
	d, e := checkout.LeerDatosBancarios(m)
	if e != nil {
		return Resultado{}, fallo(e.Mensaje)
	}
	_, id, err := s.datosBancarios(ctx)
	if err != nil {
		return Resultado{}, err
	}
	if id != nil {
		_, err = s.pool.Exec(ctx, `
			UPDATE datos_bancarios SET banco = $2, titular = $3, cuit = $4, cbu = $5, alias = $6, instrucciones = $7, updated_at = now()
			WHERE id = $1`, *id, d.Banco, d.Titular, d.Cuit, d.Cbu, d.Alias, d.Instrucciones)
	} else {
		_, err = s.pool.Exec(ctx, `
			INSERT INTO datos_bancarios (banco, titular, cuit, cbu, alias, instrucciones) VALUES ($1, $2, $3, $4, $5, $6)`,
			d.Banco, d.Titular, d.Cuit, d.Cbu, d.Alias, d.Instrucciones)
	}
	if err != nil {
		return Resultado{}, err
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEditar, "configuracion", "", "Cambió los datos bancarios para transferencias", nil)
	return Resultado{Ok: "Datos bancarios guardados."}, nil
}

// PersonaSQL es persona_user_id de un pago: el usuario ($usuario) si es una
// persona invitada a la cuenta ($cliente) y no su titular (auth/cuenta.go).
func PersonaSQL(cliente, usuario string) string {
	return `(SELECT cp.user_id FROM customer_people cp WHERE cp.customer_id = ` + cliente + `::uuid AND cp.user_id = ` + usuario + `::text)`
}

func usuarioDe(ses *auth.Sesion) *string {
	if ses == nil {
		return nil
	}
	return &ses.UserID
}
