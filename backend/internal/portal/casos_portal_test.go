package portal

import (
	"context"
	"encoding/json"
	"net/http"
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

// Dos obras (casos del portal y el reparto, 5): cada pedido con envío dice
// a dónde va; el retiro, no. Y un pedido de otro cliente no aparece.
func TestMisPedidosDicenADondeVan(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	cli, id := e.web(t, "obras@ejemplo.com")
	_, otro := e.web(t, "otro@ejemplo.com")
	if _, err := e.pool.Exec(ctx, `insert into orders (numero, customer_id, contacto_nombre, total, subtotal, estado, estado_pago, tipo_entrega, direccion_entrega) values
		('PED-5001', $1, 'Ana', 10, 10, 'pendiente', 'pendiente', 'envio', 'Obra Alem 1234'),
		('PED-5002', $1, 'Ana', 10, 10, 'pendiente', 'pendiente', 'envio', 'Casa Colón 50'),
		('PED-5003', $1, 'Ana', 10, 10, 'pendiente', 'pendiente', 'retiro', 'no va'),
		('PED-5004', $2, 'Otro', 10, 10, 'pendiente', 'pendiente', 'envio', 'Ajena 1')`, id, otro); err != nil {
		t.Fatal(err)
	}
	_, cuerpo := pedir(t, cli, "GET", e.srv.URL+"/api/v1/cuenta/pedidos", nil)
	var lista []Pedido
	if err := json.Unmarshal([]byte(cuerpo), &lista); err != nil {
		t.Fatal(err)
	}
	donde := map[string]string{}
	for _, p := range lista {
		donde[p.Numero] = texto(p.DireccionEntrega)
	}
	if len(lista) != 3 || donde["PED-5001"] != "Obra Alem 1234" || donde["PED-5002"] != "Casa Colón 50" || donde["PED-5003"] != "" {
		t.Errorf("mis pedidos: %v", donde)
	}
}

// Pedir que borren sus datos (casos del portal y el reparto, 9): queda la
// fecha en la ficha, con la bitácora; pedirlo de nuevo no la mueve; sin
// sesión, 401.
func TestPedirBorrarMisDatos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	cli, id := e.web(t, "borrar@ejemplo.com")
	u := e.srv.URL + "/api/v1/cuenta/borrar-mis-datos"
	if c, _ := pedir(t, http.DefaultClient, "POST", u, nil); c != 401 {
		t.Fatalf("sin sesión: %d", c)
	}
	if c, b := pedir(t, cli, "POST", u, nil); c != 200 || !strings.Contains(b, "cinco días hábiles") {
		t.Fatalf("pedir: %d %s", c, b)
	}
	var primera string
	_ = e.pool.QueryRow(ctx, `select borrar_datos_pedido_at::text from customers where id = $1`, id).Scan(&primera)
	if primera == "" {
		t.Fatal("no quedó la fecha")
	}
	if _, err := e.pool.Exec(ctx, `update customers set borrar_datos_pedido_at = borrar_datos_pedido_at - interval '2 days' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if c, _ := pedir(t, cli, "POST", u, nil); c != 200 {
		t.Fatalf("otra vez: %d", c)
	}
	var dias int
	_ = e.pool.QueryRow(ctx, `select extract(day from now() - borrar_datos_pedido_at)::int from customers where id = $1`, id).Scan(&dias)
	if dias != 2 {
		t.Errorf("pedirlo de nuevo movió la fecha: %d", dias)
	}
	var n int
	_ = e.pool.QueryRow(ctx, `select count(*)::int from audit_log where entidad = 'cliente' and entidad_id = $1 and descripcion like '%borren sus datos%'`, id).Scan(&n)
	if n != 1 {
		t.Errorf("bitácora: %d", n)
	}
	if _, b := pedir(t, cli, "GET", e.srv.URL+"/api/v1/cuenta/ficha", nil); !strings.Contains(b, `"borrarDatosPedidoAt":"`) {
		t.Errorf("la ficha no lo dice: %s", b)
	}
}
