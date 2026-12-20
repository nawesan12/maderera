package whatsapp

import (
	"strings"
	"testing"
)

// «Atiendo yo» (casos de la dueña, 19): el bot calla en esa conversación,
// que queda a nombre de quien la tomó, y vuelve a contestar al devolvérsela.
func TestAtiendoYoCallaAlBot(t *testing.T) {
	b := armarBot(t)
	jid := "5492235550419"
	b.texto(jid, "hola")
	antes := len(b.delBot(jid))
	if antes == 0 {
		t.Fatal("el bot no contestó el saludo")
	}
	var id string
	if err := b.pool.QueryRow(b.ctx, `select id from whatsapp_conversaciones where wa_jid = $1`, jid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := b.pool.Exec(b.ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('duena-atiende', 'Marta Gómez', 'marta@prueba.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	if ok, err := b.wa.AtiendeUnaPersona(b.ctx, id, "duena-atiende", "Marta Gómez"); err != nil || !ok {
		t.Fatalf("atiendo yo: %v %v", ok, err)
	}
	var motivo, asignado string
	if err := b.pool.QueryRow(b.ctx, `select bot_motivo, asignado_a_user_id from whatsapp_conversaciones where id = $1`, id).Scan(&motivo, &asignado); err != nil {
		t.Fatal(err)
	}
	if b.estado(jid) != "derivada" || motivo != "Atiende Marta." || asignado != "duena-atiende" {
		t.Errorf("quedó %q, %q, asignada a %q", b.estado(jid), motivo, asignado)
	}
	b.texto(jid, "a qué hora abren?")
	// Fuera de horario sale una vez el aviso de cerrado (avisarCerrado),
	// también con una persona atendiendo: eso no es el bot contestando.
	var contesto []string
	for _, r := range b.delBot(jid)[antes:] {
		if !strings.HasPrefix(r, "Ahora estamos cerrados") {
			contesto = append(contesto, r)
		}
	}
	if len(contesto) > 0 {
		t.Errorf("el bot contestó con una persona atendiendo: %q", contesto)
	}
	antes = len(b.delBot(jid))
	if ok, err := b.wa.AtiendeUnaPersona(b.ctx, "00000000-0000-0000-0000-000000000000", "duena-atiende", "Marta"); err != nil || ok {
		t.Errorf("una conversación que no existe: %v %v", ok, err)
	}

	// Al devolvérsela, contesta lo que llegue después: la asignación se
	// suelta, si no el bot la seguía tomando por atendida.
	if err := b.wa.ReactivarBot(b.ctx, id); err != nil {
		t.Fatal(err)
	}
	b.texto(jid, "aceptan transferencia?")
	if n := len(b.delBot(jid)); n == antes {
		t.Error("el bot no volvió a contestar")
	}
}
