package precios

import (
	"context"
	"net/http"
	"time"

	"mjbj/internal/api/preciosapi"
	"mjbj/internal/plataforma"
)

func (o respuesta) VisitAjustesProgramadosResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitProgramarAjusteResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitCancelarAjusteProgramadoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// AjustesProgramados son los ajustes que esperan su día (casos, 56).
func (a *API) AjustesProgramados(ctx context.Context, _ preciosapi.AjustesProgramadosRequestObject) (preciosapi.AjustesProgramadosResponseObject, error) {
	if _, err := gestion(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.Programados(ctx)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

// ProgramarAjuste guarda el ajuste para que entre solo.
func (a *API) ProgramarAjuste(ctx context.Context, r preciosapi.ProgramarAjusteRequestObject) (preciosapi.ProgramarAjusteResponseObject, error) {
	ses, err := gestion(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	para, bien := LeerMomento(b.Para)
	if !bien {
		return nil, plataforma.Invalido(map[string]string{"para": "Elegí el día y la hora."})
	}
	m, err := a.s.Programar(ctx, ses, PedidoDeAjuste{b.Porcentaje, texto(b.Categoria), texto(b.Rubro), texto(b.ListaSlug),
		texto(b.Base), texto(b.Redondeo), texto(b.Motivo), texto(b.Proveedor), texto(b.Marca)}, para, time.Now())
	if err != nil {
		return nil, err
	}
	return mensaje(m), nil
}

// CancelarAjusteProgramado lo cancela mientras no entró.
func (a *API) CancelarAjusteProgramado(ctx context.Context, r preciosapi.CancelarAjusteProgramadoRequestObject) (preciosapi.CancelarAjusteProgramadoResponseObject, error) {
	ses, err := gestion(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.CancelarProgramado(ctx, ses, r.Id)
	if err != nil {
		return nil, err
	}
	return mensaje(m), nil
}
