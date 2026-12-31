package mostrador

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"

	"mjbj/internal/api/mostradorapi"
	"mjbj/internal/auth"
	"mjbj/internal/autorizacion"
	"mjbj/internal/caja"
	"mjbj/internal/facturacion"
	"mjbj/internal/fiscal"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
	"mjbj/internal/zodjs"
)

// API son los handlers de api/mostrador.yaml. Las acciones de app/mostrador
// pedían requireStaff(): cualquier persona del panel. Ahora piden lo mismo que
// la pantalla /mostrador (ver puesto): el depósito y el aserradero no entran
// al mostrador, y por la API cobraban, anulaban ventas y leían el padrón.
type API struct {
	s *Servicio
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio) *API { return &API{s: s} }

var _ mostradorapi.StrictServerInterface = (*API)(nil)

type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func ok(v any) respuesta { return respuesta{http.StatusOK, v} }

func mensaje(m string) respuesta { return ok(map[string]string{"ok": m}) }

func (o respuesta) VisitPantallaDelMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCobrarVentaResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitDescargarVentasResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAnularVentaDeMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitBuscarEnMostradorResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitPreciosDelClienteResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitBuscarClientesEnMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitAltaRapidaDeClienteResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitClientesRecientesResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitClienteDelMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSaldoDeCuentaEnMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCobrarCuentaEnMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitPresupuestoDeMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitAbrirCajaResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitDevolucionDeMostradorDatosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitDevolucionDeMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitDevolucionDeMostradorCalculoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitMovimientoDeCajaResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCerrarCajaResponse(w http.ResponseWriter) error       { return o.escribir(w) }
func (o respuesta) VisitDesvincularTerminalResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitPedirAutorizacionADistanciaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitEstadoDeAutorizacionADistanciaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitAutorizacionesPedidasResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitResolverAutorizacionResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// comoProblema: un Rechazo es un 422 con su mensaje (lo que la acción
// devolvía como `error`).
func comoProblema(err error) error {
	var r *Rechazo
	if errors.As(err, &r) {
		return plataforma.Invalido(map[string]string{"error": r.Mensaje})
	}
	var d *autorizacion.ErrADistancia
	if errors.As(err, &d) {
		return plataforma.Invalido(map[string]string{"error": d.Mensaje})
	}
	return err
}

// --- la autorización a distancia (casos del mostrador, 9 y 10) ---

func (a *API) PedirAutorizacionADistancia(ctx context.Context, r mostradorapi.PedirAutorizacionADistanciaRequestObject) (mostradorapi.PedirAutorizacionADistanciaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	p := autorizacion.Pedido{Motivo: autorizacion.Motivo(r.Body.Motivo), Monto: r.Body.Monto, Clave: r.Body.Clave}
	if r.Body.Credito != nil {
		p.Credito = *r.Body.Credito
	}
	if r.Body.BranchId != nil {
		p.Sucursal = *r.Body.BranchId
	}
	// La cifra y el detalle que manda el mostrador no se usan: los arma Go
	// con la venta (autorizacion.PedirADistancia).
	id, err := a.s.aut.PedirADistancia(ctx, ses, p)
	if err != nil {
		return nil, comoProblema(err)
	}
	return ok(map[string]string{"id": id}), nil
}

func (a *API) EstadoDeAutorizacionADistancia(ctx context.Context, r mostradorapi.EstadoDeAutorizacionADistanciaRequestObject) (mostradorapi.EstadoDeAutorizacionADistanciaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	p, err := a.s.aut.EstadoADistancia(ctx, ses, r.Id)
	if err != nil {
		return nil, comoProblema(err)
	}
	return ok(p), nil
}

// La dueña las ve y las resuelve desde su inicio: solo admin, como la
// bitácora, que es adonde llevaban los avisos del PIN.
func soloAdmin(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/bitacora")...)
}

func (a *API) AutorizacionesPedidas(ctx context.Context, _ mostradorapi.AutorizacionesPedidasRequestObject) (mostradorapi.AutorizacionesPedidasResponseObject, error) {
	if _, err := soloAdmin(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.aut.PedidosADistancia(ctx)
	return ok(l), err
}

func (a *API) ResolverAutorizacion(ctx context.Context, r mostradorapi.ResolverAutorizacionRequestObject) (mostradorapi.ResolverAutorizacionResponseObject, error) {
	ses, err := soloAdmin(ctx)
	if err != nil {
		return nil, err
	}
	p, err := a.s.aut.ResolverADistancia(ctx, ses, r.Id, r.Body.Autorizar)
	if err != nil {
		return nil, comoProblema(err)
	}
	a.s.anotar(ctx, ses, sqlc.AccionAuditoriaCambiarEstado, "autorizacion", p.ID, autorizacion.DescripcionDelPedido(p), nil)
	return ok(p), nil
}

// puesto es quien entra a /mostrador.
func puesto(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/mostrador")...)
}

func (a *API) PantallaDelMostrador(ctx context.Context, r mostradorapi.PantallaDelMostradorRequestObject) (mostradorapi.PantallaDelMostradorResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	p, err := a.s.Pantalla(ctx, r.Params.Sucursal, ses.UserID)
	return ok(p), err
}

func (a *API) CobrarVenta(ctx context.Context, r mostradorapi.CobrarVentaRequestObject) (mostradorapi.CobrarVentaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	v, l := LeerVentaDeAccion(map[string]any(*r.Body))
	if _, m := l.Primero(); m != "" {
		// La acción mostraba issues[0].message tal cual.
		return nil, plataforma.Invalido(map[string]string{"error": m})
	}
	res, err := a.s.Cobrar(ctx, ses, v)
	return ok(res), err
}

func (a *API) DescargarVentas(ctx context.Context, r mostradorapi.DescargarVentasRequestObject) (mostradorapi.DescargarVentasResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	lote, l := LeerLoteDeLaCola(r.Body.Cuerpo)
	if _, m := l.Primero(); m != "" {
		return respuesta{http.StatusBadRequest, map[string]any{"error": "cuerpo", "detalle": m}}, nil
	}
	return ok(a.s.Descargar(ctx, ses, lote)), nil
}

func (o respuesta) VisitPreverAnulacionResponse(w http.ResponseWriter) error { return o.escribir(w) }

// PreverAnulacion: lo que dice el diálogo de «Anular» antes de confirmar
// (casos de la dueña, 13). Quien entra al mostrador, como la anulación.
func (a *API) PreverAnulacion(ctx context.Context, r mostradorapi.PreverAnulacionRequestObject) (mostradorapi.PreverAnulacionResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	p, err := a.s.Prever(ctx, r.Id)
	return ok(p), err
}

func (a *API) AnularVentaDeMostrador(ctx context.Context, r mostradorapi.AnularVentaDeMostradorRequestObject) (mostradorapi.AnularVentaDeMostradorResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	pedido := PedidoDeAnulacion{Motivo: b.Motivo, VolvioLaMercaderia: b.VolvioLaMercaderia == nil || *b.VolvioLaMercaderia,
		Rehacer: b.Rehacer != nil && *b.Rehacer}
	if b.Pin != nil {
		pedido.PIN = *b.Pin
	}
	if b.Ficha != nil {
		pedido.Ficha = *b.Ficha
	}
	res, err := a.s.Anular(ctx, ses, r.Id, pedido)
	if err != nil {
		return nil, err
	}
	if res.Autorizacion != nil {
		// Falta el PIN: no es un error del formulario, la pantalla lo pide.
		return ok(map[string]any{"error": res.Error, "autorizacion": res.Autorizacion}), nil
	}
	if !res.Ok {
		return nil, plataforma.Invalido(map[string]string{"error": res.Error})
	}
	desc := "Anuló la venta " + res.Numero + " (" + formato.Importe(res.Total) + "): " + zodjs.TrimJS(b.Motivo)
	if !pedido.VolvioLaMercaderia {
		desc += ". La mercadería no volvió"
	}
	desc += leyendaDeFirma(res.Firma, res.AutorizadoPor)
	var detalle any
	if res.AutorizadoPor != "" || !pedido.VolvioLaMercaderia {
		detalle = map[string]any{"autorizadoPor": res.AutorizadoPor, "volvioLaMercaderia": pedido.VolvioLaMercaderia, "total": res.Total}
	}
	a.s.anotar(ctx, ses, sqlc.AccionAuditoriaAnular, "pedido", r.Id, desc, detalle)
	out := map[string]any{"ok": "Venta anulada.", "porAfuera": res.PorAfuera}
	if res.PorAfuera > 0.005 {
		out["ok"] = "Venta anulada. Por afuera se devuelven " + formato.Importe(res.PorAfuera) + "."
	}
	// La factura sin CAE de la venta anulada se da de baja en el mismo paso
	// (M2S2-034): no se va a autorizar y seguía sumando en Facturación. Si la
	// baja está frenada, queda como antes, avisada.
	if res.FacturaPendiente != nil && res.FacturaSinCAE && a.s.fac != nil {
		et, err := a.s.fac.BajaDeLaVentaAnulada(ctx, ses, r.Id, zodjs.TrimJS(b.Motivo))
		if err != nil {
			return nil, err
		}
		if et != "" {
			res.FacturaPendiente = nil
			out["ok"] = out["ok"].(string) + " " + et + " se dio de baja."
		}
	}
	if res.FacturaPendiente != nil {
		out["facturaPendiente"] = *res.FacturaPendiente
		out["facturaSinCae"] = res.FacturaSinCAE
		// El vendedor no entra a Facturación: la factura que quedó viva se
		// le avisa a administración en el momento, en vez de mandarlo a una
		// pantalla que no puede abrir (mes simulado, H178). En Caja queda
		// marcada como «factura sin nota de crédito» hasta que se resuelva.
		if !ses.Tiene(sqlc.StaffRoleAdmin) {
			que := "emitirle la nota de crédito"
			if res.FacturaSinCAE {
				que = "darla de baja"
			}
			a.s.aut.Avisar(ctx, "Factura de una venta anulada", res.Numero+" se anuló en el mostrador ("+ses.Nombre+") y su factura quedó viva: hay que "+que+".")
			out["avisado"] = true
		}
	}
	// Lo que tenía la venta, para «Rehacer»: anular y volver a cargarla con
	// otro cliente sin que el stock salga dos veces (H269). El precio es el de
	// lista del renglón (el descuento de la venta ya estaba repartido en el
	// precio, y rehacerla lo aplicaría otra vez). Los renglones de un corte
	// no: el corte se vuelve a armar.
	renglones, conCorte, err := renglonesParaRehacer(ctx, a.s, r.Id)
	if err != nil {
		return nil, err
	}
	out["renglones"], out["conCorte"] = renglones, conCorte
	// El cliente, el papel y cómo pagó, con la tarjeta y el cheque: Rehacer
	// volvía con los renglones solos y había que tipear todo otra vez (mes
	// simulado, M2S1-178, M2S2-133 y M3S2-060). Y los cortes que quedaron en
	// la cola sin venta, para atarlos a la nueva (M2S3-047).
	if err := datosParaRehacer(ctx, a.s, r.Id, out); err != nil {
		return nil, err
	}
	out["cortes"] = res.Cortes
	if res.Cortes == nil {
		out["cortes"] = []string{}
	}
	return ok(out), nil
}

// datosParaRehacer suma a `out` el cliente, el comprobante y los pagos de la
// venta.
func datosParaRehacer(ctx context.Context, s *Servicio, pedido string, out map[string]any) error {
	var cliente, comprobante *string
	if err := s.pool.QueryRow(ctx, `SELECT customer_id::text, comprobante FROM orders WHERE id::text = $1`, pedido).Scan(&cliente, &comprobante); err != nil {
		return err
	}
	out["customerId"], out["comprobante"] = cliente, comprobante
	filas, err := s.pool.Query(ctx, `
		SELECT p.medio::text, p.importe, p.nro_lote, p.nro_cupon, p.tarjeta, p.cuotas,
		       c.tipo::text, c.numero, c.banco, c.librador, to_char(c.fecha_pago AT TIME ZONE 'America/Argentina/Buenos_Aires', 'YYYY-MM-DD')
		FROM order_payments p LEFT JOIN cheques c ON c.order_payment_id = p.id
		WHERE p.order_id::text = $1 ORDER BY p.importe DESC, p.id`, pedido)
	if err != nil {
		return err
	}
	defer filas.Close()
	pagos := []map[string]any{}
	for filas.Next() {
		var medio string
		var importe jsmath.Num
		var lote, cupon, tarjeta, tipo, numero, banco, librador, fecha *string
		var cuotas int32
		if err := filas.Scan(&medio, &importe, &lote, &cupon, &tarjeta, &cuotas, &tipo, &numero, &banco, &librador, &fecha); err != nil {
			return err
		}
		p := map[string]any{"medio": medio, "importe": importe.F(), "nroLote": lote, "nroCupon": cupon, "tarjeta": tarjeta, "cuotas": cuotas, "cheque": nil}
		if medio == ventas.Cheque {
			// El número y el banco del cheque viajan en cupón y tarjeta del
			// renglón; el cheque de la cartera dice el resto.
			p["nroCupon"], p["tarjeta"] = nil, nil
			if numero != nil && fecha != nil {
				p["cheque"] = map[string]any{"tipo": deref(tipo), "numero": *numero, "banco": deref(banco), "librador": librador, "fechaPago": *fecha}
			}
		}
		pagos = append(pagos, p)
	}
	out["pagos"] = pagos
	return filas.Err()
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// renglonesParaRehacer son los renglones de la venta que no salen de un
// corte, con su precio de lista si lo tienen.
func renglonesParaRehacer(ctx context.Context, s *Servicio, pedido string) ([]map[string]any, bool, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT variant_id, descripcion, unidad, cantidad, coalesce(precio_lista, precio_unitario), presentacion, del_corte
		FROM order_items WHERE order_id::text = $1 ORDER BY orden, id`, pedido)
	if err != nil {
		return nil, false, err
	}
	defer filas.Close()
	out := []map[string]any{}
	conCorte := false
	for filas.Next() {
		var variante, presentacion *string
		var descripcion, unidad string
		var cantidad, precio jsmath.Num
		var delCorte bool
		if err := filas.Scan(&variante, &descripcion, &unidad, &cantidad, &precio, &presentacion, &delCorte); err != nil {
			return nil, false, err
		}
		if delCorte {
			conCorte = true
			continue
		}
		out = append(out, map[string]any{"variantId": variante, "descripcion": descripcion, "unidad": unidad,
			"cantidad": cantidad.F(), "precioUnitario": precio.F(), "presentacion": presentacion})
	}
	return out, conCorte, filas.Err()
}

// facturaDeLaVenta es la factura (no su nota) de una venta del mostrador.
func (a *API) facturaDeLaVenta(ctx context.Context, pedido string) (string, error) {
	var id string
	err := a.s.pool.QueryRow(ctx, `SELECT i.id::text FROM invoices i JOIN orders o ON o.id = i.order_id
		WHERE o.id::text = $1 AND o.origen = 'mostrador' AND i.tipo::text NOT LIKE 'nota%' AND i.estado <> 'anulada'
		ORDER BY i.created_at LIMIT 1`, pedido).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "Esa venta no tiene factura: anulala y volvé a cobrar lo que se lleva.")
	}
	return id, err
}

// DevolucionDeMostradorDatos es la ficha de la devolución desde el
// mostrador (mes simulado, H270): devolver uno de cuatro obligaba a anular
// la venta entera, devolver todo a la tarjeta y cobrar de nuevo.
func (a *API) DevolucionDeMostradorDatos(ctx context.Context, r mostradorapi.DevolucionDeMostradorDatosRequestObject) (mostradorapi.DevolucionDeMostradorDatosResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	if a.s.fac == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "La devolución no está disponible.")
	}
	factura, err := a.facturaDeLaVenta(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	d, err := a.s.fac.ParaDevolver(ctx, factura)
	if err != nil || d == nil {
		if err == nil || errors.Is(err, facturacion.ErrNoEsta) {
			return nil, plataforma.NuevoProblema(http.StatusNotFound, "Esa venta no tiene nada para devolver.")
		}
		return nil, err
	}
	return ok(d), nil
}

func renglonesDelMostrador(rs []mostradorapi.MostradorRenglonADevolver) []facturacion.RenglonADevolver {
	out := make([]facturacion.RenglonADevolver, len(rs))
	for i, x := range rs {
		out[i] = facturacion.RenglonADevolver{ItemID: x.ItemId, Cantidad: x.Cantidad, AlStock: x.AlStock, DelAcopio: x.DelAcopio}
	}
	return out
}

func (a *API) DevolucionDeMostradorCalculo(ctx context.Context, r mostradorapi.DevolucionDeMostradorCalculoRequestObject) (mostradorapi.DevolucionDeMostradorCalculoResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	if a.s.fac == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "La devolución no está disponible.")
	}
	factura, err := a.facturaDeLaVenta(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	total, err := a.s.fac.CalcularDevolucion(ctx, factura, renglonesDelMostrador(r.Body.Renglones))
	if err != nil {
		if m := facturacion.Mensaje(err); m != "" {
			return nil, plataforma.Invalido(map[string]string{"error": m})
		}
		return nil, err
	}
	return ok(map[string]float64{"importe": total}), nil
}

// DevolucionDeMostrador la hace. Un vendedor necesita el PIN (o la
// contraseña) de un admin por el importe, como para anular: es plata que
// sale de la venta. La sesión de un admin ya firma.
func (a *API) DevolucionDeMostrador(ctx context.Context, r mostradorapi.DevolucionDeMostradorRequestObject) (mostradorapi.DevolucionDeMostradorResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	if a.s.fac == nil {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "La devolución no está disponible.")
	}
	factura, err := a.facturaDeLaVenta(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	b := r.Body
	pin, ficha := "", ""
	if b.Pin != nil {
		pin = *b.Pin
	}
	if b.Ficha != nil {
		ficha = *b.Ficha
	}
	var sucursal string
	_ = a.s.pool.QueryRow(ctx, `SELECT coalesce(branch_id::text, '') FROM orders WHERE id::text = $1`, r.Id).Scan(&sucursal)
	firma, err := a.s.aut.Exigir(ctx, ses, autorizacion.Pedido{Motivo: autorizacion.Devolver, Monto: b.Importe, Clave: "devolucion:" + b.Clave,
		Sucursal: sucursal, PIN: pin, Ficha: ficha})
	var falta *autorizacion.Falta
	if errors.As(err, &falta) {
		fa := faltaDeAutorizacion(falta)
		return ok(map[string]any{"error": fa.Error, "autorizacion": fa.Autorizacion}), nil
	}
	if err != nil {
		return nil, err
	}
	p := facturacion.PedidoDeDevolucion{InvoiceID: factura, Clave: b.Clave, Destino: string(b.Destino), Motivo: b.Motivo,
		Importe: &b.Importe, Renglones: renglonesDelMostrador(b.Renglones), DelMostrador: true}
	if b.SinStock != nil {
		p.SinStock = string(*b.SinStock)
	}
	if b.SucursalId != nil {
		p.BranchID = *b.SucursalId
	}
	d, err := a.s.fac.DevolucionParcial(ctx, ses.UserID, p)
	if err != nil {
		if m := facturacion.Mensaje(err); m != "" {
			return nil, plataforma.Invalido(map[string]string{"error": m})
		}
		return nil, err
	}
	if !d.Repetida {
		desc := "Devolución de " + formato.Importe(d.Importe) + " por " + a.porDondeVuelve(ctx, d.ID, p.Destino) + " desde el mostrador: " + zodjs.TrimJS(p.Motivo)
		if firma != nil && firma.UserID != ses.UserID {
			desc += " (autorizó " + firma.Nombre + ")"
		}
		a.s.anotar(ctx, ses, sqlc.AccionAuditoriaCrear, "factura", factura, desc, map[string]any{"devolucionId": d.ID, "notaDeCreditoId": d.NotaID})
	}
	// Cuánto, de dónde sale la plata y la nota (jornada del vendedor, 8).
	como := facturacion.ComoVuelveLaPlata(p.Destino)
	if p.Destino == facturacion.DevolverPorAfuera {
		como = "por " + a.porDondeVuelve(ctx, d.ID, p.Destino)
	}
	return ok(map[string]any{"ok": facturacion.TextoDeLaDevolucion(d.Importe, como, a.s.fac.EtiquetaDeLaNota(ctx, d.NotaID)), "notaId": d.NotaID}), nil
}

// porDondeVuelve es el medio en palabras de una devolución: la bitácora decía
// «por afuera» de una que volvió por transferencia (mes simulado, M3S1-060).
func (a *API) porDondeVuelve(ctx context.Context, devolucion, destino string) string {
	// Repartida entre varios medios, los nombra a todos con su importe.
	if tramos, err := caja.TramosDeLaDevolucion(ctx, a.s.pool, devolucion); err == nil && len(tramos) > 1 {
		partes := make([]string, len(tramos))
		for i, t := range tramos {
			n, ok := nombreDelMedio[t.Medio]
			if !ok {
				n = strings.ReplaceAll(t.Medio, "_", " ")
			}
			partes[i] = n + " (" + formato.Importe(t.Importe) + ")"
		}
		return strings.Join(partes[:len(partes)-1], ", ") + " y " + partes[len(partes)-1]
	}
	var medio string
	if err := a.s.pool.QueryRow(ctx, `SELECT `+caja.MedioDeLaDevolucion+` FROM devoluciones d WHERE d.id::text = $1`, devolucion).Scan(&medio); err != nil {
		return destino
	}
	if n, ok := nombreDelMedio[medio]; ok {
		return n
	}
	return strings.ReplaceAll(medio, "_", " ")
}

// nombreDelMedio es el medio en minúscula, para una frase.
var nombreDelMedio = map[string]string{
	"efectivo": "efectivo", "debito": "débito", "credito": "crédito", "transferencia": "transferencia",
	"cuenta_corriente": "cuenta corriente", "cheque": "cheque", "mercado_pago": "Mercado Pago",
}

func (a *API) BuscarEnMostrador(ctx context.Context, r mostradorapi.BuscarEnMostradorRequestObject) (mostradorapi.BuscarEnMostradorResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.Buscar(ctx, r.Params.Q, r.Params.Sucursal, vacioANulo(r.Params.Cliente))
	return ok(v), err
}

func vacioANulo(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func (a *API) PreciosDelCliente(ctx context.Context, r mostradorapi.PreciosDelClienteRequestObject) (mostradorapi.PreciosDelClienteResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.PreciosPara(ctx, r.Body.VariantIds, vacioANulo(r.Body.CustomerId))
	return ok(v), err
}

func (a *API) BuscarClientesEnMostrador(ctx context.Context, r mostradorapi.BuscarClientesEnMostradorRequestObject) (mostradorapi.BuscarClientesEnMostradorResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.BuscarClientes(ctx, r.Params.Q)
	return ok(v), err
}

func (a *API) AltaRapidaDeCliente(ctx context.Context, r mostradorapi.AltaRapidaDeClienteRequestObject) (mostradorapi.AltaRapidaDeClienteResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	alta, l := LeerAltaRapida(map[string]any(*r.Body))
	if _, m := l.Primero(); m != "" {
		return ok(ResultadoAlta{Error: m}), nil
	}
	v, err := a.s.AltaRapida(ctx, ses, alta)
	return ok(v), err
}

func (a *API) ClientesRecientes(ctx context.Context, r mostradorapi.ClientesRecientesRequestObject) (mostradorapi.ClientesRecientesResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.ClientesRecientes(ctx, r.Params.Sucursal)
	return ok(v), err
}

func (o respuesta) VisitPresupuestoParaElMostradorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// PresupuestoParaElMostrador: el presupuesto que se trae a la venta por su
// número (mes simulado).
func (a *API) PresupuestoParaElMostrador(ctx context.Context, r mostradorapi.PresupuestoParaElMostradorRequestObject) (mostradorapi.PresupuestoParaElMostradorResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	p, err := a.s.PresupuestoParaElMostrador(ctx, r.Numero)
	var ep *ErrPresupuesto
	if errors.As(err, &ep) {
		return nil, plataforma.NuevoProblema(http.StatusUnprocessableEntity, ep.Msj)
	}
	if err != nil {
		return nil, err
	}
	return ok(p), nil
}

func (a *API) ClienteDelMostrador(ctx context.Context, r mostradorapi.ClienteDelMostradorRequestObject) (mostradorapi.ClienteDelMostradorResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	c, err := a.s.ClientePorID(ctx, r.Id)
	if c == nil {
		return respuesta{http.StatusOK, nil}, err
	}
	return ok(c), err
}

func (a *API) SaldoDeCuentaEnMostrador(ctx context.Context, r mostradorapi.SaldoDeCuentaEnMostradorRequestObject) (mostradorapi.SaldoDeCuentaEnMostradorResponseObject, error) {
	if _, err := puesto(ctx); err != nil {
		return nil, err
	}
	s, err := a.s.SaldoDeCuenta(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	pendientes, err := a.s.PedidosSinCobrar(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	informados, err := a.s.InformadosDe(ctx, r.Id)
	return ok(map[string]any{"saldo": s, "sinCobrar": pendientes, "informados": informados}), err
}

func (a *API) CobrarCuentaEnMostrador(ctx context.Context, r mostradorapi.CobrarCuentaEnMostradorRequestObject) (mostradorapi.CobrarCuentaEnMostradorResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	clave := ""
	if r.Body.Clave != nil {
		clave = *r.Body.Clave
	}
	v, err := a.s.CobrarCuenta(ctx, ses, r.Id, r.Body.BranchId, r.Body.Partes, clave, r.Body.DebeVisto)
	if err != nil {
		return nil, comoProblema(err)
	}
	return ok(v), nil
}

func (a *API) PresupuestoDeMostrador(ctx context.Context, r mostradorapi.PresupuestoDeMostradorRequestObject) (mostradorapi.PresupuestoDeMostradorResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	p, l := LeerPresupuesto(map[string]any(*r.Body))
	if _, m := l.Primero(); m != "" {
		return nil, plataforma.Invalido(map[string]string{"error": m})
	}
	id, numero, err := a.s.Presupuesto(ctx, ses, p)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": "Presupuesto " + numero + " emitido.", "quoteId": id, "numero": numero}), nil
}

func numeroONaN(p *float64) float64 {
	if p == nil {
		return math.NaN() // el NaN de JS llega como null
	}
	return *p
}

// DesvincularTerminal es solo del admin (el default prudente del comité
// final): soltar una terminal deja esa PC sin poder cobrar sin conexión.
func (a *API) DesvincularTerminal(ctx context.Context, r mostradorapi.DesvincularTerminalRequestObject) (mostradorapi.DesvincularTerminalResponseObject, error) {
	ses, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	locales := 0
	if r.Body.Pendientes != nil {
		locales = *r.Body.Pendientes
	}
	m, err := a.s.Desvincular(ctx, ses, r.Body.CajaId, locales)
	if err != nil {
		return nil, comoProblema(err)
	}
	return mensaje(m), nil
}

func (a *API) AbrirCaja(ctx context.Context, r mostradorapi.AbrirCajaRequestObject) (mostradorapi.AbrirCajaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	motivo, puesto := "", ""
	if r.Body.Motivo != nil {
		motivo = *r.Body.Motivo
	}
	if r.Body.CajaId != nil {
		puesto = *r.Body.CajaId
	}
	m, err := a.s.AbrirCaja(ctx, ses, r.Body.BranchId, numeroONaN(r.Body.FondoInicial), motivo, puesto, r.Body.Corregir != nil && *r.Body.Corregir)
	if err != nil {
		return nil, comoProblema(err)
	}
	return mensaje(m), nil
}

func (a *API) MovimientoDeCaja(ctx context.Context, r mostradorapi.MovimientoDeCajaRequestObject) (mostradorapi.MovimientoDeCajaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	var destino *string
	if r.Body.Destino != nil {
		d := string(*r.Body.Destino)
		destino = &d
	}
	m, err := a.s.MovimientoDeCaja(ctx, ses, r.Body.SessionId, string(r.Body.Tipo), numeroONaN(r.Body.Monto), r.Body.Motivo, destino, r.Body.Categoria)
	if err != nil {
		return nil, comoProblema(err)
	}
	return mensaje(m), nil
}

func (a *API) CerrarCaja(ctx context.Context, r mostradorapi.CerrarCajaRequestObject) (mostradorapi.CerrarCajaResponseObject, error) {
	ses, err := puesto(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.CerrarCaja(ctx, ses, r.Body.SessionId, numeroONaN(r.Body.Contado), r.Body.Notas, r.Body.Esperado)
	if err != nil {
		return nil, comoProblema(err)
	}
	return mensaje(m), nil
}

// --- lo que arman los handlers ---

// Pantalla es lo que lee page.tsx del mostrador.
type Pantalla struct {
	Turno        *caja.TurnoAbierto      `json:"turno"`
	Movimientos  []caja.Movimiento       `json:"movimientos"`
	Cierre       []caja.RenglonDelCierre `json:"cierre"`
	Ventas       []caja.VentaDeHoy       `json:"ventas"`
	ListaGeneral *string                 `json:"listaGeneral"`
	FondoBase    float64                 `json:"fondoBase"`
	// DescuentoLibrePct: la pantalla avisa apenas una venta lo pasa, antes
	// de cobrar, para llamar al admin mientras se termina de cargar.
	DescuentoLibrePct float64 `json:"descuentoLibrePct"`
	// MontoIdentificar: desde cuánto la B pide el DNI o CUIT (casos, 45).
	// Es el de ARCA e impuestos, el mismo que frena la emisión.
	MontoIdentificar float64 `json:"montoIdentificar"`
	// UltimoContado: lo que quedó contado al cerrar el último turno. La
	// apertura lo propone (caja.UltimoContado).
	UltimoContado *float64 `json:"ultimoContado"`
	// UltimoCierre: el último turno cerrado hoy, para reimprimir su papel.
	UltimoCierre *caja.TurnoCerrado `json:"ultimoCierre"`
	// Lotes: las tarjetas del turno por lote, para comparar con el cierre
	// del posnet (casos del mostrador, 22).
	Lotes []caja.LoteDelTurno `json:"lotes"`
}

// Pantalla junta el turno, sus movimientos, el cierre Z, las ventas de hoy,
// la lista general y el fondo de cambio de la sucursal.
// `quien` es el usuario de la terminal: el chip de la caja avisa lo que
// cargó otra persona (M2S2-063).
func (s *Servicio) Pantalla(ctx context.Context, sucursal, quien string) (Pantalla, error) {
	p := Pantalla{Movimientos: []caja.Movimiento{}, Cierre: []caja.RenglonDelCierre{}, Ventas: []caja.VentaDeHoy{}, Lotes: []caja.LoteDelTurno{}}
	if !plataforma.UUIDValido(sucursal) {
		return p, nil
	}
	var err error
	if p.Turno, err = caja.Abierto(ctx, s.pool, sucursal); err != nil {
		return p, err
	}
	if p.Ventas, err = caja.VentasDeHoy(ctx, s.pool, sucursal, s.ahora()); err != nil {
		return p, err
	}
	lista, err := ListaDelCliente(ctx, s.pool, nil)
	if err != nil {
		return p, err
	}
	p.ListaGeneral = lista.GeneralID
	if p.FondoBase, err = caja.FondoBase(ctx, s.pool, sucursal); err != nil {
		return p, err
	}
	if p.DescuentoLibrePct, err = PorcentajeLibre(ctx, s.pool); err != nil {
		return p, err
	}
	if p.MontoIdentificar, err = fiscal.UmbralVigente(ctx, s.pool, s.ahora()); err != nil {
		return p, err
	}
	if p.Turno == nil {
		if p.UltimoContado, err = caja.UltimoContado(ctx, s.pool, sucursal); err != nil {
			return p, err
		}
	}
	if p.UltimoCierre, err = caja.UltimoCierreDeHoy(ctx, s.pool, sucursal, s.ahora()); err != nil {
		return p, err
	}
	if p.Turno != nil {
		if p.Movimientos, err = caja.MovimientosDelTurnoPara(ctx, s.pool, p.Turno.ID, quien); err != nil {
			return p, err
		}
		if p.Cierre, err = caja.CierreDelTurno(ctx, s.pool, p.Turno.ID); err != nil {
			return p, err
		}
		if p.Lotes, err = caja.LotesDelTurno(ctx, s.pool, p.Turno.ID); err != nil {
			return p, err
		}
	}
	return p, nil
}

// Cobrar es cobrarVenta: la venta en línea, con su bitácora si es nueva. El
// comprobante fiscal lo emite Next después (facturación sigue en TS).
func (s *Servicio) Cobrar(ctx context.Context, ses *auth.Sesion, v VentaPedida) (ResultadoVenta, error) {
	r, err := s.RegistrarVenta(ctx, v, ses, ses.UserID)
	if err != nil {
		return r, err
	}
	if r.ClaveUsada {
		// La misma clave con otra venta adentro: no es la venta que se pide.
		return r, plataforma.NuevoProblema(http.StatusConflict, r.Error)
	}
	if !r.Ok {
		return r, nil
	}
	if r.Nueva {
		s.anotar(ctx, ses, sqlc.AccionAuditoriaCrear, "pedido", r.OrderID, DescripcionDeLaVenta(r), controlDeLaVenta(r))
	}
	return r, nil
}

// DescripcionDeLaVenta es el renglón de la bitácora de una venta: con lo que
// se dejó de cobrar y quién lo autorizó en la misma línea (mes simulado,
// M2S2-004 y M2S3-053), que antes iba solo en el detalle y no se veía.
func DescripcionDeLaVenta(r ResultadoVenta) string {
	desc := "Venta de mostrador " + r.Numero + " por " + formato.Importe(r.Total)
	if r.DejadoDeCobrar > 0.005 {
		desc += " · descuento de " + formato.Importe(r.DejadoDeCobrar)
	}
	return desc + leyendaDeFirma(r.Firma, r.AutorizadoPor)
}

// leyendaDeFirma es cómo se firmó, para la bitácora; sin la firma (una venta
// armada a mano en una prueba), con PIN como antes.
func leyendaDeFirma(f *autorizacion.Firma, nombre string) string {
	if f == nil {
		f = &autorizacion.Firma{Nombre: nombre, Como: autorizacion.FirmaPIN}
	}
	return f.Leyenda()
}

// controlDeLaVenta es el detalle de la bitácora: lo dejado de cobrar y quién
// lo autorizó (también va en columnas de orders, para sumarlo).
func controlDeLaVenta(r ResultadoVenta) any {
	if r.DejadoDeCobrar <= 0 && r.AutorizadoPor == "" && !r.BajoLista && r.CreditoSinAutorizar <= 0 {
		return nil
	}
	d := map[string]any{"dejadoDeCobrar": r.DejadoDeCobrar}
	if r.AutorizadoPor != "" {
		d["autorizadoPor"] = r.AutorizadoPor
	}
	if r.BajoLista {
		d["bajoListaSinAutorizar"] = true
	}
	if r.CreditoSinAutorizar > 0 {
		d["creditoSinAutorizar"] = r.CreditoSinAutorizar
	}
	return d
}

// FiscalPendiente es lo que Next necesita para emitir el comprobante de una
// venta de la cola.
type FiscalPendiente struct {
	CustomerID     *string               `json:"customerId"`
	ReceptorNombre string                `json:"receptorNombre"`
	Cuit           *string               `json:"cuit"`
	Lineas         []ventas.LineaDeVenta `json:"lineas"`
}

// ResultadoDeCola es lo que pasó con una venta de la cola.
type ResultadoDeCola struct {
	Clave   string           `json:"clave"`
	Estado  string           `json:"estado"` // sincronizada | rechazada | reintentar
	Numero  string           `json:"numero,omitempty"`
	OrderID string           `json:"orderId,omitempty"`
	Nueva   *bool            `json:"nueva,omitempty"`
	Motivo  string           `json:"motivo,omitempty"`
	Fiscal  *FiscalPendiente `json:"fiscal,omitempty"`
}

// Descarga es la respuesta de la cola.
type Descarga struct {
	Resultados []ResultadoDeCola `json:"resultados"`
	ServidorAt string            `json:"servidorAt"`
}

// Descargar es el drenaje de la cola (app/api/mostrador/ventas): una por una
// y en orden (la serie PED sigue el orden real de venta). Una regla de
// negocio es «rechazada» (no se arregla insistiendo); cualquier otra cosa,
// «reintentar». Las de la cola entran aunque pasen el límite de cuenta
// corriente: ya sucedieron.
func (s *Servicio) Descargar(ctx context.Context, ses *auth.Sesion, lote []VentaPedida) Descarga {
	out := Descarga{Resultados: []ResultadoDeCola{}}
	// En el orden en que se cobraron: la cola de la PC las lee por clave, al
	// azar, y A, B y C salían PED-1111, 1110 y 1109 (mes simulado, M2S3-099).
	lote = slices.Clone(lote)
	sort.SliceStable(lote, func(i, j int) bool {
		a, b := lote[i].CobradaAt, lote[j].CobradaAt
		if a == nil || b == nil {
			return a != nil
		}
		return a.Before(*b)
	})
	for _, v := range lote {
		// Quien vendió, no quien drena, si es alguien real. El TS lo decía y
		// no lo miraba: con un usuario que ya no existe, la caja (y el
		// movimiento de caja, con su clave foránea) fallaban y la venta
		// quedaba en «reintentar» para siempre.
		usuario := ses.UserID
		// Y solo con la firma de la sesión que la encoló: sin ella, cualquiera
		// que drenara la cola firmaba a nombre de otro vendedor real.
		firmada := v.UsuarioID != nil && v.FirmaUsuario != nil && s.FirmaValida(*v.FirmaUsuario, *v.UsuarioID, v.CobradaAt)
		if v.UsuarioID != nil && *v.UsuarioID != ses.UserID && !firmada {
			s.log.Warn("mostrador.drenaje: venta de otro usuario sin firma válida; queda a nombre de quien la sube",
				"clave", v.Clave, "dice", *v.UsuarioID, "sube", ses.UserID)
		}
		if v.UsuarioID != nil && *v.UsuarioID != ses.UserID && firmada {
			var existe bool
			// Y que sea alguien que atiende el mostrador: si no, cualquier
			// vendedor firmaba ventas a nombre del administrador.
			if err := s.pool.QueryRow(ctx, `
				SELECT exists(SELECT 1 FROM profiles WHERE user_id = $1 AND role = 'staff' AND staff_role IN ('admin', 'vendedor'))`,
				*v.UsuarioID).Scan(&existe); err == nil && existe {
				usuario = *v.UsuarioID
			}
		}
		v.Autorizado = true
		r, err := s.RegistrarVenta(ctx, v, ses, usuario)
		if err != nil {
			s.log.Error("mostrador.drenaje", "clave", v.Clave, "error", err)
			out.Resultados = append(out.Resultados, ResultadoDeCola{Clave: v.Clave, Estado: "reintentar", Motivo: "No se pudo guardar en este momento."})
			continue
		}
		if !r.Ok {
			out.Resultados = append(out.Resultados, ResultadoDeCola{Clave: v.Clave, Estado: "rechazada", Motivo: r.Error})
			continue
		}
		prov := ""
		if v.NumeroProvisorio != nil {
			prov = *v.NumeroProvisorio
		}
		if r.Nueva {
			desc := "Venta sin conexión " + prov + " → " + r.Numero + ", subida por " + ses.Nombre
			if r.BajoLista {
				// Ya pasó y no se rechaza, pero queda marcada: va en rojo en el
				// inicio del panel.
				desc += ": bajo lista sin autorizar (" + formato.Importe(r.DejadoDeCobrar) + ")"
			}
			if r.CreditoSinAutorizar > 0 {
				desc += ": a cuenta pasado el límite sin autorizar (" + formato.Importe(r.CreditoSinAutorizar) + ")"
			}
			s.anotar(ctx, ses, sqlc.AccionAuditoriaCrear, "pedido", r.OrderID, desc, controlDeLaVenta(r))
			// Y se avisa en el momento, no a fin de semana: el número
			// provisorio lo pone el puesto, así que «sin conexión» puede ser
			// un wifi apagado a propósito para no llamar al admin.
			if r.BajoLista || r.CreditoSinAutorizar > 0 {
				motivo, monto, credito := autorizacion.Precio, r.DejadoDeCobrar, r.CreditoSinAutorizar
				if !r.BajoLista {
					motivo, monto, credito = autorizacion.Credito, r.CreditoSinAutorizar, 0
				}
				s.aut.Avisar(ctx, "Venta sin conexión sin PIN", r.Numero+" de "+nombreDe(ctx, s, usuario, ses)+": "+
					autorizacion.QueSeAutoriza(motivo, monto, credito)+".")
			}
		}
		nueva := r.Nueva
		res := ResultadoDeCola{Clave: v.Clave, Estado: "sincronizada", Numero: r.Numero, OrderID: r.OrderID, Nueva: &nueva}
		// También si ya estaba: un reintento después de un corte puede haber
		// dejado la venta sin su comprobante. Emitir es idempotente (una
		// venta, un comprobante).
		if v.Comprobante == "fiscal" {
			// Con las líneas de la venta, ya con el descuento repartido (el TS
			// mandaba las de entrada: ver progreso.md, tanda 5).
			res.Fiscal = &FiscalPendiente{CustomerID: v.CustomerID, ReceptorNombre: v.ContactoNombre, Cuit: v.Cuit, Lineas: r.Lineas}
		}
		out.Resultados = append(out.Resultados, res)
	}
	out.ServidorAt = FechaJS(s.ahora())
	return out
}

// nombreDe es el nombre de quien vendió (el de la sesión, si es quien sube).
func nombreDe(ctx context.Context, s *Servicio, usuario string, ses *auth.Sesion) string {
	if usuario == ses.UserID {
		return ses.Nombre
	}
	var n string
	if err := s.pool.QueryRow(ctx, `SELECT name FROM "user" WHERE id = $1`, usuario).Scan(&n); err != nil {
		return ses.Nombre
	}
	return n
}
