package mayorista

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"mjbj/internal/api/mayoristasapi"
	"mjbj/internal/auth"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// API son las rutas de api/mayoristas.yaml.
type API struct {
	s   *Servicio
	lim *limites.Limitador
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, lim *limites.Limitador) *API { return &API{s: s, lim: lim} }

var _ mayoristasapi.StrictServerInterface = (*API)(nil)

type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	if o.codigo == http.StatusNoContent {
		w.WriteHeader(o.codigo)
		return nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func (o respuesta) VisitPanelDeMayoristasResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCrearListaMayoristaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitGuardarListaMayoristaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitMandarMoldavaPorCorreoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCatalogoMayoristaResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitPedidoMayoristaResponse(w http.ResponseWriter) error   { return o.escribir(w) }

// pdfArchivo es el PDF: nunca en una caché compartida (los precios son de
// una lista que no es pública).
type pdfArchivo Archivo

func (a pdfArchivo) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+a.Nombre+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(a.Datos)))
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(a.Datos)
	return err
}

func (a pdfArchivo) VisitPdfDeListaMoldavaResponse(w http.ResponseWriter) error { return a.escribir(w) }
func (a pdfArchivo) VisitPdfDeMoldavaDelClienteResponse(w http.ResponseWriter) error {
	return a.escribir(w)
}

// Pantalla es la del panel.
const Pantalla = "/admin/mayoristas"

func panel(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra(Pantalla)...)
}

// PanelDeMayoristas lee la pantalla.
func (a *API) PanelDeMayoristas(ctx context.Context, _ mayoristasapi.PanelDeMayoristasRequestObject) (mayoristasapi.PanelDeMayoristasResponseObject, error) {
	if _, err := panel(ctx); err != nil {
		return nil, err
	}
	p, err := a.s.DelPanel(ctx)
	return respuesta{http.StatusOK, p}, err
}

// Las listas son precios: solo el admin las crea o las cambia, como
// /admin/precios/listas.
func formLista(b *mayoristasapi.FormularioDeListaMayorista) FormLista {
	if b == nil {
		return FormLista{}
	}
	return FormLista{Nombre: b.Nombre, Porcentaje: b.Porcentaje, PedidoMinimo: b.PedidoMinimo}
}

// CrearListaMayorista da de alta una lista.
func (a *API) CrearListaMayorista(ctx context.Context, r mayoristasapi.CrearListaMayoristaRequestObject) (mayoristasapi.CrearListaMayoristaResponseObject, error) {
	ses, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	id, err := a.s.CrearLista(ctx, ses, formLista(r.Body))
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusCreated, map[string]string{"id": id}}, nil
}

// GuardarListaMayorista cambia una lista.
func (a *API) GuardarListaMayorista(ctx context.Context, r mayoristasapi.GuardarListaMayoristaRequestObject) (mayoristasapi.GuardarListaMayoristaResponseObject, error) {
	ses, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin)
	if err != nil {
		return nil, err
	}
	if err := a.s.GuardarLista(ctx, ses, r.Id.String(), formLista(r.Body)); err != nil {
		return nil, err
	}
	return respuesta{http.StatusNoContent, nil}, nil
}

// PdfDeListaMoldava baja la lista de Moldava de una lista.
func (a *API) PdfDeListaMoldava(ctx context.Context, r mayoristasapi.PdfDeListaMoldavaRequestObject) (mayoristasapi.PdfDeListaMoldavaResponseObject, error) {
	if _, err := panel(ctx); err != nil {
		return nil, err
	}
	x, err := a.s.PdfDeLista(ctx, r.Id.String())
	if err != nil {
		return nil, err
	}
	return pdfArchivo(x), nil
}

// PdfDeMoldavaDelCliente es la lista con los precios de la ficha.
func (a *API) PdfDeMoldavaDelCliente(ctx context.Context, r mayoristasapi.PdfDeMoldavaDelClienteRequestObject) (mayoristasapi.PdfDeMoldavaDelClienteResponseObject, error) {
	if _, err := panel(ctx); err != nil {
		return nil, err
	}
	x, err := a.s.PdfDelCliente(ctx, r.Id.String())
	if err != nil {
		return nil, err
	}
	return pdfArchivo(x), nil
}

// MandarMoldavaPorCorreo manda la lista por correo.
func (a *API) MandarMoldavaPorCorreo(ctx context.Context, r mayoristasapi.MandarMoldavaPorCorreoRequestObject) (mayoristasapi.MandarMoldavaPorCorreoResponseObject, error) {
	ses, err := panel(ctx)
	if err != nil {
		return nil, err
	}
	para, err := a.s.MandarPorCorreo(ctx, ses, r.Id.String())
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusOK, map[string]string{"para": para}}, nil
}

// CatalogoMayorista es lo que ve el revendedor.
func (a *API) CatalogoMayorista(ctx context.Context, _ mayoristasapi.CatalogoMayoristaRequestObject) (mayoristasapi.CatalogoMayoristaResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	c, err := a.s.CatalogoDe(ctx, ses)
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusOK, c}, nil
}

// PedidoMayorista es el pedido del revendedor: el mismo freno que comprar.
func (a *API) PedidoMayorista(ctx context.Context, r mayoristasapi.PedidoMayoristaRequestObject) (mayoristasapi.PedidoMayoristaResponseObject, error) {
	ses, err := auth.ExigirSesion(ctx)
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, invalido("renglones", "Elegí al menos un producto.")
	}
	if v := a.lim.Permitido(ctx, limites.Comprar, "usuario:"+ses.UserID); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	f := FormPedido{Entrega: string(r.Body.Entrega)}
	if r.Body.Direccion != nil {
		f.Direccion = *r.Body.Direccion
	}
	if r.Body.Notas != nil {
		f.Notas = *r.Body.Notas
	}
	for _, x := range r.Body.Renglones {
		f.Renglones = append(f.Renglones, Renglon{VarianteID: x.VarianteId.String(), Cantidad: x.Cantidad})
	}
	p, err := a.s.Pedir(ctx, ses, f)
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusCreated, p}, nil
}
