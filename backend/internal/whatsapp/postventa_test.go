package whatsapp

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func pedidoDePrueba() PedidoBot {
	return PedidoBot{Numero: "PED-1001", Token: "tok", Estado: "pendiente", Pago: "pendiente", Total: 1000, FaltaPagar: 1000,
		Entrega: "retiro", Sucursal: "casa-central", DelBot: true}
}

// Un pedido nombrado que no es de este teléfono no se contesta con nada del
// pedido (ni con el de la conversación): sigue el camino de siempre.
func TestPostventaNoHablaDeUnPedidoAjeno(t *testing.T) {
	pedidos := []PedidoBot{pedidoDePrueba()}
	for _, texto := range []string{"les llego el pago del pedido 2002?", "como va el PED-2002", "perdi el link del pedido 2002"} {
		if pv, ok := responderPostventa(texto, pedidos, EstadoBot{}, datosDePrueba); ok {
			t.Errorf("%q habló del pedido: %q", texto, pv.r.Texto)
		}
	}
	// El suyo, nombrado, sí.
	if pv, ok := responderPostventa("perdi el link del pedido 1001", pedidos, EstadoBot{}, datosDePrueba); !ok || !strings.Contains(pv.r.Texto, "/pedido/PED-1001?t=tok") {
		t.Errorf("el suyo: %v %q", ok, pv.r.Texto)
	}
	// Uno del teléfono que no es el de la conversación, sin nombrarlo: no.
	solo := pedidoDePrueba()
	solo.SoloPorTelefono = true
	if _, ok := responderPostventa("perdi el link", []PedidoBot{solo}, EstadoBot{}, datosDePrueba); ok {
		t.Error("contestó con un pedido que no es el de la conversación")
	}
	// Sin pedidos, nada.
	if _, ok := responderPostventa("les llego el pago?", nil, EstadoBot{}, datosDePrueba); ok {
		t.Error("contestó sin pedido")
	}
}

// Con uno del bot sin pagar no se arma otro: vuelve el enlace y lo nuevo lo
// ve una persona (revisión de seguridad, 22/12/2026).
func TestUnPedidoDelBotSinPagarPorVez(t *testing.T) {
	if pedidoDelBotSinPagar([]PedidoBot{pedidoDePrueba()}) == nil {
		t.Fatal("no vio el pedido sin pagar")
	}
	pagado := pedidoDePrueba()
	pagado.Pago, pagado.FaltaPagar = "pagado", 0
	otro := pedidoDePrueba()
	otro.DelBot = false
	if pedidoDelBotSinPagar([]PedidoBot{pagado, otro}) != nil {
		t.Fatal("un pagado o uno que no es del bot no frena")
	}
	cp := &ConversacionSimulada{Fuente: nuevoCatalogoDePrueba(t), D: datosDePrueba, Pedidos: []PedidoBot{pedidoDePrueba()}}
	cp.D.NombreCliente = "Ana"
	if r := cp.turno([]string{"quiero 2 placas de melamina blanca 18"}); !r.tocoCarrito {
		t.Fatalf("no armó el carrito: %v", r.textos)
	}
	r := cp.turno([]string{"listo"})
	texto := strings.Join(r.textos, "\n")
	if r.pedido != nil || !r.derivo || !strings.Contains(texto, "Ya tenés el pedido *PED-1001*") || !strings.Contains(r.motivo, "otro carrito") {
		t.Errorf("armó otro pedido o no lo pasó: pedido=%v derivó=%v %q (%q)", r.pedido, r.derivo, texto, r.motivo)
	}
}

// El tope del carrito es por renglón sumado, no por mensaje: tres veces 150
// placas no son 450 reservadas.
func TestTopeDelRenglonDelCarrito(t *testing.T) {
	cp := &ConversacionSimulada{Fuente: nuevoCatalogoDePrueba(t), D: datosDePrueba}
	cp.D.NombreCliente = "Ana"
	if r := cp.turno([]string{"quiero 150 placas de melamina blanca 18"}); !r.tocoCarrito || r.derivo {
		t.Fatalf("150 tenía que entrar: %v", r.textos)
	}
	r := cp.turno([]string{"y 100 placas de melamina blanca 18"})
	if !r.derivo || !strings.Contains(r.motivo, "tope") {
		t.Errorf("250 en el renglón tenía que pasar a una persona: derivó=%v %q", r.derivo, r.motivo)
	}
	if n := cp.Carrito.Items[0].Cantidad; n != 150 {
		t.Errorf("el renglón quedó en %v", n)
	}
	c := &CarritoBot{Items: []ItemCarritoBot{{Slug: "x", VarianteID: "1", Cantidad: 200, Unidad: "placa"}}}
	if c.cabe(ItemCarritoBot{Slug: "x", VarianteID: "1", Cantidad: 1, Unidad: "placa"}) {
		t.Error("201 cabía")
	}
	if !c.cabe(ItemCarritoBot{Slug: "y", VarianteID: "2", Cantidad: 1500, Unidad: "metro_cuadrado"}) {
		t.Error("1500 m² no cabía")
	}
}

func TestTopeDelSimuladorPorRedYSinVaciar(t *testing.T) {
	if claveDeIP("2001:db8:1:2::1") != claveDeIP("2001:db8:1:2:ffff::9") {
		t.Error("dos IPv6 de la misma /64 cuentan aparte")
	}
	if claveDeIP("2001:db8:1:2::1") == claveDeIP("2001:db8:1:3::1") {
		t.Error("dos /64 distintas cuentan juntas")
	}
	if claveDeIP("::ffff:10.0.0.1") != "10.0.0.1" || claveDeIP("10.0.0.1") != "10.0.0.1" {
		t.Error("la IPv4 cambió")
	}
	ahora := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	tp := &topeSimulador{limite: 2}
	tp.permite("abusivo", ahora)
	tp.permite("abusivo", ahora)
	// 5000 claves vencidas: se sacan esas, no la que está en el tope.
	for i := 0; i < 5000; i++ {
		tp.por[strings.Repeat("v", 1)+time.Duration(i).String()] = []time.Time{ahora.Add(-time.Hour)}
	}
	if !tp.permite("nueva", ahora) {
		t.Error("una clave nueva no entró")
	}
	if tp.permite("abusivo", ahora) {
		t.Error("vaciar el mapa dejó pasar al que estaba en el tope")
	}
	if len(tp.por) > 10 {
		t.Errorf("quedaron %d claves vencidas", len(tp.por))
	}
	total := &topeSimulador{limite: 3, ventana: time.Hour}
	for i := 0; i < 3; i++ {
		if !total.permite("todos", ahora.Add(time.Duration(i)*10*time.Minute)) {
			t.Fatal("el tope global cortó antes")
		}
	}
	if total.permite("todos", ahora.Add(40*time.Minute)) {
		t.Error("el tope global por hora no cortó")
	}
	if !total.permite("todos", ahora.Add(61*time.Minute)) {
		t.Error("pasada la hora sigue cortado")
	}
}

func oggDe(segundos int) []byte {
	b := make([]byte, 200)
	copy(b[100:], "OggS")
	binary.LittleEndian.PutUint64(b[106:], uint64(segundos*48000))
	return b
}

func TestAudioDelSimuladorHasta30Segundos(t *testing.T) {
	if audioMuyLargo(oggDe(20)) {
		t.Error("20 s era muy largo")
	}
	if !audioMuyLargo(oggDe(45)) {
		t.Error("45 s en Ogg pasó")
	}
	if !audioMuyLargo(make([]byte, maxBytesAudioSimulador+1)) {
		t.Error("un archivo más grande que 30 s a 128 kbps pasó")
	}
	if audioMuyLargo(make([]byte, 100<<10)) {
		t.Error("100 KB sin Ogg era muy largo")
	}
}

// La memoria la escribe el navegador: un slug inventado o un pedido que no
// es el de ejemplo no llegan al catálogo ni a la respuesta.
func TestSanearMemoriaDelSimulador(t *testing.T) {
	cp := &ConversacionSimulada{
		Estado:  EstadoBot{Pendiente: &Presupuestar{Slug: "x'; drop table products; --"}, Visto: &Presupuestar{Slug: "melamina-blanca"}},
		Carrito: &CarritoBot{Items: []ItemCarritoBot{{Slug: "../../etc", Cantidad: 1}, {Slug: "fenolico", Cantidad: 5000, Unidad: "placa"}, {Slug: "fenolico", Cantidad: 2, Unidad: "placa"}}, Ultimo: 2},
		Pedidos: []PedidoBot{{Numero: "PED-1234", Token: "robado"}, {Numero: "PED-EJEMPLO", Token: "otro"}},
	}
	sanearMemoria(cp)
	if cp.Estado.Pendiente != nil || cp.Estado.Visto == nil {
		t.Errorf("slugs: pendiente=%v visto=%v", cp.Estado.Pendiente, cp.Estado.Visto)
	}
	if len(cp.Carrito.Items) != 1 || cp.Carrito.Items[0].Cantidad != 2 || cp.Carrito.Ultimo != 0 {
		t.Errorf("carrito: %+v", cp.Carrito)
	}
	if len(cp.Pedidos) != 1 || cp.Pedidos[0].Numero != "PED-EJEMPLO" || cp.Pedidos[0].Token != "ejemplo" {
		t.Errorf("pedidos: %+v", cp.Pedidos)
	}
}

// El simulador prueba lo de después de la venta con el pedido de ejemplo.
func TestSimuladorConPedidoDeEjemplo(t *testing.T) {
	for estado, quiere := range map[string]string{"sin-pagar": "Todavía no nos figura", "en-revision": "verificando", "preparando": "acreditado",
		"listo": "acreditado", "en-camino": "acreditado", "entregado": "acreditado"} {
		p, ok := pedidoDelSimulador(estado, datosDePrueba)
		if !ok {
			t.Fatalf("%s: no armó el pedido", estado)
		}
		cp := &ConversacionSimulada{Fuente: nuevoCatalogoDePrueba(t), D: datosDePrueba, Pedidos: []PedidoBot{p}}
		r := cp.turno([]string{"les llego el pago?"})
		if texto := strings.Join(r.textos, "\n"); !strings.Contains(texto, quiere) || !strings.Contains(texto, "PED-EJEMPLO") {
			t.Errorf("%s: %q", estado, texto)
		}
	}
	if _, ok := pedidoDelSimulador("", datosDePrueba); ok {
		t.Error("sin elegir armó un pedido")
	}
}
