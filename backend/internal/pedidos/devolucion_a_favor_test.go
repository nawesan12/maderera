package pedidos

import (
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Le sobró material de la obra (casos, 60): devuelve una parte, la placa
// vuelve al stock y la plata queda a favor en su cuenta. La caja queda igual
// (sale y entra como pago a cuenta) y el reintento con la misma clave no
// duplica nada. Sin cliente no hay a favor.
func TestDevolucionParcialQuedaAFavor(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 3)
	e.exec(t, `update orders set medio_pago = 'efectivo', estado = 'entregado' where id = $1`, pedido)
	turno := e.id(t, `insert into cash_sessions (branch_id, abierta_por) values ($1, (select id from "user" where email = 'vendedor@prueba.test')) returning id`, e.sucursal)
	total := e.numero(t, `select total from orders where id = $1`, pedido)
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido
	if c, b := pedir(t, ven, "POST", u+"/cobro", map[string]any{"partes": `[{"medio":"efectivo","importe":"` + texto2(total) + `"}]`, "clave": "c-1"}); c != 200 {
		t.Fatalf("cobrar: %d %s", c, b)
	}
	placa := e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
	variante := e.texto(t, `select variant_id::text from order_items where id = $1`, placa)
	stock := e.numero(t, `select coalesce(sum(qty - reservado), 0) from inventory where variant_id = $1`, variante)
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": placa, "cantidad": 1}}, "motivo": "Le sobró de la obra", "clave": "d-1", "destino": "favor"}

	// Sin cliente, no.
	if c, b := pedir(t, ven, "POST", u+"/devolucion", cuerpo); c != 422 || !strings.Contains(b, "no tiene cliente") {
		t.Fatalf("sin cliente: %d %s", c, b)
	}
	cliente := e.id(t, `insert into customers (nombre) values ('Constructora Sur') returning id`)
	e.exec(t, `update orders set customer_id = $2 where id = $1`, pedido, cliente)
	if _, b := pedir(t, ven, "GET", u+"/devolucion", nil); !strings.Contains(b, `"conCliente":true`) {
		t.Fatalf("datos: %s", b)
	}
	for i := 0; i < 2; i++ { // el reintento devuelve la misma
		if c, b := pedir(t, ven, "POST", u+"/devolucion", cuerpo); c != 200 {
			t.Fatalf("a favor (%d): %d %s", i, c, b)
		}
	}
	if n := e.numero(t, `select count(*) from devoluciones where order_id = $1`, pedido); n != 1 {
		t.Fatalf("devoluciones: %v", n)
	}
	if n := e.numero(t, `select coalesce(sum(qty - reservado), 0) from inventory where variant_id = $1`, variante); n != stock+1 {
		t.Errorf("la placa no volvió a lo disponible: %v → %v", stock, n)
	}
	// La caja queda con lo cobrado: salió y entró.
	if m := e.numero(t, `select coalesce(sum(monto), 0) from cash_movements where session_id = $1`, turno); m != total {
		t.Errorf("caja: %v, quería %v", m, total)
	}
	// Un recibo a cuenta por lo devuelto, y el cliente queda con saldo a favor.
	importe := e.numero(t, `select importe from devoluciones where order_id = $1`, pedido)
	if n := e.numero(t, `select count(*) from receipts where customer_id = $1 and concepto like 'Saldo a favor por la devolución%' and total = $2`, cliente, importe); n != 1 {
		t.Errorf("recibo a cuenta: %v", n)
	}
	if s := e.numero(t, `select coalesce(sum(monto), 0) from account_movements where customer_id = $1`, cliente); s != -importe {
		t.Errorf("saldo del cliente: %v, quería %v", s, -importe)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and nota like '%Queda a favor en su cuenta'`, pedido); n != 1 {
		t.Errorf("historial: %v", n)
	}
}
