package whatsapp

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/pagos"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// TestComprobantePorWhatsapp: la foto de la transferencia que mandó el
// cliente queda en revisión en su pedido con un toque, por el mismo camino
// que el comprobante del portal (casos post-03 y post-19).
func TestComprobantePorWhatsapp(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	disco := subidas.Nuevo(subidas.Config{Carpeta: t.TempDir(), CarpetaPrivada: t.TempDir()})
	pg := pagos.Nuevo(e.pool, pagos.Config{}, silencio)
	x := pagos.Extras{Disco: disco}
	e.wa.ConComprobantes(func(ctx context.Context, c ComprobanteParaCargar) error {
		_, err := pg.CargarComprobanteRecibido(ctx, x, pagos.ComprobanteRecibido{Pedido: c.Pedido, Importe: c.Importe,
			Archivo: &pagos.Archivo{Datos: c.Datos, Tipo: c.Tipo}, MensajeID: c.MensajeID, Sesion: c.Sesion})
		return err
	})
	vendedora := e.staff(t, "vera@prueba.test", sqlc.StaffRoleVendedor)
	deposito := e.staff(t, "dario@prueba.test", sqlc.StaffRoleDeposito)

	conv := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, bot_motivo, ultimo_entrante_at, ultimo_mensaje_at)
		values ('5492235550123@s.whatsapp.net', 'derivada', 'Mandó un archivo: puede ser el comprobante del pedido PED-2001.', now(), now()) returning id::text`)
	foto := func(wamid string, contenido []byte, mime, tipo string) string {
		ref, _, err := e.wa.GuardarPrivado(contenido, mime)
		if err != nil {
			t.Fatal(err)
		}
		return e.uno(t, `insert into whatsapp_mensajes (conversacion_id, direccion, wa_message_id, tipo, media_url, media_tipo, media_mime, media_estado, estado, origen, ocurrido_at)
			values ($1, 'entrante', $2, $4::text, $3, $4::text::tipo_media, $5, 'listo', 'entregado', 'cliente', now()) returning id::text`, conv, wamid, ref, tipo, mime)
	}
	jpg := []byte("\xff\xd8\xff\xe0 la transferencia")
	m1 := foto("wamid.F1", jpg, "image/jpeg", "image")
	// El pedido que armó el bot en esta conversación, otro del mismo
	// teléfono, y uno de otro teléfono que nunca se ofrece.
	pedido := func(numero, total, tel string, delBot bool) string {
		var bot *string
		if delBot {
			bot = &conv
		}
		return e.uno(t, `insert into orders (numero, estado, subtotal, total, contacto_nombre, contacto_telefono, medio_pago, bot_conversacion_id)
			values ($1, 'pendiente', $2::numeric, $2::numeric, 'Marta', $3, 'transferencia', $4) returning id::text`, numero, total, tel, bot)
	}
	p1 := pedido("PED-2001", "100000", "223 555-0123", true)
	p2 := pedido("PED-2002", "60000", "+54 9 223 555-0123", false)
	ajeno := pedido("PED-2003", "80000", "223 555-0999", false)

	detalle := func() DetalleConversacion {
		c, b := pedir(t, vendedora, "GET", e.srv.URL+"/api/v1/admin/whatsapp/conversaciones/"+conv, nil)
		if c != 200 {
			t.Fatalf("detalle: %d %s", c, b)
		}
		return leer[DetalleConversacion](t, b)
	}
	d := detalle()
	if len(d.ParaComprobante) != 2 || d.ParaComprobante[0].Numero != "PED-2001" || !d.ParaComprobante[0].Vinculado ||
		d.ParaComprobante[0].Falta != 100000 || d.ParaComprobante[1].Numero != "PED-2002" || d.ParaComprobante[1].Vinculado {
		t.Fatalf("pedidos para el comprobante: %+v", d.ParaComprobante)
	}
	// Sin ficha: lo de más se devuelve, y el diálogo lo dice antes.
	if d.ParaComprobante[0].ConCliente || d.ParaComprobante[1].ConCliente {
		t.Fatalf("pedidos sin ficha marcados con cliente: %+v", d.ParaComprobante)
	}

	url := func(m string) string { return e.srv.URL + "/api/v1/admin/whatsapp/mensajes/" + m + "/comprobante" }
	// El depósito no cobra.
	if c, b := pedir(t, deposito, "POST", url(m1), map[string]any{"pedidoId": p1, "importe": 100000}); c != 403 {
		t.Fatalf("depósito: %d %s", c, b)
	}
	resultado := func(m, p string, importe float64, avisar bool) Resultado {
		t.Helper()
		c, b := pedir(t, vendedora, "POST", url(m), map[string]any{"pedidoId": p, "importe": importe, "avisar": avisar})
		if c != 200 {
			t.Fatalf("cargar: %d %s", c, b)
		}
		return leer[Resultado](t, b)
	}
	// Nunca el pedido de otro teléfono.
	if r := resultado(m1, ajeno, 80000, false); !strings.Contains(r.Error, "no es de este cliente") {
		t.Fatalf("pedido ajeno: %+v", r)
	}
	// Por más de lo que falta se puede cargar: al acreditarla, lo de más
	// queda a favor o se devuelve (pagos.TestLaTransferenciaDeMasDeUnPedido).
	r := resultado(m1, p1, 100000, true)
	if r.Error != "" || !strings.Contains(r.Ok, "quedó en revisión en el pedido PED-2001") || !strings.Contains(r.Ok, "Le avisamos") {
		t.Fatalf("cargar: %+v", r)
	}
	if got := e.uno(t, `select p.estado::text || ' ' || p.monto::text || ' ' || p.proveedor::text || ' ' || (u.email) || ' ' || (p.comprobante_url like 'privado:comprobante-%')::text
		from payments p join "user" u on u.id = p.created_by_user_id where p.whatsapp_mensaje_id = $1`, m1); got != "en_revision 100000.00 transferencia vera@prueba.test true" {
		t.Errorf("el pago: %s", got)
	}
	if got := e.uno(t, `select cuerpo from whatsapp_mensajes where conversacion_id = $1 and direccion = 'saliente' order by created_at desc limit 1`, conv); !strings.Contains(got, "Recibimos el comprobante del pedido *PED-2001*") {
		t.Errorf("el aviso al cliente: %s", got)
	}
	// Dos veces el mismo mensaje, no.
	if r := resultado(m1, p2, 60000, false); !strings.Contains(r.Error, "ya se cargó como comprobante del pedido PED-2001") {
		t.Fatalf("dos veces: %+v", r)
	}
	d = detalle()
	var marcado bool
	for _, m := range d.Mensajes {
		if m.ID == m1 && m.ComprobanteDe != nil && *m.ComprobanteDe == "PED-2001" && m.ComprobanteEstado != nil && *m.ComprobanteEstado == "en_revision" {
			marcado = true
		}
	}
	if !marcado {
		t.Error("la burbuja no dice en qué pedido se cargó")
	}
	// Sin otra foto sin cargar, no hay botón ni pedidos que ofrecer.
	if len(d.ParaComprobante) != 0 {
		t.Fatalf("sin archivos para cargar: %+v", d.ParaComprobante)
	}

	// Un PDF por una parte: al acreditarlo, el pedido sigue debiendo el resto.
	m2 := foto("wamid.F2", []byte("%PDF-1.4 comprobante"), "application/pdf", "document")
	// El que está en revisión ya no se ofrece; el otro del teléfono, sí.
	if d = detalle(); len(d.ParaComprobante) != 1 || d.ParaComprobante[0].Numero != "PED-2002" {
		t.Fatalf("después de cargar: %+v", d.ParaComprobante)
	}
	if r := resultado(m2, p2, 40000, false); r.Error != "" {
		t.Fatalf("parcial: %+v", r)
	}
	var pago string
	if err := e.pool.QueryRow(ctx, `select id::text from payments where whatsapp_mensaje_id = $1`, m2).Scan(&pago); err != nil {
		t.Fatal(err)
	}
	var admin string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'vera@prueba.test'`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Conciliar(ctx, &auth.Sesion{UserID: admin}, pago, "aprobar", nil); err != nil {
		t.Fatal(err)
	}
	if got := e.uno(t, `select estado_pago::text from orders where id = $1`, p2); got != "pendiente" {
		t.Errorf("con una parte acreditada el pedido quedó %s", got)
	}
	foto("wamid.F4", jpg, "image/jpeg", "image")
	d = detalle()
	if len(d.ParaComprobante) != 1 || d.ParaComprobante[0].Falta != 20000 {
		t.Fatalf("lo que falta después de la parte: %+v", d.ParaComprobante)
	}
	// El del pedido entero, acreditado, lo deja pagado como siempre.
	if err := e.pool.QueryRow(ctx, `select id::text from payments where whatsapp_mensaje_id = $1`, m1).Scan(&pago); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Conciliar(ctx, &auth.Sesion{UserID: admin}, pago, "aprobar", nil); err != nil {
		t.Fatal(err)
	}
	if got := e.uno(t, `select estado_pago::text from orders where id = $1`, p1); got != "pagado" {
		t.Errorf("el pedido entero quedó %s", got)
	}
	// La burbuja dice cómo quedó: decía «en revisión» después de acreditarlo.
	for _, m := range detalle().Mensajes {
		if m.ID == m1 && (m.ComprobanteEstado == nil || *m.ComprobanteEstado != "aprobado") {
			t.Errorf("la burbuja del comprobante acreditado: %v", m.ComprobanteEstado)
		}
	}
	// Un audio no es un comprobante.
	audio := foto("wamid.F3", []byte("OggS"), "audio/ogg", "audio")
	if r := resultado(audio, p2, 1000, false); !strings.Contains(r.Error, "Solo una foto o un PDF") {
		t.Fatalf("audio: %+v", r)
	}
}

// TestElEpigrafeDelComprobante: la foto con «ahí va la transferencia» es el
// comprobante, no una consulta (salía la lista de medios de pago); con el
// pedido ya pagado, quien atiende lee que puede ser un pago de más, y al
// cliente no se le dice «el pago está acreditado» (recorrido del 29/12).
func TestElEpigrafeDelComprobante(t *testing.T) {
	for _, x := range []string{"ahí va la transferencia del curvin", "Les transferí el pedido", "te pasé la plata", "comprobante", "Ya pagué"} {
		if !esEpigrafeDelPago(x) {
			t.Errorf("%q no se leyó como el epígrafe de un pago", x)
		}
	}
	for _, x := range []string{"así quedó la pared, ¿cuántas placas necesito?", "esta medida", "plano de la cocina"} {
		if esEpigrafeDelPago(x) {
			t.Errorf("%q se leyó como un pago", x)
		}
	}
	d := DatosBot{}
	pagado := []PedidoBot{{Numero: "PED-3001", Estado: "pendiente", Pago: "pagado", Total: 93600, Entrega: "retiro"}}
	texto, motivo := notaDelArchivo(pagado, d, true)
	if !strings.Contains(texto, "PED-3001* ya figura pagado") || strings.Contains(texto, "acreditado") || !strings.Contains(motivo, "pagó dos veces") {
		t.Errorf("pedido pagado con epígrafe: %q / %q", texto, motivo)
	}
	// Una foto sin epígrafe: al cliente no se le habla de pagos.
	if texto, motivo := notaDelArchivo(pagado, d, false); texto != "" || motivo == "" {
		t.Errorf("pedido pagado sin epígrafe: %q / %q", texto, motivo)
	}
	// Entregado: una foto ya no es un pago.
	entregado := []PedidoBot{{Numero: "PED-3002", Estado: "entregado", Pago: "pagado", Total: 1000}}
	if texto, motivo := notaDelArchivo(entregado, d, true); texto != "" || motivo != "" {
		t.Errorf("pedido entregado: %q / %q", texto, motivo)
	}
	sinPagar := []PedidoBot{{Numero: "PED-3003", Estado: "pendiente", Pago: "pendiente", Total: 1000, FaltaPagar: 1000}}
	if texto, _ := notaDelArchivo(sinPagar, d, false); !strings.Contains(texto, "Si es el comprobante del pedido *PED-3003*") {
		t.Errorf("pedido sin pagar: %q", texto)
	}
}
