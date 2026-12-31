package profesionales

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"mjbj/internal/api/profesionalesapi"
	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cuit"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// API son los handlers de api/profesionales.yaml.
type API struct {
	s       *Servicio
	lim     *limites.Limitador
	interna plataforma.ConfigInterna
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, lim *limites.Limitador, interna plataforma.ConfigInterna) *API {
	return &API{s: s, lim: lim, interna: interna}
}

var _ profesionalesapi.StrictServerInterface = (*API)(nil)

type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func ok(v any) respuesta { return respuesta{http.StatusOK, v} }

func listo(m string) respuesta { return ok(map[string]string{"ok": m}) }

func (o respuesta) VisitAnotarseAEventoResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitAprobarSolicitudResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitAsistentesDeEventoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitAvisarInscripcionPorPagoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCambiarEstadoEventoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCrearEventoResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitEstadoProfesionalResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitListarEventosAdminResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitListarSolicitudesProfesionalesResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitListasAsignablesResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitMandarRecordatoriosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitMarcarAsistenciaResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitRechazarSolicitudResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitResumenProfesionalesResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSolicitarAccesoProfesionalResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// El panel sigue el ACCESO de la pantalla (el TS pedía solo ser personal: el
// depósito y el aserradero, que no entran a la pantalla, podían aprobar).
func panelProfesionales(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/profesionales")...)
}

func panelEventos(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/eventos")...)
}

func espera(v limites.Veredicto) error {
	return plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
}

/* ------------------------------ profesionales ------------------------------ */

func (a *API) ListarSolicitudesProfesionales(ctx context.Context, _ profesionalesapi.ListarSolicitudesProfesionalesRequestObject) (profesionalesapi.ListarSolicitudesProfesionalesResponseObject, error) {
	if _, err := panelProfesionales(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.Solicitudes(ctx)
	return ok(l), err
}

func (a *API) ListasAsignables(ctx context.Context, _ profesionalesapi.ListasAsignablesRequestObject) (profesionalesapi.ListasAsignablesResponseObject, error) {
	if _, err := panelProfesionales(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.Listas(ctx)
	return ok(l), err
}

func (a *API) ResumenProfesionales(ctx context.Context, _ profesionalesapi.ResumenProfesionalesRequestObject) (profesionalesapi.ResumenProfesionalesResponseObject, error) {
	if _, err := panelProfesionales(ctx); err != nil {
		return nil, err
	}
	r, err := a.s.Resumen(ctx)
	return ok(r), err
}

func (a *API) AprobarSolicitud(ctx context.Context, r profesionalesapi.AprobarSolicitudRequestObject) (profesionalesapi.AprobarSolicitudResponseObject, error) {
	ses, err := panelProfesionales(ctx)
	if err != nil {
		return nil, err
	}
	id, lista, limite, l := ValidarAprobar(*r.Body)
	if !l.Ok() {
		return nil, invalido("No pudimos identificar esa solicitud. Recargá la pantalla y probá de nuevo.")
	}
	// La condición frente al IVA y el plazo viajan en el mismo formulario
	// (M2S1-020, M2S1-137); fuera del esquema de zod del TS, que no los tenía.
	var op Aprobacion
	if v, ok := (*r.Body)["condicionIva"].(string); ok {
		op.CondicionIva = strings.TrimSpace(v)
	}
	if v, ok := (*r.Body)["diasCredito"].(string); ok && strings.TrimSpace(v) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, invalido("Revisá a cuántos días paga.")
		}
		op.DiasCredito = &n
	}
	m, err := a.s.Aprobar(ctx, ses, id, lista, limite, op)
	if err != nil {
		return nil, err
	}
	return listo(m), nil
}

func (a *API) EnlaceDeAcceso(ctx context.Context, r profesionalesapi.EnlaceDeAccesoRequestObject) (profesionalesapi.EnlaceDeAccesoResponseObject, error) {
	ses, err := panelProfesionales(ctx)
	if err != nil {
		return nil, err
	}
	url, nombre, telefono, err := a.s.EnlaceDeAcceso(ctx, ses, r.Id.String())
	if err != nil {
		return nil, err
	}
	return profesionalesapi.EnlaceDeAcceso200JSONResponse{Url: url, Nombre: nombre, Telefono: telefono}, nil
}

func (a *API) RechazarSolicitud(ctx context.Context, r profesionalesapi.RechazarSolicitudRequestObject) (profesionalesapi.RechazarSolicitudResponseObject, error) {
	ses, err := panelProfesionales(ctx)
	if err != nil {
		return nil, err
	}
	id, motivo, l := ValidarRechazar(*r.Body)
	if err := l.Problema(); err != nil {
		return nil, err
	}
	if err := a.s.Rechazar(ctx, ses, id, motivo); err != nil {
		return nil, err
	}
	return listo("Solicitud rechazada. Le avisamos por correo."), nil
}

func (a *API) SolicitarAccesoProfesional(ctx context.Context, r profesionalesapi.SolicitarAccesoProfesionalRequestObject) (profesionalesapi.SolicitarAccesoProfesionalResponseObject, error) {
	f, l := ValidarSolicitud(*r.Body)
	if err := l.Problema(); err != nil {
		return nil, err
	}
	// El freno, además de la de una pendiente por documento: por documento
	// (el que probó varias veces) y, con un techo alto, por conexión (la cola
	// del panel no se llena desde un solo lugar cambiando un dígito). Por IP
	// sola culpaba a quien compartía la conexión (M3S2-033).
	if v := a.lim.Permitido(ctx, limites.Profesional, "doc:"+cuit.SoloDigitos(f.DocumentoNumero)); !v.Permitido {
		return nil, espera(v)
	}
	ip := plataforma.IPDelCliente(plataforma.PedidoDe(ctx))
	if v := a.lim.Permitido(ctx, limites.ProfesionalPorIP, "ip:"+ip); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests,
			"Recibimos muchas solicitudes desde esta conexión. Esperá "+limites.CuantoFalta(v.EsperaSegundos)+" o escribinos por WhatsApp.")
	}
	m, err := a.s.Solicitar(ctx, auth.DeContexto(ctx), f)
	if err != nil {
		return nil, err
	}
	return listo(m), nil
}

func (a *API) EstadoProfesional(ctx context.Context, _ profesionalesapi.EstadoProfesionalRequestObject) (profesionalesapi.EstadoProfesionalResponseObject, error) {
	e, err := a.s.Estado(ctx, auth.DeContexto(ctx))
	return ok(e), err
}

/* ------------------------------ eventos ------------------------------ */

func (a *API) ListarEventosAdmin(ctx context.Context, _ profesionalesapi.ListarEventosAdminRequestObject) (profesionalesapi.ListarEventosAdminResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.Eventos(ctx)
	return ok(l), err
}

func (a *API) AsistentesDeEvento(ctx context.Context, r profesionalesapi.AsistentesDeEventoRequestObject) (profesionalesapi.AsistentesDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.Asistentes(ctx, r.Id.String())
	return ok(l), err
}

func (a *API) CrearEvento(ctx context.Context, r profesionalesapi.CrearEventoRequestObject) (profesionalesapi.CrearEventoResponseObject, error) {
	ses, err := panelEventos(ctx)
	if err != nil {
		return nil, err
	}
	f, l := ValidarEvento(*r.Body)
	if err := l.Problema(); err != nil {
		return nil, err
	}
	editado, err := a.s.GuardarEvento(ctx, f)
	if err != nil {
		return nil, err
	}
	// Los eventos tienen cupo y cobran: quién los carga y los publica queda en
	// la bitácora (mes simulado, M2S3-017).
	accion, verbo := sqlc.AccionAuditoriaCrear, "Cargó el evento «"
	if editado {
		accion, verbo = sqlc.AccionAuditoriaEditar, "Editó el evento «"
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, accion, "evento", f.ID, verbo+f.Titulo+"»", nil)
	if editado {
		return listo("Evento actualizado."), nil
	}
	return listo("Evento creado como borrador. Revisalo y publicalo."), nil
}

func (a *API) CambiarEstadoEvento(ctx context.Context, r profesionalesapi.CambiarEstadoEventoRequestObject) (profesionalesapi.CambiarEstadoEventoResponseObject, error) {
	ses, err := panelEventos(ctx)
	if err != nil {
		return nil, err
	}
	id, estado, l := ValidarEstadoEvento(*r.Body)
	if !l.Ok() {
		return nil, invalido("No pudimos identificar ese evento. Recargá la pantalla y probá de nuevo.")
	}
	var titulo string
	_ = a.s.pool.QueryRow(ctx, `select titulo from events where id = $1`, id).Scan(&titulo)
	if err := a.s.CambiarEstadoEvento(ctx, id, estado); err != nil {
		return nil, err
	}
	bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "evento", id,
		"Evento «"+titulo+"»: "+estado, nil)
	return listo(TextoDeEstado[estado]), nil
}

func (a *API) MarcarAsistencia(ctx context.Context, r profesionalesapi.MarcarAsistenciaRequestObject) (profesionalesapi.MarcarAsistenciaResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	id, estado, l := ValidarAsistencia(*r.Body)
	if !l.Ok() {
		return nil, invalido("No pudimos registrar la asistencia. Recargá la pantalla y probá de nuevo.")
	}
	if err := a.s.MarcarAsistencia(ctx, id, estado); err != nil {
		return nil, err
	}
	return listo("Listo."), nil
}

func (a *API) MandarRecordatorios(ctx context.Context, _ profesionalesapi.MandarRecordatoriosRequestObject) (profesionalesapi.MandarRecordatoriosResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	n, err := a.s.EnviarRecordatorios(ctx)
	if err != nil {
		return nil, err
	}
	return listo(textoDeRecordatorios(n)), nil
}

func textoDeRecordatorios(n int) string {
	switch n {
	case 0:
		return "No hay anotados sin avisar."
	case 1:
		return "Salió 1 recordatorio."
	}
	return fmt.Sprintf("Salieron %d recordatorios.", n)
}

func (o respuesta) VisitBorrarEventoResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitRecordarEventoResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) BorrarEvento(ctx context.Context, r profesionalesapi.BorrarEventoRequestObject) (profesionalesapi.BorrarEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	if err := a.s.BorrarEvento(ctx, r.Id.String()); err != nil {
		return nil, err
	}
	return listo("Evento borrado."), nil
}

func (a *API) RecordarEvento(ctx context.Context, r profesionalesapi.RecordarEventoRequestObject) (profesionalesapi.RecordarEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	n, err := a.s.RecordarEvento(ctx, r.Id.String())
	if err != nil {
		return nil, err
	}
	return listo(textoDeRecordatorios(n)), nil
}

func (a *API) AnotarseAEvento(ctx context.Context, r profesionalesapi.AnotarseAEventoRequestObject) (profesionalesapi.AnotarseAEventoResponseObject, error) {
	f, l := ValidarAnotarse(*r.Body)
	if err := l.Problema(); err != nil {
		return nil, err
	}
	// El evento con precio crea una preferencia real en Mercado Pago por
	// inscripción: esto impide las mil con mil correos desde el mismo lado.
	ip := plataforma.IPDelCliente(plataforma.PedidoDe(ctx))
	// Por correo el de siempre; por conexión, un techo alto: el wifi de un
	// taller lo comparten varias personas (mes 23).
	if v := a.lim.Permitido(ctx, limites.EventoPorIP, "ip:"+ip); !v.Permitido {
		return nil, espera(v)
	}
	if v := a.lim.Permitido(ctx, limites.Evento, "correo:"+strings.ToLower(f.Email)); !v.Permitido {
		return nil, espera(v)
	}
	ses := auth.DeContexto(ctx)
	e, err := a.s.Estado(ctx, ses)
	if err != nil {
		return nil, err
	}
	var userID *string
	if ses != nil {
		userID = &ses.UserID
	}
	ins, err := a.s.Anotar(ctx, f, e.cuentaDelEvento, userID, e.EventosProfesionales)
	if err != nil {
		return nil, err
	}
	return ok(ins), nil
}

func (o respuesta) VisitNoVoyAlEventoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// NoVoyAlEvento libera el lugar de quien se anotó con su cuenta (no_voy.go).
func (a *API) NoVoyAlEvento(ctx context.Context, r profesionalesapi.NoVoyAlEventoRequestObject) (profesionalesapi.NoVoyAlEventoResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.s.NoVoy(ctx, ses.UserID, r.Id.String()); err != nil {
		return nil, err
	}
	return listo("Listo, liberamos tu lugar. Gracias por avisar."), nil
}

func (a *API) AvisarInscripcionPorPago(ctx context.Context, r profesionalesapi.AvisarInscripcionPorPagoRequestObject) (profesionalesapi.AvisarInscripcionPorPagoResponseObject, error) {
	if !a.interna.EsInterno(plataforma.PedidoDe(ctx)) {
		return nil, plataforma.NuevoProblema(http.StatusForbidden, "Solo el servidor.")
	}
	a.s.AvisarInscripcionPorPago(ctx, r.Body.CustomerId.String())
	return listo("Listo."), nil
}
