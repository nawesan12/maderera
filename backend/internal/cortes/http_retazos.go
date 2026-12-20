package cortes

import (
	"context"
	"net/http"

	"mjbj/internal/api/cortesapi"
	"mjbj/internal/auth"
	"mjbj/internal/roles"
)

// Los retazos: los ve y los carga quien entra a /admin/retazos (el
// aserradero también: los guarda desde la ficha del corte).

func (o respuesta) VisitListarRetazosResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitGuardarRetazoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCambiarRetazoResponse(w http.ResponseWriter) error { return o.escribir(w) }

func retazos(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/retazos")...)
}

func entero(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func (a *API) ListarRetazos(ctx context.Context, r cortesapi.ListarRetazosRequestObject) (cortesapi.ListarRetazosResponseObject, error) {
	if _, err := retazos(ctx); err != nil {
		return nil, err
	}
	estado := ""
	if r.Params.Estado != nil {
		estado = string(*r.Params.Estado)
	}
	v, err := a.s.ListarRetazos(ctx, FiltroDeRetazos{
		Largo: entero(r.Params.Largo), Ancho: entero(r.Params.Ancho), Material: texto(r.Params.Material),
		Sucursal: texto(r.Params.Sucursal), Estado: estado, Corte: texto(r.Params.Corte),
	})
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) GuardarRetazo(ctx context.Context, r cortesapi.GuardarRetazoRequestObject) (cortesapi.GuardarRetazoResponseObject, error) {
	ses, err := retazos(ctx)
	if err != nil {
		return nil, err
	}
	b := r.Body
	v, err := a.s.GuardarRetazo(ctx, ses, NuevoRetazo{
		Largo: b.Largo, Ancho: b.Ancho, Material: texto(b.Material), VariantID: texto(b.VariantId),
		Sucursal: texto(b.Sucursal), Corte: texto(b.Corte), Notas: texto(b.Notas),
	})
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) CambiarRetazo(ctx context.Context, r cortesapi.CambiarRetazoRequestObject) (cortesapi.CambiarRetazoResponseObject, error) {
	ses, err := retazos(ctx)
	if err != nil {
		return nil, err
	}
	v, err := a.s.CambiarRetazo(ctx, ses, r.Id.String(), string(r.Body.Estado))
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, retazoNoEsta
	}
	return ok(v), nil
}
