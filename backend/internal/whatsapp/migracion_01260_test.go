package whatsapp

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"mjbj/db"
	"mjbj/internal/pruebas"
)

// La 01260 corrige lo que sembró la 01240 (revisión del 27/12): «por el
// enlace» solo si el bot mandó el enlace en esa derivación, y la razón con
// todas las ramas de razonDelMotivo, en el mismo orden. Lo que anotó el bot
// después no lo toca. Correrla dos veces da lo mismo.
func TestMigracion01260(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	crudo, err := fs.ReadFile(db.Migraciones, "migraciones/01260_derivaciones_sembradas_bien.sql")
	if err != nil {
		t.Fatal(err)
	}
	texto := string(crudo)
	up, _, _ := strings.Cut(texto[strings.Index(texto, "-- +goose Up"):], "-- +goose Down")

	uno := func(q string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, q, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	conv := func(jid string) string {
		return uno(`insert into whatsapp_conversaciones (wa_jid, bot_estado) values ($1, 'derivada') returning id::text`, jid)
	}
	// Sembrada por la 01240: at de hace dos días, created_at de ahora.
	sembrada := func(c, motivo, razon, via string, token *string) string {
		return uno(`insert into whatsapp_derivaciones (conversacion_id, at, motivo, razon, via, token)
			values ($1, now() - interval '2 days', nullif($2, ''), $3, $4, $5) returning id::text`, c, motivo, razon, via, token)
	}

	// Las razones: cada motivo, como lo escribe el bot o la bandeja.
	motivos := []string{
		"Es un reclamo.", "Se llegó al tope de WhatsApp del mes.", "El bot contestó demasiadas veces seguidas.",
		"El bot no pudo contestar.", "Tiene el cupón MADERERA2026", "Pide un mejor precio", "Quiere cancelar el pedido PED-1",
		"Pide un cambio en su pedido PED-2", "Quiere repetir un pedido", "Dice que la factura salió mal", "Factura A: CUIT 30-1",
		"Mandó un archivo", "Pregunta por su cuenta", "Pregunta por su pedido", "Es un pedido de otra persona",
		"Pide el CBU o el alias", "El carrito no se pudo armar", "Pasó el tope del bot", "¿Llegan a Batán?",
		"Pidió presupuesto de 3 placas", "Producto sin precio", "No se cotizó el flete", "La medida no quedó clara",
		"¿Se vende por metro?", "También pidió tornillos", "Una consulta rara", "  RECLAMO por placas rotas  ",
	}
	ids := make([]string, len(motivos))
	for i, m := range motivos {
		ids[i] = sembrada(conv("54922300"+string(rune('a'+i))), m, razonOtra, "panel", nil)
	}
	sinMotivo := sembrada(conv("5492230sin"), "", razonPersona, "panel", nil)

	// «Por el enlace» con un token viejo de la conversación, sin el
	// mensaje del enlace en esta derivación: era por la bandeja.
	tokenViejo := "tok-viejo"
	cViejo := conv("5492230viejo")
	if _, err := pool.Exec(ctx, `insert into whatsapp_mensajes (conversacion_id, direccion, origen, cuerpo, ocurrido_at)
		values ($1, 'saliente', 'bot', 'Escribile acá: https://mjbj.test/api/whatsapp/hablar/tok-viejo', now() - interval '6 days')`, cViejo); err != nil {
		t.Fatal(err)
	}
	viejo := sembrada(cViejo, "Pide hablar con alguien", razonOtra, "enlace", &tokenViejo)
	// Con el mensaje del enlace en la derivación: sigue por el enlace.
	tokenBueno := "tok-bueno"
	cBueno := conv("5492230bueno")
	if _, err := pool.Exec(ctx, `insert into whatsapp_mensajes (conversacion_id, direccion, origen, cuerpo, ocurrido_at)
		values ($1, 'saliente', 'bot', 'Escribile acá: https://mjbj.test/api/whatsapp/hablar/tok-bueno', now() - interval '2 days' - interval '3 seconds')`, cBueno); err != nil {
		t.Fatal(err)
	}
	bueno := sembrada(cBueno, "Pide hablar con alguien", razonOtra, "enlace", &tokenBueno)
	// La que anotó el bot (at = ahora): no se toca.
	cVivo := conv("5492230vivo")
	tokenVivo := "tok-vivo"
	vivo := uno(`insert into whatsapp_derivaciones (conversacion_id, at, motivo, razon, via, token)
		values ($1, now(), 'Pide un mejor precio', 'algo que puso el bot', 'enlace', $2) returning id::text`, cVivo, tokenVivo)

	for range 2 {
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	fila := func(id string) (razon, via, token string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `select razon, via, coalesce(token, '') from whatsapp_derivaciones where id = $1`, id).
			Scan(&razon, &via, &token); err != nil {
			t.Fatal(err)
		}
		return
	}
	for i, m := range motivos {
		if r, _, _ := fila(ids[i]); r != razonDelMotivo(m) {
			t.Errorf("%q: la migración dice %q, razonDelMotivo %q", m, r, razonDelMotivo(m))
		}
	}
	if r, _, _ := fila(sinMotivo); r != razonPersona {
		t.Errorf("sin motivo cambió la razón: %q", r)
	}
	if _, via, tok := fila(viejo); via != "panel" || tok != "" {
		t.Errorf("el token viejo: %s %q", via, tok)
	}
	if _, via, tok := fila(bueno); via != "enlace" || tok != tokenBueno {
		t.Errorf("con el enlace: %s %q", via, tok)
	}
	if r, via, tok := fila(vivo); r != "algo que puso el bot" || via != "enlace" || tok != tokenVivo {
		t.Errorf("la del bot cambió: %q %s %q", r, via, tok)
	}
}
