package stock

import (
	"encoding/json"
	"strconv"
	"testing"
)

// Los caminos del stock que suben el físico sin ser un ajuste ni un
// traslado (27/12/2026): la transferencia directa y el cierre del inventario
// también le dan lo que entra al pedido que espera esa medida.

// esperaEnCentral arma un pedido con la placa reservada en Casa Central y
// un faltante de `falta` placas; lo disponible queda en cero.
func (e *entorno) esperaEnCentral(t *testing.T, numero string, falta float64) string {
	t.Helper()
	pedido := e.pedidoConReserva(t, numero, "preparando", 1)
	item := e.uno(t, `select id::text from order_items where order_id = $1`, pedido)
	e.exec(t, `update order_items set cantidad = cantidad + $2 where id = $1`, item, falta)
	e.exec(t, `insert into pedido_faltantes (order_id, order_item_id, variant_id, branch_id, descripcion, unidad, cantidad, bajo_del_fisico, motivo)
		values ($1, $2, $3, $4, 'Fenólico 18', 'placa', $5, $5, 'no_esta')`, pedido, item, e.placa, e.central, falta)
	e.exec(t, `update inventory set qty = reservado where variant_id = $1 and branch_id = $2`, e.placa, e.central)
	return pedido
}

func (e *entorno) faltaDe(t *testing.T, pedido string) string {
	t.Helper()
	return e.uno(t, `select estado || ' ' || (cantidad - repuesto)::text from pedido_faltantes where order_id = $1`, pedido)
}

func TestTransferenciaReponeAlQueEspera(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	pedido := e.esperaEnCentral(t, "PED-0901", 2)
	if c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/stock/transferencia",
		map[string]string{"variantId": e.placa, "origenId": e.aserradero, "destinoId": e.central, "cantidad": "2"}); c != 204 {
		t.Fatalf("transferir: %d %s", c, b)
	}
	if s := e.faltaDe(t, pedido); s != "repuesto 0.000" {
		t.Errorf("faltante: %s", s)
	}
	if n := e.uno(t, `select count(*)::text from trabajos where tipo = 'pedido.repuesto'`); n != "1" {
		t.Errorf("aviso al depósito: %s", n)
	}
}

func TestInventarioQueSumaReponeAlQueEspera(t *testing.T) {
	e := armar(t)
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	pedido := e.esperaEnCentral(t, "PED-0902", 2)
	fisico := e.qty(t, e.placa, e.central)
	u := e.srv.URL + "/api/v1/admin/stock/inventarios"
	c, b := pedir(t, dep, "POST", u, map[string]any{"sucursalId": e.central, "sectores": []string{"Todo"}})
	var inv Inventario
	_ = json.Unmarshal([]byte(b), &inv)
	if c != 200 || len(inv.Sectores) != 1 {
		t.Fatalf("abrir: %d %s", c, b)
	}
	// Al contar aparece una de más: va al pedido, que sigue esperando una.
	if c, b := pedir(t, dep, "PUT", u+"/"+inv.ID+"/sectores/"+inv.Sectores[0].ID+"/conteos",
		map[string]any{"variantId": e.placa, "cantidad": strconv.FormatFloat(fisico+1, 'f', -1, 64)}); c >= 300 {
		t.Fatalf("contar: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u+"/"+inv.ID+"/cerrar", nil); c != 200 {
		t.Fatalf("cerrar: %d %s", c, b)
	}
	if s := e.faltaDe(t, pedido); s != "abierto 1.000" {
		t.Errorf("faltante: %s", s)
	}
	if s := e.uno(t, `select count(*)::text from order_status_history where order_id = $1 and nota like 'Llegó 1 % con el inventario INV-%'`, pedido); s != "1" {
		t.Errorf("historial: %s", s)
	}
}
