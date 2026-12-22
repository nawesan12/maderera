package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/conexiones"
	"mjbj/internal/email"
	"mjbj/internal/fiscal"
	"mjbj/internal/pagos"
	"mjbj/internal/push"
	"mjbj/internal/vigia"
	"mjbj/internal/whatsapp"
)

// chequeosDelSistema son los servicios que revisa la vigía del worker
// (casos de operación y fallas), en el orden de las tarjetas de
// /admin/sistema.
func chequeosDelSistema(pool *pgxpool.Pool, cfg configWorker, conexionMP *pagos.Conexion, wa *whatsapp.Servicio, log *slog.Logger) []vigia.Chequeo {
	envio := email.Elegir(cfg.Email, log)
	con := conexiones.Nuevo(conexiones.Opciones{Pool: pool, Log: log, Pagos: cfg.Pagos, MP: conexionMP, WhatsApp: cfg.WhatsApp,
		Correo: envio, Privada: cfg.Subidas.CarpetaPrivada})
	cliente := &http.Client{Timeout: 20 * time.Second}
	// El reloj se compara con la respuesta tal cual, sin seguir redirecciones.
	sinSeguir := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sitio := cfg.Campanas.URLDelSitio()
	return []vigia.Chequeo{
		vigia.WhatsApp(pool, vigia.FuenteWhatsApp{
			Conectado:    wa.Proveedor().ID() == "cloud",
			Diagnosticar: wa.DiagnosticoGuardado,
			VenceElToken: wa.VenceElToken,
		}, time.Now),
		vigia.Correo(pool, envio.Real()),
		vigia.Arca(pool, vigia.FuenteArca{UsaArca: fiscal.DelProceso.UsaArca(), Certificado: con.Arca}),
		vigia.MercadoPago(con.MercadoPago),
		vigia.Respaldos(pool, time.Now),
		vigia.Disco(cfg.Subidas.CarpetaPrivada, vigia.MedirDisco),
		vigia.Cola(pool),
		vigia.Base(pool),
		vigia.HTTPS(sitio, vigia.LeerCertificado, time.Now),
		vigia.Dominio(sitio, cfg.Vigia.RDAP, cliente, time.Now),
		vigia.Whisper(pool, cfg.WhatsApp.WhisperURL, cliente),
		vigia.Reloj(cfg.Vigia.Hora, sinSeguir, time.Now),
		vigia.Despliegue(pool, time.Now),
	}
}

// correrVigia revisa cada minuto lo que toca (cada chequeo tiene su
// frecuencia) en su propia rutina: si la cola se traba, la vigía lo ve.
// Empieza a los 30 s de arrancar, para no sumarse al arranque.
func correrVigia(ctx context.Context, pool *pgxpool.Pool, cfg configWorker, conexionMP *pagos.Conexion, wa *whatsapp.Servicio,
	avisador *push.Avisador, log *slog.Logger) {
	envio := email.Elegir(cfg.Email, log)
	v := vigia.Nuevo(pool, &vigia.Avisador{Pool: pool, Push: avisador, Envio: avisos.Nuevo(pool, envio, cfg.Email.Remitente, log),
		Sitio: cfg.Campanas.URLDelSitio(), Extra: cfg.Vigia.Lista(), AvisarAdmins: cfg.Vigia.ConAdmins(), Log: log}, log)
	chequeos := chequeosDelSistema(pool, cfg, conexionMP, wa, log)
	espera := time.NewTimer(30 * time.Second)
	defer espera.Stop()
	select {
	case <-ctx.Done():
		return
	case <-espera.C:
	}
	minuto := time.NewTicker(time.Minute)
	defer minuto.Stop()
	for {
		vuelta, cancelar := context.WithTimeout(context.Background(), 10*time.Minute)
		if r, err := v.Correr(vuelta, chequeos); err != nil {
			log.Error("vigía", "error", err)
		} else if len(r.Avisos) > 0 {
			log.Info("vigía", "revisados", r.Revisados, "avisos", len(r.Avisos))
		}
		cancelar()
		select {
		case <-ctx.Done():
			return
		case <-minuto.C:
		}
	}
}
