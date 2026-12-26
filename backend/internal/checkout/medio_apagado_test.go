package checkout

import (
	"strings"
	"testing"
)

func TestMedioOfrecido(t *testing.T) {
	todos := []string{"mercado_pago", "transferencia", "debito", "efectivo"}
	casos := []struct {
		nombre   string
		medio    string
		posibles []string
		apagados map[string]bool
		quiere   bool
	}{
		{"prendido", "efectivo", todos, map[string]bool{}, true},
		{"apagado con otros prendidos", "efectivo", todos, map[string]bool{"efectivo": true}, false},
		{"todos apagados: se ofrecen igual", "efectivo", todos,
			map[string]bool{"mercado_pago": true, "transferencia": true, "debito": true, "efectivo": true}, true},
		{"los prendidos no son posibles: se ofrecen los apagados", "efectivo", []string{"debito", "efectivo"},
			map[string]bool{"debito": true, "efectivo": true}, true},
		{"cuenta corriente la decide el crédito", "cuenta_corriente", todos, map[string]bool{"efectivo": true}, true},
		{"no posible: lo frena su propio control", "mercado_pago", []string{"debito"}, map[string]bool{"mercado_pago": true}, true},
	}
	for _, c := range casos {
		if got := MedioOfrecido(c.medio, c.posibles, c.apagados); got != c.quiere {
			t.Errorf("%s: %v, quería %v", c.nombre, got, c.quiere)
		}
	}
}

// Un medio que la clienta apagó en Textos y fotos del sitio no se acepta
// aunque llegue en el formulario (un borrador guardado de antes, o a mano):
// antes Go no miraba el interruptor y el pedido salía con el −10 % del
// efectivo que ya no se ofrecía.
func TestConfirmarRechazaUnMedioApagado(t *testing.T) {
	e := armar(t)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 2})
	e.exec(t, `insert into payment_discounts (medio, desde_monto, porcentaje, etiqueta) values ('efectivo', 0, 10, '10% en efectivo')`)
	e.exec(t, `insert into textos_del_sitio (clave, valor) values ('compra.pago.efectivo.mostrar', 'no')`)

	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(map[string]any{"medioPago": "efectivo"}))
	if code != 422 || !strings.Contains(b, MsjMedioApagado) || !strings.Contains(b, "medioPago") {
		t.Fatalf("efectivo apagado: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from orders`); n != 0 {
		t.Fatalf("se crearon %v pedidos", n)
	}

	// Con todos apagados la pantalla los ofrece igual: Go también.
	e.exec(t, `insert into textos_del_sitio (clave, valor) values ('compra.pago.mercado-pago.mostrar', 'no'),
		('compra.pago.transferencia.mostrar', 'no'), ('compra.pago.debito.mostrar', 'no')`)
	if code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(map[string]any{"medioPago": "efectivo"})); code != 200 {
		t.Fatalf("todos apagados: %d %s", code, b)
	}
}
