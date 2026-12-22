package compras

import (
	"context"
	"net/http"

	"mjbj/internal/api/comprasapi"
)

func (o respuesta) VisitUltimaListaDeProveedorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitDeshacerListaDeProveedorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// UltimaListaDeProveedor es la última lista que se puede deshacer (casos, 58).
func (a *API) UltimaListaDeProveedor(ctx context.Context, r comprasapi.UltimaListaDeProveedorRequestObject) (comprasapi.UltimaListaDeProveedorResponseObject, error) {
	if _, err := proveedores(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.UltimaListaDe(ctx, r.Params.SupplierId)
	if err != nil {
		return nil, err
	}
	return ok(v), nil
}

// DeshacerListaDeProveedor vuelve atrás la última lista del proveedor.
func (a *API) DeshacerListaDeProveedor(ctx context.Context, r comprasapi.DeshacerListaDeProveedorRequestObject) (comprasapi.DeshacerListaDeProveedorResponseObject, error) {
	ses, err := proveedores(ctx)
	if err != nil {
		return nil, err
	}
	m, err := a.s.DeshacerLista(ctx, ses, r.Body.SupplierId)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": m}), nil
}

func (o respuesta) VisitAparearCodigoDeProveedorResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// AparearCodigoDeProveedor guarda que un código de la lista del proveedor es
// una de nuestras medidas (casos de compras, 3 y 4).
func (a *API) AparearCodigoDeProveedor(ctx context.Context, r comprasapi.AparearCodigoDeProveedorRequestObject) (comprasapi.AparearCodigoDeProveedorResponseObject, error) {
	ses, err := proveedores(ctx)
	if err != nil {
		return nil, err
	}
	unidades := 0.0
	if r.Body.Unidades != nil {
		unidades = *r.Body.Unidades
	}
	nombre, err := a.s.AparearCodigo(ctx, ses, r.Body.SupplierId, r.Body.Codigo, r.Body.VariantId, unidades)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"ok": "Listo: «" + trimJS(r.Body.Codigo) + "» es " + nombre + ".", "nuestro": nombre}), nil
}

func (o respuesta) VisitComprasDelProductoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// ComprasDelProducto son las últimas compras y las listas de un producto,
// para su ficha (casos de compras, 7). Lleva costos: quien entra a Compras.
func (a *API) ComprasDelProducto(ctx context.Context, r comprasapi.ComprasDelProductoRequestObject) (comprasapi.ComprasDelProductoResponseObject, error) {
	if _, err := compras(ctx); err != nil {
		return nil, err
	}
	v, err := a.s.ComprasDe(ctx, r.Id)
	return ok(v), err
}
