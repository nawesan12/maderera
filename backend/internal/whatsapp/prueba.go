package whatsapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// La prueba de humo del día de la conexión (17/12/2026, «que quede perfecto
// para el día que se conecte»): `mjbj whatsapp prueba` en el servidor. Junta
// el chequeo contra Meta del panel (token, número registrado, cuenta, app
// suscripta, firma) con lo que el panel no ve desde adentro: que la URL
// pública del webhook conteste el alta de Meta con el token de verificación
// y acepte la firma con el secreto de la app, y que el bot esté listo. No
// manda ningún mensaje ni escribe en la base.

// PruebaDeHumo devuelve los puntos revisados; alcanza con que uno esté en
// «error» para que la conexión no ande.
func (s *Servicio) PruebaDeHumo(ctx context.Context, cliente *http.Client) []PuntoDeDiagnostico {
	if cliente == nil {
		cliente = &http.Client{Timeout: 15 * time.Second}
	}
	var puntos []PuntoDeDiagnostico
	if s.prov.ID() == "demo" {
		puntos = append(puntos, PuntoDeDiagnostico{"credenciales", "Credenciales de Meta", "error",
			"El servidor está en modo demostración: faltan WHATSAPP_PHONE_NUMBER_ID y WHATSAPP_ACCESS_TOKEN (o WHATSAPP_PROVIDER dice «demo»)."})
	} else {
		puntos = append(puntos, s.prov.Diagnosticar(ctx).Puntos...)
	}
	puntos = append(puntos, s.probarWebhookPublico(ctx, cliente)...)
	puntos = append(puntos, s.probarBot(ctx)...)
	return puntos
}

// probarWebhookPublico le hace a la URL pública lo mismo que Meta: el alta
// (GET con el token de verificación) y un aviso firmado. El aviso firmado no
// es JSON a propósito: con la firma buena el webhook contesta 200 sin
// encolar nada (no cuenta como señal de Meta); con la mala, 401.
func (s *Servicio) probarWebhookPublico(ctx context.Context, cliente *http.Client) []PuntoDeDiagnostico {
	base := strings.TrimRight(s.cfg.URLBase, "/")
	direccion := base + "/api/whatsapp/webhook"
	var puntos []PuntoDeDiagnostico
	if !strings.HasPrefix(base, "https://") {
		puntos = append(puntos, PuntoDeDiagnostico{"url", "Dirección del webhook", "error",
			"APP_URL es «" + base + "»: Meta solo llama a una dirección https pública."})
	}
	if s.cfg.WebhookSecret == "" {
		puntos = append(puntos, PuntoDeDiagnostico{"alta", "Alta del webhook", "error", "Falta WHATSAPP_WEBHOOK_SECRET."})
	} else {
		desafio := azar()
		q := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {s.cfg.WebhookSecret}, "hub.challenge": {desafio}}
		estado, cuerpo, err := pedirWebhook(ctx, cliente, http.MethodGet, direccion+"?"+q.Encode(), nil, "")
		switch {
		case err != nil:
			puntos = append(puntos, PuntoDeDiagnostico{"alta", "Alta del webhook", "error", "No se pudo llegar a " + direccion + ": " + err.Error()})
		case estado != http.StatusOK || cuerpo != desafio:
			puntos = append(puntos, PuntoDeDiagnostico{"alta", "Alta del webhook", "error",
				"La URL no devolvió el desafío (contestó " + http.StatusText(estado) + "): el token de verificación del servidor no es el que se cargó en Meta, o la ruta no llega a la API."})
		default:
			puntos = append(puntos, PuntoDeDiagnostico{"alta", "Alta del webhook", "ok", direccion + " contesta el alta de Meta."})
		}
	}
	if s.cfg.AppSecret == "" {
		return puntos
	}
	cuerpo := []byte("prueba de humo: no es json")
	estado, _, err := pedirWebhook(ctx, cliente, http.MethodPost, direccion, cuerpo, Firmar(cuerpo, s.cfg.AppSecret))
	malFirmado, _, errMal := pedirWebhook(ctx, cliente, http.MethodPost, direccion, cuerpo, Firmar(cuerpo, "otro secreto"))
	switch {
	case err != nil || errMal != nil:
		puntos = append(puntos, PuntoDeDiagnostico{"firma-publica", "Firma de los avisos", "error", "No se pudo mandar un aviso de prueba a " + direccion + "."})
	case estado == http.StatusOK && malFirmado == http.StatusUnauthorized:
		puntos = append(puntos, PuntoDeDiagnostico{"firma-publica", "Firma de los avisos", "ok", "Acepta lo firmado con el secreto de la app y rechaza lo demás."})
	default:
		puntos = append(puntos, PuntoDeDiagnostico{"firma-publica", "Firma de los avisos", "error",
			"Con la firma buena contestó " + http.StatusText(estado) + " y con la mala " + http.StatusText(malFirmado) +
				": WHATSAPP_APP_SECRET no es el de la app de Meta (Configuración → Básica), o el servidor público no es este."})
	}
	return puntos
}

// probarBot dice si el bot va a contestar y a quién deriva, y si ya llegó
// algo de Meta.
func (s *Servicio) probarBot(ctx context.Context) []PuntoDeDiagnostico {
	var puntos []PuntoDeDiagnostico
	a, err := s.ajustesBot(ctx)
	switch {
	case err != nil:
		puntos = append(puntos, PuntoDeDiagnostico{"bot", "Respuestas automáticas", "error", "No se pudo leer la configuración: " + err.Error()})
	case !a.encendido:
		puntos = append(puntos, PuntoDeDiagnostico{"bot", "Respuestas automáticas", "aviso", "Están apagadas: nadie contesta solo. Se prenden en WhatsApp → Configuración."})
	case len(a.numeroHumano) < 10:
		puntos = append(puntos, PuntoDeDiagnostico{"bot", "Respuestas automáticas", "error",
			"Están prendidas pero falta el número de la persona a la que se derivan las consultas (WhatsApp → Configuración)."})
	default:
		puntos = append(puntos, PuntoDeDiagnostico{"bot", "Respuestas automáticas", "ok", "Prendidas; derivan a +" + a.numeroHumano + "."})
	}
	var ultimo *time.Time
	err = s.pool.QueryRow(ctx, `select ultimo_webhook_at from whatsapp_sesion limit 1`).Scan(&ultimo)
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		puntos = append(puntos, PuntoDeDiagnostico{"senal", "Avisos de Meta", "error", "No se pudo leer: " + err.Error()})
	case ultimo == nil:
		puntos = append(puntos, PuntoDeDiagnostico{"senal", "Avisos de Meta", "aviso",
			"Todavía no llegó ninguno. Escribile al número desde un celular: tiene que aparecer en la bandeja."})
	default:
		puntos = append(puntos, PuntoDeDiagnostico{"senal", "Avisos de Meta", "ok", "El último llegó el " + ultimo.In(argentina).Format("02/01 a las 15:04") + "."})
	}
	return puntos
}

func pedirWebhook(ctx context.Context, cliente *http.Client, metodo, direccion string, cuerpo []byte, firma string) (int, string, error) {
	var r io.Reader
	if cuerpo != nil {
		r = strings.NewReader(string(cuerpo))
	}
	req, err := http.NewRequestWithContext(ctx, metodo, direccion, r)
	if err != nil {
		return 0, "", err
	}
	if firma != "" {
		req.Header.Set("X-Hub-Signature-256", firma)
	}
	res, err := cliente.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return res.StatusCode, strings.TrimSpace(string(b)), nil
}

func azar() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
