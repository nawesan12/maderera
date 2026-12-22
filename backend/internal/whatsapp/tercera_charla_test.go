package whatsapp

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mjbj/internal/asistente"
)

// Tercera charla en vivo (21/12/2026): 15 clientes, 5 por audio, y los
// detalles que habían quedado de la segunda.
func TestTerceraCharlaEnVivo(t *testing.T) {
	noche := time.Date(2026, 12, 21, 20, 0, 0, 0, argentina)
	d := DatosBot{Ahora: noche, Sitio: "https://mjbj.test"}

	// Ale, por audio: «mañana a la mañana» es el día y la hora.
	if r := Responder("Hola, paso mañana a la mañana. ¿A qué hora abren?", EstadoBot{}, d, true); !strings.HasPrefix(r.Texto, "De lunes a viernes abrimos de 8 a 16.") {
		t.Errorf("mañana a la mañana: %q", r.Texto)
	}
	// «a la mañana» sola sigue siendo la hora.
	if respuestaDeManana("abren a la mañana?", noche, Sucursales) != "" {
		t.Error("«a la mañana» no es el día de mañana")
	}

	// Ines: «3 tablas de 60 x 40 cm» son 3 piezas.
	dp := asistente.LeerDespiece("necesito cortar 3 tablas de 60 x 40 cm en mdf 18")
	if dp == nil || len(dp.Piezas) != 1 || dp.Piezas[0].Cantidad != 3 || dp.Piezas[0].LargoMm != 600 {
		t.Errorf("3 tablas: %+v", dp)
	}
	if dp := asistente.LeerDespiece("cortame 2 puertas de 700x400 y 4 estantes de 600x300"); dp == nil || len(dp.Piezas) != 2 || dp.Piezas[1].Cantidad != 4 {
		t.Errorf("puertas y estantes: %+v", dp)
	}

	// Karen: repetir el pedido de la otra vez lo hace una persona.
	for _, x := range []string{"quiero lo mismo que la vez pasada", "repetime el ultimo pedido", "lo de siempre porfa"} {
		if r := Responder(x, EstadoBot{}, d, true); !r.Derivar {
			t.Errorf("%q: tenía que pasar a una persona, dijo %q", x, r.Texto)
		}
	}

	// Nico: dos consultas en un mensaje se contestan las dos.
	if p := partirConsultas("cuanto sale el fenolico de 18 y donde estan?"); len(p) != 2 || p[1] != "donde estan?" {
		t.Errorf("dos consultas: %q", p)
	}
	if p := partirConsultas("tienen fenolico y mdf?"); len(p) != 1 {
		t.Errorf("dos productos no se parten: %q", p)
	}

	// Flor: un cambio en el pedido dice que lo hace una persona.
	if m := motivoDePersona("mi pedido 1234 ya salió? necesito cambiar la dirección de entrega"); !strings.Contains(porQuePasa(m), "cambio en tu pedido") {
		t.Errorf("cambio del pedido: %q → %q", m, porQuePasa(m))
	}

	// Dario: «…, necesito para un techo de 20 m2» no es otro producto.
	if rs := renglonesDelPedido("Tienen machimbre de pino de media pulgada, necesito para un techo de 20 metros cuadrados."); rs != nil {
		t.Errorf("el machimbre se partió: %q", rs)
	}
	if rs := renglonesDelPedido("3 placas de fenolico 18, 2 de osb 15"); len(rs) != 2 {
		t.Errorf("dos productos siguen siendo dos: %q", rs)
	}

	// Mora: una medida con partes va una por renglón.
	deck := ProductoBot{Slug: "deck-pvc", Nombre: "Deck PVC", Medidas: []string{"2,90 m · 140 mm · Gris", "2,90 m · 140 mm · Símil madera"}}
	if l := listarProductos([]ProductoBot{deck}, "https://mjbj.test", false); !strings.Contains(l, "Gris\n2,90 m") {
		t.Errorf("las medidas del deck: %q", l)
	}

	// Horacio: «mdf de 18» / «y de 3» / «precio de los dos».
	a := &Presupuestar{Slug: "mdf", Eleccion: "2600 x 1830 mm · 18 mm", Texto: "tenes mdf de 18", Visto: true}
	b := &Presupuestar{Slug: "mdf", Eleccion: "2600 x 1830 mm · 3 mm", Texto: "y de 3", Visto: true}
	r := Responder("precio de los dos", EstadoBot{Consulta: "mdf", Visto: b, VistoAntes: a}, d, true)
	if r.Presupuestar == nil || r.Presupuestar.Eleccion != a.Eleccion || len(r.Ademas) != 1 || !strings.Contains(r.Ademas[0], "3 mm") {
		t.Errorf("los dos: %+v / %q", r.Presupuestar, r.Ademas)
	}

	// Nora: le escribe a la mamá; no es para la maderera.
	for _, x := range []string{"hola ma ya sali para casa", "amor compro pan?"} {
		if !numeroEquivocado(x) {
			t.Errorf("%q era para otro número", x)
		}
	}
	if numeroEquivocado("hola tenes melamina para casa?") {
		t.Error("una consulta no es un número equivocado")
	}

	// Oscar: lo que falta se dice solo si lo escribió.
	if slices.Contains(strings.Fields(asistente.Normalizar("compensado naval")), "multilaminado") {
		t.Error("el cliente no escribió multilaminado")
	}
}
