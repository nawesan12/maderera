package reportes

import (
	"context"
	"net/http"

	"mjbj/internal/api/reportesapi"
)

// Los números para crecer (casos de la dueña, 46, 49 y 50).

func (o respuesta) VisitProductosQueSeMuevenResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitClientesSinComprarResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCompararSucursalesResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCompararSucursalesArchivoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// ProductosQueSeMueven: lo más vendido y lo quieto. Mezcla los dos
// circuitos, como la reposición: el contador no entra.
func (a *API) ProductosQueSeMueven(ctx context.Context, r reportesapi.ProductosQueSeMuevenRequestObject) (reportesapi.ProductosQueSeMuevenResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/reportes/productos"); err != nil {
		return nil, err
	}
	v, err := a.s.ProductosQueSeMueven(ctx, texto(r.Params.Sucursal))
	return ok(v), err
}

// ClientesSinComprar: los que compraban seguido y dejaron de venir.
func (a *API) ClientesSinComprar(ctx context.Context, r reportesapi.ClientesSinComprarRequestObject) (reportesapi.ClientesSinComprarResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/clientes/sin-comprar"); err != nil {
		return nil, err
	}
	dias := 0
	if r.Params.Dias != nil {
		dias = *r.Params.Dias
	}
	v, err := a.s.ClientesDormidos(ctx, dias)
	return ok(v), err
}

// CompararSucursales: lado a lado en el mismo período; al contador, solo lo
// facturado entero, como en Reportes.
func (a *API) CompararSucursales(ctx context.Context, r reportesapi.CompararSucursalesRequestObject) (reportesapi.CompararSucursalesResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/reportes/sucursales")
	if err != nil {
		return nil, err
	}
	v, err := a.s.CompararSucursales(ctx, a.periodo(r.Params.Periodo), filtrosDe(ses, "", ""))
	return ok(v), err
}

// CompararSucursalesArchivo es la misma comparación para Excel.
func (a *API) CompararSucursalesArchivo(ctx context.Context, r reportesapi.CompararSucursalesArchivoRequestObject) (reportesapi.CompararSucursalesArchivoResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/reportes/sucursales")
	if err != nil {
		return nil, err
	}
	p := a.periodo(r.Params.Periodo)
	v, err := a.s.CompararSucursales(ctx, p, filtrosDe(ses, "", ""))
	if err != nil {
		return nil, err
	}
	return exportar("sucursales-"+ClaveDelArchivo(p)+".csv", CsvComparacionDeSucursales(v), texto(r.Params.Formato), "Sucursales")
}

func (o respuesta) VisitCompradoYVendidoResponse(w http.ResponseWriter) error { return o.escribir(w) }

// CompradoYVendido: lo comprado contra lo vendido de cada medida en el mes
// (casos de compras, 22). Mezcla los dos circuitos: el contador no entra.
func (a *API) CompradoYVendido(ctx context.Context, r reportesapi.CompradoYVendidoRequestObject) (reportesapi.CompradoYVendidoResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/reportes/compras-y-ventas"); err != nil {
		return nil, err
	}
	v, err := a.s.CompradoYVendidoDelMes(ctx, a.mes(r.Params.Periodo), texto(r.Params.Buscar))
	return ok(v), err
}
