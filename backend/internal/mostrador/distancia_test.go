package mostrador

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos del mostrador, 9 y 10: la dueña no está y autoriza desde el
// teléfono, sin dictar el PIN. El vendedor pide, a ella le aparece en su
// inicio, autoriza con su sesión y la venta recibe la ficha: atada a la
// clave y a los montos.
func TestCasoAutorizacionADistancia(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	otra := e.staff(t, "vendedora@prueba.test", sqlc.StaffRoleVendedor)
	duena := e.conPIN(t)
	u := e.u + "/api/v1/mostrador/ventas"

	v := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 2, "precioUnitario": 40000})
	_, m, _ := pedir(t, ven, "POST", u, v)
	a := autorizacionDe(t, m)
	pedido := map[string]any{"motivo": a["motivo"], "monto": a["monto"], "clave": v["clave"], "branchId": e.central, "detalle": "Consumidor final · 1 renglón"}

	// Pedirlo dos veces (doble toque) es el mismo pedido.
	_, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", pedido)
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("pedir: %s", b)
	}
	if _, m, _ = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", pedido); m["id"] != id {
		t.Errorf("el segundo toque hizo otro pedido: %v", m)
	}
	// Lo que dice el mostrador de la cifra no cuenta: la cifra es la que vio
	// Go (es el mismo pedido de arriba), y una venta que Go no vio pedir
	// firma no se pide.
	trucho := map[string]any{"motivo": a["motivo"], "monto": 1, "clave": v["clave"], "branchId": e.central, "detalle": "Un tornillo"}
	if _, m, _ = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", trucho); m["id"] != id {
		t.Errorf("con otra cifra hizo otro pedido: %v", m)
	}
	if st, m, _ := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", map[string]any{"motivo": "precio", "monto": 1, "clave": "venta-inventada", "branchId": e.central}); st != 422 ||
		!strings.Contains(strings.Join(errores(m), ""), "Cobrar") {
		t.Errorf("una venta que Go no vio: %d %v", st, m)
	}
	// Devolver no se pide a distancia: va con el PIN ahí mismo.
	if st, _, _ := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", map[string]any{"motivo": "devolver", "monto": 1, "clave": "x"}); st != 400 && st != 422 {
		t.Errorf("devolver a distancia: %d", st)
	}

	// Mientras espera: pedida y sin ficha. Otra vendedora no lo ve.
	if _, m, _ = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id, nil); m["estado"] != "pedida" || m["ficha"] != nil {
		t.Fatalf("esperando: %v", m)
	}
	if st, _, _ := pedir(t, otra, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id, nil); st != 422 {
		t.Errorf("otra vendedora lo leyó: %d", st)
	}
	// Un vendedor no lo resuelve ni ve la lista.
	if st, _, _ := pedir(t, otra, "POST", e.u+"/api/v1/autorizaciones/"+id, map[string]any{"autorizar": true}); st != 403 {
		t.Errorf("un vendedor autorizó: %d", st)
	}
	if st, _, _ := pedir(t, otra, "GET", e.u+"/api/v1/autorizaciones", nil); st != 403 {
		t.Errorf("un vendedor vio la lista: %d", st)
	}

	// La dueña la ve con la cifra y la autoriza. El detalle y la cifra los
	// arma Go con la venta, no los que mandó el mostrador (revisión de
	// seguridad, 22/12/2026).
	_, lista, b := pedirLista(t, duena, e.u+"/api/v1/autorizaciones")
	if len(lista) != 1 || lista[0]["id"] != id || !strings.Contains(lista[0]["queSeAutoriza"].(string), "abajo del precio") || lista[0]["quien"] == "" {
		t.Fatalf("la lista de la dueña: %s", b)
	}
	if d, _ := lista[0]["detalle"].(string); !strings.Contains(d, "Fenólico 18 mm a $") || !strings.Contains(d, "total $") || strings.Contains(d, "1 renglón") {
		t.Errorf("el detalle no es el de la venta: %q", d)
	}
	if st, m, b := pedir(t, duena, "POST", e.u+"/api/v1/autorizaciones/"+id, map[string]any{"autorizar": true}); st != 200 || m["estado"] != "autorizada" || m["ficha"] != nil {
		t.Fatalf("autorizar: %d %s", st, b)
	}
	// Una sola vez.
	if st, m, _ := pedir(t, duena, "POST", e.u+"/api/v1/autorizaciones/"+id, map[string]any{"autorizar": false}); st != 422 || !strings.Contains(strings.Join(errores(m), ""), "Ya lo autorizó") {
		t.Errorf("segunda respuesta: %d %v", st, m)
	}

	// El mostrador recibe la ficha y cobra con ella.
	_, m, _ = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id, nil)
	ficha, _ := m["ficha"].(string)
	if m["estado"] != "autorizada" || !strings.HasPrefix(ficha, "v2d.") {
		t.Fatalf("la ficha: %v", m)
	}
	// La ficha no cubre otra venta (otra clave) ni más descuento.
	otraVenta := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 2, "precioUnitario": 40000})
	otraVenta["ficha"] = ficha
	if _, m, _ = pedir(t, ven, "POST", u, otraVenta); m["autorizacion"] == nil {
		t.Errorf("la ficha sirvió para otra venta: %v", m)
	}
	masBarata := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 2, "precioUnitario": 30000})
	masBarata["clave"], masBarata["ficha"] = v["clave"], ficha
	if _, m, _ = pedir(t, ven, "POST", u, masBarata); m["autorizacion"] == nil {
		t.Errorf("la ficha cubrió más descuento: %v", m)
	}
	// Ni la misma clave con otra cosa adentro, aunque deje de cobrar menos:
	// lo autorizado es esa venta, no «hasta» esa cifra.
	otraCosa := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1, "precioUnitario": 40000})
	otraCosa["clave"], otraCosa["ficha"] = v["clave"], ficha
	if _, m, _ = pedir(t, ven, "POST", u, otraCosa); m["autorizacion"] == nil {
		t.Errorf("la ficha cubrió otra venta con la misma clave: %v", m)
	}
	v["ficha"] = ficha
	st, m, b := pedir(t, ven, "POST", u, v)
	if st != 200 || m["ok"] != true {
		t.Fatalf("cobrar con la ficha: %d %s", st, b)
	}
	if s := e.txt(t, `select u.email from orders o join "user" u on u.id = o.autorizado_por where o.id = $1`, m["orderId"]); s != "duena@prueba.test" {
		t.Errorf("autorizó: %s", s)
	}
	if d := e.txt(t, `select descripcion from audit_log where entidad = 'autorizacion' and entidad_id = $1`, id); !strings.HasPrefix(d, "Autorizó a distancia lo que pidió") {
		t.Errorf("bitácora de la respuesta: %s", d)
	}

	// La que no autoriza: rechazada y sin ficha.
	v2 := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1, "precioUnitario": 30000})
	_, m, _ = pedir(t, ven, "POST", u, v2)
	a = autorizacionDe(t, m)
	_, m, _ = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", map[string]any{"motivo": a["motivo"], "monto": a["monto"], "clave": v2["clave"]})
	id2 := m["id"].(string)
	if _, m, _ = pedir(t, duena, "POST", e.u+"/api/v1/autorizaciones/"+id2, map[string]any{"autorizar": false}); m["estado"] != "rechazada" {
		t.Fatalf("rechazar: %v", m)
	}
	if _, m, _ = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id2, nil); m["estado"] != "rechazada" || m["ficha"] != nil {
		t.Errorf("rechazada: %v", m)
	}
}

func errores(m map[string]any) []string {
	var out []string
	if e, ok := m["errores"].(map[string]any); ok {
		for _, v := range e {
			out = append(out, v.(string))
		}
	}
	return out
}

func pedirLista(t *testing.T, c *http.Client, url string) (int, []map[string]any, string) {
	t.Helper()
	st, _, b := pedir(t, c, "GET", url, nil)
	var l []map[string]any
	_ = json.Unmarshal([]byte(b), &l)
	return st, l, b
}

// Caso 5: se cobró en efectivo lo que el cliente pagó con débito, y anular
// el efectivo pide el PIN. Con la dueña afuera, la anulación se pide a su
// celular y entra con la ficha atada al pedido.
func TestCasoAnularADistancia(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	duena := e.conPIN(t)
	e.abrir(t, ven, e.central, 1000)
	v := e.venta("efectivo", map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": 10, "precioUnitario": 150})
	_, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v)
	if m["ok"] != true {
		t.Fatalf("venta: %s", b)
	}
	venta := m["orderId"].(string)
	cuerpo := map[string]any{"motivo": "Era con débito", "volvioLaMercaderia": true, "rehacer": true}
	_, m, _ = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas/"+venta+"/anular", cuerpo)
	a := autorizacionDe(t, m)
	if a["motivo"] != "anular" {
		t.Fatalf("pide: %v", a)
	}
	_, m, b = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", map[string]any{"motivo": "anular", "monto": a["monto"], "clave": venta, "branchId": e.central})
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("pedir: %s", b)
	}
	if _, m, b = pedir(t, duena, "POST", e.u+"/api/v1/autorizaciones/"+id, map[string]any{"autorizar": true}); m["estado"] != "autorizada" {
		t.Fatalf("autorizar: %s", b)
	}
	_, m, _ = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id, nil)
	cuerpo["ficha"] = m["ficha"]
	if st, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas/"+venta+"/anular", cuerpo); st != 200 || m["ok"] == nil {
		t.Fatalf("anular con la ficha: %d %s", st, b)
	}
	if s := e.txt(t, `select estado::text from orders where id = $1`, venta); s != "cancelado" {
		t.Errorf("estado: %s", s)
	}
}

// Caso 25: cinco PIN mal un sábado y el mostrador queda bloqueado quince
// minutos con la cola esperando. La autorización a distancia no pasa por el
// tope (no hay nada que adivinar): destraba la venta.
func TestCasoPINBloqueadoSeDestrabaADistancia(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	duena := e.conPIN(t)
	u := e.u + "/api/v1/mostrador/ventas"
	v := e.venta("transferencia", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 2, "precioUnitario": 40000})
	var a map[string]any
	for i := 0; i < 6; i++ {
		v["pin"] = "000000"
		_, m, _ := pedir(t, ven, "POST", u, v)
		a = autorizacionDe(t, m)
	}
	if a["bloqueadoHasta"] == nil {
		t.Fatalf("no quedó bloqueado: %v", a)
	}
	delete(v, "pin")
	_, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/autorizaciones", map[string]any{"motivo": "precio", "monto": a["monto"], "clave": v["clave"], "branchId": e.central})
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("pedir: %s", b)
	}
	if _, m, b = pedir(t, duena, "POST", e.u+"/api/v1/autorizaciones/"+id, map[string]any{"autorizar": true}); m["estado"] != "autorizada" {
		t.Fatalf("autorizar: %s", b)
	}
	_, m, _ = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/autorizaciones/"+id, nil)
	v["ficha"] = m["ficha"]
	if st, m, b := pedir(t, ven, "POST", u, v); st != 200 || m["ok"] != true {
		t.Fatalf("bloqueado y autorizado a distancia: %d %s", st, b)
	}
}
