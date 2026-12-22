package vigia

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"mjbj/internal/conexiones"
	"mjbj/internal/pruebas"
	"mjbj/internal/reportes"
	"mjbj/internal/whatsapp"
)

func revisarYa(t *testing.T, ch Chequeo) Resultado {
	t.Helper()
	r, err := ch.Revisar(context.Background())
	if err != nil {
		t.Fatalf("%s: %v", ch.Clave, err)
	}
	return r
}

func diagnostico(puntos ...whatsapp.PuntoDeDiagnostico) func(context.Context) (whatsapp.Diagnostico, error) {
	return func(context.Context) (whatsapp.Diagnostico, error) { return whatsapp.Diagnostico{Puntos: puntos}, nil }
}

var tokenBien = whatsapp.PuntoDeDiagnostico{Clave: "token", Titulo: "Token de acceso", Estado: "ok", Detalle: "Válido."}

// WhatsApp: el token vencido (el caso del 22/12), el que está por vencer, lo
// que Meta rechaza aunque el diagnóstico dé bien, y el webhook callado.
func TestChequeoDeWhatsApp(t *testing.T) {
	pool := pruebas.Base(t)
	ahora := time.Now()
	reloj := func() time.Time { return ahora }

	if r := revisarYa(t, WhatsApp(pool, FuenteWhatsApp{}, reloj)); r.Estado != Apagado {
		t.Fatalf("en demostración no se avisa: %+v", r)
	}
	// El token vencido, como lo dice el diagnóstico (Meta, código 190).
	vencido := whatsapp.PuntoDeDiagnostico{Clave: "token", Titulo: "Token de acceso", Estado: "error",
		Detalle: "Meta dice que el token venció o lo revocaron. Hay que generar uno permanente del usuario del sistema."}
	r := revisarYa(t, WhatsApp(pool, FuenteWhatsApp{Conectado: true, Diagnosticar: diagnostico(vencido)}, reloj))
	if r.Estado != Falla || r.Titulo != "El bot de WhatsApp no contesta" || r.QueHacer != QueHacerToken || r.Llave != "token" {
		t.Fatalf("token vencido: %+v", r)
	}
	// Sin llegar a Meta (un corte): otra condición, otro título.
	sinRed := whatsapp.PuntoDeDiagnostico{Clave: "token", Estado: "error", Detalle: "Meta no aceptó el token: No se pudo conectar con Meta."}
	if r := revisarYa(t, WhatsApp(pool, FuenteWhatsApp{Conectado: true, Diagnosticar: diagnostico(sinRed)}, reloj)); r.Llave != "meta" ||
		r.Titulo != "No se puede hablar con WhatsApp" {
		t.Fatalf("sin red: %+v", r)
	}
	// El webhook sin suscribir.
	sinWebhook := whatsapp.PuntoDeDiagnostico{Clave: "webhook", Estado: "error", Detalle: "Ninguna app está suscripta a la cuenta."}
	if r := revisarYa(t, WhatsApp(pool, FuenteWhatsApp{Conectado: true, Diagnosticar: diagnostico(tokenBien, sinWebhook)}, reloj)); r.Titulo != "No llegan los mensajes de WhatsApp" {
		t.Fatalf("webhook: %+v", r)
	}
	// El token temporal de 24 h: avisa antes de que venga el problema.
	vence := ahora.Add(20 * time.Hour)
	f := FuenteWhatsApp{Conectado: true, Diagnosticar: diagnostico(tokenBien), VenceElToken: func(context.Context) *time.Time { return &vence }}
	r = revisarYa(t, WhatsApp(pool, f, reloj))
	if r.Estado != Atencion || !strings.HasPrefix(r.Titulo, "El token de WhatsApp vence el ") || !strings.Contains(r.Detalle, "temporal") {
		t.Fatalf("por vencer: %+v", r)
	}
	// El permanente: bien.
	f.VenceElToken = func(context.Context) *time.Time { return nil }
	if r := revisarYa(t, WhatsApp(pool, f, reloj)); r.Estado != Bien {
		t.Fatalf("permanente: %+v", r)
	}
	// El diagnóstico da bien pero Meta rechaza los mensajes por el pago de
	// la cuenta: falla, hasta que salga uno.
	exec(t, pool, `insert into whatsapp_conversaciones (id, wa_jid) values ('00000000-0000-0000-0000-0000000000aa', '5492235550311')`)
	exec(t, pool, `insert into whatsapp_mensajes (conversacion_id, direccion, tipo, cuerpo, estado, origen, ocurrido_at, error_codigo)
		values ('00000000-0000-0000-0000-0000000000aa', 'saliente', 'texto', 'Hola', 'fallido', 'bot', now(), 131042)`)
	r = revisarYa(t, WhatsApp(pool, f, reloj))
	if r.Estado != Falla || r.Titulo != "WhatsApp no está mandando mensajes" || !strings.Contains(r.Detalle, "medio de pago") || r.Llave != "meta-131042" {
		t.Fatalf("rechazo de Meta: %+v", r)
	}
	// Un rechazo de un cliente (no tiene WhatsApp) no es del sistema.
	exec(t, pool, `update whatsapp_mensajes set error_codigo = 131026`)
	if r := revisarYa(t, WhatsApp(pool, f, reloj)); r.Estado != Bien {
		t.Fatalf("un cliente sin WhatsApp no es una falla: %+v", r)
	}
	// El 190 en un mensaje del bot: el mismo aviso que el diagnóstico.
	exec(t, pool, `update whatsapp_mensajes set error_codigo = 190`)
	if r := revisarYa(t, WhatsApp(pool, f, reloj)); r.Llave != "token" || r.Titulo != "El bot de WhatsApp no contesta" {
		t.Fatalf("190 del bot: %+v", r)
	}
	// Sale uno después: ya no.
	exec(t, pool, `insert into whatsapp_mensajes (conversacion_id, direccion, tipo, cuerpo, estado, origen, ocurrido_at, created_at)
		values ('00000000-0000-0000-0000-0000000000aa', 'saliente', 'texto', 'Hola', 'enviado', 'bot', now(), now() + interval '1 second')`)
	if r := revisarYa(t, WhatsApp(pool, f, reloj)); r.Estado != Bien {
		t.Fatalf("salió uno después: %+v", r)
	}
	// Dos días sin ningún aviso de Meta.
	exec(t, pool, `insert into whatsapp_sesion (ultimo_webhook_at, updated_at) values (now() - interval '3 days', now())`)
	if r := revisarYa(t, WhatsApp(pool, f, reloj)); r.Estado != Atencion || !strings.HasPrefix(r.Titulo, "No llegan mensajes de WhatsApp desde el ") {
		t.Fatalf("webhook callado: %+v", r)
	}
}

// El correo: tres que no salen sin uno bueno después, y los rebotes de a
// muchos.
func TestChequeoDelCorreo(t *testing.T) {
	pool := pruebas.Base(t)
	if r := revisarYa(t, Correo(pool, false)); r.Estado != Apagado {
		t.Fatalf("de prueba: %+v", r)
	}
	if r := revisarYa(t, Correo(pool, true)); r.Estado != Bien || r.Detalle != "Salen bien." {
		t.Fatalf("sin correos: %+v", r)
	}
	for i := 0; i < 3; i++ {
		exec(t, pool, `insert into notifications_log (canal, evento, destinatario, estado, error, created_at)
			values ('email', 'pedido_recibido', 'a@b.test', 'fallida', '535 Authentication failed', now() - make_interval(mins => $1))`, i)
	}
	r := revisarYa(t, Correo(pool, true))
	if r.Estado != Falla || r.Titulo != "Los correos no están saliendo" || !strings.Contains(r.Detalle, "535 Authentication failed") {
		t.Fatalf("no salen: %+v", r)
	}
	exec(t, pool, `insert into notifications_log (canal, evento, destinatario, estado) values ('email', 'pedido_recibido', 'a@b.test', 'enviada')`)
	if r := revisarYa(t, Correo(pool, true)); r.Estado != Bien || !strings.HasPrefix(r.Detalle, "El último salió el ") {
		t.Fatalf("salió uno: %+v", r)
	}
	for i := 0; i < RebotesParaAvisar; i++ {
		exec(t, pool, `insert into notifications_log (canal, evento, destinatario, estado, rebotado_at) values ('email', 'pedido_recibido', 'x@hotmail.test', 'enviada', now())`)
	}
	if r := revisarYa(t, Correo(pool, true)); r.Estado != Atencion || r.Titulo != "5 correos rebotaron hoy" {
		t.Fatalf("rebotes: %+v", r)
	}
}

// ARCA: lo apagado, el certificado (sin aviso propio: ya avisa su tarea) y
// las facturas que esperan el CAE más de una hora.
func TestChequeoDeArca(t *testing.T) {
	pool := pruebas.Base(t)
	cert := func(c conexiones.Conexion) func() conexiones.Conexion { return func() conexiones.Conexion { return c } }
	sin := conexiones.Conexion{Estado: conexiones.SinConectar}
	if r := revisarYa(t, Arca(pool, FuenteArca{Certificado: cert(sin)})); r.Estado != Apagado {
		t.Fatalf("sin ARCA: %+v", r)
	}
	vencido := conexiones.Conexion{Estado: conexiones.Desconectada, Detalle: "Venció el 01/12/2026: ARCA no autoriza facturas."}
	if r := revisarYa(t, Arca(pool, FuenteArca{UsaArca: true, Certificado: cert(vencido)})); r.Estado != Falla || !r.SinAviso {
		t.Fatalf("certificado vencido: %+v", r)
	}
	bien := conexiones.Conexion{Estado: conexiones.Conectada, Detalle: "Vale hasta el 01/12/2027."}
	r := revisarYa(t, Arca(pool, FuenteArca{UsaArca: true, Certificado: cert(bien)}))
	if r.Estado != Bien || r.Detalle != "Autoriza facturas. El certificado vale hasta el 01/12/2027." {
		t.Fatalf("bien: %+v", r)
	}
	// Una de hace diez minutos todavía no; una de hace dos horas sí.
	exec(t, pool, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado, fecha_emision, created_at)
		values ('factura_b', 3, 10, 'Juan', 100, 21, 0, 0, 0, 121, 'emitida', now(), now() - interval '10 minutes')`)
	if r := revisarYa(t, Arca(pool, FuenteArca{UsaArca: true, Certificado: cert(bien)})); r.Estado != Bien {
		t.Fatalf("recién emitida: %+v", r)
	}
	exec(t, pool, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado, fecha_emision, created_at)
		values ('factura_b', 3, 9, 'Juan', 100, 21, 0, 0, 0, 121, 'emitida', now(), now() - interval '2 hours')`)
	r = revisarYa(t, Arca(pool, FuenteArca{UsaArca: true, Certificado: cert(bien)}))
	if r.Estado != Falla || r.Titulo != "Hay 1 factura sin autorizar en ARCA" || r.SinAviso || r.Llave != "sin-cae" {
		t.Fatalf("sin CAE: %+v", r)
	}
}

func TestChequeoDeMercadoPago(t *testing.T) {
	estado := func(c conexiones.Conexion, err error) func(context.Context) (conexiones.Conexion, error) {
		return func(context.Context) (conexiones.Conexion, error) { return c, err }
	}
	casos := []struct {
		c    conexiones.Conexion
		want Estado
	}{
		{conexiones.Conexion{Estado: conexiones.Desconectada, Detalle: "El permiso venció el 01/12/2026."}, Falla},
		{conexiones.Conexion{Estado: conexiones.PorVencer, Aviso: "Mercado Pago se desconecta el 30/12/2026"}, Atencion},
		{conexiones.Conexion{Estado: conexiones.Conectada}, Bien},
		{conexiones.Conexion{Estado: conexiones.DePrueba}, Apagado},
	}
	for _, c := range casos {
		if r := revisarYa(t, MercadoPago(estado(c.c, nil))); r.Estado != c.want {
			t.Fatalf("%s: %+v", c.c.Estado, r)
		}
	}
	if r := revisarYa(t, MercadoPago(estado(casos[0].c, nil))); r.Titulo != "Mercado Pago está desconectado" || !strings.Contains(r.Detalle, "no pueden pagar") {
		t.Fatalf("desconectado: %+v", r)
	}
	if _, err := MercadoPago(estado(conexiones.Conexion{}, errors.New("base"))).Revisar(context.Background()); err == nil {
		t.Fatal("un error de la base no es un estado")
	}
}

// Los respaldos: ninguno, uno que falló, uno viejo, sin copia afuera, sin
// probar restaurar, y todo bien.
func TestChequeoDeRespaldos(t *testing.T) {
	pool := pruebas.Base(t)
	ahora := time.Now()
	ch := Respaldos(pool, func() time.Time { return ahora })
	if r := revisarYa(t, ch); r.Estado != Atencion || r.Llave != "ninguno" {
		t.Fatalf("ninguno: %+v", r)
	}
	exec(t, pool, `insert into respaldos (hecho_at, ok, archivo, bytes, copia_externa, restauracion) values (now() - interval '30 hours', true, 'mjbj-1.dump', 52428800, 'ok', 'ok')`)
	if r := revisarYa(t, ch); r.Estado != Falla || r.Titulo != "Los respaldos no se están haciendo" {
		t.Fatalf("viejo: %+v", r)
	}
	exec(t, pool, `insert into respaldos (hecho_at, ok, detalle) values (now() - interval '1 hour', false, 'pg_dump: could not write: No space left on device')`)
	if r := revisarYa(t, ch); r.Estado != Falla || r.Titulo != "El respaldo de la base falló" || !strings.Contains(r.Detalle, "No space left") {
		t.Fatalf("falló: %+v", r)
	}
	exec(t, pool, `insert into respaldos (hecho_at, ok, archivo, bytes, copia_externa) values (now(), true, 'mjbj-2.dump', 52428800, 'fallo')`)
	if r := revisarYa(t, ch); r.Estado != Atencion || r.Llave != "copia" {
		t.Fatalf("sin copia: %+v", r)
	}
	exec(t, pool, `update respaldos set copia_externa = null where archivo = 'mjbj-2.dump'`)
	if r := revisarYa(t, ch); r.Llave != "sin-copia" || !r.SinAviso {
		t.Fatalf("sin destino afuera: %+v", r)
	}
	exec(t, pool, `update respaldos set copia_externa = 'ok' where archivo = 'mjbj-2.dump'`)
	exec(t, pool, `update respaldos set restauracion = null`)
	if r := revisarYa(t, ch); r.Llave != "restaurar" {
		t.Fatalf("sin probar: %+v", r)
	}
	exec(t, pool, `update respaldos set restauracion = 'ok' where archivo = 'mjbj-2.dump'`)
	if r := revisarYa(t, ch); r.Estado != Bien || !strings.Contains(r.Detalle, "(50 MB)") {
		t.Fatalf("bien: %+v", r)
	}
}

func TestChequeoDelDisco(t *testing.T) {
	medir := func(libre uint64) func(string) (Uso, error) {
		return func(string) (Uso, error) { return Uso{Total: 100 << 30, Libre: libre << 30}, nil }
	}
	if r := revisarYa(t, Disco("/datos", medir(50))); r.Estado != Bien || r.Detalle != "50 % usado: quedan 50,0 GB libres de 100,0 GB." {
		t.Fatalf("mitad: %+v", r)
	}
	if r := revisarYa(t, Disco("/datos", medir(14))); r.Estado != Atencion || r.Titulo != "El disco del servidor está al 86 %" || r.Llave != "85" {
		t.Fatalf("85: %+v", r)
	}
	if r := revisarYa(t, Disco("/datos", medir(3))); r.Estado != Falla || r.Llave != "95" {
		t.Fatalf("95: %+v", r)
	}
	// El de verdad, contra una carpeta de la máquina.
	if u, err := MedirDisco(t.TempDir()); err != nil || u.Total == 0 || u.Libre > u.Total {
		t.Fatalf("medir: %+v %v", u, err)
	}
}

func TestChequeoDeLaColaYLaBase(t *testing.T) {
	pool := pruebas.Base(t)
	// Las migraciones dejan encolado un «next.revalidar»: con una plantilla
	// de hace días ese trabajo ya cuenta como trabado. La cola arranca vacía.
	exec(t, pool, `delete from trabajos`)
	if r := revisarYa(t, Cola(pool)); r.Estado != Bien {
		t.Fatalf("vacía: %+v", r)
	}
	exec(t, pool, `insert into trabajos (tipo, carga, estado, terminado_at) values ('next.revalidar', '{}', 'fallido', now())`)
	if r := revisarYa(t, Cola(pool)); r.Estado != Atencion || !r.SinAviso {
		t.Fatalf("fallidos (ya los avisa la cola): %+v", r)
	}
	exec(t, pool, `insert into trabajos (tipo, carga, proximo_intento_at) values ('pedido.recibido', '{}', now() - interval '40 minutes')`)
	if r := revisarYa(t, Cola(pool)); r.Estado != Falla || r.Titulo != "Los trabajos automáticos están trabados" {
		t.Fatalf("trabada: %+v", r)
	}
	if r := revisarYa(t, Base(pool)); r.Estado != Bien || !strings.HasPrefix(r.Detalle, "Contesta en ") {
		t.Fatalf("base: %+v", r)
	}
}

func TestChequeoDelCertificadoDelSitio(t *testing.T) {
	ahora := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	reloj := func() time.Time { return ahora }
	leer := func(desde, hasta time.Time, err error) func(context.Context, string) (CertificadoDelSitio, error) {
		return func(context.Context, string) (CertificadoDelSitio, error) {
			return CertificadoDelSitio{desde, hasta}, err
		}
	}
	sitio := "https://mjbj.iamnaw.dev"
	// Let's Encrypt, 90 días: con 60 por delante, bien; con 12, ya se
	// tendría que haber renovado; con 2, falla.
	if r := revisarYa(t, HTTPS(sitio, leer(ahora.Add(-30*24*time.Hour), ahora.Add(60*24*time.Hour), nil), reloj)); r.Estado != Bien {
		t.Fatalf("nuevo: %+v", r)
	}
	if r := revisarYa(t, HTTPS(sitio, leer(ahora.Add(-78*24*time.Hour), ahora.Add(12*24*time.Hour), nil), reloj)); r.Estado != Atencion {
		t.Fatalf("sin renovar: %+v", r)
	}
	if r := revisarYa(t, HTTPS(sitio, leer(ahora.Add(-88*24*time.Hour), ahora.Add(2*24*time.Hour), nil), reloj)); r.Estado != Falla || r.Llave != "vence-ya" {
		t.Fatalf("vence ya: %+v", r)
	}
	if r := revisarYa(t, HTTPS("http://localhost:3000", leer(ahora, ahora, nil), reloj)); r.Estado != Apagado {
		t.Fatalf("local: %+v", r)
	}
	// Contra un servidor de verdad con un certificado que nadie firmó: el
	// navegador diría que no es seguro.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	r := revisarYa(t, HTTPS(srv.URL, LeerCertificado, reloj))
	if r.Estado != Falla || r.Llave != "invalido" {
		t.Fatalf("autofirmado: %+v", r)
	}
	url := srv.URL
	srv.Close()
	if r := revisarYa(t, HTTPS(url, LeerCertificado, reloj)); r.Estado != Falla || r.Llave != "no-contesta" {
		t.Fatalf("caído: %+v", r)
	}
}

func TestChequeoDelDominio(t *testing.T) {
	if d := DominioDe("https://mjbj.iamnaw.dev"); d != "iamnaw.dev" {
		t.Fatalf("iamnaw: %q", d)
	}
	if d := DominioDe("https://www.mjbj.com.ar/"); d != "mjbj.com.ar" {
		t.Fatalf("com.ar: %q", d)
	}
	if d := DominioDe("http://179.197.224.61"); d != "" {
		t.Fatalf("una IP: %q", d)
	}
	ahora := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	vence := "2027-01-10T00:00:00Z"
	var pedido string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedido = r.URL.Path
		w.Header().Set("Content-Type", "application/rdap+json")
		_, _ = w.Write([]byte(`{"events":[{"eventAction":"registration","eventDate":"2020-01-10T00:00:00Z"},{"eventAction":"expiration","eventDate":"` + vence + `"}]}`))
	}))
	defer srv.Close()
	reloj := func() time.Time { return ahora }
	r := revisarYa(t, Dominio("https://www.mjbj.com.ar", srv.URL, srv.Client(), reloj))
	if pedido != "/domain/mjbj.com.ar" || r.Estado != Atencion || r.Titulo != "El dominio mjbj.com.ar vence el 10/01/2027" ||
		!strings.Contains(r.QueHacer, "NIC Argentina") {
		t.Fatalf("a 19 días: %s %+v", pedido, r)
	}
	vence = "2026-12-25T00:00:00Z"
	if r := revisarYa(t, Dominio("https://www.mjbj.com.ar", srv.URL, srv.Client(), reloj)); r.Estado != Falla {
		t.Fatalf("a 3 días: %+v", r)
	}
	vence = "2028-01-10T00:00:00Z"
	if r := revisarYa(t, Dominio("https://www.mjbj.com.ar", srv.URL, srv.Client(), reloj)); r.Estado != Bien {
		t.Fatalf("lejos: %+v", r)
	}
	if r := revisarYa(t, Dominio("https://www.mjbj.com.ar", "http://127.0.0.1:1", srv.Client(), reloj)); r.Estado != Apagado {
		t.Fatalf("sin RDAP no se inventa una falla: %+v", r)
	}
}

func TestChequeoDeWhisperYDelReloj(t *testing.T) {
	pool := pruebas.Base(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Cinco minutos atrasado respecto del servidor.
		w.Header().Set("Date", time.Now().Add(-5*time.Minute).UTC().Format(http.TimeFormat))
	}))
	if r := revisarYa(t, Whisper(pool, "", srv.Client())); r.Estado != Apagado {
		t.Fatalf("sin whisper: %+v", r)
	}
	if r := revisarYa(t, Whisper(pool, srv.URL, srv.Client())); r.Estado != Bien {
		t.Fatalf("anda: %+v", r)
	}
	r := revisarYa(t, Reloj(srv.URL, srv.Client(), time.Now))
	if r.Estado != Falla || !strings.Contains(r.Detalle, "5 minutos adelantado") {
		t.Fatalf("reloj: %+v", r)
	}
	url := srv.URL
	srv.Close()
	if r := revisarYa(t, Whisper(pool, url, &http.Client{Timeout: time.Second})); r.Estado != Falla || r.Titulo != "Los audios de WhatsApp no se transcriben" {
		t.Fatalf("caído: %+v", r)
	}
	if r := revisarYa(t, Reloj(url, &http.Client{Timeout: time.Second}, time.Now)); r.Estado != Apagado {
		t.Fatalf("sin con qué comparar no se inventa: %+v", r)
	}
}

func TestChequeoDelDespliegue(t *testing.T) {
	pool := pruebas.Base(t)
	ahora := time.Now()
	ch := Despliegue(pool, func() time.Time { return ahora })
	if r := revisarYa(t, ch); r.Estado != Apagado {
		t.Fatalf("sin despliegues: %+v", r)
	}
	exec(t, pool, `insert into despliegues (version, empezado_at, terminado_at, ok) values ('abc123', now() - interval '1 day', now() - interval '1 day', true)`)
	if r := revisarYa(t, ch); r.Estado != Bien || !strings.HasPrefix(r.Detalle, "Versión abc123") {
		t.Fatalf("bien: %+v", r)
	}
	exec(t, pool, `insert into despliegues (version, empezado_at) values ('def456', now() - interval '5 minutes')`)
	if r := revisarYa(t, ch); r.Estado != Bien || !strings.Contains(r.Detalle, "Actualizando") {
		t.Fatalf("en curso: %+v", r)
	}
	exec(t, pool, `update despliegues set empezado_at = now() - interval '2 hours' where version = 'def456'`)
	if r := revisarYa(t, ch); r.Estado != Falla || r.Titulo != "Una actualización del sistema quedó a mitad" {
		t.Fatalf("cortado: %+v", r)
	}
}

// El orden de las tarjetas es uno solo: el de la vigía y el de la pantalla.
func TestElOrdenEsElDeLaPantalla(t *testing.T) {
	ws := []string{}
	for _, c := range []Chequeo{WhatsApp(nil, FuenteWhatsApp{}, nil), Correo(nil, false), Arca(nil, FuenteArca{}), MercadoPago(nil),
		Respaldos(nil, nil), Disco("", nil), Cola(nil), Base(nil), HTTPS("", nil, nil), Dominio("", "", nil, nil), Whisper(nil, "", nil),
		Reloj("", nil, nil), Despliegue(nil, nil)} {
		ws = append(ws, c.Clave)
	}
	if !reflect.DeepEqual(ws, Orden) || !reflect.DeepEqual(Orden, reportes.OrdenDeLosServicios) {
		t.Fatalf("orden: %v", ws)
	}
}
