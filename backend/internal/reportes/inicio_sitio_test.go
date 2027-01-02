package reportes

import (
	"context"
	"testing"
)

// Casos del contenido, 1, 2 y 14 (22/12/2026): los avisos que se apagaron
// solos, los que están por apagarse y los que llevan a un producto que ya no
// está aparecen en el inicio de quien maneja el sitio, y no en el de quien
// vende.
func TestPendientesDelSitio(t *testing.T) {
	e := armar(t)
	e.catalogo(t)
	e.exec(t, `update products set active = false where slug = 'tirante'`)
	// ahoraDePrueba es el 15/10/2026 a las 12.
	e.exec(t, `insert into banners (ubicacion, titulo, activo, desde, hasta, enlace) values
		('portada', 'Vencido 1', true, null, '2026-10-06 23:59:59-03', null),
		('portada', 'Vencido 2', true, null, '2026-10-06 23:59:59-03', null),
		('portada', 'Apagado y vencido', false, null, '2026-10-06 23:59:59-03', null),
		('portada', 'Al aire', true, null, null, '/catalogo/fenolico?medida=18'),
		('portada', 'A un producto apagado', true, null, null, '/catalogo/tirante'),
		('franja', 'A uno que no existe', true, null, null, '/catalogo/no-existe#fotos'),
		('portada', 'Vence pasado mañana', true, null, '2026-10-17 23:59:59-03', null),
		('portada', 'Programado para Navidad', true, '2026-12-20 00:00:00-03', '2026-12-26 23:59:59-03', null)`)
	e.exec(t, `insert into bank_promotions (medio, titulo, detalle, dias, activo, vigencia_hasta) values
		('MODO', 'Vencida', '', '', true, '2026-09-30 23:59:59-03'),
		('Visa', 'Vence mañana', '', '', true, '2026-10-16 23:59:59-03'),
		('Cabal', 'Apagada', '', '', false, '2026-09-30 23:59:59-03')`)

	ps, err := e.s.PendientesDelRol(context.Background(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	quiere := map[string]struct {
		n       int
		urgente bool
		href    string
	}{
		"sitio-vencidos":    {2, true, "/admin/contenido/carrusel"},
		"sitio-enlace-roto": {2, true, "/admin/contenido/banners"},
		"sitio-por-vencer":  {1, false, "/admin/contenido/carrusel"},
		"promos-vencidas":   {1, false, "/admin/contenido/promociones"},
		"promos-por-vencer": {1, false, "/admin/contenido/promociones"},
	}
	vistos := map[string]bool{}
	for _, p := range ps {
		q, ok := quiere[p.Clave]
		if !ok {
			continue
		}
		vistos[p.Clave] = true
		if p.Cantidad != q.n || p.Urgente != q.urgente || p.Href != q.href || p.Vencido {
			t.Errorf("%s: cantidad %d, urgente %v, href %s, vencido %v; quería %+v", p.Clave, p.Cantidad, p.Urgente, p.Href, p.Vencido, q)
		}
	}
	if len(vistos) != len(quiere) {
		t.Errorf("faltan pendientes del sitio: vi %v", vistos)
	}

	// Quien vende no maneja el sitio: no los ve.
	ps, err = e.s.PendientesDelRol(context.Background(), "vendedor")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if _, ok := quiere[p.Clave]; ok {
			t.Errorf("quien vende ve %s", p.Clave)
		}
	}

	// Apagarlos es «ya sé»: el renglón se va.
	e.exec(t, `update banners set activo = false where titulo like 'Vencido%'`)
	ps, err = e.s.PendientesDelRol(context.Background(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Clave == "sitio-vencidos" {
			t.Errorf("apagados, siguen figurando: %+v", p)
		}
	}
}

// Semana del 2/1/2027: con el número en la app WhatsApp Business la bandeja
// sale del menú, y el inicio seguía diciendo «10 clientes piden hablar con
// una persona» con un enlace a esa pantalla apagada.
func TestSinBandejaNoHayWhatsAppEnElInicio(t *testing.T) {
	e := armar(t)
	e.exec(t, `insert into whatsapp_conversaciones (wa_jid, bot_estado, no_leidos) values ('1@s', 'derivada', 2)`)
	claves := func() map[string]bool {
		ps, err := e.s.PendientesDelRol(context.Background(), "vendedor")
		if err != nil {
			t.Fatal(err)
		}
		v := map[string]bool{}
		for _, p := range ps {
			v[p.Clave] = true
		}
		return v
	}
	e.exec(t, `insert into site_settings (clave, valor) values ('whatsapp_bandeja', 'si')
		on conflict (clave) do update set valor = 'si'`)
	if v := claves(); !v["whatsapp"] || !v["whatsapp-sin-asignar"] {
		t.Errorf("con la bandeja prendida faltan los de WhatsApp: %v", v)
	}
	e.exec(t, `update site_settings set valor = 'no' where clave = 'whatsapp_bandeja'`)
	if v := claves(); v["whatsapp"] || v["whatsapp-sin-asignar"] {
		t.Errorf("con la bandeja apagada siguen los de WhatsApp: %v", v)
	}
}
