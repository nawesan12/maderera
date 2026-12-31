package pagos

import (
	"context"
	"math"
	"net/http"
	"testing"
)

// sumaDeLaPreferencia es lo que Mercado Pago le cobra a la persona: la suma
// de los renglones (cantidad entera por precio unitario).
func sumaDeLaPreferencia(pref map[string]any) float64 {
	total := 0.0
	for _, it := range pref["items"].([]any) {
		m := it.(map[string]any)
		total += m["quantity"].(float64) * m["unit_price"].(float64)
	}
	return math.Round(total*100) / 100
}

// La preferencia de Mercado Pago tiene que sumar el total del pedido: Mercado
// Pago cobra la suma de los renglones, y si no es el total el cobro queda «en
// revisión» y el pedido sin pagar (recorrido de la compra web, 31/12/2026).
// El envío no es un renglón del pedido, el descuento tampoco, y una cantidad
// con decimales (los metros de un tirante) Mercado Pago la redondea.
func TestLaPreferenciaSumaElTotalDelPedido(t *testing.T) {
	casos := []struct {
		nombre    string
		envio     float64
		desc      float64
		cantidad  float64
		precio    float64
		renglones int
	}{
		{"con envío", 12500, 0, 2, 84500, 2},
		{"con descuento", 0, 8450, 2, 84500, 1},
		{"con cantidad con decimales", 0, 0, 2.5, 3573.2, 1},
		{"sin envío ni descuento", 0, 0, 2, 84500, 1},
	}
	for i, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := armar(t, true)
			ctx := context.Background()
			sub := math.Round(c.cantidad*c.precio*100) / 100
			total := sub + c.envio - c.desc
			numero := "PED-20" + string(rune('0'+i))
			id := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, estado, origen, tipo_entrega, zona_envio, costo_envio,
				subtotal, descuento, total, medio_pago, estado_pago)
				values ($1, 'Juan', 'juan@prueba.test', 'pendiente', 'tienda', 'envio', 'Zona 1', $2, $3, $4, $5, 'mercado_pago', 'pendiente') returning id`,
				numero, c.envio, sub, c.desc, total)
			if _, err := e.pool.Exec(ctx, `insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
				values ($1, 'Fenólico 18 mm', 'unidad', $2, $3, $4, 0)`, id, c.cantidad, c.precio, sub); err != nil {
				t.Fatal(err)
			}
			token := e.texto(t, `select public_token from orders where id = $1`, id)
			code, b := pedir(t, &http.Client{}, "POST", e.srv.URL+"/api/v1/pagos/pedido", map[string]any{"numero": numero, "token": token})
			if code != 200 {
				t.Fatalf("pagar: %d %s", code, b)
			}
			abierto := leer[CobroAbierto](t, b)
			pref := e.mp.preferencias[0]
			if s := sumaDeLaPreferencia(pref); math.Abs(s-total) > 0.001 {
				t.Fatalf("la preferencia suma %v y el pedido es de %v: %v", s, total, pref["items"])
			}
			if n := len(pref["items"].([]any)); n != c.renglones {
				t.Fatalf("%d renglones, esperaba %d: %v", n, c.renglones, pref["items"])
			}

			// Mercado Pago cobra lo que suma la preferencia: el pedido queda
			// pagado, no en revisión.
			e.mp.pago("555000"+string(rune('0'+i)), "approved", "accredited", sumaDeLaPreferencia(pref), abierto.PagoID)
			if c := e.avisar(t, "555000"+string(rune('0'+i)), "req-total", claveMP); c != 200 {
				t.Fatalf("webhook: %d", c)
			}
			if _, err := e.cola.Procesar(ctx, 20); err != nil {
				t.Fatal(err)
			}
			if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "aprobado" {
				t.Fatalf("cobro %s: %s", est, e.texto(t, `select coalesce(motivo_rechazo, '') from payments where id = $1`, abierto.PagoID))
			}
			if est := e.texto(t, `select estado_pago::text from orders where id = $1`, id); est != "pagado" {
				t.Fatalf("pedido %s", est)
			}
		})
	}
}
