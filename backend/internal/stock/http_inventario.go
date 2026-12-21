package stock

import (
	"context"
	"math"
	"net/http"

	"mjbj/internal/api/stockapi"
	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
)

// El inventario por sectores (casos, 57). Entran los de la pantalla
// /admin/stock/inventario: los mismos que ajustan el stock.

func (o respuesta) VisitInventariosResponse(w http.ResponseWriter) error        { return o.escribir(w) }
func (o respuesta) VisitAbrirInventarioResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitVerInventarioResponse(w http.ResponseWriter) error      { return o.escribir(w) }
func (o respuesta) VisitAnularInventarioResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitCerrarInventarioResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitConteosDelSectorResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitContarEnInventarioResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitDiferenciasDeInventarioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSumarSectorDeInventarioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitTerminarSectorDeInventarioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

func cuentan(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/stock/inventario")...)
}

func sinContenido() respuesta { return respuesta{codigo: http.StatusNoContent} }

func (a *API) Inventarios(ctx context.Context, _ stockapi.InventariosRequestObject) (stockapi.InventariosResponseObject, error) {
	if _, err := cuentan(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.Inventarios(ctx)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) AbrirInventario(ctx context.Context, r stockapi.AbrirInventarioRequestObject) (stockapi.AbrirInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	v, err := a.s.AbrirInventario(ctx, ses, r.Body.SucursalId, r.Body.Sectores)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) VerInventario(ctx context.Context, r stockapi.VerInventarioRequestObject) (stockapi.VerInventarioResponseObject, error) {
	if _, err := cuentan(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.VerInventario(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) SumarSectorDeInventario(ctx context.Context, r stockapi.SumarSectorDeInventarioRequestObject) (stockapi.SumarSectorDeInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.s.SumarSector(ctx, ses, r.Id, r.Body.Nombre); err != nil {
		return nil, err
	}
	return sinContenido(), nil
}

func (a *API) ConteosDelSector(ctx context.Context, r stockapi.ConteosDelSectorRequestObject) (stockapi.ConteosDelSectorResponseObject, error) {
	if _, err := cuentan(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.ConteosDelSector(ctx, r.Id, r.Sector)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) ContarEnInventario(ctx context.Context, r stockapi.ContarEnInventarioRequestObject) (stockapi.ContarEnInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	var cantidad *float64
	if r.Body.Cantidad != nil {
		c := LeerCantidad(*r.Body.Cantidad)
		if math.IsNaN(c) {
			return nil, plataforma.Invalido(map[string]string{"cantidad": "La cantidad tiene que ser un número, sin letras."})
		}
		cantidad = &c
	}
	m, err := a.s.Contar(ctx, ses, r.Id, r.Sector, r.Body.VariantId, cantidad)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": m}), nil
}

func (a *API) TerminarSectorDeInventario(ctx context.Context, r stockapi.TerminarSectorDeInventarioRequestObject) (stockapi.TerminarSectorDeInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.s.TerminarSector(ctx, ses, r.Id, r.Sector, r.Body.Terminado); err != nil {
		return nil, err
	}
	return sinContenido(), nil
}

func (a *API) DiferenciasDeInventario(ctx context.Context, r stockapi.DiferenciasDeInventarioRequestObject) (stockapi.DiferenciasDeInventarioResponseObject, error) {
	if _, err := cuentan(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.Diferencias(ctx, r.Id)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

func (a *API) CerrarInventario(ctx context.Context, r stockapi.CerrarInventarioRequestObject) (stockapi.CerrarInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.CerrarInventario(ctx, ses, r.Id)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": m}), nil
}

func (a *API) AnularInventario(ctx context.Context, r stockapi.AnularInventarioRequestObject) (stockapi.AnularInventarioResponseObject, error) {
	ses, err := cuentan(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.AnularInventario(ctx, ses, r.Id)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": m}), nil
}
