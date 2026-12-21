package main

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/cola"
	"mjbj/internal/conexiones"
	"mjbj/internal/email"
	"mjbj/internal/pagos"
	"mjbj/internal/push"
	"mjbj/internal/tareas"
	"mjbj/internal/whatsapp"
)

// tareasCasosLN son los trabajos y las tareas del worker de lo que vence o
// se corta (casos de la cuarta tanda, 72 a 75): la exportación completa, el
// aviso del certificado de ARCA, los rebotes que llegan a la casilla, el
// estado de WhatsApp contra Meta y la limpieza de lo guardado.
func tareasCasosLN(c *cola.Cola, pool *pgxpool.Pool, cfg configWorker, conexionMP *pagos.Conexion, avisador *push.Avisador,
	wa *whatsapp.Servicio, log *slog.Logger) []tareas.Tarea {
	envio := email.Elegir(cfg.Email, log)
	s := conexiones.Nuevo(conexiones.Opciones{Pool: pool, Log: log, Pagos: cfg.Pagos, MP: conexionMP, WhatsApp: cfg.WhatsApp,
		Correo: envio, Avisos: avisos.Nuevo(pool, envio, cfg.Email.Remitente, log), Privada: cfg.Subidas.CarpetaPrivada})
	c.Registrar(conexiones.TrabajoExportacion, s.ManejadorExportacion())
	return []tareas.Tarea{{
		Nombre: "arca-certificado", Frecuencia: tareas.Dia, DesdeHora: 8,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			return s.AvisarCertificado(ctx, avisador, cfg.Campanas.URLDelSitio())
		},
	}, {
		Nombre: "correo-rebotes", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) { return s.LeerRebotes(ctx, cfg.Rebotes) },
	}, {
		Nombre: "whatsapp-conexion", Frecuencia: tareas.Dia, DesdeHora: 7,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			if wa.Proveedor().ID() != "cloud" {
				return map[string]any{"whatsapp": "modo demostración"}, nil
			}
			r, err := wa.Diagnosticar(ctx)
			if err != nil {
				return nil, err
			}
			if r.Error != "" {
				return map[string]any{"aviso": r.Error}, nil
			}
			return map[string]any{"whatsapp": r.Ok}, nil
		},
	}, {
		Nombre: "limpiar-correos-y-exportaciones", Frecuencia: tareas.Dia, DesdeHora: 3,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			a, err := s.OlvidarCuerpos(ctx)
			if err != nil {
				return nil, err
			}
			b, err := s.Vencer(ctx)
			if err != nil {
				return nil, err
			}
			a["exportaciones"] = b["vencidas"]
			return a, nil
		},
	}}
}
