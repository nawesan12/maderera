package contenido

import (
	"context"
	"net/http"

	"mjbj/internal/api/contenidoapi"
	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
)

func (o respuesta) VisitTextosDelSitioResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitGuardarTextoDelSitioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitSubirImagenDeCampanaResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// SubirImagenDeCampana guarda la foto de una campaña de correo. Va acá porque
// contenido es quien tiene el disco de las subidas; el permiso es el de
// Campañas (panel sin objeciones, 17/12/2026: había que pegar una dirección).
func (a *API) SubirImagenDeCampana(ctx context.Context, r contenidoapi.SubirImagenDeCampanaRequestObject) (contenidoapi.SubirImagenDeCampanaResponseObject, error) {
	if _, err := auth.Exigir(ctx, roles.QuienEntra("/admin/campanas")...); err != nil {
		return nil, err
	}
	_, img, err := leerFormulario(r.Body, conImagen)
	if err != nil {
		return nil, err
	}
	if img == nil || len(img.Datos) == 0 {
		return nil, plataforma.Invalido(map[string]string{"imagen": "Elegí una foto."})
	}
	url, err := a.s.guardarImagenDe(img, "campana", "imagen")
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"url": *url}), nil
}

func (o respuesta) VisitSubirImagenDelSitioResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

func (a *API) TextosDelSitio(ctx context.Context, _ contenidoapi.TextosDelSitioRequestObject) (contenidoapi.TextosDelSitioResponseObject, error) {
	t, err := a.s.TextosDelSitio(ctx)
	return ok(t), err
}

func (a *API) GuardarTextoDelSitio(ctx context.Context, r contenidoapi.GuardarTextoDelSitioRequestObject) (contenidoapi.GuardarTextoDelSitioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	return listo(), a.s.GuardarTexto(ctx, ses, r.Clave, r.Body.Valor)
}

func (a *API) SubirImagenDelSitio(ctx context.Context, r contenidoapi.SubirImagenDelSitioRequestObject) (contenidoapi.SubirImagenDelSitioResponseObject, error) {
	ses, err := admin(ctx)
	if err != nil {
		return nil, err
	}
	_, img, err := leerFormulario(r.Body, conImagen)
	if err != nil {
		return nil, err
	}
	url, err := a.s.SubirImagenDelSitio(ctx, ses, r.Clave, img)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"url": url}), nil
}
