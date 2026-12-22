package whatsapp

import (
	"strings"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// Los casos de quien atiende la bandeja (docs/casos-de-la-bandeja-de-whatsapp.md).

// Caso 1: a la mañana hay quince conversaciones; «Para contestar» trae las
// que esperan a una persona, la que más esperó primero, con el motivo de la
// derivación en la lista y su número en la pastilla.
func TestBandejaParaContestarConMotivo(t *testing.T) {
	e := armar(t, false)
	vieja := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, bot_motivo, ultimo_entrante_at, ultimo_mensaje_at)
		values ('1@s', 'derivada', 'Factura A: CUIT 30-71234567-1, responsable inscripto.', now() - interval '10 hours', now() - interval '10 hours') returning id::text`)
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, bot_motivo, ultimo_entrante_at, ultimo_mensaje_at)
		values ('2@s', 'derivada', 'Pide hablar con una persona.', now() - interval '1 hour', now() - interval '1 hour') returning id::text`)
	// El bot la atiende: no es para contestar.
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, ultimo_entrante_at, ultimo_mensaje_at)
		values ('3@s', 'activo', now(), now()) returning id::text`)
	// Derivada pero ya contestada: tampoco, y el motivo sigue en la fila.
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, bot_motivo, ultimo_entrante_at, ultimo_mensaje_at)
		values ('4@s', 'derivada', 'Reclamo.', now() - interval '2 hours', now()) returning id::text`)
	// Resuelta: no cuenta.
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, estado, bot_estado, bot_motivo, ultimo_entrante_at, ultimo_mensaje_at)
		values ('5@s', 'cerrada', 'derivada', 'Viejo.', now(), now()) returning id::text`)

	cs, err := e.wa.ListarConversaciones(e.ctx, "para-contestar", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].ID != vieja || cs[1].WaJid != "2@s" {
		t.Fatalf("para contestar, la que más esperó primero: %+v", cs)
	}
	if cs[0].Motivo == nil || !strings.HasPrefix(*cs[0].Motivo, "Factura A") {
		t.Errorf("sin el motivo en la lista: %v", cs[0].Motivo)
	}
	todas, err := e.wa.ListarConversaciones(e.ctx, "todas", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range todas {
		if c.WaJid == "3@s" && c.Motivo != nil {
			t.Errorf("la que atiende el bot muestra motivo: %q", *c.Motivo)
		}
		if c.WaJid == "4@s" && (c.Motivo == nil || *c.Motivo != "Reclamo.") {
			t.Errorf("la derivada contestada pierde el motivo: %v", c.Motivo)
		}
	}
	n, err := e.wa.ContarBandeja(e.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if n.ParaContestar != 2 {
		t.Errorf("contador para contestar: %d", n.ParaContestar)
	}
	filtro := "para-contestar"
	if normalizarFiltro(&filtro) != "para-contestar" {
		t.Error("el filtro se pierde al leerlo")
	}
}

// Caso 12: buscar una conversación vieja, resuelta y fuera de las 150 de la
// lista, por nombre o por una parte del teléfono. «%» se busca como letra.
func TestBandejaBuscaEntreTodas(t *testing.T) {
	e := armar(t, false)
	cliente := e.uno(t, `insert into customers (nombre, telefono) values ('Carpintería Ruiz', '223 555-0777') returning id::text`)
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, estado, customer_id, ultimo_mensaje_at, ultimo_mensaje_preview)
		values ('5492235550777@s.whatsapp.net', 'cerrada', $1, now() - interval '60 days', 'gracias') returning id::text`, cliente)
	e.uno(t, `insert into whatsapp_conversaciones (wa_jid, display_name, ultimo_mensaje_at, ultimo_mensaje_preview)
		values ('5491144440000@s.whatsapp.net', 'Marcos', now(), '¿hacen 50% de seña?') returning id::text`)

	for _, q := range []string{"ruiz", "0777", "555-0777"} {
		cs, err := e.wa.BuscarConversaciones(e.ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(cs) != 1 || cs[0].Nombre != "Carpintería Ruiz" || cs[0].Estado != "cerrada" {
			t.Errorf("buscar %q: %+v", q, cs)
		}
	}
	cs, err := e.wa.BuscarConversaciones(e.ctx, "50%")
	if err != nil || len(cs) != 1 || cs[0].Nombre != "Marcos" {
		t.Errorf("buscar 50%%: %v %+v", err, cs)
	}
	if cs, _ := e.wa.BuscarConversaciones(e.ctx, "%"); len(cs) != 0 {
		t.Errorf("una sola letra no busca: %d", len(cs))
	}

	vendedora := e.staff(t, "vera@prueba.test", sqlc.StaffRoleVendedor)
	_, b := pedir(t, vendedora, "GET", e.srv.URL+"/api/v1/admin/whatsapp/bandeja?q=ruiz", nil)
	if bd := leer[Bandeja](t, b); len(bd.Conversaciones) != 1 || bd.Conversaciones[0].Nombre != "Carpintería Ruiz" {
		t.Errorf("la bandeja con ?q=: %s", b)
	}
}

// Caso 2: el bot armó un presupuesto a alguien sin ficha. La conversación lo
// muestra «para revisar», se manda desde ahí y queda enviado.
func TestBandejaPresupuestoDelBotEnRevision(t *testing.T) {
	e := armar(t, false)
	vendedora := e.staff(t, "vera@prueba.test", sqlc.StaffRoleVendedor)
	conv := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, display_name, ultimo_entrante_at, ultimo_mensaje_at)
		values ('5492235550888@s.whatsapp.net', 'Lucía', now(), now()) returning id::text`)
	quote := e.uno(t, `insert into quotes (numero, contacto_nombre, contacto_telefono, estado, origen, subtotal, total, valido_hasta, asesor)
		values ('P-2026-0100', 'Lucía', '+5492235550888', 'revision', 'whatsapp', 90000, 90000, now() + interval '7 days', 'Bot de WhatsApp') returning id::text`)
	e.uno(t, `insert into quote_items (quote_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
		values ($1, 'Fenólico 18 mm', 'unidad', 3, 30000, 90000, 0) returning id::text`, quote)
	// De otro número: no aparece.
	e.uno(t, `insert into quotes (numero, contacto_nombre, contacto_telefono, estado, origen, subtotal, total)
		values ('P-2026-0101', 'Otro', '+5492235550999', 'revision', 'whatsapp', 1, 1) returning id::text`)

	_, b := pedir(t, vendedora, "GET", e.srv.URL+"/api/v1/admin/whatsapp/bandeja?chat="+conv, nil)
	d := leer[Bandeja](t, b).Detalle
	if d == nil || len(d.EnRevision) != 1 || d.EnRevision[0].Numero != "P-2026-0100" || d.EnRevision[0].Detalle != "3 × Fenólico 18 mm" {
		t.Fatalf("el presupuesto del bot no está en la conversación: %s", b)
	}
	if len(d.Documentos) != 1 || d.Documentos[0].ID != quote {
		t.Fatalf("sin ficha, «Documento» no ofrece el presupuesto: %+v", d.Documentos)
	}

	e.uno(t, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('u', 'Vera', 'u@prueba.test', true, now(), now()) returning id`)
	rol := sqlc.StaffRoleVendedor
	ses := &auth.Sesion{UserID: "u", Rol: sqlc.UserRoleStaff, RolStaff: &rol}
	pdf := &PDF{Contenido: []byte("%PDF-1.4 prueba"), Nombre: "P-2026-0100.pdf", Descripcion: "el presupuesto P-2026-0100"}
	if r, err := e.wa.EnviarDocumento(e.ctx, ses, conv, "presupuesto", quote, "Te mandamos el presupuesto P-2026-0100.", pdf, false); err != nil || r.Error != "" {
		t.Fatalf("mandarlo: %v %+v", err, r)
	}
	if got := e.uno(t, `select estado::text from quotes where id = $1`, quote); got != "enviado" {
		t.Errorf("mandado quedó %s", got)
	}
	d2, err := e.wa.ObtenerConversacion(e.ctx, conv)
	if err != nil || len(d2.EnRevision) != 0 {
		t.Errorf("mandado, sigue para revisar: %v %+v", err, d2.EnRevision)
	}
}

// Caso 4: le contestaron desde el panel hace un rato y el bot calla 12
// horas, o alguien la tomó. La conversación lo dice (no «Contesta el bot») y
// «Devolver al bot» lo vuelve a prender.
func TestBandejaPorQueCallaElBot(t *testing.T) {
	e := armar(t, false)
	conv := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, ultimo_entrante_at, ultimo_mensaje_at)
		values ('1@s', 'activo', now(), now()) returning id::text`)
	d, err := e.wa.ObtenerConversacion(e.ctx, conv)
	if err != nil || d.BotCalla != "" || d.BotVuelveAt != nil {
		t.Fatalf("sin nadie, contesta el bot: %v %q %v", err, d.BotCalla, d.BotVuelveAt)
	}
	e.uno(t, `insert into whatsapp_mensajes (conversacion_id, direccion, origen, ocurrido_at) values ($1, 'saliente', 'panel', now() - interval '2 hours') returning id::text`, conv)
	d, _ = e.wa.ObtenerConversacion(e.ctx, conv)
	if d.BotCalla != "reciente" || d.BotVuelveAt == nil || time.Until(*d.BotVuelveAt) < 9*time.Hour || time.Until(*d.BotVuelveAt) > 11*time.Hour {
		t.Errorf("contestada desde el panel: %q %v", d.BotCalla, d.BotVuelveAt)
	}
	if err := e.wa.ReactivarBot(e.ctx, conv); err != nil {
		t.Fatal(err)
	}
	d, _ = e.wa.ObtenerConversacion(e.ctx, conv)
	if d.BotCalla != "" {
		t.Errorf("devuelta al bot sigue callado: %q", d.BotCalla)
	}
	e.uno(t, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('m', 'Marina', 'marina@prueba.test', true, now(), now()) returning id`)
	e.uno(t, `update whatsapp_conversaciones set asignado_a_user_id = 'm' where id = $1 returning id::text`, conv)
	d, _ = e.wa.ObtenerConversacion(e.ctx, conv)
	if d.BotCalla != "asignada" {
		t.Errorf("asignada: %q", d.BotCalla)
	}
}

// Caso 11: resuelta, vuelve al bot. Derivada, el bot callaba para siempre y
// la pregunta de un mes después esperaba a una persona. Lo que contestó
// alguien hace menos de 12 horas lo sigue viendo una persona.
func TestBandejaResueltaVuelveAlBot(t *testing.T) {
	b := armarBot(t)
	vendedor := sqlc.StaffRoleVendedor
	ses := &auth.Sesion{UserID: "v", Nombre: "Vera", Rol: sqlc.UserRoleStaff, RolStaff: &vendedor}
	if _, err := b.pool.Exec(b.ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('v', 'Vera', 'vera@prueba.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	jid := "5492235550420"
	b.texto(jid, "hola")
	conv := b.uno(t, `select id::text from whatsapp_conversaciones where wa_jid = $1`, jid)
	if ok, err := b.wa.AtiendeUnaPersona(b.ctx, conv, "v", "Vera"); err != nil || !ok {
		t.Fatal(err)
	}
	if r, err := b.wa.CambiarEstado(b.ctx, ses, conv, "cerrada"); err != nil || r.Ok == "" {
		t.Fatalf("resolver: %v %+v", err, r)
	}
	if b.estado(jid) != "activo" || b.uno(t, `select coalesce(asignado_a_user_id, 'nadie') from whatsapp_conversaciones where id = $1`, conv) != "nadie" {
		t.Fatalf("resuelta sigue de una persona: %s", b.estado(jid))
	}
	antes := len(b.delBot(jid))
	b.texto(jid, "aceptan transferencia?")
	if len(b.delBot(jid)) == antes {
		t.Error("resuelta, el bot no contesta lo que llega después")
	}
	if b.uno(t, `select estado::text from whatsapp_conversaciones where id = $1`, conv) != "abierta" {
		t.Error("el mensaje nuevo no la reabre")
	}

	// Le contestaron desde el panel hace un rato y se resolvió: la
	// respuesta del cliente la ve una persona.
	jid = "5492235550421"
	b.texto(jid, "hola")
	conv = b.uno(t, `select id::text from whatsapp_conversaciones where wa_jid = $1`, jid)
	b.uno(t, `insert into whatsapp_mensajes (conversacion_id, direccion, origen, cuerpo, ocurrido_at)
		values ($1, 'saliente', 'panel', 'te paso el presupuesto', now()) returning id::text`, conv)
	if _, err := b.wa.CambiarEstado(b.ctx, ses, conv, "cerrada"); err != nil {
		t.Fatal(err)
	}
	antes = len(b.delBot(jid))
	b.texto(jid, "dale, lo quiero")
	for _, r := range b.delBot(jid)[antes:] {
		if !strings.HasPrefix(r, "Ahora estamos cerrados") {
			t.Errorf("el bot contestó lo que era para la vendedora: %q", r)
		}
	}
}

// Caso 3: el corte que armó el bot (o que el cliente mandó del sitio) queda
// en la conversación hasta que alguien lo pasa a corte o le pone precio.
func TestBandejaCorteEnRevision(t *testing.T) {
	e := armar(t, false)
	conv := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, ultimo_entrante_at, ultimo_mensaje_at)
		values ('5492235550889@s.whatsapp.net', now(), now()) returning id::text`)
	e.uno(t, `insert into consultas_corte (token, material, placa_largo_mm, placa_ancho_mm, piezas, ancho_sierra_mm, whatsapp_conversacion_id)
		values ('tok-1', 'MDF 18 mm', 2750, 1830, '[{"cantidad": 4}, {"cantidad": 2}]', 4, $1) returning id::text`, conv)
	// Cotizado: ya lo atendió alguien.
	e.uno(t, `insert into consultas_corte (token, material, placa_largo_mm, placa_ancho_mm, piezas, ancho_sierra_mm, whatsapp_conversacion_id, cotizado_at, cotizado_total)
		values ('tok-2', 'Melamina', 2750, 1830, '[{"cantidad": 1}]', 4, $1, now(), 1000) returning id::text`, conv)
	vendedora := e.staff(t, "vera@prueba.test", sqlc.StaffRoleVendedor)
	_, b := pedir(t, vendedora, "GET", e.srv.URL+"/api/v1/admin/whatsapp/conversaciones/"+conv, nil)
	d := leer[DetalleConversacion](t, b)
	if len(d.CortesEnRevision) != 1 || d.CortesEnRevision[0].Token != "tok-1" || d.CortesEnRevision[0].Piezas != 6 {
		t.Errorf("cortes para revisar: %s", b)
	}
}
