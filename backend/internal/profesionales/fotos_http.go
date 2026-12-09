package profesionales

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"mjbj/internal/api/profesionalesapi"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Los handlers de la galería y la crónica de un evento. El mismo ACCESO que
// la pantalla de eventos.

func creado(v any) respuesta { return respuesta{http.StatusCreated, v} }

func (o respuesta) VisitFotosDeEventoResponse(w http.ResponseWriter) error     { return o.escribir(w) }
func (o respuesta) VisitSubirFotoDeEventoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitOrdenarFotosDeEventoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitDescribirFotoDeEventoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitBorrarFotoDeEventoResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCronicaDeEventoResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitGuardarCronicaDeEventoResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

// La foto llega en multipart, en el campo «archivo». El panel la achica
// antes de mandarla (lib/imagenes/preparar.ts); el tope es el del disco.
const topeFoto = 9 << 20

func leerFoto(r *multipart.Reader) ([]byte, string, error) {
	for {
		p, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", plataforma.NuevoProblema(http.StatusBadRequest, "El formulario llegó cortado.")
		}
		if p.FormName() != "archivo" {
			_, _ = io.Copy(io.Discard, p)
			continue
		}
		datos, err := io.ReadAll(io.LimitReader(p, topeFoto+1))
		if err != nil {
			return nil, "", err
		}
		if len(datos) > topeFoto {
			return nil, "", plataforma.Invalido(map[string]string{"archivo": "La imagen pesa más de 8 MB."})
		}
		return datos, p.Header.Get("Content-Type"), nil
	}
}

func (a *API) FotosDeEvento(ctx context.Context, r profesionalesapi.FotosDeEventoRequestObject) (profesionalesapi.FotosDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	l, err := a.s.FotosDeEvento(ctx, r.Id.String())
	return ok(l), err
}

func (a *API) SubirFotoDeEvento(ctx context.Context, r profesionalesapi.SubirFotoDeEventoRequestObject) (profesionalesapi.SubirFotoDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	datos, tipo, err := leerFoto(r.Body)
	if err != nil {
		return nil, err
	}
	f, err := a.s.SubirFoto(ctx, r.Id.String(), datos, tipo)
	if err != nil {
		return nil, err
	}
	return creado(f), nil
}

func (a *API) OrdenarFotosDeEvento(ctx context.Context, r profesionalesapi.OrdenarFotosDeEventoRequestObject) (profesionalesapi.OrdenarFotosDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	ids := make([]string, len(r.Body.Ids))
	for i, id := range r.Body.Ids {
		ids[i] = id.String()
	}
	if err := a.s.OrdenarFotos(ctx, r.Id.String(), ids); err != nil {
		return nil, err
	}
	return listo("Orden guardado."), nil
}

func (a *API) DescribirFotoDeEvento(ctx context.Context, r profesionalesapi.DescribirFotoDeEventoRequestObject) (profesionalesapi.DescribirFotoDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	ev, err := a.s.DescribirFoto(ctx, r.FotoId.String(), r.Body.Alt)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"eventId": ev}), nil
}

func (a *API) BorrarFotoDeEvento(ctx context.Context, r profesionalesapi.BorrarFotoDeEventoRequestObject) (profesionalesapi.BorrarFotoDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	ev, err := a.s.BorrarFoto(ctx, r.FotoId.String())
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"eventId": ev}), nil
}

func (a *API) CronicaDeEvento(ctx context.Context, r profesionalesapi.CronicaDeEventoRequestObject) (profesionalesapi.CronicaDeEventoResponseObject, error) {
	if _, err := panelEventos(ctx); err != nil {
		return nil, err
	}
	c, err := a.s.CronicaDeEvento(ctx, r.Id.String())
	return ok(c), err
}

func (a *API) GuardarCronicaDeEvento(ctx context.Context, r profesionalesapi.GuardarCronicaDeEventoRequestObject) (profesionalesapi.GuardarCronicaDeEventoResponseObject, error) {
	ses, err := panelEventos(ctx)
	if err != nil {
		return nil, err
	}
	// Los bloques vuelven a JSON tal cual llegaron: los valida
	// internal/bloques, no el tipo generado del contrato.
	crudo, err := json.Marshal(r.Body.Bloques)
	if err != nil {
		return nil, err
	}
	c, err := a.s.GuardarCronica(ctx, r.Id.String(), crudo, r.Body.Publicar)
	if err != nil {
		return nil, err
	}
	// Publicar cambia lo que ve el sitio: queda en la bitácora. El borrador
	// que se guarda solo mientras se escribe, no (serían cientos).
	if r.Body.Publicar {
		var titulo string
		_ = a.s.pool.QueryRow(ctx, `select titulo from events where id = $1`, r.Id.String()).Scan(&titulo)
		bitacora.Anotar(ctx, sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEditar, "evento", r.Id.String(),
			"Publicó la crónica del evento «"+titulo+"»", nil)
	}
	return ok(c), nil
}
