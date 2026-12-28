package whatsapp

import (
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
)

// El registro de derivaciones (la tarde de la dueña, tarea 10): cada vez que
// el bot pasa una charla a una persona queda una fila, con el porqué, por
// dónde sigue y qué pasó después.

type filaDerivacion struct {
	razon, via                           string
	motivo, token, tomadaComo, tomadaPor *string
	terminadaComo                        *string
	enlaceAbierto, tomada, terminada     bool
}

func (b *entornoDelBot) derivaciones(jid string) []filaDerivacion {
	b.t.Helper()
	filas, err := b.pool.Query(b.ctx, `
		select d.razon, d.via, d.motivo, d.token, d.tomada_como, d.tomada_por_user_id, d.terminada_como,
		       d.enlace_abierto_at is not null, d.tomada_at is not null, d.terminada_at is not null
		  from whatsapp_derivaciones d join whatsapp_conversaciones c on c.id = d.conversacion_id
		 where c.wa_jid = $1 order by d.at, d.created_at`, jid)
	if err != nil {
		b.t.Fatal(err)
	}
	defer filas.Close()
	var out []filaDerivacion
	for filas.Next() {
		var f filaDerivacion
		if err := filas.Scan(&f.razon, &f.via, &f.motivo, &f.token, &f.tomadaComo, &f.tomadaPor, &f.terminadaComo,
			&f.enlaceAbierto, &f.tomada, &f.terminada); err != nil {
			b.t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func (b *entornoDelBot) idDe(jid string) string {
	b.t.Helper()
	var id string
	if err := b.pool.QueryRow(b.ctx, `select id::text from whatsapp_conversaciones where wa_jid = $1`, jid).Scan(&id); err != nil {
		b.t.Fatal(err)
	}
	return id
}

func (b *entornoDelBot) paraContestar(jid string) bool {
	b.t.Helper()
	cs, err := b.wa.ListarConversaciones(b.ctx, "para-contestar", "")
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range cs {
		if c.WaJid == jid {
			return true
		}
	}
	return false
}

func (b *entornoDelBot) usuario(id, nombre string) *auth.Sesion {
	b.t.Helper()
	if _, err := b.pool.Exec(b.ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ($1, $2, $1 || '@prueba.test', true, now(), now())`, id, nombre); err != nil {
		b.t.Fatal(err)
	}
	return &auth.Sesion{UserID: id, Nombre: nombre}
}

func hablar(b *entornoDelBot, token, agente string) {
	b.t.Helper()
	req := httptest.NewRequest("GET", "/api/whatsapp/hablar/"+token, nil)
	req.SetPathValue("token", token)
	req.Header.Set("User-Agent", agente)
	rec := httptest.NewRecorder()
	b.wa.Hablar(rec, req)
	if rec.Code != 302 || !strings.Contains(rec.Header().Get("Location"), "wa.me/") {
		b.t.Fatalf("hablar: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

// Un reclamo con el número humano cargado: la derivación queda con su
// motivo, por el enlace y con el token que se le mandó; la vista previa de
// WhatsApp no es abrirlo, tocarlo sí. Lo que contesta el bot no cambia.
func TestDerivacionConElEnlaceAlNumeroHumano(t *testing.T) {
	b := armarBot(t)
	jid := "5492235550501"
	b.texto(jid, "me llegaron 3 placas rotas, quiero hablar con alguien")
	r := b.delBot(jid)
	if len(r) != 1 || !strings.Contains(r[0], "/api/whatsapp/hablar/") || !strings.Contains(r[0], "Lamento lo que pasó") {
		t.Fatalf("el pase: %q", r)
	}
	ds := b.derivaciones(jid)
	if len(ds) != 1 {
		t.Fatalf("%d derivaciones", len(ds))
	}
	d := ds[0]
	token := r[0][strings.LastIndex(r[0], "/")+1:]
	if d.razon != "hizo un reclamo" || d.via != viaEnlace || d.motivo == nil || *d.motivo != "Es un reclamo." ||
		d.token == nil || *d.token != token || d.tomada || d.terminada || d.enlaceAbierto {
		t.Fatalf("la derivación: %+v", d)
	}
	// Por el enlace la charla sigue en el otro teléfono: acá no espera.
	if b.paraContestar(jid) {
		t.Error("con el enlace no espera en la bandeja")
	}
	hablar(b, token, "WhatsApp/2.24.1 A")
	if b.derivaciones(jid)[0].enlaceAbierto {
		t.Error("la vista previa de WhatsApp contó como abierto")
	}
	hablar(b, token, "Mozilla/5.0 (Linux; Android 14)")
	if !b.derivaciones(jid)[0].enlaceAbierto {
		t.Error("tocó el enlace y no quedó anotado")
	}
	// Le contestan desde el teléfono: tomada, sin saber quién.
	if _, err := b.wa.RegistrarEco(b.ctx, MensajeMeta{WaMessageID: "wamid.eco501", Tipo: "text", Texto: "Hola, ¿qué placas?"}, jid); err != nil {
		t.Fatal(err)
	}
	d = b.derivaciones(jid)[0]
	if !d.tomada || d.tomadaComo == nil || *d.tomadaComo != tomadaTelefono || d.tomadaPor != nil {
		t.Errorf("desde el teléfono: %+v", d)
	}
}

// Sin número humano el bot la pasa a la bandeja: espera en «Para contestar»
// aunque lo último sea el pase. Le escriben desde el panel: tomada por esa
// persona, y deja de esperar. Resuelta, termina.
func TestDerivacionTomadaDesdeElPanel(t *testing.T) {
	b := armarBot(t)
	if _, err := b.pool.Exec(b.ctx, `delete from site_settings where clave = 'whatsapp_numero_humano'`); err != nil {
		t.Fatal(err)
	}
	jid := "5492235550502"
	b.texto(jid, "quiero hablar con una persona")
	if r := b.delBot(jid); len(r) != 1 || !strings.Contains(r[0], "Te va a contestar una persona del mostrador por acá") {
		t.Fatalf("el pase: %q", r)
	}
	d := b.derivaciones(jid)
	if len(d) != 1 || d[0].razon != razonPersona || d[0].via != viaPanel || d[0].token != nil || d[0].tomada {
		t.Fatalf("la derivación: %+v", d)
	}
	if !b.paraContestar(jid) {
		t.Fatal("la pasó a la bandeja y nadie la tomó: espera")
	}
	ses := b.usuario("vera-panel", "Vera Ruiz")
	id := b.idDe(jid)
	if r, err := b.wa.Responder(b.ctx, ses, id, "Hola, soy Vera. ¿En qué te ayudo?", "", true); err != nil || r.Error != "" {
		t.Fatalf("responder: %+v %v", r, err)
	}
	f := b.derivaciones(jid)[0]
	if !f.tomada || f.tomadaComo == nil || *f.tomadaComo != tomadaPanel || f.tomadaPor == nil || *f.tomadaPor != "vera-panel" || f.terminada {
		t.Fatalf("tomada: %+v", f)
	}
	if b.paraContestar(jid) {
		t.Error("ya le contestaron: no espera")
	}
	// La ficha lo dice, con el nombre de quien la tomó.
	det, err := b.wa.ObtenerConversacion(b.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(det.Derivaciones) != 1 || det.Derivaciones[0].TomadaPor == nil || *det.Derivaciones[0].TomadaPor != "Vera Ruiz" ||
		det.Derivaciones[0].Razon != razonPersona || det.Derivaciones[0].Via != viaPanel {
		t.Fatalf("la ficha: %+v", det.Derivaciones)
	}
	if r, err := b.wa.CambiarEstado(b.ctx, ses, id, "cerrada"); err != nil || r.Error != "" {
		t.Fatalf("resolver: %+v %v", r, err)
	}
	f = b.derivaciones(jid)[0]
	if !f.terminada || f.terminadaComo == nil || *f.terminadaComo != terminadaResuelta {
		t.Errorf("resuelta: %+v", f)
	}
}

// «Atiendo yo» toma lo derivado; «Devolver al bot» la termina; la próxima
// derivación es otra fila, y la ficha las muestra, la más nueva primero.
// Asignarla también es tomarla.
func TestDerivacionDevueltaAlBot(t *testing.T) {
	b := armarBot(t)
	jid := "5492235550503"
	b.texto(jid, "quiero hablar con una persona")
	id := b.idDe(jid)
	ses := b.usuario("marta-atiende", "Marta Gómez")
	if ok, err := b.wa.AtiendeUnaPersona(b.ctx, id, ses.UserID, ses.Nombre); err != nil || !ok {
		t.Fatalf("atiendo yo: %v %v", ok, err)
	}
	f := b.derivaciones(jid)
	if len(f) != 1 || !f[0].tomada || *f[0].tomadaComo != tomadaAtiendo || *f[0].tomadaPor != "marta-atiende" {
		t.Fatalf("atiendo yo: %+v", f)
	}
	if err := b.wa.ReactivarBot(b.ctx, id); err != nil {
		t.Fatal(err)
	}
	f = b.derivaciones(jid)
	if !f[0].terminada || *f[0].terminadaComo != terminadaBot {
		t.Fatalf("devuelta: %+v", f[0])
	}
	// «Atiendo yo» sin derivación no inventa una.
	if ok, err := b.wa.AtiendeUnaPersona(b.ctx, id, ses.UserID, ses.Nombre); err != nil || !ok {
		t.Fatal(err)
	}
	if n := len(b.derivaciones(jid)); n != 1 {
		t.Fatalf("«Atiendo yo» no es una derivación del bot: %d", n)
	}
	if err := b.wa.ReactivarBot(b.ctx, id); err != nil {
		t.Fatal(err)
	}
	// Otra vez, ahora por un descuento.
	b.texto(jid, "me hacen un mejor precio si llevo 40 placas?")
	f = b.derivaciones(jid)
	if len(f) != 2 || f[1].tomada || f[1].terminada {
		t.Fatalf("la segunda: %+v (respuestas %q)", f, b.delBot(jid))
	}
	if r, err := b.wa.Asignar(b.ctx, ses, id, "yo"); err != nil || r.Error != "" {
		t.Fatalf("asignar: %+v %v", r, err)
	}
	if f = b.derivaciones(jid); !f[1].tomada || *f[1].tomadaComo != tomadaAsignada {
		t.Fatalf("asignada: %+v", f[1])
	}
	det, err := b.wa.ObtenerConversacion(b.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(det.Derivaciones) != 2 || det.Derivaciones[0].Razon != f[1].razon || det.Derivaciones[1].TerminadaComo == nil {
		t.Fatalf("la ficha: %+v", det.Derivaciones)
	}
}

// Las que derivan sin respuesta del bot: el tope del mes y el freno. Y la
// respuesta que no salió después del pase con enlace es la misma
// derivación, que sigue por la bandeja.
func TestDerivacionesSinRespuesta(t *testing.T) {
	b := armarBot(t)
	jid := "5492235550504"
	b.texto(jid, "hola")
	id := b.idDe(jid)
	if err := b.wa.pasarAPersona(b.ctx, derivacionDelBot{convID: id, motivo: "El bot contestó demasiadas veces seguidas.", via: viaPanel}); err != nil {
		t.Fatal(err)
	}
	f := b.derivaciones(jid)
	if len(f) != 1 || f[0].razon != "el bot contestó demasiadas veces seguidas" || b.estado(jid) != "derivada" {
		t.Fatalf("frenado: %+v %s", f, b.estado(jid))
	}
	if err := b.wa.ReactivarBot(b.ctx, id); err != nil {
		t.Fatal(err)
	}
	b.texto(jid, "quiero hablar con una persona")
	if f = b.derivaciones(jid); len(f) != 2 || f[1].via != viaEnlace {
		t.Fatalf("con enlace: %+v", f)
	}
	if err := b.wa.botNoPudoContestar(b.ctx, id, &ErrorDeEnvio{Texto: "rechazado"}); err != nil {
		t.Fatal(err)
	}
	f = b.derivaciones(jid)
	if len(f) != 2 || f[1].via != viaPanel || f[1].token != nil || f[1].razon != razonPersona {
		t.Fatalf("no salió: %+v", f)
	}
	if !b.paraContestar(jid) {
		t.Error("el enlace no le llegó: espera en la bandeja")
	}
}

// **La derivación que nadie tomó no espera para siempre (revisión del
// 27/12).** El pase a la bandeja sin tomar no tenía corte: si se resolvió
// por afuera o pasaron las 24 h de Meta, seguía en «Para contestar» y en el
// contador. Ahora espera mientras la ventana está abierta y hasta que Meta
// rechaza un envío por la ventana; si el cliente vuelve a escribir, vuelve.
func TestLaDerivacionSinTomarVenceConLaVentana(t *testing.T) {
	b := armarBot(t)
	if _, err := b.pool.Exec(b.ctx, `delete from site_settings where clave = 'whatsapp_numero_humano'`); err != nil {
		t.Fatal(err)
	}
	contador := func() int {
		r, err := b.wa.ContarBandeja(b.ctx, "")
		if err != nil {
			b.t.Fatal(err)
		}
		return r.ParaContestar
	}

	jid := "5492235550505"
	b.texto(jid, "quiero hablar con una persona")
	if d := b.derivaciones(jid); len(d) != 1 || d[0].via != viaPanel || d[0].tomada {
		t.Fatalf("la derivación: %+v", d)
	}
	if !b.paraContestar(jid) || contador() != 1 {
		t.Fatalf("recién pasada espera: %v, contador %d", b.paraContestar(jid), contador())
	}
	// Pasaron 25 horas sin que nadie la tome ni el cliente escriba.
	id := b.idDe(jid)
	if _, err := b.pool.Exec(b.ctx, `update whatsapp_conversaciones set ultimo_entrante_at = ultimo_entrante_at - interval '25 hours',
		ultimo_mensaje_at = ultimo_mensaje_at - interval '25 hours' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := b.pool.Exec(b.ctx, `update whatsapp_derivaciones set at = at - interval '25 hours' where conversacion_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if b.paraContestar(jid) || contador() != 0 {
		t.Errorf("con la ventana cerrada sigue esperando: contador %d", contador())
	}
	// Vuelve a escribir: espera por lo que escribió.
	b.texto(jid, "hola? sigo esperando")
	if !b.paraContestar(jid) {
		t.Error("el cliente volvió a escribir y no espera")
	}

	// Otra: Meta rechazó un envío por la ventana después del pase.
	jid = "5492235550506"
	b.texto(jid, "quiero hablar con una persona")
	id = b.idDe(jid)
	if !b.paraContestar(jid) {
		t.Fatal("recién pasada espera")
	}
	if _, err := b.pool.Exec(b.ctx, `insert into whatsapp_mensajes (conversacion_id, direccion, cuerpo, estado, estado_at, error_codigo, ocurrido_at, origen)
		values ($1, 'saliente', 'Hola', 'fallido', now() + interval '1 second', 131047, now(), 'panel')`, id); err != nil {
		t.Fatal(err)
	}
	if b.paraContestar(jid) {
		t.Error("Meta dijo que la ventana cerró y sigue esperando")
	}
}

func TestRazonDelMotivo(t *testing.T) {
	for motivo, quiero := range map[string]string{
		"":               "",
		"Es un reclamo.": "hizo un reclamo",
		"Tiene el cupón NOTEVAYAS: aplicale el descuento a mano.":                             "pidió un descuento",
		"Pregunta por un cupón de descuento.":                                                 "pidió un descuento",
		"Factura A: CUIT 30-71234567-8, responsable inscripto.":                               "pidió factura con sus datos",
		"Dice que la factura salió mal.":                                                      "dice que la factura salió mal",
		"Pregunta por su pedido. Pedido PED-00012 (pendiente)":                                "preguntó por su pedido",
		"Mandó un archivo: puede ser el comprobante del pedido PED-1.":                        razonArchivo,
		"Pregunta por su cuenta, un cheque o un comprobante.":                                 "preguntó por su cuenta",
		"Se llegó al tope de WhatsApp del mes.":                                               "se llegó al tope de WhatsApp del mes",
		"El bot no pudo contestar: WhatsApp no está mandando mensajes. Llamalo por teléfono.": "el bot no pudo contestar",
		"Sin precio cargado: Fenólico 18 mm.":                                                 "pidió un presupuesto que el bot no cotizó",
		"Pregunta si llegan a Balcarce.":                                                      "preguntó si llegamos con el envío",
		"Algo raro.":                                                                          razonOtra,
	} {
		if got := razonDelMotivo(motivo); got != quiero {
			t.Errorf("%q: %q, quería %q", motivo, got, quiero)
		}
	}
}
