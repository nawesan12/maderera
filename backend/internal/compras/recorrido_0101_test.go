package compras

import (
	"context"
	"strings"
	"testing"
)

// Recorrido de compras del 1/1/2027: lo que apareció cargando proveedores,
// órdenes y recepciones como lo hace el personal.

// Un CUIT con el último número mal tipeado entraba igual y terminaba en el
// libro IVA compras y en los certificados de retención. Un CBU de 21 números
// también. El CUIT se guarda con guiones y el CBU con sus 22 números; una
// ficha vieja con un CUIT malo se sigue editando si no se toca el CUIT.
func TestElProveedorConCuitOCbuMalTipeado(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	alta := func(cuit, cbu string) (int, string) {
		return pedir(t, adm, "POST", e.u+"proveedores", map[string]any{"nombre": "Maderas Misiones", "cuit": cuit, "cbu": cbu,
			"condicionIva": "responsable_inscripto", "diasPago": 30})
	}
	if c, b := alta("30-71589632-1", ""); c != 422 || !strings.Contains(b, "Revisá el CUIT: el último número no coincide") {
		t.Errorf("CUIT con el verificador mal: %d %s", c, b)
	}
	if c, b := alta("30-7158963", ""); c != 422 || !strings.Contains(b, "El CUIT tiene 11 números y escribiste 9") {
		t.Errorf("CUIT corto: %d %s", c, b)
	}
	if c, b := alta("30715896326", "285059094009041813520"); c != 422 || !strings.Contains(b, "El CBU tiene 22 números y escribiste 21") {
		t.Errorf("CBU de 21 números: %d %s", c, b)
	}
	if c, b := alta("30715896326", "2850590940090418135209"); c != 422 || !strings.Contains(b, "Revisá el CBU: algún número no coincide") {
		t.Errorf("CBU con el verificador mal: %d %s", c, b)
	}
	c, b := alta("30715896326", "2850 5909 4009 0418 1352 01")
	if c != 200 {
		t.Fatalf("alta buena: %d %s", c, b)
	}
	id := idDe(t, b)
	var cuit, cbu string
	_ = e.pool.QueryRow(context.Background(), `select cuit, cbu from suppliers where id = $1`, id).Scan(&cuit, &cbu)
	if cuit != "30-71589632-6" || cbu != "2850590940090418135201" {
		t.Errorf("guardado: %q %q", cuit, cbu)
	}
	// La ficha de la base de pruebas tiene un CUIT que no verifica (como
	// las que vinieron de ISIS): cambiarle el teléfono no frena.
	if c, b := pedir(t, adm, "POST", e.u+"proveedores", map[string]any{"id": e.proveedor, "nombre": "Maderas del Sur", "cuit": "30-12345678-9",
		"telefono": "223 555-0101", "condicionIva": "responsable_inscripto", "diasPago": 30}); c != 200 {
		t.Errorf("editar sin tocar el CUIT viejo: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"proveedores", map[string]any{"id": e.proveedor, "nombre": "Maderas del Sur", "cuit": "30-12345678-8",
		"condicionIva": "responsable_inscripto", "diasPago": 30}); c != 422 || !strings.Contains(b, "Revisá el CUIT") {
		t.Errorf("cambiarlo por otro malo: %d %s", c, b)
	}
}

// «Recibir» de una orden que ya tiene un borrador abre ese borrador (el del
// depósito quedaba con un aviso y sin camino al borrador). Con el remito
// del borrador vacío, el que se escribe ahora se le pone; con otro remito
// distinto, sigue frenando.
func TestRecibirOtraVezAbreElBorrador(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	orden := e.ordenEnviada(t, adm)
	c, b := pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": ""})
	if c != 200 {
		t.Fatalf("recibir: %d %s", c, b)
	}
	primera := idDe(t, b)
	c, b = pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": ""})
	if c != 200 || idDe(t, b) != primera {
		t.Fatalf("otra vez sin remito: %d %s", c, b)
	}
	c, b = pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": "0001-00004602"})
	if c != 200 || idDe(t, b) != primera {
		t.Fatalf("con el remito: %d %s", c, b)
	}
	if n := e.numero(t, `select count(*)::float8 from goods_receipts where purchase_order_id = $1 and numero_remito = '0001-00004602'`, orden); n != 1 {
		t.Errorf("el borrador no tomó el remito: %v", n)
	}
	if n := e.numero(t, `select count(*)::float8 from goods_receipts where purchase_order_id = $1`, orden); n != 1 {
		t.Errorf("se hizo otro borrador: %v", n)
	}
	if c, b := pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": "0001-00009999"}); c != 422 ||
		!strings.Contains(b, "remito 0001-00004602") {
		t.Errorf("otro remito: %d %s", c, b)
	}
}

func TestCbuValido(t *testing.T) {
	for _, c := range []struct {
		cbu string
		ok  bool
	}{
		{"2850590940090418135201", true},
		{"2850590940090418135202", false},
		{"285059094009041813520", false},
		{"28505909400904181352011", false},
		{"285059094009041813520a", false},
	} {
		if CbuValido(c.cbu) != c.ok {
			t.Errorf("%s: quería %v", c.cbu, c.ok)
		}
	}
}
