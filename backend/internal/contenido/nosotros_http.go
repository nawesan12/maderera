package contenido

import (
	"context"
	"encoding/json"
	"net/http"

	"mjbj/internal/api/contenidoapi"
)

func (o respuesta) VisitNosotrosResponse(w http.ResponseWriter) error         { return o.escribir(w) }
func (o respuesta) VisitNosotrosDelPanelResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitGuardarEncabezadoDeNosotrosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitGuardarRelatoDeNosotrosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSubirFotoDeNosotrosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitBorrarFotoDeNosotrosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitCrearPartnerResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitEditarPartnerResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitBorrarPartnerResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitOrdenarPartnersResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) Nosotros(ctx context.Context, _ contenidoapi.NosotrosRequestObject) (contenidoapi.NosotrosResponseObject, error) {
	p, err := a.s.Nosotros(ctx)
	return ok(p), err
}

func (a *API) NosotrosDelPanel(ctx context.Context, _ contenidoapi.NosotrosDelPanelRequestObject) (contenidoapi.NosotrosDelPanelResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	p, err := a.s.NosotrosDelPanel(ctx)
	return ok(p), err
}

func (a *API) GuardarEncabezadoDeNosotros(ctx context.Context, r contenidoapi.GuardarEncabezadoDeNosotrosRequestObject) (contenidoapi.GuardarEncabezadoDeNosotrosResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	c, img, err := leerFormulario(r.Body, conArchivo{"foto", 9 << 20, "La foto pesa más de 8 MB."})
	if err != nil {
		return nil, err
	}
	return listo(), a.s.GuardarEncabezado(ctx, ses, FormEncabezado{
		Titulo: c["titulo"], Bajada: c["bajada"], Foto: img, QuitarFoto: marcado(c["quitarFoto"]),
	})
}

func (a *API) GuardarRelatoDeNosotros(ctx context.Context, r contenidoapi.GuardarRelatoDeNosotrosRequestObject) (contenidoapi.GuardarRelatoDeNosotrosResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	// Los bloques vuelven a JSON tal cual llegaron: los valida
	// internal/bloques, no el tipo generado del contrato.
	crudo, err := json.Marshal(r.Body.Bloques)
	if err != nil {
		return nil, err
	}
	p, err := a.s.GuardarRelato(ctx, ses, crudo, r.Body.Publicar)
	return ok(p), err
}

func (a *API) SubirFotoDeNosotros(ctx context.Context, r contenidoapi.SubirFotoDeNosotrosRequestObject) (contenidoapi.SubirFotoDeNosotrosResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	c, img, err := leerFormulario(r.Body, conArchivo{"archivo", 9 << 20, "La foto pesa más de 8 MB."})
	if err != nil {
		return nil, err
	}
	f, err := a.s.SubirFotoDePagina(ctx, img, c["alt"])
	if err != nil {
		return nil, err
	}
	return creado(f), nil
}

func (a *API) BorrarFotoDeNosotros(ctx context.Context, r contenidoapi.BorrarFotoDeNosotrosRequestObject) (contenidoapi.BorrarFotoDeNosotrosResponseObject, error) {
	if _, err := admin(ctx); err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarFotoDePagina(ctx, r.Id.String())
}

func (a *API) CrearPartner(ctx context.Context, r contenidoapi.CrearPartnerRequestObject) (contenidoapi.CrearPartnerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	c, img, err := leerFormulario(r.Body, conArchivo{"logo", 5 << 20, "El logo pesa más de 4 MB."})
	if err != nil {
		return nil, err
	}
	id, err := a.s.GuardarPartner(ctx, ses, FormPartner{
		Nombre: c["nombre"], Enlace: c["enlace"], Activa: marcado(c["activa"]), Logo: img, QuitarLogo: marcado(c["quitarLogo"]),
	})
	if err != nil {
		return nil, err
	}
	return creado(map[string]string{"id": id}), nil
}

func (a *API) EditarPartner(ctx context.Context, r contenidoapi.EditarPartnerRequestObject) (contenidoapi.EditarPartnerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	c, img, err := leerFormulario(r.Body, conArchivo{"logo", 5 << 20, "El logo pesa más de 4 MB."})
	if err != nil {
		return nil, err
	}
	_, err = a.s.GuardarPartner(ctx, ses, FormPartner{
		ID: r.Id.String(), Nombre: c["nombre"], Enlace: c["enlace"], Activa: marcado(c["activa"]), Logo: img, QuitarLogo: marcado(c["quitarLogo"]),
	})
	return listo(), err
}

func (a *API) BorrarPartner(ctx context.Context, r contenidoapi.BorrarPartnerRequestObject) (contenidoapi.BorrarPartnerResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarPartner(ctx, ses, r.Id.String())
}

func (a *API) OrdenarPartners(ctx context.Context, r contenidoapi.OrdenarPartnersRequestObject) (contenidoapi.OrdenarPartnersResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(r.Body.Ids))
	for i, id := range r.Body.Ids {
		ids[i] = id.String()
	}
	return listo(), a.s.OrdenarPartners(ctx, ses, ids)
}
