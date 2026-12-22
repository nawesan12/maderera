package pedidos

import (
	"strings"
	"sync"
	"testing"

	"mjbj/internal/sqlc"
)

// **Dos personas corrigen el mismo pedido (casos sin señal y a la vez,
// 12).** Marina y Rubén abren «Corregir» del mismo pedido. Marina sube la
// cantidad de 1 a 3 y guarda; Rubén, con el diálogo abierto desde antes,
// baja el precio y guarda. El diálogo manda todos los renglones con su
// cantidad, así que antes lo de Rubén volvía la cantidad a 1 sin que nadie
// se enterara. Ahora se rechaza con «Mientras corregías…». Lo mismo con la
// corrección que se vuelve a mandar porque se cortó la señal después de
// guardarse: antes sumaba otra vez los renglones nuevos. Y si las dos llegan
// a la vez, pasa una sola.
func TestDosCorreccionesDelMismoPedido(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 1)
	e.exec(t, `update orders set medio_pago = 'efectivo' where id = $1`, pedido)
	// El pedido de prueba trae la placa y el flete: dos renglones.
	item := e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
	precio := e.numero(t, `select precio_unitario from order_items where id = $1`, item)
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido + "/correccion"
	visto := func(cantidad, precioNuevo float64, nuevos ...any) map[string]any {
		c := map[string]any{"motivo": "Lo pidió el cliente", "renglonesVistos": 2,
			"renglones": []any{map[string]any{"orderItemId": item, "cantidad": cantidad, "precioUnitario": precioNuevo,
				"cantidadVista": 1, "precioVisto": precio}}}
		if len(nuevos) > 0 {
			c["nuevos"] = nuevos
		}
		return c
	}
	otraPlaca := map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1, "precioUnitario": precio}

	// Marina: tres placas y una más aparte.
	marina := visto(3, precio, otraPlaca)
	if c, b := pedir(t, ven, "POST", u, marina); c != 200 {
		t.Fatalf("Marina: %d %s", c, b)
	}
	// Rubén, con lo que vio antes: no pisa.
	if c, b := pedir(t, ven, "POST", u, visto(1, precio-1000)); c != 422 || !strings.Contains(b, "Mientras corregías") {
		t.Errorf("Rubén: %d %s", c, b)
	}
	if q := e.numero(t, `select cantidad from order_items where id = $1`, item); q != 3 {
		t.Errorf("la cantidad de Marina quedó en %v", q)
	}
	// El reintento de Marina (la señal se cortó después de guardar).
	if c, b := pedir(t, ven, "POST", u, marina); c != 422 || !strings.Contains(b, "ya se guardó") {
		t.Errorf("reintento: %d %s", c, b)
	}
	if n := e.numero(t, `select count(*) from order_items where order_id = $1`, pedido); n != 3 {
		t.Errorf("renglones después del reintento: %v", n)
	}

	// A la vez, sobre lo mismo que vieron: pasa una.
	otro := e.pedido(t, ses, 1)
	e.exec(t, `update orders set medio_pago = 'efectivo' where id = $1`, otro)
	item = e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, otro)
	u = e.srv.URL + "/api/v1/admin/pedidos/" + otro + "/correccion"
	var wg sync.WaitGroup
	var bien, mal int
	var mu sync.Mutex
	listos := make(chan struct{})
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-listos
			c, _ := pedir(t, ven, "POST", u, visto(float64(2+i), precio))
			mu.Lock()
			defer mu.Unlock()
			if c == 200 {
				bien++
			} else if c == 422 {
				mal++
			}
		}()
	}
	close(listos)
	wg.Wait()
	if bien != 1 || mal != 3 {
		t.Errorf("a la vez: %d guardadas, %d rechazadas", bien, mal)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and nota like 'Corregido:%'`, otro); n != 1 {
		t.Errorf("correcciones en el historial: %v", n)
	}

	// Sin lo visto (quien no lo manda), como antes.
	if c, b := pedir(t, ven, "POST", u, map[string]any{"motivo": "otra", "renglones": []any{
		map[string]any{"orderItemId": item, "cantidad": 7, "precioUnitario": precio}}}); c != 200 {
		t.Errorf("sin lo visto: %d %s", c, b)
	}
}
