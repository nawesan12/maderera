package vigia

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/net/publicsuffix"

	"mjbj/internal/conexiones"
	"mjbj/internal/whatsapp"
)

// Cada chequeo es una función que devuelve un Chequeo: lo que necesita lo
// recibe armado, para que las pruebas lo cambien por uno de mentira.

// --- WhatsApp ---

// FuenteWhatsApp es lo que el chequeo de WhatsApp le pregunta al servicio.
type FuenteWhatsApp struct {
	// Conectado: hay credenciales de la Cloud API (no es la demostración).
	Conectado bool
	// Diagnosticar es whatsapp.Servicio.DiagnosticoGuardado: lo mismo que
	// `mjbj whatsapp prueba` contra Meta, y lo guarda.
	Diagnosticar func(ctx context.Context) (whatsapp.Diagnostico, error)
	// VenceElToken es whatsapp.Servicio.VenceElToken.
	VenceElToken func(ctx context.Context) *time.Time
}

// HrefWhatsApp es la configuración de WhatsApp en el panel.
const HrefWhatsApp = "/admin/whatsapp/configuracion"

// QueHacerToken es lo que hay que hacer con el token de Meta.
const QueHacerToken = "Hay que generar uno nuevo y permanente en Meta (Business → Usuarios del sistema → Generar token) y cargarlo en el servidor como WHATSAPP_ACCESS_TOKEN. Lo hace quien mantiene el sistema. Mientras tanto, lo que escriben los clientes queda en la bandeja: hay que llamarlos."

// AvisoTokenAntes es cuánto antes de que venza el token se avisa.
const AvisoTokenAntes = 3 * 24 * time.Hour

// SilencioWebhook es cuánto sin ningún aviso de Meta empieza a ser raro.
const SilencioWebhook = 48 * time.Hour

// WhatsApp revisa el número contra Meta, el token, los rechazos de Meta y
// que sigan llegando avisos del webhook.
func WhatsApp(pool *pgxpool.Pool, f FuenteWhatsApp, ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "whatsapp", Nombre: "WhatsApp", Cada: 5 * time.Minute, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			if !f.Conectado {
				return Resultado{Estado: Apagado, Detalle: "Modo demostración: los mensajes no salen a WhatsApp.", Href: HrefWhatsApp}, nil
			}
			d, err := f.Diagnosticar(ctx)
			if err != nil {
				return Resultado{}, err
			}
			var atencion *Resultado
			for _, p := range d.Puntos {
				if p.Estado == "error" {
					return falloDeWhatsApp(p), nil
				}
				if p.Estado == "aviso" && p.Clave == "calidad" && atencion == nil {
					atencion = &Resultado{Estado: Atencion, Titulo: "Bajó la calidad del número de WhatsApp", Detalle: p.Detalle,
						QueHacer: "Mandá menos mensajes que no pidieron (promociones) y revisá quién marcó como no deseado.", Href: HrefWhatsApp, Llave: "calidad"}
				}
			}
			// Lo que Meta rechazó en las últimas seis horas por un problema
			// de la cuenta (no de un cliente), sin nada que haya salido
			// después: el diagnóstico puede dar bien y los mensajes no salir
			// (el pago de Meta, un bloqueo por política).
			var codigo *float64
			var cuando time.Time
			err = pool.QueryRow(ctx, `
				SELECT m.error_codigo::float8, m.created_at FROM whatsapp_mensajes m
				WHERE m.direccion = 'saliente' AND m.estado = 'fallido' AND m.error_codigo IS NOT NULL
				  AND m.error_codigo = ANY($1::int[]) AND m.created_at > now() - interval '6 hours'
				  AND NOT EXISTS (SELECT 1 FROM whatsapp_mensajes o WHERE o.direccion = 'saliente'
				                  AND o.estado IN ('enviado', 'entregado', 'leido') AND o.created_at > m.created_at)
				ORDER BY m.created_at DESC LIMIT 1`, CodigosDeLaCuenta).Scan(&codigo, &cuando)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Resultado{}, err
			}
			if codigo != nil {
				e := whatsapp.ExplicarError(codigo, "")
				r := Resultado{Estado: Falla, Titulo: "WhatsApp no está mandando mensajes", Detalle: e.Texto + " Desde el " + DiaYHora(cuando) + ".",
					QueHacer: "Lo que escriben los clientes queda en la bandeja para una persona: hay que llamarlos.", Href: HrefWhatsApp,
					Llave: "meta-" + strconv.Itoa(int(*codigo))}
				if *codigo == 190 {
					r.Titulo, r.Detalle, r.QueHacer, r.Llave = "El bot de WhatsApp no contesta", "El token de Meta venció o lo revocaron: no sale ningún mensaje.", QueHacerToken, "token"
				}
				return r, nil
			}
			if atencion != nil {
				return *atencion, nil
			}
			if f.VenceElToken != nil {
				if t := f.VenceElToken(ctx); t != nil && t.Sub(ahora()) < AvisoTokenAntes {
					return Resultado{Estado: Atencion, Titulo: "El token de WhatsApp vence el " + DiaYHora(*t),
						Detalle: "Es un token temporal: cuando venza, el bot deja de contestar.", QueHacer: QueHacerToken, Href: HrefWhatsApp,
						Llave: "token-vence-" + t.UTC().Format(time.RFC3339)}, nil
				}
			}
			var webhook *time.Time
			err = pool.QueryRow(ctx, `SELECT ultimo_webhook_at FROM whatsapp_sesion LIMIT 1`).Scan(&webhook)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Resultado{}, err
			}
			if webhook != nil && ahora().Sub(*webhook) > SilencioWebhook {
				return Resultado{Estado: Atencion, Titulo: "No llegan mensajes de WhatsApp desde el " + DiaYHora(*webhook),
					Detalle:  "Meta no mandó ningún aviso en dos días.",
					QueHacer: "Escribile al número desde un celular. Si no aparece en la bandeja, hay que revisar el webhook en Meta.",
					Href:     HrefWhatsApp, Llave: "webhook-" + webhook.UTC().Format(time.RFC3339)}, nil
			}
			det := "Conectado."
			if d.Numero != nil && d.Numero.Telefono != nil {
				det = "Conectado: " + *d.Numero.Telefono + "."
			}
			return Resultado{Estado: Bien, Detalle: det, Href: HrefWhatsApp}, nil
		}}
}

// CodigosDeLaCuenta son los rechazos de Meta que no son de un cliente sino
// de la cuenta entera (los «avisale a quien mantiene el sistema» de
// whatsapp.ExplicarError).
var CodigosDeLaCuenta = []int{190, 10, 200, 131005, 133010, 131031, 368, 131042, 131048}

// falloDeWhatsApp es un punto en error del diagnóstico, dicho para la dueña.
func falloDeWhatsApp(p whatsapp.PuntoDeDiagnostico) Resultado {
	r := Resultado{Estado: Falla, Titulo: "WhatsApp tiene un problema", Detalle: p.Detalle, Href: HrefWhatsApp, Llave: p.Clave,
		QueHacer: "Avisale a quien mantiene el sistema. Mientras tanto, lo que escriben los clientes queda en la bandeja para una persona."}
	switch p.Clave {
	case "token":
		r.Titulo = "El bot de WhatsApp no contesta"
		if strings.Contains(p.Detalle, "venció o lo revocaron") {
			r.Detalle = "El token de Meta venció o lo revocaron: no sale ningún mensaje."
			r.QueHacer = QueHacerToken
		} else {
			// No se pudo llegar a Meta: puede ser un corte de internet.
			r.Titulo, r.Llave = "No se puede hablar con WhatsApp", "meta"
		}
	case "webhook":
		r.Titulo = "No llegan los mensajes de WhatsApp"
	case "calidad":
		r.Titulo = "Meta puede frenar los mensajes de WhatsApp"
		r.QueHacer = "La calidad del número es baja: frená las promociones y revisá la configuración de WhatsApp."
	case "registro", "numero", "waba", "credenciales":
		r.Titulo = "El número de WhatsApp no está conectado"
	}
	return r
}

// --- Correo ---

// Correo revisa que los correos salgan y que no reboten de a muchos.
func Correo(pool *pgxpool.Pool, real bool) Chequeo {
	return Chequeo{Clave: "correo", Nombre: "Correo", Cada: 5 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			if !real {
				return Resultado{Estado: Apagado, Detalle: "Los correos se arman y quedan anotados, pero no salen."}, nil
			}
			// Los rechazos que no son de una dirección (el servidor caído, la
			// clave cambiada) sin uno bueno después: como conexiones.
			var fallas int
			var ultimoError *string
			err := pool.QueryRow(ctx, `
				SELECT count(*)::int, (array_agg(f.error ORDER BY f.created_at DESC))[1] FROM notifications_log f
				WHERE f.canal = 'email' AND f.estado = 'fallida' AND f.rebotado_at IS NULL AND f.created_at > now() - interval '1 day'
				  AND NOT EXISTS (SELECT 1 FROM notifications_log o WHERE o.canal = 'email' AND o.estado = 'enviada' AND o.created_at > f.created_at)`).
				Scan(&fallas, &ultimoError)
			if err != nil {
				return Resultado{}, err
			}
			if fallas >= 3 {
				det := strconv.Itoa(fallas) + " correos seguidos no salieron."
				if ultimoError != nil && *ultimoError != "" {
					det += " El último: «" + cortar(*ultimoError, 140) + "»."
				}
				return Resultado{Estado: Falla, Titulo: "Los correos no están saliendo", Detalle: det,
					QueHacer: "Revisá el servidor de correo y su clave (SMTP). Los avisos al teléfono siguen andando.", Href: "/admin/correos", Llave: "no-salen"}, nil
			}
			var rebotes int
			if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM notifications_log WHERE canal = 'email' AND rebotado_at > now() - interval '1 day'`).
				Scan(&rebotes); err != nil {
				return Resultado{}, err
			}
			if rebotes >= RebotesParaAvisar {
				return Resultado{Estado: Atencion, Titulo: strconv.Itoa(rebotes) + " correos rebotaron hoy",
					Detalle:  "Con tantos, puede que un proveedor (Gmail, Hotmail) esté bloqueando el correo de la maderera.",
					QueHacer: "Mirá a quiénes en Correos enviados. Si son de distintas personas, avisale a quien mantiene el sistema.",
					Href:     "/admin/correos", Llave: "rebotes"}, nil
			}
			var ultimo *time.Time
			if err := pool.QueryRow(ctx, `SELECT max(created_at) FROM notifications_log WHERE canal = 'email' AND estado = 'enviada'`).Scan(&ultimo); err != nil {
				return Resultado{}, err
			}
			det := "Salen bien."
			if ultimo != nil {
				det = "El último salió el " + DiaYHora(*ultimo) + "."
			}
			return Resultado{Estado: Bien, Detalle: det, Href: "/admin/correos"}, nil
		}}
}

// RebotesParaAvisar son los rebotes de un día que hacen sospechar un bloqueo.
const RebotesParaAvisar = 5

// --- ARCA ---

// FuenteArca es lo que el chequeo de ARCA necesita.
type FuenteArca struct {
	// UsaArca: hay credenciales y no se pidió el comprobante interno.
	UsaArca bool
	// Certificado es conexiones.Servicio.Arca.
	Certificado func() conexiones.Conexion
}

// SinCAEDespuesDe es cuánto puede esperar una factura su CAE antes de avisar
// (el reintento de facturacion corre cada diez minutos).
const SinCAEDespuesDe = time.Hour

// Arca revisa el certificado y las facturas que ARCA no autorizó.
func Arca(pool *pgxpool.Pool, f FuenteArca) Chequeo {
	return Chequeo{Clave: "arca", Nombre: "ARCA", Cada: 10 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			c := f.Certificado()
			if !f.UsaArca && (c.Estado == conexiones.SinConectar || c.Estado == conexiones.DePrueba) {
				return Resultado{Estado: Apagado, Detalle: "Sin certificado: las facturas salen con el comprobante interno.", Href: "/admin/arca/configuracion"}, nil
			}
			// El certificado vencido o por vencer ya lo avisa la tarea
			// «arca-certificado» a 30, 7 y 1 días: acá se muestra.
			switch c.Estado {
			case conexiones.Desconectada:
				return Resultado{Estado: Falla, Titulo: "ARCA no autoriza facturas", Detalle: c.Detalle,
					QueHacer: "Hay que renovar el certificado de ARCA.", Href: conexiones.GuiaCertificado, Llave: "certificado", SinAviso: true}, nil
			}
			if f.UsaArca {
				var n int
				var vieja *time.Time
				err := pool.QueryRow(ctx, `SELECT count(*)::int, min(i.created_at) FROM invoices i
					WHERE i.estado = 'emitida' AND i.cae IS NULL AND i.created_at < now() - make_interval(secs => $1)
					  AND i.created_at > now() - interval '10 days'
					  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = i.order_id AND o.estado = 'cancelado')`,
					SinCAEDespuesDe.Seconds()).Scan(&n, &vieja)
				if err != nil {
					return Resultado{}, err
				}
				if n > 0 && vieja != nil {
					titulo := "Hay " + strconv.Itoa(n) + " facturas sin autorizar en ARCA"
					if n == 1 {
						titulo = "Hay 1 factura sin autorizar en ARCA"
					}
					return Resultado{Estado: Falla, Titulo: titulo,
						Detalle:  "La más vieja es del " + DiaYHora(*vieja) + ". ARCA no contesta o la rechaza.",
						QueHacer: "El sistema las vuelve a pedir solo cada diez minutos. Si mañana siguen sin autorizar, avisale al contador y a quien mantiene el sistema.",
						Href:     "/admin/facturacion", Llave: "sin-cae"}, nil
				}
			}
			if c.Estado == conexiones.PorVencer {
				return Resultado{Estado: Atencion, Titulo: c.Aviso, Detalle: c.Detalle, QueHacer: "Hay que renovar el certificado de ARCA.",
					Href: conexiones.GuiaCertificado, Llave: "certificado", SinAviso: true}, nil
			}
			det := "Autoriza facturas."
			if c.Estado == conexiones.Conectada && c.Detalle != "" {
				det += " El certificado " + strings.ToLower(c.Detalle[:1]) + c.Detalle[1:]
			}
			return Resultado{Estado: Bien, Detalle: det, Href: "/admin/arca"}, nil
		}}
}

// --- Mercado Pago ---

// MercadoPago es el permiso de la cuenta conectada (conexiones).
func MercadoPago(estado func(ctx context.Context) (conexiones.Conexion, error)) Chequeo {
	return Chequeo{Clave: "mercadopago", Nombre: "Mercado Pago", Cada: 15 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			c, err := estado(ctx)
			if err != nil {
				return Resultado{}, err
			}
			href := "/admin/conexiones"
			switch c.Estado {
			case conexiones.Desconectada:
				return Resultado{Estado: Falla, Titulo: "Mercado Pago está desconectado", Detalle: c.Detalle + " Los clientes no pueden pagar en línea.",
					QueHacer: "Entrá a Conexiones y tocá «Volver a conectar», con la cuenta de Mercado Pago de la maderera.", Href: href, Llave: "desconectado"}, nil
			case conexiones.PorVencer:
				return Resultado{Estado: Atencion, Titulo: c.Aviso, Detalle: c.Detalle,
					QueHacer: "Entrá a Conexiones y tocá «Volver a conectar».", Href: href, Llave: "por-vencer"}, nil
			case conexiones.Conectada:
				return Resultado{Estado: Bien, Detalle: c.Detalle, Href: href}, nil
			}
			return Resultado{Estado: Apagado, Detalle: c.Detalle, Href: href}, nil
		}}
}

// --- Respaldos ---

// RespaldoViejo es cuánto puede pasar sin un respaldo bueno: uno por día,
// pasadas las 3, con un poco de margen.
const RespaldoViejo = 26 * time.Hour

// PruebaDeRestaurarVieja: el script prueba restaurar una vez por semana.
const PruebaDeRestaurarVieja = 8 * 24 * time.Hour

// Respaldos mira lo que anotó scripts/respaldo.sh.
func Respaldos(pool *pgxpool.Pool, ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "respaldos", Nombre: "Respaldos", Cada: 15 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			href := "/admin/sistema"
			var ultimo, ultimoBueno, ultimaRestauracion *time.Time
			var ok *bool
			var detalle, copia *string
			var bytes *int64
			err := pool.QueryRow(ctx, `
				SELECT (SELECT hecho_at FROM respaldos ORDER BY hecho_at DESC LIMIT 1),
				       (SELECT ok FROM respaldos ORDER BY hecho_at DESC LIMIT 1),
				       (SELECT detalle FROM respaldos ORDER BY hecho_at DESC LIMIT 1),
				       (SELECT max(hecho_at) FROM respaldos WHERE ok),
				       (SELECT copia_externa FROM respaldos WHERE ok ORDER BY hecho_at DESC LIMIT 1),
				       (SELECT bytes FROM respaldos WHERE ok ORDER BY hecho_at DESC LIMIT 1),
				       (SELECT max(hecho_at) FROM respaldos WHERE restauracion = 'ok')`).
				Scan(&ultimo, &ok, &detalle, &ultimoBueno, &copia, &bytes, &ultimaRestauracion)
			if err != nil {
				return Resultado{}, err
			}
			que := "Avisale a quien mantiene el sistema: hay que mirar el servicio «respaldo» del servidor."
			if ultimo == nil {
				return Resultado{Estado: Atencion, Titulo: "No hay registro de ningún respaldo",
					Detalle: "El servidor de respaldos todavía no anotó ninguno.", QueHacer: que, Href: href, Llave: "ninguno", SinAviso: true}, nil
			}
			if ok != nil && !*ok {
				det := "El último intento, del " + DiaYHora(*ultimo) + ", falló"
				if detalle != nil && *detalle != "" {
					det += ": " + cortar(*detalle, 160)
				}
				return Resultado{Estado: Falla, Titulo: "El respaldo de la base falló", Detalle: det + ".", QueHacer: que, Href: href,
					Llave: "fallo-" + ultimo.UTC().Format("2006-01-02")}, nil
			}
			if ultimoBueno == nil || ahora().Sub(*ultimoBueno) > RespaldoViejo {
				det := "No se hizo ninguno bueno todavía."
				if ultimoBueno != nil {
					det = "El último bueno es del " + DiaYHora(*ultimoBueno) + "."
				}
				return Resultado{Estado: Falla, Titulo: "Los respaldos no se están haciendo", Detalle: det, QueHacer: que, Href: href, Llave: "viejo"}, nil
			}
			det := "El último es del " + DiaYHora(*ultimoBueno)
			if bytes != nil && *bytes > 0 {
				det += " (" + Tamano(*bytes) + ")"
			}
			det += "."
			switch {
			case copia != nil && *copia == "fallo":
				return Resultado{Estado: Atencion, Titulo: "El respaldo no se copió fuera del servidor",
					Detalle: det + " Quedó solo en el disco del servidor.", QueHacer: que, Href: href, Llave: "copia"}, nil
			case copia == nil:
				return Resultado{Estado: Atencion, Titulo: "Los respaldos quedan solo en el servidor",
					Detalle:  det + " Si se pierde el disco, se pierden también los respaldos.",
					QueHacer: "Configurar una copia fuera de la máquina (RCLONE_REMOTE, ver docs/SERVIDOR-PROPIO.md).", Href: href, Llave: "sin-copia", SinAviso: true}, nil
			case ultimaRestauracion == nil || ahora().Sub(*ultimaRestauracion) > PruebaDeRestaurarVieja:
				return Resultado{Estado: Atencion, Titulo: "Falta probar que el respaldo se puede restaurar",
					Detalle:  det + " La prueba de restaurarlo corre los domingos y no hay una buena en la última semana.",
					QueHacer: que, Href: href, Llave: "restaurar", SinAviso: true}, nil
			}
			return Resultado{Estado: Bien, Detalle: det + " Copiado fuera del servidor; probado el " + Dia(*ultimaRestauracion) + ".", Href: href}, nil
		}}
}

// Tamano: «48 MB».
func Tamano(b int64) string {
	switch {
	case b >= 1<<30:
		return strings.Replace(strconv.FormatFloat(float64(b)/(1<<30), 'f', 1, 64), ".", ",", 1) + " GB"
	case b >= 1<<20:
		return strconv.FormatInt(b>>20, 10) + " MB"
	case b >= 1<<10:
		return strconv.FormatInt(b>>10, 10) + " KB"
	}
	return strconv.FormatInt(b, 10) + " B"
}

// --- Disco ---

// Uso es lo que ocupa un disco.
type Uso struct{ Total, Libre uint64 }

// Pct es el por ciento usado.
func (u Uso) Pct() int {
	if u.Total == 0 {
		return 0
	}
	return int((u.Total - u.Libre) * 100 / u.Total)
}

// Umbrales del disco.
const (
	DiscoAtencion = 85
	DiscoFalla    = 95
)

// Disco mira el disco donde Docker guarda los volúmenes (la carpeta privada
// del worker es un volumen): es el mismo de la base y los respaldos, salvo
// que el servidor tenga Docker en otro disco (ver docs/SERVIDOR-PROPIO.md).
func Disco(carpeta string, medir func(string) (Uso, error)) Chequeo {
	return Chequeo{Clave: "disco", Nombre: "Disco del servidor", Cada: 10 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			if carpeta == "" {
				return Resultado{Estado: Apagado, Detalle: "Sin carpeta para medir."}, nil
			}
			u, err := medir(carpeta)
			if err != nil {
				return Resultado{Estado: Apagado, Detalle: "No se pudo medir: " + err.Error()}, nil
			}
			p := u.Pct()
			det := strconv.Itoa(p) + " % usado: quedan " + Tamano(int64(u.Libre)) + " libres de " + Tamano(int64(u.Total)) + "."
			que := "Avisale a quien mantiene el sistema: hay que borrar imágenes viejas de Docker (docker system prune) o agrandar el disco."
			switch {
			case p >= DiscoFalla:
				return Resultado{Estado: Falla, Titulo: "El disco del servidor está casi lleno",
					Detalle: det + " Lleno, la base deja de guardar ventas y no se hacen respaldos.", QueHacer: que, Llave: "95"}, nil
			case p >= DiscoAtencion:
				return Resultado{Estado: Atencion, Titulo: "El disco del servidor está al " + strconv.Itoa(p) + " %", Detalle: det, QueHacer: que, Llave: "85"}, nil
			}
			return Resultado{Estado: Bien, Detalle: det}, nil
		}}
}

// --- Cola ---

// ColaTrabada es cuánto puede esperar un trabajo ya vencido.
const ColaTrabada = 15 * time.Minute

// Cola mira los trabajos automáticos: los que esperan de más (el worker
// trabado) y los que fallaron en el día (esos ya los avisa la cola uno por
// uno, «Un trabajo automático no se pudo hacer»).
func Cola(pool *pgxpool.Pool) Chequeo {
	return Chequeo{Clave: "cola", Nombre: "Trabajos automáticos", Cada: 5 * time.Minute, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			var atrasados, fallidos, pendientes int
			var desde *time.Time
			err := pool.QueryRow(ctx, `SELECT
				  count(*) FILTER (WHERE estado = 'pendiente' AND proximo_intento_at < now() - make_interval(secs => $1))::int,
				  min(proximo_intento_at) FILTER (WHERE estado = 'pendiente' AND proximo_intento_at < now() - make_interval(secs => $1)),
				  count(*) FILTER (WHERE estado = 'fallido' AND terminado_at > now() - interval '1 day')::int,
				  count(*) FILTER (WHERE estado = 'pendiente')::int
				FROM trabajos WHERE estado IN ('pendiente', 'fallido')`, ColaTrabada.Seconds()).Scan(&atrasados, &desde, &fallidos, &pendientes)
			if err != nil {
				return Resultado{}, err
			}
			if atrasados > 0 && desde != nil {
				return Resultado{Estado: Falla, Titulo: "Los trabajos automáticos están trabados",
					Detalle:  strconv.Itoa(atrasados) + " esperan desde el " + DiaYHora(*desde) + ": avisos, correos y mensajes que no salen.",
					QueHacer: "Avisale a quien mantiene el sistema: hay que reiniciar el worker (docker compose restart worker).", Llave: "trabada"}, nil
			}
			if fallidos > 0 {
				return Resultado{Estado: Atencion, Titulo: strconv.Itoa(fallidos) + " trabajos fallaron hoy",
					Detalle: "Están abajo, en «Trabajos con error», con el botón para volver a intentarlos.", Llave: "fallidos", SinAviso: true}, nil
			}
			return Resultado{Estado: Bien, Detalle: "Al día: " + strconv.Itoa(pendientes) + " en cola."}, nil
		}}
}

// --- Base ---

// Umbrales de la base.
const (
	BaseLenta       = 2 * time.Second
	ConsultaTrabada = 5 * time.Minute
)

// Base mide cuánto tarda en contestar y si hay una consulta trabada.
func Base(pool *pgxpool.Pool) Chequeo {
	return Chequeo{Clave: "base", Nombre: "Base de datos", Cada: 5 * time.Minute, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			inicio := time.Now()
			var n int
			if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM trabajos WHERE estado = 'pendiente'`).Scan(&n); err != nil {
				return Resultado{Estado: Falla, Titulo: "La base de datos no contesta", Detalle: cortar(err.Error(), 160),
					QueHacer: "Avisale a quien mantiene el sistema.", Llave: "no-contesta"}, nil
			}
			tardo := time.Since(inicio)
			// Lo que lleva corriendo más de cinco minutos en esta base, sin
			// contar los respaldos (pg_dump) ni la prueba de restaurar (otra
			// base).
			var trabadas int
			var masVieja *float64
			if err := pool.QueryRow(ctx, `SELECT count(*)::int, max(extract(epoch FROM now() - query_start))::float8 FROM pg_stat_activity
				WHERE datname = current_database() AND state = 'active' AND pid <> pg_backend_pid()
				  AND coalesce(application_name, '') NOT IN ('pg_dump', 'pg_restore')
				  AND backend_type = 'client backend' AND query_start < now() - make_interval(secs => $1)`, ConsultaTrabada.Seconds()).
				Scan(&trabadas, &masVieja); err != nil {
				return Resultado{}, err
			}
			ms := strconv.FormatInt(tardo.Milliseconds(), 10) + " ms"
			if trabadas > 0 && masVieja != nil {
				return Resultado{Estado: Atencion, Titulo: "Hay una consulta trabada en la base",
					Detalle:  strconv.Itoa(trabadas) + " lleva" + map[bool]string{true: "n", false: ""}[trabadas > 1] + " más de " + strconv.Itoa(int(*masVieja/60)) + " minutos corriendo. Las pantallas pueden andar lentas.",
					QueHacer: "Si sigue, avisale a quien mantiene el sistema.", Llave: "trabada", SinAviso: true}, nil
			}
			if tardo > BaseLenta {
				return Resultado{Estado: Atencion, Titulo: "La base de datos anda lenta", Detalle: "Tardó " + ms + " en contestar una consulta simple.",
					QueHacer: "Si sigue, avisale a quien mantiene el sistema.", Llave: "lenta", SinAviso: true}, nil
			}
			return Resultado{Estado: Bien, Detalle: "Contesta en " + ms + "."}, nil
		}}
}

// --- Certificado del sitio (HTTPS) ---

// CertificadoDelSitio es lo que se lee del certificado.
type CertificadoDelSitio struct{ Desde, Hasta time.Time }

// LeerCertificado se conecta al sitio («host» o «host:puerto», el 443 si no
// dice) y lee su certificado, verificándolo como un navegador.
func LeerCertificado(ctx context.Context, host string) (CertificadoDelSitio, error) {
	nombre, puerto, err := net.SplitHostPort(host)
	if err != nil {
		nombre, puerto = host, "443"
	}
	d := tls.Dialer{Config: &tls.Config{ServerName: nombre}, NetDialer: &net.Dialer{Timeout: 15 * time.Second}}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(nombre, puerto))
	if err != nil {
		return CertificadoDelSitio{}, err
	}
	defer c.Close()
	certs := c.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return CertificadoDelSitio{}, errors.New("el sitio no mandó certificado")
	}
	return CertificadoDelSitio{Desde: certs[0].NotBefore, Hasta: certs[0].NotAfter}, nil
}

// HTTPS revisa el certificado del sitio: Caddy lo renueva solo cuando le
// queda un tercio de vida; con un sexto, la renovación viene fallando.
func HTTPS(sitio string, leer func(ctx context.Context, host string) (CertificadoDelSitio, error), ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "https", Nombre: "Certificado del sitio", Cada: time.Hour, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			u, err := url.Parse(sitio)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Hostname() == "localhost" {
				return Resultado{Estado: Apagado, Detalle: "El sitio no está publicado con https."}, nil
			}
			que := "Avisale a quien mantiene el sistema: hay que mirar los registros de Caddy (docker compose logs web)."
			c, err := leer(ctx, u.Host)
			if err != nil {
				var verif *tls.CertificateVerificationError
				if errors.As(err, &verif) {
					return Resultado{Estado: Falla, Titulo: "El sitio muestra un certificado inválido",
						Detalle: "Los navegadores avisan que el sitio no es seguro: " + cortar(err.Error(), 140), QueHacer: que, Llave: "invalido"}, nil
				}
				return Resultado{Estado: Falla, Titulo: "El sitio no contesta", Detalle: "No se pudo entrar a " + u.Hostname() + ": " + cortar(err.Error(), 140),
					QueHacer: que, Llave: "no-contesta"}, nil
			}
			return estadoDelCertificado(c, ahora(), que), nil
		}}
}

func estadoDelCertificado(c CertificadoDelSitio, ahora time.Time, que string) Resultado {
	queda := c.Hasta.Sub(ahora)
	vida := c.Hasta.Sub(c.Desde)
	det := "Vale hasta el " + Dia(c.Hasta) + "."
	switch {
	case queda <= 0:
		return Resultado{Estado: Falla, Titulo: "El certificado del sitio venció", Detalle: "Venció el " + Dia(c.Hasta) + ": los navegadores dicen que el sitio no es seguro.",
			QueHacer: que, Llave: "vencido"}
	case queda < 3*24*time.Hour:
		return Resultado{Estado: Falla, Titulo: "El certificado del sitio vence el " + Dia(c.Hasta), Detalle: "No se renovó solo. Vencido, los navegadores dicen que el sitio no es seguro.",
			QueHacer: que, Llave: "vence-ya"}
	case vida > 0 && queda < vida/6:
		return Resultado{Estado: Atencion, Titulo: "El certificado del sitio no se está renovando", Detalle: det + " Ya se tendría que haber renovado solo.",
			QueHacer: que, Llave: "no-renueva"}
	}
	return Resultado{Estado: Bien, Detalle: det + " Se renueva solo."}
}

// --- Dominio ---

// DominioDe es el dominio registrable del sitio: «mjbj.iamnaw.dev» es
// «iamnaw.dev» y «www.mjbj.com.ar», «mjbj.com.ar».
func DominioDe(sitio string) string {
	u, err := url.Parse(sitio)
	if err != nil || u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil || !strings.Contains(u.Hostname(), ".") {
		return ""
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(u.Hostname())
	if err != nil {
		return ""
	}
	return d
}

// Umbrales del dominio.
const (
	DominioAtencion = 30 * 24 * time.Hour
	DominioFalla    = 7 * 24 * time.Hour
)

// Dominio pregunta por RDAP (el whois de ahora) cuándo vence el dominio.
// rdap es la base del servicio (https://rdap.org, que deriva al registro de
// cada terminación; .ar es NIC Argentina).
func Dominio(sitio, rdap string, cliente *http.Client, ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "dominio", Nombre: "Dominio", Cada: 24 * time.Hour,
		Revisar: func(ctx context.Context) (Resultado, error) {
			dom := DominioDe(sitio)
			if dom == "" || strings.HasSuffix(dom, ".sslip.io") || strings.HasSuffix(dom, ".nip.io") {
				return Resultado{Estado: Apagado, Detalle: "El sitio no tiene un dominio propio."}, nil
			}
			vence, err := VenceElDominio(ctx, cliente, rdap, dom)
			if err != nil || vence == nil {
				det := "No se pudo saber cuándo vence " + dom + "."
				return Resultado{Estado: Apagado, Detalle: det}, nil
			}
			queda := vence.Sub(ahora())
			que := "Hay que renovarlo en " + registroDe(dom) + " antes de esa fecha. Vencido, el sitio, el correo y WhatsApp dejan de andar."
			switch {
			case queda < DominioFalla:
				return Resultado{Estado: Falla, Titulo: "El dominio " + dom + " vence el " + vence.UTC().Format("02/01/2006"), Detalle: "Faltan " + diasDe(queda) + ".",
					QueHacer: que, Llave: "7-" + vence.UTC().Format("2006-01-02")}, nil
			case queda < DominioAtencion:
				return Resultado{Estado: Atencion, Titulo: "El dominio " + dom + " vence el " + vence.UTC().Format("02/01/2006"), Detalle: "Faltan " + diasDe(queda) + ".",
					QueHacer: que, Llave: "30-" + vence.UTC().Format("2006-01-02")}, nil
			}
			return Resultado{Estado: Bien, Detalle: dom + " vale hasta el " + vence.UTC().Format("02/01/2006") + "."}, nil
		}}
}

func registroDe(dom string) string {
	if strings.HasSuffix(dom, ".ar") {
		return "NIC Argentina"
	}
	return "el registro donde se compró"
}

func diasDe(d time.Duration) string {
	n := int(d.Hours() / 24)
	if n <= 0 {
		return "menos de un día"
	}
	if n == 1 {
		return "1 día"
	}
	return strconv.Itoa(n) + " días"
}

// VenceElDominio lee el evento «expiration» del RDAP del dominio.
func VenceElDominio(ctx context.Context, cliente *http.Client, rdap, dom string) (*time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(rdap, "/")+"/domain/"+url.PathEscape(dom), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/rdap+json")
	res, err := cliente.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("RDAP contestó %d", res.StatusCode)
	}
	var r struct {
		Events []struct {
			Action string `json:"eventAction"`
			Date   string `json:"eventDate"`
		} `json:"events"`
	}
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return nil, err
	}
	for _, e := range r.Events {
		if e.Action == "expiration" {
			t, err := time.Parse(time.RFC3339, e.Date)
			if err != nil {
				return nil, err
			}
			return &t, nil
		}
	}
	return nil, nil
}

// --- Whisper ---

// Whisper revisa que el servidor que transcribe los audios conteste.
func Whisper(pool *pgxpool.Pool, base string, cliente *http.Client) Chequeo {
	return Chequeo{Clave: "whisper", Nombre: "Audios de WhatsApp", Cada: 10 * time.Minute, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			if base == "" {
				return Resultado{Estado: Apagado, Detalle: "Sin transcripción: el bot pide que escriban lo que mandan por audio."}, nil
			}
			var perdidos int
			if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM whatsapp_mensajes WHERE direccion = 'entrante' AND tipo = 'audio'
				AND datos->>'audio' = 'fallido' AND created_at > now() - interval '1 day'`).Scan(&perdidos); err != nil {
				return Resultado{}, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/", nil)
			if err != nil {
				return Resultado{}, err
			}
			res, err := cliente.Do(req)
			if err == nil {
				res.Body.Close()
			}
			if err != nil || res.StatusCode >= 500 {
				motivo := "no contesta"
				if err == nil {
					motivo = "contestó " + strconv.Itoa(res.StatusCode)
				}
				return Resultado{Estado: Falla, Titulo: "Los audios de WhatsApp no se transcriben",
					Detalle:  "El servicio que pasa los audios a texto " + motivo + ". El bot les contesta que no pudo escucharlo y que lo escriban.",
					QueHacer: "Avisale a quien mantiene el sistema: hay que reiniciar whisper (docker compose restart whisper).", Llave: "caido"}, nil
			}
			det := "Anda."
			if perdidos > 0 {
				det = "Anda. " + strconv.Itoa(perdidos) + " audios no se pudieron escuchar en el último día."
			}
			return Resultado{Estado: Bien, Detalle: det}, nil
		}}
}

// --- Reloj ---

// RelojCorrido es cuánto se puede correr el reloj: ARCA rechaza el pedido de
// acceso con la hora corrida, y los «hace 5 minutos» mienten.
const RelojCorrido = 2 * time.Minute

// Reloj compara la hora del servidor con la del encabezado Date de un
// servidor de afuera.
func Reloj(referencia string, cliente *http.Client, ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "reloj", Nombre: "Reloj del servidor", Cada: time.Hour, Confirmar: 2,
		Revisar: func(ctx context.Context) (Resultado, error) {
			if referencia == "" {
				return Resultado{Estado: Apagado}, nil
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, referencia, nil)
			if err != nil {
				return Resultado{}, err
			}
			antes := ahora()
			res, err := cliente.Do(req)
			if err != nil {
				return Resultado{Estado: Apagado, Detalle: "No se pudo comparar la hora: " + cortar(err.Error(), 120)}, nil
			}
			res.Body.Close()
			despues := ahora()
			afuera, err := http.ParseTime(res.Header.Get("Date"))
			if err != nil {
				return Resultado{Estado: Apagado, Detalle: "No se pudo comparar la hora."}, nil
			}
			local := antes.Add(despues.Sub(antes) / 2)
			corrido := local.Sub(afuera)
			if corrido < 0 {
				corrido = -corrido
			}
			if corrido > RelojCorrido {
				return Resultado{Estado: Falla, Titulo: "El reloj del servidor está corrido",
					Detalle:  "Está " + strconv.Itoa(int(corrido.Minutes())) + " minutos " + map[bool]string{true: "adelantado", false: "atrasado"}[local.After(afuera)] + ". ARCA rechaza las facturas con la hora mal.",
					QueHacer: "Avisale a quien mantiene el sistema: hay que sincronizar la hora (timedatectl set-ntp true).", Llave: "corrido"}, nil
			}
			return Resultado{Estado: Bien, Detalle: "En hora."}, nil
		}}
}

// --- Despliegue ---

// DespliegueCortado: un despliegue que empezó hace más de esto y no
// terminó, se cortó.
const DespliegueCortado = 30 * time.Minute

// Despliegue mira lo que anotó scripts/desplegar.sh.
func Despliegue(pool *pgxpool.Pool, ahora func() time.Time) Chequeo {
	return Chequeo{Clave: "despliegue", Nombre: "Última actualización", Cada: 5 * time.Minute,
		Revisar: func(ctx context.Context) (Resultado, error) {
			var version string
			var empezado time.Time
			var terminado *time.Time
			var ok *bool
			err := pool.QueryRow(ctx, `SELECT version, empezado_at, terminado_at, ok FROM despliegues ORDER BY empezado_at DESC LIMIT 1`).
				Scan(&version, &empezado, &terminado, &ok)
			if errors.Is(err, pgx.ErrNoRows) {
				return Resultado{Estado: Apagado, Detalle: "Sin actualizaciones anotadas."}, nil
			}
			if err != nil {
				return Resultado{}, err
			}
			que := "Avisale a quien mantiene el sistema: hay que volver a correr scripts/desplegar.sh y mirar dónde se cortó."
			if (ok != nil && !*ok) || (terminado == nil && ahora().Sub(empezado) > DespliegueCortado) {
				return Resultado{Estado: Falla, Titulo: "Una actualización del sistema quedó a mitad",
					Detalle:  "La versión " + version + " empezó el " + DiaYHora(empezado) + " y no terminó. Sigue andando lo de antes, o una parte nueva y otra vieja.",
					QueHacer: que, Llave: version}, nil
			}
			if terminado == nil {
				return Resultado{Estado: Bien, Detalle: "Actualizando a " + version + "…"}, nil
			}
			return Resultado{Estado: Bien, Detalle: "Versión " + version + ", del " + DiaYHora(*terminado) + "."}, nil
		}}
}
