package conexiones

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"mjbj/internal/api/conexionesapi"
	"mjbj/internal/auth"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// API son las rutas de api/conexiones.yaml.
type API struct {
	s   *Servicio
	lim *limites.Limitador
}

// NuevaAPI arma los handlers.
func NuevaAPI(s *Servicio, lim *limites.Limitador) *API { return &API{s: s, lim: lim} }

var _ conexionesapi.StrictServerInterface = (*API)(nil)

type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func (o respuesta) VisitEstadoDeLasConexionesResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitAvisosDeConexionResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitCorreosEnviadosResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitReenviarCorreoResponse(w http.ResponseWriter) error   { return o.escribir(w) }
func (o respuesta) VisitListarExportacionesResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitPedirExportacionResponse(w http.ResponseWriter) error { return o.escribir(w) }

// zipArchivo es el .zip de la exportación: para bajar, nunca en una caché.
type zipArchivo struct {
	datos  []byte
	nombre string
}

func (z zipArchivo) VisitBajarExportacionResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+z.nombre+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(z.datos)))
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(z.datos)
	return err
}

func pantalla(ctx context.Context, ruta string) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra(ruta)...)
}

// EstadoDeLasConexiones es la pantalla Conexiones.
func (a *API) EstadoDeLasConexiones(ctx context.Context, _ conexionesapi.EstadoDeLasConexionesRequestObject) (conexionesapi.EstadoDeLasConexionesResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/conexiones"); err != nil {
		return nil, err
	}
	cs, err := a.s.Estado(ctx)
	return respuesta{http.StatusOK, map[string]any{"conexiones": cs}}, err
}

// AvisosDeConexion son los avisos del inicio: solo los ve el admin, que es
// quien puede volver a conectar.
func (a *API) AvisosDeConexion(ctx context.Context, _ conexionesapi.AvisosDeConexionRequestObject) (conexionesapi.AvisosDeConexionResponseObject, error) {
	if _, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin); err != nil {
		return nil, err
	}
	cs, err := a.s.Avisos(ctx)
	return respuesta{http.StatusOK, map[string]any{"avisos": cs}}, err
}

// CorreosEnviados es la pantalla Correos enviados.
func (a *API) CorreosEnviados(ctx context.Context, r conexionesapi.CorreosEnviadosRequestObject) (conexionesapi.CorreosEnviadosResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/correos"); err != nil {
		return nil, err
	}
	para := ""
	if r.Params.Para != nil {
		para = *r.Params.Para
	}
	c, err := a.s.DeUnaDireccion(ctx, para)
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusOK, c}, nil
}

// ReenviarCorreo vuelve a mandar un correo.
func (a *API) ReenviarCorreo(ctx context.Context, r conexionesapi.ReenviarCorreoRequestObject) (conexionesapi.ReenviarCorreoResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/correos")
	if err != nil {
		return nil, err
	}
	para := ""
	if r.Body != nil && r.Body.Para != nil {
		para = *r.Body.Para
	}
	x, err := a.s.Reenviar(ctx, ses, r.Id.String(), para)
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusOK, x}, nil
}

// ListarExportaciones son las últimas.
func (a *API) ListarExportaciones(ctx context.Context, _ conexionesapi.ListarExportacionesRequestObject) (conexionesapi.ListarExportacionesResponseObject, error) {
	if _, err := pantalla(ctx, "/admin/exportar"); err != nil {
		return nil, err
	}
	xs, err := a.s.Exportaciones(ctx)
	return respuesta{http.StatusOK, map[string]any{"exportaciones": xs}}, err
}

// PedirExportacion la deja pedida: el admin, tres por día.
func (a *API) PedirExportacion(ctx context.Context, r conexionesapi.PedirExportacionRequestObject) (conexionesapi.PedirExportacionResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/exportar")
	if err != nil {
		return nil, err
	}
	if r.Body == nil {
		return nil, plataforma.Invalido(map[string]string{"formato": "Elegí Excel o CSV."})
	}
	if v := a.lim.Permitido(ctx, limites.Exportacion, "usuario:"+ses.UserID); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	id, err := a.s.PedirExportacion(ctx, ses, string(r.Body.Formato))
	if err != nil {
		return nil, err
	}
	return respuesta{http.StatusAccepted, map[string]string{"id": id}}, nil
}

// BajarExportacion entrega el .zip.
func (a *API) BajarExportacion(ctx context.Context, r conexionesapi.BajarExportacionRequestObject) (conexionesapi.BajarExportacionResponseObject, error) {
	ses, err := pantalla(ctx, "/admin/exportar")
	if err != nil {
		return nil, err
	}
	b, nombre, err := a.s.Archivo(ctx, ses, r.Id.String())
	if err != nil {
		return nil, err
	}
	return zipArchivo{b, nombre}, nil
}
