package whatsapp

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// «¿Qué hizo el bot hoy?» (la tarde de la dueña, tarea 10): conversaciones
// simuladas de cada tipo, con el borde del día en hora argentina. El
// martes 23/12/2026 a las 15:00 de Buenos Aires son las 18:00 UTC; el día
// empezó a las 03:00 UTC.
func TestResumenDelBot(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, Config{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ahora := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	en := func(hhmm string) time.Time {
		h, _ := time.Parse("2006-01-02 15:04", "2026-12-23 "+hhmm)
		return h.UTC()
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	uno := func(q string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec(`insert into site_settings (clave, valor) values ('whatsapp_bot', 'si') on conflict (clave) do update set valor = 'si'`)

	type msj struct {
		at        time.Time
		dir, orig string
		texto     string
		importado bool
	}
	conv := func(jid, botEstado string, derivadaAt *time.Time, carrito bool, ms ...msj) string {
		t.Helper()
		var ultEnt, ult time.Time
		for _, m := range ms {
			if m.dir == "entrante" && !m.importado && m.at.After(ultEnt) {
				ultEnt = m.at
			}
			if m.at.After(ult) {
				ult = m.at
			}
		}
		var car *string
		if carrito {
			c := `{"items": []}`
			car = &c
		}
		id := uno(`insert into whatsapp_conversaciones (wa_jid, bot_estado, bot_derivada_at, bot_carrito, ultimo_entrante_at, ultimo_mensaje_at)
			values ($1, $2, $3, $4::jsonb, $5, $6) returning id::text`, jid, botEstado, derivadaAt, car, ultEnt, ult)
		for _, m := range ms {
			var origen *string
			if m.orig != "" {
				origen = &m.orig
			}
			exec(`insert into whatsapp_mensajes (conversacion_id, direccion, origen, cuerpo, importado, ocurrido_at)
				values ($1, $2::direccion_mensaje, $3, $4, $5, $6)`, id, m.dir, origen, m.texto, m.importado, m.at)
		}
		return id
	}
	ent := func(at time.Time, texto string) msj { return msj{at: at, dir: "entrante", texto: texto} }
	bot := func(at time.Time) msj { return msj{at: at, dir: "saliente", orig: "bot", texto: "respuesta del bot"} }
	panel := func(at time.Time) msj {
		return msj{at: at, dir: "saliente", orig: "panel", texto: "respuesta de una persona"}
	}

	// Hoy, el bot solo: un precio a la mañana (con el carrito abierto) y un
	// horario a las 0:05 de Buenos Aires (03:05 UTC: ya es hoy).
	solo := conv("5492231000001", "activo", nil, true, ent(en("13:00"), "cuánto sale el fenólico de 18?"), bot(en("13:01")))
	conv("5492231000002", "activo", nil, false, ent(en("03:05"), "a qué hora abren el sábado?"), bot(en("03:06")))
	// Ayer a las 23:55 de Buenos Aires (02:55 UTC de hoy): es de ayer.
	conv("5492231000003", "activo", nil, false, ent(en("02:55"), "tienen tirantes de 3x3?"), bot(en("02:56")))
	// Pidió una persona, el bot se la pasó y el cliente volvió a escribir:
	// espera.
	derivada := en("13:31")
	conv("5492231000004", "derivada", &derivada, false,
		ent(en("13:30"), "quiero hablar con una persona"), bot(en("13:31")), ent(en("14:00"), "hola??"))
	// Un reclamo que el bot pasó y una persona ya contestó desde el panel.
	derivada2 := en("15:01")
	conv("5492231000005", "derivada", &derivada2, false, ent(en("15:00"), "me llegaron 3 placas rotas"), bot(en("15:01")), panel(en("15:10")))
	// La atendió una persona y se la devolvió al bot: sigue contando como
	// atendida por una persona (le escribió hoy).
	conv("5492231000006", "activo", nil, false, ent(en("16:00"), "cuánto sale el flete a Mar del Plata?"), panel(en("16:05")), bot(en("16:30")))
	// Un «gracias» que nadie contestó: escribió, pero ni el bot ni una persona.
	conv("5492231000007", "activo", nil, false, ent(en("17:00"), "gracias"))
	// El historial importado del teléfono no es de hoy aunque tenga la fecha.
	conv("5492231000008", "activo", nil, false, msj{at: en("12:00"), dir: "entrante", texto: "precio del mdf", importado: true})
	// De la semana: hace cinco días entra; hace ocho, no.
	conv("5492231000009", "activo", nil, false, ent(en("13:00").AddDate(0, 0, -5), "hacen envíos?"), bot(en("13:01").AddDate(0, 0, -5)))
	conv("5492231000010", "activo", nil, false, ent(en("13:00").AddDate(0, 0, -8), "hacen envíos?"), bot(en("13:01").AddDate(0, 0, -8)))

	// Lo que vendió: dos pedidos del bot hoy (uno pagado), uno cancelado,
	// uno pagado ayer, y uno del mostrador que no es del bot.
	pedido := func(numero, estado, pago string, total float64, at time.Time, delBot bool) {
		var c *string
		if delBot {
			c = &solo
		}
		exec(`insert into orders (numero, contacto_nombre, estado, estado_pago, total, bot_conversacion_id, created_at)
			values ($1, 'Cliente', $2::estado_pedido, $3::estado_pago, $4, $5, $6)`, numero, estado, pago, total, c, at)
	}
	pedido("B-1", "pendiente", "pagado", 150000.5, en("13:20"), true)
	pedido("B-2", "pendiente", "pendiente", 80000, en("14:20"), true)
	pedido("B-3", "cancelado", "pagado", 99999, en("14:30"), true)
	pedido("B-4", "pendiente", "pagado", 1000, en("02:00"), true)
	pedido("M-1", "pendiente", "pagado", 5000, en("14:00"), false)
	presupuesto := func(numero, asesor string, at time.Time) {
		exec(`insert into quotes (numero, contacto_nombre, estado, origen, asesor, created_at)
			values ($1, 'Cliente', 'revision', 'whatsapp', $2, $3)`, numero, asesor, at)
	}
	presupuesto("P-1", "Bot de WhatsApp", en("13:05"))
	presupuesto("P-2", "Bot de WhatsApp", en("02:59"))
	presupuesto("P-3", "Marta", en("13:10"))

	r, err := s.ResumenDelBot(ctx, ahora)
	if err != nil {
		t.Fatal(err)
	}
	if !r.BotPrendido {
		t.Error("el bot está prendido")
	}
	if want := time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC); !r.Desde.Equal(want) {
		t.Errorf("hoy empieza %v, quería %v", r.Desde, want)
	}
	if want := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC); !r.SemanaDesde.Equal(want) {
		t.Errorf("la semana empieza %v, quería %v", r.SemanaDesde, want)
	}
	hoy := CifrasDelBot{Personas: 6, Solo: 2, ConPersona: 3, Esperan: 1, Presupuestos: 1, CarritosAbiertos: 1, Links: 2, Pagados: 1, Cobrado: 150000.5}
	if r.Hoy != hoy {
		t.Errorf("hoy:\n got %+v\nwant %+v", r.Hoy, hoy)
	}
	semana := CifrasDelBot{Personas: 8, Solo: 4, ConPersona: 3, Esperan: 1, Presupuestos: 2, CarritosAbiertos: 1, Links: 3, Pagados: 2, Cobrado: 151000.5}
	if r.Semana != semana {
		t.Errorf("semana:\n got %+v\nwant %+v", r.Semana, semana)
	}
	temas := map[string]int{}
	for _, x := range r.Temas {
		temas[x.Tema] = x.Personas
		if x.Titulo == "" {
			t.Errorf("tema %q sin título", x.Tema)
		}
	}
	// El mdf importado no cuenta; los tirantes son de ayer.
	for tema, n := range map[string]int{"precios": 1, "horarios": 1, "persona": 1, "reclamos": 1, "envios": 1} {
		if temas[tema] != n {
			t.Errorf("tema %s: %d personas, quería %d (temas: %v)", tema, temas[tema], n, temas)
		}
	}
	if _, ok := temas["stock"]; ok {
		t.Errorf("los tirantes eran de ayer: %v", temas)
	}
	if r.Mensajes.Tope == 0 {
		t.Errorf("sin el tope de mensajes: %+v", r.Mensajes)
	}
}

// Un día sin nadie: todo en cero, sin temas, y el bot apagado lo dice.
func TestResumenDelBotVacio(t *testing.T) {
	pool := pruebas.Base(t)
	s := Nuevo(pool, Config{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r, err := s.ResumenDelBot(context.Background(), time.Date(2026, 12, 24, 2, 59, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if r.BotPrendido || r.Hoy != (CifrasDelBot{}) || len(r.Temas) != 0 {
		t.Errorf("vacío: %+v", r)
	}
	// Las 23:59 del 23 en Buenos Aires siguen siendo el 23.
	if want := time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC); !r.Desde.Equal(want) {
		t.Errorf("hoy empieza %v, quería %v", r.Desde, want)
	}
}

func TestTemaDe(t *testing.T) {
	for texto, quiero := range map[string]string{
		"cuánto sale el fenólico de 18?": "precios",
		"precio del machimbre":           "precios",
		"a qué hora abren el sábado?":    "horarios",
		"hacen cortes a medida?":         "cortes",
		"hacen envíos a Mar del Plata?":  "envios",
		"aceptan transferencia?":         "pagos",
		"quiero hablar con una persona":  "persona",
		"me llegaron 3 placas rotas":     "reclamos",
		"cómo va mi pedido?":             "pedidos",
		"hola":                           "",
		"gracias":                        "",
		"":                               "",
	} {
		if got := TemaDe(texto); got != quiero {
			t.Errorf("%q: %q, quería %q", texto, got, quiero)
		}
	}
}
