package clientes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mjbj/internal/formato"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cuit"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/sqlc"
)

// Servicio son las acciones de clientes del panel.
type Servicio struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
	log  *slog.Logger
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), log: log}
}

var argentina = func() *time.Location {
	l, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		return time.FixedZone("ART", -3*3600)
	}
	return l
}()

func mal(campo, m string) error { return plataforma.Invalido(map[string]string{campo: m}) }

func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func demasiado(n int) string {
	return "Too big: expected string to have <=" + strconv.Itoa(n) + " characters"
}

// FormCliente es la ficha, como texto.
type FormCliente struct {
	ID, Nombre, RazonSocial, Cuit, CondicionIva, Tipo, Email, Telefono, Direccion, Rubro, Asesor string
	SellerID, LimiteCredito, PriceListID, Notas                                                  string
}

// Cliente es la ficha validada.
type Cliente struct {
	ID, Nombre                                                          string
	RazonSocial, Cuit, Email, Telefono, Direccion, Rubro, Asesor, Notas *string
	SellerID, PriceListID                                               *string
	CondicionIva, Tipo                                                  string
	LimiteCredito                                                       string
}

var reCuitForma = regexp.MustCompile(`^\d{2}-?\d{8}-?\d$`)

// reNoImporte es lo que no puede ir en un importe («$», espacios, letras).
var reNoImporte = regexp.MustCompile(`[^\d.,-]`)

var condiciones = []string{"responsable_inscripto", "monotributista", "exento", "consumidor_final", "no_categorizado"}

// LimiteDeCredito lee el límite como un importe (parsearImporte):
// «1.500.000», «250.000,50» o «1500000». El TS sacaba todo lo que no fuera
// dígito, punto o guion y lo pasaba por Number(): «1.500.000» daba 0 y
// «250.000,99» daba 250, y el cliente quedaba sin poder comprar a cuenta.
func LimiteDeCredito(t string) string {
	n := precios.ParsearImporte(reNoImporte.ReplaceAllString(t, ""))
	if math.IsNaN(n) || math.IsInf(n, 0) {
		n = 0
	}
	return jsmath.Fijo2(n)
}

// ValidarCliente es clienteSchema, mensaje por mensaje.
func ValidarCliente(f FormCliente) (Cliente, error) {
	var c Cliente
	recortado := func(campo, v string, max int) (*string, error) {
		v = strings.TrimSpace(v)
		if plataforma.LargoJS(v) > max {
			return nil, mal(campo, demasiado(max))
		}
		return nulo(v), nil
	}
	var err error
	if f.ID != "" && !plataforma.UUIDValido(f.ID) {
		return c, mal("id", "Invalid UUID")
	}
	c.ID = f.ID
	c.Nombre = strings.TrimSpace(f.Nombre)
	switch {
	case plataforma.LargoJS(c.Nombre) < 2:
		return c, mal("nombre", "El nombre es obligatorio.")
	case plataforma.LargoJS(c.Nombre) > 160:
		return c, mal("nombre", demasiado(160))
	}
	if c.RazonSocial, err = recortado("razonSocial", f.RazonSocial, 160); err != nil {
		return c, err
	}
	if f.Cuit != "" {
		v := strings.TrimSpace(f.Cuit)
		if plataforma.LargoJS(v) > 20 {
			return c, mal("cuit", demasiado(20))
		}
		if v != "" && !reCuitForma.MatchString(v) {
			return c, mal("cuit", "El CUIT tiene que tener 11 dígitos, con o sin guiones.")
		}
		// El verificador (mes simulado): un CUIT mal tipeado se guardaba y la
		// factura A la rechazaba ARCA en el mostrador, con el cliente enfrente.
		if v != "" && !cuit.Valido(v) {
			return c, mal("cuit", "El CUIT no es válido: revisá los números, el último es el verificador.")
		}
		c.Cuit = nulo(strings.ReplaceAll(v, "-", ""))
	}
	c.CondicionIva = f.CondicionIva
	if c.CondicionIva == "" {
		c.CondicionIva = "consumidor_final"
	}
	valida := false
	for _, x := range condiciones {
		valida = valida || x == c.CondicionIva
	}
	if !valida {
		return c, mal("condicionIva", `Invalid option: expected one of "responsable_inscripto"|"monotributista"|"exento"|"consumidor_final"|"no_categorizado"`)
	}
	c.Tipo = f.Tipo
	if c.Tipo == "" {
		c.Tipo = "particular"
	}
	if c.Tipo != "particular" && c.Tipo != "profesional" {
		return c, mal("tipo", `Invalid option: expected one of "particular"|"profesional"`)
	}
	// .email().optional().or(z.literal("")): el literal se compara sin recortar.
	if f.Email != "" {
		e := strings.TrimSpace(f.Email)
		if !plataforma.CorreoValido(e) {
			return c, mal("email", "Revisá el correo.")
		}
		c.Email = &e
	}
	if c.Telefono, err = recortado("telefono", f.Telefono, 40); err != nil {
		return c, err
	}
	if c.Direccion, err = recortado("direccion", f.Direccion, 200); err != nil {
		return c, err
	}
	if c.Rubro, err = recortado("rubro", f.Rubro, 80); err != nil {
		return c, err
	}
	if c.Asesor, err = recortado("asesor", f.Asesor, 60); err != nil {
		return c, err
	}
	if f.SellerID != "" {
		if !plataforma.UUIDValido(f.SellerID) {
			return c, mal("sellerId", "Invalid UUID")
		}
		c.SellerID = &f.SellerID
	}
	c.LimiteCredito = LimiteDeCredito(f.LimiteCredito)
	if f.PriceListID != "" {
		if !plataforma.UUIDValido(f.PriceListID) {
			return c, mal("priceListId", "Invalid UUID")
		}
		c.PriceListID = &f.PriceListID
	}
	if c.Notas, err = recortado("notas", f.Notas, 1000); err != nil {
		return c, err
	}
	return c, nil
}

// Guardar da de alta o edita la ficha. Un CUIT que ya es de otra ficha
// frena el alta: se abre esa en vez de duplicar.
func (s *Servicio) Guardar(ctx context.Context, ses *auth.Sesion, f FormCliente) (string, error) {
	_, m, err := s.GuardarConID(ctx, ses, f)
	return m, err
}

// GuardarConID es Guardar devolviendo también el id de la ficha: después del
// alta, el panel abre la ficha nueva (había que volver a buscarla).
func (s *Servicio) GuardarConID(ctx context.Context, ses *auth.Sesion, f FormCliente) (string, string, error) {
	c, err := ValidarCliente(f)
	if err != nil {
		return "", "", err
	}
	// «2235550483» tipeado de corrido se guarda como las demás fichas:
	// «223 555-0483» (M3S1-069).
	if c.Telefono != nil {
		t := formato.Telefono(*c.Telefono)
		c.Telefono = &t
	}
	if c.Cuit != nil {
		if doc, e := LeerDocumento(*c.Cuit); e == "" && doc.Tipo != "ninguno" {
			formas := []string{doc.Digitos}
			if doc.Tipo == "cuit" {
				formas = append(formas, cuit.FormatearLargo(doc.Digitos))
			}
			otro, err := s.q.ClientePorCuit(ctx, formas)
			if err == nil && otro.ID != c.ID {
				return "", "", mal("cuit", "Ese CUIT ya es de "+otro.Nombre+". Abrí esa ficha en vez de crear otra.")
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return "", "", err
			}
		}
	}
	id := c.ID
	// El límite es crédito: lo da quien bloquea la cuenta, el admin (manual,
	// 28/11/2026: el vendedor se lo ponía desde «Editar datos»).
	if id == "" && jsmath.Numero(c.LimiteCredito) > 0 && !daCredito(ses) {
		return "", "", mal("limiteCredito", "El límite de cuenta corriente lo pone administración.")
	}
	// Lo que cambió de la ficha, para la bitácora (mes simulado, M2S2-087):
	// «Editó a Constructora» no decía que le habían cambiado la lista.
	var cambios []string
	if id != "" {
		var lista, limite, vendedor string
		if err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT name FROM price_lists WHERE id = c.price_list_id), 'general'),
			coalesce(c.limite_credito::text, ''), coalesce((SELECT nombre FROM sellers WHERE id = c.seller_id), '')
			FROM customers c WHERE c.id = $1`, id).Scan(&lista, &limite, &vendedor); err == nil {
			var nueva, nuevoVendedor string
			_ = s.pool.QueryRow(ctx, `SELECT coalesce((SELECT name FROM price_lists WHERE id::text = $1), 'general'),
				coalesce((SELECT nombre FROM sellers WHERE id::text = $2), '')`, deref(c.PriceListID), deref(c.SellerID)).Scan(&nueva, &nuevoVendedor)
			if nueva != lista {
				cambios = append(cambios, "lista de precios: "+lista+" → "+nueva)
			}
			if nuevoVendedor != vendedor {
				cambios = append(cambios, "vendedor: "+vacioComo(vendedor, "ninguno")+" → "+vacioComo(nuevoVendedor, "ninguno"))
			}
			if l := c.LimiteCredito; jsmath.Numero(l) != jsmath.Numero(limite) && !(l == "" && limite == "") {
				if !daCredito(ses) {
					return "", "", mal("limiteCredito", "El límite de cuenta corriente lo pone administración.")
				}
				cambios = append(cambios, "límite de crédito: "+limiteEnPesos(limite)+" → "+limiteEnPesos(l))
			}
		}
	}
	if id != "" {
		err = s.q.EditarCliente(ctx, sqlc.EditarClienteParams{
			ID: id, Nombre: c.Nombre, RazonSocial: c.RazonSocial, Cuit: c.Cuit, CondicionIva: sqlc.CondicionIva(c.CondicionIva),
			Tipo: sqlc.TipoCliente(c.Tipo), Email: c.Email, Telefono: c.Telefono, Direccion: c.Direccion, Rubro: c.Rubro,
			Asesor: c.Asesor, SellerID: c.SellerID, Limite: c.LimiteCredito, PriceListID: c.PriceListID, Notas: c.Notas,
		})
	} else {
		id, err = s.q.CrearCliente(ctx, sqlc.CrearClienteParams{
			Nombre: c.Nombre, RazonSocial: c.RazonSocial, Cuit: c.Cuit, CondicionIva: sqlc.CondicionIva(c.CondicionIva),
			Tipo: sqlc.TipoCliente(c.Tipo), Email: c.Email, Telefono: c.Telefono, Direccion: c.Direccion, Rubro: c.Rubro,
			Asesor: c.Asesor, SellerID: c.SellerID, Limite: c.LimiteCredito, PriceListID: c.PriceListID, Notas: c.Notas,
		})
	}
	if err != nil {
		return "", "", err
	}
	accion, verbo := sqlc.AccionAuditoriaCrear, "Dio de alta"
	if c.ID != "" {
		accion, verbo = sqlc.AccionAuditoriaEditar, "Editó"
	}
	desc := verbo + " a " + c.Nombre
	if len(cambios) > 0 {
		desc += ": " + strings.Join(cambios, " · ")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "cliente", id, desc,
		map[string]any{"limiteCredito": c.LimiteCredito, "tipo": c.Tipo})
	if c.ID != "" {
		return id, "Cliente actualizado.", nil
	}
	return id, "Cliente creado.", nil
}

// Movimiento es registrarMovimiento: una compra, nota o ajuste cargado a
// mano (solo el admin). El signo lo pone el tipo.
func (s *Servicio) Movimiento(ctx context.Context, ses *auth.Sesion, cliente, tipo, monto, detalle string, fecha ...string) error {
	if !plataforma.UUIDValido(cliente) {
		return mal("customerId", "Invalid UUID")
	}
	switch tipo {
	case "compra", "nota_credito", "nota_debito", "ajuste":
	default:
		return mal("tipo", `Invalid option: expected one of "compra"|"nota_credito"|"nota_debito"|"ajuste"`)
	}
	d := strings.TrimSpace(detalle)
	if plataforma.LargoJS(d) > 200 {
		return mal("detalle", demasiado(200))
	}
	m := math.Abs(precios.ParsearImporte(monto))
	if math.IsNaN(m) || math.IsInf(m, 0) || m <= 0 {
		return mal("monto", "Poné un importe mayor a cero.")
	}
	if tipo != "compra" && tipo != "nota_debito" {
		m = -m
	}
	texto := jsmath.Fijo2(m)
	// Una deuda vieja que se carga hoy lleva su fecha (M3S3-017): entraba
	// como de hoy, vencía dentro de 15 días y el seguimiento no la contaba
	// atrasada. Hasta un año para atrás, nunca para adelante; un mes cerrado
	// lo frena la base (mes_cerrado_cuentas, 01180; la 00221 no lo tenía).
	var cuando pgtype.Timestamptz
	dia := ""
	if len(fecha) > 0 {
		dia = strings.TrimSpace(fecha[0])
	}
	if dia != "" {
		t, err := time.ParseInLocation("2006-01-02", dia, argentina)
		if err != nil {
			return mal("fecha", "Revisá la fecha.")
		}
		hoy := time.Now().In(argentina)
		hoyDia := time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, argentina)
		switch {
		case t.After(hoyDia):
			return mal("fecha", "La fecha no puede ser de mañana en adelante.")
		case t.Before(hoyDia.AddDate(-1, 0, 0)):
			return mal("fecha", "La fecha es de hace más de un año: revisala.")
		case t.Before(hoyDia):
			// Al mediodía de ese día: cae en ese día en cualquier zona.
			cuando = pgtype.Timestamptz{Time: t.Add(12 * time.Hour), Valid: true}
		}
	}
	if err := s.q.MovimientoManual(ctx, sqlc.MovimientoManualParams{CustomerID: cliente, Tipo: sqlc.TipoMovimientoCuenta(tipo),
		Monto: texto, Detalle: nulo(d), CreatedByUserID: &ses.UserID, Fecha: cuando}); err != nil {
		return err
	}
	det := map[string]any{"tipo": tipo, "monto": texto}
	if cuando.Valid {
		det["fecha"] = dia
	}
	if d != "" {
		det["detalleCarga"] = d
	}
	// Con las palabras y la plata de la pantalla: decía «nota_debito por
	// 180000.00» (mes 23).
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "cliente", cliente,
		"Cargó "+movimientoEnPalabras[tipo]+" de "+formato.Importe(math.Abs(m))+" en la cuenta corriente", det)
	return nil
}

// DescripcionDeVinculo es lo que anota la bitácora al vincular: el portal la
// lee para no ofrecerle «vincular» a quien ya está vinculado (H090).
const DescripcionDeVinculo = "Vinculó una cuenta web con la ficha del mostrador"

// tablasDeLaFicha son las que cuelgan de una ficha y se mudan enteras al
// vincular (además de pedidos, presupuestos, movimientos y direcciones, que
// van por sqlc, y de las retenciones y las personas, que tienen su regla).
var tablasDeLaFicha = []string{"receipts", "payments", "cheques", "invoices", "invoices_dadas_de_baja", "cutting_orders",
	"event_registrations", "professional_applications", "customer_follow_ups", "whatsapp_conversaciones", "campana_envios",
	"historical_invoices", "historical_sales", "product_reviews"}

// VincularCuentaWeb pasa la cuenta del sitio de una ficha web a la del
// mostrador: todo lo de la ficha web se muda (pedidos, presupuestos, cuenta,
// recibos, facturas, cobros, personas con acceso…), lo que la del mostrador
// no tenía (la lista, el límite, el CUIT) pasa, y la ficha web queda apagada.
func (s *Servicio) VincularCuentaWeb(ctx context.Context, ses *auth.Sesion, cliente, web string) error {
	if !plataforma.UUIDValido(cliente) || !plataforma.UUIDValido(web) {
		return mal("customerId", "No pudimos encontrar esos dos clientes. Recargá la pantalla y probá de nuevo.")
	}
	if cliente == web {
		return mal("cuentaWebId", "Son la misma ficha.")
	}
	destino, err1 := s.q.UsuarioDeLaFicha(ctx, cliente)
	origen, err2 := s.q.UsuarioDeLaFicha(ctx, web)
	if errors.Is(err1, pgx.ErrNoRows) || errors.Is(err2, pgx.ErrNoRows) || (err2 == nil && origen.UserID == nil) {
		return mal("cuentaWebId", "Esa cuenta web ya no está disponible.")
	}
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	if destino.UserID != nil {
		return mal("customerId", "Este cliente ya tiene una cuenta web vinculada.")
	}
	usuario := *origen.UserID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Las dos fichas tomadas, en orden, y vueltas a mirar: dos vínculos a
		// la vez se pisaban la cuenta web.
		var libre bool
		if err := tx.QueryRow(ctx, `SELECT count(*) = 2 AND bool_and(CASE WHEN id = $1 THEN user_id IS NULL ELSE user_id = $3 END)
			FROM (SELECT id, user_id FROM customers WHERE id = ANY(ARRAY[$1, $2]::uuid[]) ORDER BY id FOR UPDATE) f`,
			cliente, web, usuario).Scan(&libre); err != nil {
			return err
		}
		if !libre {
			return mal("cuentaWebId", "Esa cuenta web ya no está disponible.")
		}
		// Lo que la ficha del sitio tenía y la del mostrador no (recorrido de
		// los profesionales, 31/12): el profesional aprobado en el sitio
		// perdía su lista y su límite al vincularlo, y quedaba como
		// particular. Lo que la ficha del mostrador ya tiene no se pisa.
		if _, err := tx.Exec(ctx, `UPDATE customers d SET
				price_list_id = coalesce(d.price_list_id, o.price_list_id),
				tipo = CASE WHEN d.tipo = 'particular' THEN o.tipo ELSE d.tipo END,
				rubro = coalesce(nullif(trim(d.rubro), ''), o.rubro),
				limite_credito = CASE WHEN d.limite_credito = 0 THEN o.limite_credito ELSE d.limite_credito END,
				telefono = coalesce(nullif(trim(d.telefono), ''), o.telefono),
				razon_social = coalesce(nullif(trim(d.razon_social), ''), o.razon_social),
				updated_at = now()
			FROM customers o WHERE d.id = $1 AND o.id = $2`, cliente, web); err != nil {
			return err
		}
		// El CUIT (y con él la condición frente al IVA) pasa si la del
		// mostrador no tiene: se le facturaba B a quien se aprobó con CUIT.
		if _, err := tx.Exec(ctx, `UPDATE customers d SET cuit = o.cuit, condicion_iva = o.condicion_iva
			FROM customers o WHERE d.id = $1 AND o.id = $2 AND nullif(trim(d.cuit), '') IS NULL AND nullif(trim(o.cuit), '') IS NOT NULL`,
			cliente, web); err != nil {
			return err
		}
		for _, paso := range []func() error{
			func() error { return q.SoltarCuentaWeb(ctx, web) },
			func() error { return q.AtarCuentaWeb(ctx, sqlc.AtarCuentaWebParams{ID: cliente, UserID: &usuario}) },
			func() error { return q.MudarPedidos(ctx, sqlc.MudarPedidosParams{Destino: &cliente, Origen: &web}) },
			func() error {
				return q.MudarPresupuestos(ctx, sqlc.MudarPresupuestosParams{Destino: &cliente, Origen: &web})
			},
			func() error {
				return q.MudarMovimientos(ctx, sqlc.MudarMovimientosParams{Destino: cliente, Origen: web})
			},
			func() error {
				return q.MudarDirecciones(ctx, sqlc.MudarDireccionesParams{Destino: cliente, Origen: web})
			},
		} {
			if err := paso(); err != nil {
				return err
			}
		}
		// El resto de lo que es de la ficha (recorrido de los profesionales,
		// 31/12): se mudaban los pedidos y la cuenta, y quedaban en la ficha
		// apagada la transferencia informada que esperaba conciliarse (se
		// acreditaba a esa ficha), los recibos y las facturas (el portal ya
		// no se los mostraba: dejaban de ser suyos), los cheques, la
		// inscripción al evento, el seguimiento, y las personas con acceso,
		// que lo perdían.
		for _, tabla := range tablasDeLaFicha {
			if _, err := tx.Exec(ctx, `UPDATE `+tabla+` SET customer_id = $1 WHERE customer_id = $2`, cliente, web); err != nil {
				return err
			}
		}
		// Una retención con el mismo número en las dos queda donde estaba:
		// el número no se repite en una ficha.
		if _, err := tx.Exec(ctx, `UPDATE retenciones_sufridas r SET customer_id = $1 WHERE r.customer_id = $2
			AND NOT EXISTS (SELECT 1 FROM retenciones_sufridas o WHERE o.customer_id = $1 AND o.numero = r.numero AND o.anulada_at IS NULL)`,
			cliente, web); err != nil {
			return err
		}
		// Las personas, salvo el titular mismo y quien ya estaba en las dos.
		if _, err := tx.Exec(ctx, `UPDATE customer_people p SET customer_id = $1 WHERE p.customer_id = $2 AND p.user_id <> $3
			AND NOT EXISTS (SELECT 1 FROM customer_people o WHERE o.customer_id = $1 AND o.user_id = p.user_id)`,
			cliente, web, usuario); err != nil {
			return err
		}
		// Quien estaba mirando la cuenta vieja sigue en la nueva.
		if _, err := tx.Exec(ctx, `UPDATE session SET cuenta_id = $1 WHERE cuenta_id = $2`, cliente, web); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "cliente", cliente, DescripcionDeVinculo,
		map[string]any{"customerId": cliente, "cuentaWebId": web, "userId": usuario})
	return nil
}

// Bloquear bloquea (o habilita) la cuenta corriente: el mostrador no le vende
// a cuenta. Bloquear pide el motivo.
func (s *Servicio) Bloquear(ctx context.Context, ses *auth.Sesion, cliente string, bloquear bool, motivo string) (string, error) {
	m := strings.TrimSpace(motivo)
	if !plataforma.UUIDValido(cliente) || plataforma.LargoJS(m) > 200 {
		return "", mal("motivo", "No se pudo actualizar la cuenta.")
	}
	if bloquear && plataforma.LargoJS(m) < 3 {
		return "", mal("motivo", "Escribí por qué se bloquea: se lo van a preguntar.")
	}
	var mot *string
	if bloquear {
		mot = &m
	}
	nombre, err := s.q.BloquearCuenta(ctx, sqlc.BloquearCuentaParams{ID: cliente, CuentaBloqueada: bloquear, MotivoBloqueo: mot})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa ficha ya no está.")
	}
	if err != nil {
		return "", err
	}
	desc := "Volvió a habilitar la cuenta corriente de " + nombre
	if bloquear {
		desc = "Bloqueó la cuenta corriente de " + nombre + ": " + m
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cliente", cliente, desc, nil)
	if bloquear {
		return "Cuenta corriente bloqueada. El mostrador no va a poder venderle a cuenta.", nil
	}
	return "Cuenta corriente habilitada de nuevo.", nil
}

// MotivosDeBaja son por qué se da de baja a un cliente (casos, quinta tanda,
// 89), como los dice la ficha.
var MotivosDeBaja = map[string]string{"cerro": "Cerró", "fallecio": "Falleció", "no-compra": "No compra más"}

// prefijoDeLaBaja va en el motivo del bloqueo que pone la baja: al volver a
// activarlo se levanta solo ese, no uno que la dueña había puesto antes.
const prefijoDeLaBaja = "Dado de baja: "

// DarDeBaja da de baja (o vuelve a activar) a un cliente que cerró o
// falleció. No borra nada: sus compras, facturas y su cuenta quedan, y si
// debe sigue en Por cobrar. Deja de ofrecerse en Al día, en las campañas y
// en «Dejaron de comprar» (estado inactivo), y no se le vende a cuenta.
func (s *Servicio) DarDeBaja(ctx context.Context, ses *auth.Sesion, cliente string, baja bool, motivo string) (string, error) {
	if !plataforma.UUIDValido(cliente) {
		return "", plataforma.NuevoProblema(404, "Esa ficha ya no está.")
	}
	texto, ok := MotivosDeBaja[motivo]
	if baja && !ok {
		return "", mal("motivo", "Elegí por qué se da de baja.")
	}
	var nombre string
	var saldo float64
	var err error
	if baja {
		err = s.pool.QueryRow(ctx, `UPDATE customers SET estado_antes_de_la_baja = estado, estado = 'inactivo', baja_at = now(), baja_motivo = $2,
			  motivo_bloqueo = CASE WHEN cuenta_bloqueada THEN motivo_bloqueo ELSE $3 END, cuenta_bloqueada = true, updated_at = now()
			WHERE id = $1 AND baja_at IS NULL
			RETURNING nombre, (SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = $1)`,
			cliente, texto, prefijoDeLaBaja+texto).Scan(&nombre, &saldo)
	} else {
		err = s.pool.QueryRow(ctx, `UPDATE customers SET estado = coalesce(estado_antes_de_la_baja, 'activo'), estado_antes_de_la_baja = NULL, baja_at = NULL, baja_motivo = NULL,
			  cuenta_bloqueada = CASE WHEN motivo_bloqueo LIKE $2 || '%' THEN false ELSE cuenta_bloqueada END,
			  motivo_bloqueo = CASE WHEN motivo_bloqueo LIKE $2 || '%' THEN NULL ELSE motivo_bloqueo END, updated_at = now()
			WHERE id = $1 AND baja_at IS NOT NULL
			RETURNING nombre, 0::float8`, cliente, prefijoDeLaBaja).Scan(&nombre, &saldo)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if baja {
			return "", plataforma.NuevoProblema(409, "Ese cliente ya estaba dado de baja.")
		}
		return "", plataforma.NuevoProblema(409, "Ese cliente no estaba dado de baja.")
	}
	if err != nil {
		return "", err
	}
	if !baja {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cliente", cliente, "Volvió a activar a "+nombre, nil)
		return nombre + " está activo de nuevo.", nil
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cliente", cliente, "Dio de baja a "+nombre+": "+texto, nil)
	m := nombre + " quedó dado de baja. Sus compras y facturas siguen en el historial."
	if saldo > 0.005 {
		m += " Debe " + formato.Moneda(saldo) + ": sigue en Por cobrar."
	}
	return m, nil
}

// Plazo es cambiarPlazoDePago: días de 0 a 365.
func (s *Servicio) Plazo(ctx context.Context, ses *auth.Sesion, cliente string, dias float64) (string, error) {
	if !plataforma.UUIDValido(cliente) || dias != math.Trunc(dias) || dias < 0 || dias > 365 {
		return "", mal("dias", "El plazo va en días, de 0 a 365.")
	}
	nombre, err := s.q.CambiarPlazo(ctx, sqlc.CambiarPlazoParams{ID: cliente, DiasCredito: int32(dias)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa ficha ya no está.")
	}
	if err != nil {
		return "", err
	}
	d := strconv.Itoa(int(dias))
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "cliente", cliente, "Dejó el plazo de pago de "+nombre+" en "+d+" días", nil)
	return "Listo: paga a " + d + " días.", nil
}

// GuardarVendedor da de alta o edita un vendedor.
func (s *Servicio) GuardarVendedor(ctx context.Context, ses *auth.Sesion, id, nombre, tipo string) error {
	if id != "" && !plataforma.UUIDValido(id) {
		return mal("id", "Invalid UUID")
	}
	n := strings.TrimSpace(nombre)
	switch {
	case plataforma.LargoJS(n) < 2:
		return mal("nombre", "Poné el nombre.")
	case plataforma.LargoJS(n) > 80:
		return mal("nombre", demasiado(80))
	}
	if tipo == "" {
		tipo = "salon"
	}
	if tipo != "salon" && tipo != "calle" {
		return mal("tipo", `Invalid option: expected one of "salon"|"calle"`)
	}
	var err error
	if id != "" {
		err = s.q.EditarVendedor(ctx, sqlc.EditarVendedorParams{ID: id, Nombre: n, Tipo: sqlc.TipoVendedor(tipo)})
	} else {
		err = s.q.CrearVendedor(ctx, sqlc.CrearVendedorParams{Nombre: n, Tipo: sqlc.TipoVendedor(tipo)})
	}
	if err != nil {
		if strings.Contains(err.Error(), "sellers_nombre_idx") {
			return mal("nombre", "Ya hay un vendedor con ese nombre.")
		}
		return err
	}
	cual := "de salón"
	if tipo == "calle" {
		cual = "de calle"
	}
	accion := sqlc.AccionAuditoriaCrear
	if id != "" {
		accion = sqlc.AccionAuditoriaEditar
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "vendedor", id, "Vendedor: "+n+" ("+cual+")", nil)
	return nil
}

// AlternarVendedor lo desactiva o lo reactiva.
func (s *Servicio) AlternarVendedor(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	v, err := s.q.VendedorPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese vendedor ya no está.")
	}
	if err != nil {
		return "", err
	}
	if err := s.q.AlternarVendedor(ctx, id); err != nil {
		return "", err
	}
	estado, ok := "reactivado", "Reactivado."
	if v.Activo {
		estado, ok = "desactivado", "Desactivado."
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "vendedor", id, "Vendedor "+estado+": "+v.Nombre, nil)
	return ok, nil
}

// PasarClientes le pasa los clientes de un vendedor a otro activo (casos,
// quinta tanda, 87: «se va el vendedor de calle»). Solo cambia a quién están
// asignados: los presupuestos, pedidos y lo vendido siguen a nombre del que
// los hizo, así Reportes por vendedor no cambia hacia atrás.
func (s *Servicio) PasarClientes(ctx context.Context, ses *auth.Sesion, de, a string) (string, error) {
	if de == a {
		return "", mal("a", "Elegí otro vendedor.")
	}
	origen, err := s.q.VendedorPorID(ctx, de)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese vendedor ya no está.")
	}
	if err != nil {
		return "", err
	}
	destino, err := s.q.VendedorPorID(ctx, a)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !destino.Activo {
		return "", mal("a", "Elegí un vendedor activo.")
	}
	if err != nil {
		return "", err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE customers SET seller_id = $2, updated_at = now() WHERE seller_id = $1`, de, a)
	if err != nil {
		return "", err
	}
	n := tag.RowsAffected()
	if n == 0 {
		return origen.Nombre + " no tenía clientes asignados.", nil
	}
	cuantos := fmt.Sprintf("Los %d clientes", n)
	if n == 1 {
		cuantos = "El cliente"
	}
	m := cuantos + " de " + origen.Nombre + " pasaron a " + destino.Nombre + "."
	if n == 1 {
		m = cuantos + " de " + origen.Nombre + " pasó a " + destino.Nombre + "."
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "vendedor", de, m, map[string]any{"a": a, "clientes": n})
	return m, nil
}

// mediodia es new Date(`${v}T12:00:00`): el mediodía de ese día, acá.
func mediodia(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02T15:04:05", v+"T12:00:00", argentina)
	if err != nil {
		return nil, mal("proximaAccion", "Revisá la fecha.")
	}
	return &t, nil
}

// noEnElPasado: la próxima acción es de hoy en adelante, en el día
// argentino.
func noEnElPasado(cuando *time.Time, ahora time.Time) error {
	if cuando == nil {
		return nil
	}
	a := ahora.In(argentina)
	hoy := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, argentina)
	if cuando.Before(hoy) {
		return mal("proximaAccion", "La fecha ya pasó: poné de hoy en adelante.")
	}
	return nil
}

// CrearGestion abre un seguimiento de cobranza o de venta.
func (s *Servicio) CrearGestion(ctx context.Context, ses *auth.Sesion, cliente, asunto, notas, proxima string) error {
	a, n := strings.TrimSpace(asunto), strings.TrimSpace(notas)
	switch {
	case !plataforma.UUIDValido(cliente):
		return mal("customerId", "Elegí el cliente.")
	case plataforma.LargoJS(a) < 3:
		return mal("asunto", "Escribí de qué se trata, aunque sea en tres palabras.")
	case plataforma.LargoJS(a) > 160:
		return mal("asunto", demasiado(160))
	case plataforma.LargoJS(n) > 2000:
		return mal("notas", demasiado(2000))
	}
	cuando, err := mediodia(proxima)
	if err != nil {
		return err
	}
	// Una fecha pasada nacía vencida (mes simulado 2).
	if err := noEnElPasado(cuando, time.Now()); err != nil {
		return err
	}
	// La misma gestión abierta dos veces (un doble envío) no se duplica
	// (M4-033: quedaban dos tarjetas iguales en «Para hacer»). El candado
	// del cliente ordena dos altas a la vez.
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('seguimiento:' || $1))`, cliente); err != nil {
			return err
		}
		// Una ficha que ya no está (borrada mientras la pantalla seguía
		// abierta) daba 500 por la clave foránea. Una dada de baja sigue
		// activa: puede quedar una cobranza por seguir.
		var activa bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1 AND active)`, cliente).Scan(&activa); err != nil {
			return err
		}
		if !activa {
			return plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está. Recargá la pantalla.")
		}
		var ya bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customer_follow_ups
			WHERE customer_id = $1 AND etapa <> 'cerrado' AND lower(trim(asunto)) = lower($2))`, cliente, a).Scan(&ya); err != nil {
			return err
		}
		if ya {
			return mal("asunto", "Ese cliente ya tiene un seguimiento abierto con ese asunto: movelo desde su tarjeta.")
		}
		return s.q.WithTx(tx).CrearGestion(ctx, sqlc.CrearGestionParams{CustomerID: cliente, Asunto: a, Notas: nulo(n),
			ProximaAccionAt: cuando, ResponsableUserID: &ses.UserID})
	})
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "cliente", cliente, "Abrió un seguimiento: "+a, nil)
	return nil
}

var etiquetaDeEtapa = map[string]string{"pendiente": "queda para hacer", "hablando": "se está hablando", "promesa": "prometió pagar", "cerrado": "cerrado"}

// MoverGestion la cambia de etapa, con una nota fechada que se agrega a las
// anteriores. Devuelve el cliente, para revalidar su ficha.
func (s *Servicio) MoverGestion(ctx context.Context, ses *auth.Sesion, id, etapa, nota, proxima string, ahora time.Time) (string, error) {
	n := strings.TrimSpace(nota)
	if _, ok := etiquetaDeEtapa[etapa]; !ok || !plataforma.UUIDValido(id) || plataforma.LargoJS(n) > 500 {
		return "", mal("etapa", "No se pudo mover el seguimiento.")
	}
	g, err := s.q.GestionPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese seguimiento ya no está.")
	}
	if err != nil {
		return "", err
	}
	notas := g.Notas
	if n != "" {
		l := ahora.In(argentina)
		linea := fmt.Sprintf("%d/%d/%d · %s", l.Day(), int(l.Month()), l.Year(), n)
		if notas != nil && *notas != "" {
			linea = *notas + "\n" + linea
		}
		notas = &linea
	}
	actual, err := s.q.ProximaAccionDeGestion(ctx, id)
	if err != nil {
		return "", err
	}
	if p, err := mediodia(proxima); err != nil {
		return "", err
	} else if p != nil {
		if err := noEnElPasado(p, ahora); err != nil {
			return "", err
		}
		actual = p
	} else if etapa == "promesa" && (actual == nil || !actual.After(ahora)) {
		// «Prometió» es para cuándo (mes simulado 2: quedaba en rojo con la
		// fecha vieja).
		return "", mal("proximaAccion", "Poné para cuándo prometió.")
	}
	var cerrado *time.Time
	if etapa == "cerrado" {
		cerrado, actual = &ahora, nil
	}
	if err := s.q.MoverGestion(ctx, sqlc.MoverGestionParams{ID: id, Etapa: sqlc.EtapaSeguimiento(etapa), Notas: notas,
		ProximaAccionAt: actual, CerradoAt: cerrado}); err != nil {
		return "", err
	}
	desc := g.Asunto + ": " + etiquetaDeEtapa[etapa]
	if n != "" {
		desc += " — " + n
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cliente", g.CustomerID, desc, nil)
	return g.CustomerID, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// movimientoEnPalabras nombra el tipo de un movimiento cargado a mano.
var movimientoEnPalabras = map[string]string{
	"compra": "una compra", "nota_credito": "una nota de crédito", "nota_debito": "una nota de débito", "ajuste": "un ajuste",
}

// limiteEnPesos es el límite de crédito como se lee en la ficha: «$ 5.000.000»
// o «sin límite». Decía «5000000.00» (mes 23).
func limiteEnPesos(l string) string {
	if strings.TrimSpace(l) == "" {
		return "sin límite"
	}
	v := jsmath.Numero(l)
	if math.IsNaN(v) {
		return l
	}
	return formato.Importe(v)
}

func vacioComo(s, siVacio string) string {
	if s == "" {
		return siVacio
	}
	return s
}

// daCredito: el límite de cuenta corriente lo fija el admin (o una tarea sin
// sesión, como la migración de planillas).
func daCredito(ses *auth.Sesion) bool {
	return ses == nil || !ses.EsStaff() || ses.Tiene(sqlc.StaffRoleAdmin)
}
