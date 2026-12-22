package whatsapp

import (
	"context"
	"strings"
	"testing"
)

// El carrito del bot de punta a punta, con la base: «quiero 2…», «listo»,
// «retiro en Casa Central» crea un pedido y manda el enlace. Y si la base se
// cae al guardar la respuesta que lleva el enlace, el reintento manda el
// mismo enlace sin crear otro pedido.
func TestElPedidoDelBotEsUnoSoloAunqueFalleLaBase(t *testing.T) {
	b := armarBot(t)
	ctx := b.ctx
	b.wa.ConBuscador(
		func(context.Context, string, string) ([]ProductoBot, error) {
			return []ProductoBot{{Nombre: "Melamina Blanca", Slug: "melamina-blanca", Medidas: []string{"1830 x 2600mm — 18mm"}}}, nil
		},
		func(context.Context, string) (*FichaBot, error) {
			return &FichaBot{Nombre: "Melamina Blanca", Unidad: "placa", Variantes: []VarianteBot{
				{ID: "v-18", Label: "1830 x 2600mm — 18mm", EspesorMm: 18, Precio: "52000.50"},
			}}, nil
		})
	var creados []PedidoDelBot
	b.wa.ConPedidos(func(_ context.Context, p PedidoDelBot) (PedidoArmado, string, error) {
		creados = append(creados, p)
		return PedidoArmado{ID: "00000000-0000-4000-8000-000000000001", Numero: "PED-1001", Token: "tok", Total: 104001}, "", nil
	})
	jid := "5492235550202"
	b.texto(jid, "quiero 2 placas de melamina blanca")
	// El nombre del perfil de WhatsApp: con él, el cierre no lo pregunta.
	if _, err := b.pool.Exec(ctx, `update whatsapp_conversaciones set display_name = 'Marta Gómez' where wa_jid = $1`, jid); err != nil {
		t.Fatal(err)
	}
	b.texto(jid, "listo")
	if c := carritoDeLaPrueba(t, b.entorno, jid); len(c.Items) != 1 || c.Paso != "entrega" {
		t.Fatalf("el carrito no quedó guardado esperando la entrega: %+v", c)
	}

	// La respuesta con el enlace no se puede guardar.
	if _, err := b.pool.Exec(ctx, `
		create function prueba_falla() returns trigger language plpgsql as $$
		begin
			if new.origen = 'bot' and exists (select 1 from site_settings where clave = 'prueba_falla') then
				raise exception 'la base se cayó';
			end if;
			return new;
		end $$;
		create trigger prueba_falla before insert on whatsapp_mensajes for each row execute function prueba_falla();
		insert into site_settings (clave, valor) values ('prueba_falla', 'si');`); err != nil {
		t.Fatal(err)
	}
	b.texto(jid, "retiro en casa central")
	if len(creados) != 1 || creados[0].Sucursal != "casa-central" || creados[0].Entrega != "retiro" || len(creados[0].Items) != 1 ||
		creados[0].Items[0].Cantidad != 2 || creados[0].Nombre != "Marta Gómez" {
		t.Fatalf("pedido: %+v %q", creados, b.delBot(jid))
	}
	if r := b.delBot(jid); len(r) != 2 {
		t.Fatalf("con la base caída no tenía que salir nada más: %q", r)
	}

	// Vuelve la base: el reintento contesta con el mismo pedido.
	if _, err := b.pool.Exec(ctx, `delete from site_settings where clave = 'prueba_falla'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := b.wa.atenderTurno(ctx, b.conv(jid), jid); err != nil {
			t.Fatal(err)
		}
	}
	r := b.delBot(jid)
	if len(creados) != 1 || len(r) != 3 || !strings.Contains(r[2], "/pedido/PED-1001?t=tok") || !strings.Contains(r[2], "$ 104.001") || !strings.Contains(r[2], "¡Listo, Marta!") {
		t.Fatalf("después del reintento: %d pedidos, %q", len(creados), r)
	}
	if c := carritoDeLaPrueba(t, b.entorno, jid); c.abierto() {
		t.Errorf("el carrito tenía que quedar vacío: %+v", c)
	}
}
