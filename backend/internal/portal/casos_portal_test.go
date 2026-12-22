package portal

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Un presupuesto vencido no se acepta (casos del portal y el reparto, 2):
// la tarjeta lo escondía, pero el inicio de Mi cuenta lo contaba «a
// responder» y Go lo aceptaba con los precios de hace un mes. Rechazarlo
// sí se puede; el que vence hoy todavía vale.
func TestPresupuestoVencidoNoSeAcepta(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	cli, id := e.web(t, "vencido@ejemplo.com")
	if _, err := e.pool.Exec(ctx, `insert into quotes (numero, customer_id, contacto_nombre, estado, subtotal, total, valido_hasta) values
		('P-2026-0901', $1, 'Ana', 'enviado', 1000, 1000, now() - interval '3 days'),
		('P-2026-0902', $1, 'Ana', 'enviado', 1000, 1000, (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date::timestamp AT TIME ZONE 'UTC'),
		('P-2026-0903', $1, 'Ana', 'enviado', 1000, 1000, now() - interval '3 days')`, id); err != nil {
		t.Fatal(err)
	}
	u := e.srv.URL + "/api/v1/cuenta/"

	_, cuerpo := pedir(t, cli, "GET", u+"presupuestos", nil)
	var lista []Presupuesto
	if err := json.Unmarshal([]byte(cuerpo), &lista); err != nil {
		t.Fatal(err)
	}
	if len(lista) != 3 {
		t.Fatalf("lista: %s", cuerpo)
	}
	for _, p := range lista {
		if quiere := p.Numero == "P-2026-0902"; p.AResponder != quiere {
			t.Errorf("%s: aResponder = %v", p.Numero, p.AResponder)
		}
	}
	_, cuerpo = pedir(t, cli, "GET", u+"resumen", nil)
	if !strings.Contains(cuerpo, `"presupuestosAResponder":1`) {
		t.Errorf("resumen: %s", cuerpo)
	}
	if c, b := pedir(t, cli, "GET", u+"presupuestos/P-2026-0901", nil); c != 200 || !strings.Contains(b, `"aResponder":false`) {
		t.Errorf("detalle vencido: %d %s", c, b)
	}

	if c, b := pedir(t, cli, "POST", u+"presupuestos/P-2026-0901/respuesta", map[string]string{"respuesta": "aceptado"}); c != 422 || !strings.Contains(b, "ya venció") {
		t.Errorf("aceptar vencido: %d %s", c, b)
	}
	var estado string
	_ = e.pool.QueryRow(ctx, `select estado::text from quotes where numero = 'P-2026-0901'`).Scan(&estado)
	if estado != "enviado" {
		t.Errorf("quedó %s", estado)
	}
	if c, b := pedir(t, cli, "POST", u+"presupuestos/P-2026-0903/respuesta", map[string]string{"respuesta": "rechazado", "motivo": "Precio"}); c != 200 {
		t.Errorf("rechazar vencido: %d %s", c, b)
	}
	if c, b := pedir(t, cli, "POST", u+"presupuestos/P-2026-0902/respuesta", map[string]string{"respuesta": "aceptado"}); c != 200 {
		t.Errorf("aceptar el que vence hoy: %d %s", c, b)
	}
}
