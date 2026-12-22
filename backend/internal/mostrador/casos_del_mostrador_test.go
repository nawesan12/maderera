package mostrador

import (
	"context"
	"fmt"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos del mostrador y la caja (docs/casos-del-mostrador-y-la-caja.md).

// Caso 11: paga con tres medios y el efectivo con un billete más grande. El
// vuelto es contra la parte en efectivo, y queda en la venta para el ticket.
// Antes «con cuánto pagó» solo valía si todo era efectivo.
func TestCasoTresMediosConVuelto(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	e.abrir(t, ven, e.central, 1000)
	v := e.venta("transferencia", map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": 100, "precioUnitario": 150})
	v["pagos"] = []any{
		map[string]any{"medio": "transferencia", "importe": 8000},
		map[string]any{"medio": "debito", "importe": 5000, "nroLote": "12", "nroCupon": "345", "tarjeta": "Visa"},
		map[string]any{"medio": "efectivo", "importe": 2000},
	}
	v["efectivoRecibido"] = 5000
	v["sinEscala"] = true
	_, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v)
	if m["ok"] != true {
		t.Fatalf("venta: %s", b)
	}
	if r := e.num(t, `select coalesce(efectivo_recibido, -1)::float8 from orders where id = $1`, m["orderId"]); r != 5000 {
		t.Errorf("recibido en el pago partido: %v", r)
	}
	// Al turno entra solo la parte en efectivo, no el billete.
	if r := e.num(t, `select sum(monto)::float8 from cash_movements m join cash_sessions s on s.id = m.session_id where s.estado = 'abierta'`); r != 3000 {
		t.Errorf("en el cajón: %v", r)
	}

	// Un billete que no alcanza para la parte en efectivo no se guarda.
	v = e.venta("transferencia", map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": 10, "precioUnitario": 150})
	v["pagos"] = []any{
		map[string]any{"medio": "transferencia", "importe": 500},
		map[string]any{"medio": "efectivo", "importe": 1000},
	}
	v["efectivoRecibido"] = 800
	v["sinEscala"] = true
	_, m, b = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v)
	if m["ok"] != true {
		t.Fatalf("venta: %s", b)
	}
	if r := e.num(t, `select coalesce(efectivo_recibido, -1)::float8 from orders where id = $1`, m["orderId"]); r != -1 {
		t.Errorf("no alcanzaba y quedó: %v", r)
	}
}

// Caso 3: cambio de turno con la caja a medio contar. Mientras uno cuenta,
// la compañera cobra en efectivo: el cierre contra la cifra que se vio no
// pasa, dice cuánto entró y se cuenta de nuevo.
func TestCasoCierreMientrasOtraCobra(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	otra := e.staff(t, "vendedora@prueba.test", sqlc.StaffRoleVendedor)
	e.abrir(t, ven, e.central, 1000)
	sesion := e.txt(t, `select id::text from cash_sessions where estado = 'abierta'`)

	// Lo que se veía al empezar a contar: el fondo.
	visto := 1000.0
	// La otra cobra $ 1.500 en efectivo mientras tanto.
	v := e.venta("efectivo", map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": 10, "precioUnitario": 150})
	if _, m, b := pedir(t, otra, "POST", e.u+"/api/v1/mostrador/ventas", v); m["ok"] != true {
		t.Fatalf("venta: %s", b)
	}
	st, m, _ := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/caja/cerrar", map[string]any{"sessionId": sesion, "contado": 1000, "notas": "", "esperado": visto})
	if st != 422 || fmt.Sprint(m["errores"]) != "map[error:"+MensajeDelTurnoQueSeMovio(1000, 2500)+"]" {
		t.Fatalf("cerró contra una cifra vieja: %d %v", st, m)
	}
	if e.txt(t, `select estado::text from cash_sessions where id = $1`, sesion) != "abierta" {
		t.Fatal("se cerró igual")
	}
	// Contando de nuevo contra lo de ahora, cierra sin diferencia.
	if st, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/caja/cerrar", map[string]any{"sessionId": sesion, "contado": 2500, "notas": "", "esperado": 2500}); st != 200 || m["ok"] != "Caja cerrada sin diferencia." {
		t.Fatalf("cerrar: %d %v %s", st, m, b)
	}
	// Sin la cifra vista (una pantalla vieja), como siempre.
	e.abrir(t, ven, e.central, 2500)
	sesion = e.txt(t, `select id::text from cash_sessions where estado = 'abierta'`)
	if st, _, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/caja/cerrar", map[string]any{"sessionId": sesion, "contado": 2500, "notas": ""}); st != 200 {
		t.Fatalf("sin esperado: %s", b)
	}
}

func TestMensajeDelTurnoQueSeMovio(t *testing.T) {
	nb := " "
	if m := MensajeDelTurnoQueSeMovio(1000, 2500); m != "Mientras contabas entraron $"+nb+"1.500 en efectivo: ahora debería haber $"+nb+"2.500. Contá de nuevo y cerrá." {
		t.Errorf("entró: %q", m)
	}
	if m := MensajeDelTurnoQueSeMovio(2500, 2000); m != "Mientras contabas salieron $"+nb+"500 en efectivo: ahora debería haber $"+nb+"2.000. Contá de nuevo y cerrá." {
		t.Errorf("salió: %q", m)
	}
}

// Caso 22: el posnet cierra el lote y su papel va tarjeta por tarjeta y lote
// por lote. La pantalla de la caja lo trae igual, para comparar renglón por
// renglón; la vendida y anulada en el turno no cuenta.
func TestCasoLotesDelPosnet(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	e.abrir(t, ven, e.central, 1000)
	tarjeta := func(medio, marca, lote string, cant int) string {
		v := e.venta(medio, map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": cant, "precioUnitario": 150})
		v["pagos"] = []any{map[string]any{"medio": medio, "importe": float64(cant * 150), "nroLote": lote, "nroCupon": fmt.Sprint(cant), "tarjeta": marca}}
		_, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v)
		if m["ok"] != true {
			t.Fatalf("venta: %s", b)
		}
		return m["orderId"].(string)
	}
	tarjeta("debito", "Visa", "12", 2)
	tarjeta("debito", "Visa", "12", 3)
	tarjeta("credito", "Master", "7", 4)
	anulada := tarjeta("debito", "Visa", "12", 10)
	if st, m, b := pedir(t, adm, "POST", e.u+"/api/v1/mostrador/ventas/"+anulada+"/anular", map[string]any{"motivo": "Se pasó mal", "volvioLaMercaderia": true}); st != 200 {
		t.Fatalf("anular: %d %v %s", st, m, b)
	}
	_, m, _ := pedir(t, ven, "GET", e.u+"/api/v1/mostrador/pantalla?sucursal="+e.central, nil)
	lotes, _ := m["lotes"].([]any)
	var got []string
	for _, l := range lotes {
		x := l.(map[string]any)
		got = append(got, fmt.Sprintf("%v %v %v %v %v", x["medio"], x["tarjeta"], x["lote"], x["cupones"], x["total"]))
	}
	if fmt.Sprint(got) != "[debito Visa 12 2 750 credito Master 7 1 600]" {
		t.Errorf("lotes: %v", got)
	}
}

// Caso 8: viene alguien «de parte de Pérez Construcciones» a llevar a
// cuenta. Lo que la dueña anotó en la ficha (quién retira) se ve en el
// mostrador al elegir al cliente; una ficha sin notas no trae nada.
func TestCasoNotasDeLaFichaEnElMostrador(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	if _, err := e.pool.Exec(context.Background(), `update customers set notas = 'A cuenta retiran Juan Gómez y Carlos Ruiz' where id = $1`, e.cliente); err != nil {
		t.Fatal(err)
	}
	_, m, b := pedir(t, ven, "GET", e.u+"/api/v1/mostrador/clientes/"+e.cliente, nil)
	if m["notas"] != "A cuenta retiran Juan Gómez y Carlos Ruiz" {
		t.Fatalf("notas: %s", b)
	}
	if _, err := e.pool.Exec(context.Background(), `update customers set notas = '   ' where id = $1`, e.cliente); err != nil {
		t.Fatal(err)
	}
	if _, m, b = pedir(t, ven, "GET", e.u+"/api/v1/mostrador/clientes/"+e.cliente, nil); m["notas"] != nil {
		t.Errorf("notas en blanco: %s", b)
	}
}
