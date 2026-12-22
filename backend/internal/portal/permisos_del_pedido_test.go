package portal

import (
	"context"
	"strings"
	"testing"
)

// Lo que una persona de la cuenta ve y hace con un pedido (revisión de
// seguridad, 22/12/2026):
//   - sin permiso de hacer pedidos no pide cancelarlo ni cambiar la dirección;
//   - el token del enlace no le llega (le seguía abriendo el pedido después
//     de que le sacaran el acceso): sigue el pedido con su sesión;
//   - sin permiso de ver precios, los importes de los pedidos no le llegan y
//     los presupuestos tampoco.
//
// El titular, todo.
func TestLoQueVeYHaceLaPersonaConElPedido(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/"
	titular, cuenta := e.web(t, "lopez@carpinteria.test")
	if _, err := e.pool.Exec(ctx, `insert into orders (numero, customer_id, contacto_nombre, total, subtotal, costo_envio, estado, estado_pago,
		tipo_entrega, direccion_entrega, medio_pago, origen) values
		('PED-8001', $1, 'López', 5000, 4000, 1000, 'pendiente', 'pendiente', 'envio', 'Alem 123', 'transferencia', 'tienda')`, cuenta); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
		select id, 'Placa MDF 18 mm', 'u', 2, 2000, 4000, 0 from orders where numero = 'PED-8001'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into quotes (numero, customer_id, contacto_nombre, estado, subtotal, total, valido_hasta) values
		('P-2026-8001', $1, 'López', 'enviado', 1000, 1000, now() + interval '5 days')`, cuenta); err != nil {
		t.Fatal(err)
	}
	var token string
	_ = e.pool.QueryRow(ctx, `select public_token::text from orders where numero = 'PED-8001'`).Scan(&token)

	// Juan solo sigue los pedidos: ningún permiso.
	if c, b := pedir(t, titular, "POST", u+"cuenta/personas", map[string]any{"nombre": "Juan", "correo": "juan@ejemplo.test",
		"permisos": map[string]bool{"precios": false, "pedidos": false, "cuenta": false, "pagar": false}}); c != 200 {
		t.Fatalf("invitar: %d %s", c, b)
	}
	juan, _ := e.entrarConElLink(t)

	_, b := pedir(t, juan, "GET", u+"cuenta/pedidos", nil)
	if !strings.Contains(b, "PED-8001") || strings.Contains(b, `"total":5000`) {
		t.Errorf("lista sin precios: %s", b)
	}
	_, b = pedir(t, juan, "GET", u+"cuenta/pedidos/PED-8001", nil)
	if strings.Contains(b, token) || strings.Contains(b, "2000") || strings.Contains(b, "5000") || !strings.Contains(b, "Placa MDF") {
		t.Errorf("detalle sin precios ni token: %s", b)
	}
	c, b := pedir(t, juan, "GET", u+"pedidos/PED-8001/seguimiento", nil)
	if c != 200 || strings.Contains(b, token) || strings.Contains(b, "5000") || !strings.Contains(b, `"sinPrecios":true`) {
		t.Errorf("seguimiento por sesión: %d %s", c, b)
	}
	if c, b := pedir(t, juan, "POST", u+"pedidos/PED-8001/solicitud", map[string]any{"tipo": "cancelar"}); c != 403 {
		t.Errorf("pedir cancelar sin permiso de pedidos: %d %s", c, b)
	}
	if c, b := pedir(t, juan, "POST", u+"pedidos/PED-8001/solicitud", map[string]any{"tipo": "direccion", "direccion": "Otra calle 456"}); c != 403 {
		t.Errorf("cambiar la dirección sin permiso de pedidos: %d %s", c, b)
	}
	if _, b := pedir(t, juan, "GET", u+"cuenta/presupuestos", nil); strings.Contains(b, "P-2026-8001") {
		t.Errorf("presupuestos sin ver precios: %s", b)
	}
	if c, _ := pedir(t, juan, "GET", u+"cuenta/presupuestos/P-2026-8001", nil); c != 403 {
		t.Errorf("un presupuesto sin ver precios: %d", c)
	}
	// Con el enlace del pedido (el que el titular le compartió) ve todo: el
	// enlace es del pedido.
	if _, b := pedir(t, juan, "GET", u+"pedidos/PED-8001/seguimiento?t="+token, nil); !strings.Contains(b, `"total":"5000`) {
		t.Errorf("con el enlace: %s", b)
	}

	// Con permiso de pedidos (que trae el de ver precios) pide el cambio y
	// ve los importes, pero el token sigue sin llegarle.
	var persona string
	_ = e.pool.QueryRow(ctx, `select id from customer_people where customer_id = $1`, cuenta).Scan(&persona)
	if c, b := pedir(t, titular, "PUT", u+"cuenta/personas/"+persona, map[string]bool{"precios": false, "pedidos": true, "cuenta": false, "pagar": false}); c != 200 ||
		!strings.Contains(b, `"precios":true`) {
		t.Fatalf("permisos: %d %s", c, b)
	}
	if c, b := pedir(t, juan, "POST", u+"pedidos/PED-8001/solicitud", map[string]any{"tipo": "cancelar"}); c != 200 {
		t.Errorf("pedir cancelar con permiso: %d %s", c, b)
	}
	_, b = pedir(t, juan, "GET", u+"cuenta/pedidos/PED-8001", nil)
	if strings.Contains(b, token) || !strings.Contains(b, `"total":"5000`) {
		t.Errorf("detalle con precios y sin token: %s", b)
	}
	// Ver la cuenta trae ver los precios.
	if c, b := pedir(t, titular, "PUT", u+"cuenta/personas/"+persona, map[string]bool{"precios": false, "pedidos": false, "cuenta": true, "pagar": false}); c != 200 ||
		!strings.Contains(b, `"precios":true`) {
		t.Errorf("ver la cuenta sin ver precios: %d %s", c, b)
	}

	// El titular ve todo, con el token para compartir.
	_, b = pedir(t, titular, "GET", u+"cuenta/pedidos/PED-8001", nil)
	if !strings.Contains(b, `"publicToken":"`+token+`"`) || !strings.Contains(b, `"total":"5000`) {
		t.Errorf("titular: %s", b)
	}
}
