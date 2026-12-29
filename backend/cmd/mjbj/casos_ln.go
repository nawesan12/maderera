package main

import (
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/api/claudeapi"
	"mjbj/internal/api/conexionesapi"
	"mjbj/internal/api/mayoristasapi"
	"mjbj/internal/avisos"
	"mjbj/internal/conector"
	"mjbj/internal/conexiones"
	"mjbj/internal/email"
	"mjbj/internal/limites"
	"mjbj/internal/mayorista"
	"mjbj/internal/pagos"
	"mjbj/internal/plataforma"
)

// montarCasosLN son las rutas de Moldava al por mayor (casos de la cuarta
// tanda, 66 y 68) y de lo que vence o se corta (72 a 75), aparte para no
// tocar la lista de api.go que comparten todas las tandas.
func montarCasosLN(m *http.ServeMux, pool *pgxpool.Pool, cfg configAPI, conexionMP *pagos.Conexion, lim *limites.Limitador, log *slog.Logger) {
	envio := email.Elegir(cfg.Email, log)
	correo := avisos.Nuevo(pool, envio, cfg.Email.Remitente, log)
	mayoristasapi.HandlerWithOptions(
		mayoristasapi.NewStrictHandlerWithOptions(
			mayorista.NuevaAPI(mayorista.Nuevo(pool, log).ConCorreo(correo, cfg.Campanas.URLDelSitio()), lim),
			[]mayoristasapi.StrictMiddlewareFunc{plataforma.ConPedido[mayoristasapi.StrictHandlerFunc]},
			mayoristasapi.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  plataforma.ErrorDePedido,
				ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(log),
			}),
		mayoristasapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido},
	)
	conexionesapi.HandlerWithOptions(
		conexionesapi.NewStrictHandlerWithOptions(
			conexiones.NuevaAPI(conexiones.Nuevo(conexiones.Opciones{Pool: pool, Log: log, Pagos: cfg.Pagos, MP: conexionMP,
				WhatsApp: cfg.WhatsApp, Correo: envio, Avisos: correo, Privada: cfg.Subidas.CarpetaPrivada}), lim),
			[]conexionesapi.StrictMiddlewareFunc{plataforma.ConPedido[conexionesapi.StrictHandlerFunc]},
			conexionesapi.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  plataforma.ErrorDePedido,
				ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(log),
			}),
		conexionesapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido},
	)
	// Las conexiones con Claude (conector MCP): la pantalla /admin/claude y
	// la sección de Mi cuenta.
	claudeapi.HandlerWithOptions(
		claudeapi.NewStrictHandlerWithOptions(conector.NuevaAPI(pool, log, cfg.Auth.URL),
			[]claudeapi.StrictMiddlewareFunc{plataforma.ConPedido[claudeapi.StrictHandlerFunc]},
			claudeapi.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  plataforma.ErrorDePedido,
				ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(log),
			}),
		claudeapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido},
	)
}

// contratosDeLosCasosLN son los contratos que valida cada pedido.
var contratosDeLosCasosLN = []func() (*openapi3.T, error){mayoristasapi.GetSwagger, conexionesapi.GetSwagger, claudeapi.GetSwagger}
