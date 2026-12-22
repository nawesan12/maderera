package whatsapp

import (
	"encoding/json"
	"strings"
	"testing"
)

// Lo que cierra el carrito, y lo que no: «listo» sí, «listo, y 2 tirantes»
// no (sigue sumando).
func TestDiceListo(t *testing.T) {
	si := []string{"listo", "Listo!", "nada más", "no, gracias", "eso es todo", "ya está", "no", "nop", "eso nomás gracias",
		"pasame el link", "listo, mandame el link para pagar", "quiero pagar", "dale listo", "con eso estamos", "así está bien"}
	no := []string{"listo, y 2 tirantes", "no tienen mdf?", "no se", "quiero 3 placas de fenolico", "gracias", "ok", "no quiero el mdf"}
	for _, x := range si {
		if !diceListo(x) {
			t.Errorf("%q cierra el carrito", x)
		}
	}
	for _, x := range no {
		if diceListo(x) {
			t.Errorf("%q no cierra el carrito", x)
		}
	}
}

func TestNombreYDireccionDelCierre(t *testing.T) {
	for in, quiere := range map[string]string{"marta gomez": "Marta Gomez", "Soy Juan": "Juan", "a nombre de Ana María López": "Ana María López",
		"listo": "", "3 placas": "", "si": ""} {
		if got := nombreDicho(in); got != quiere {
			t.Errorf("nombreDicho(%q) = %q, quería %q", in, got, quiere)
		}
	}
	for in, quiere := range map[string]bool{"Alem 3200": true, "calle 12 n 1450 entre 5 y 7": true, "en mi casa": false, "alem": false} {
		if got := pareceDireccion(in); got != quiere {
			t.Errorf("pareceDireccion(%q) = %v", in, got)
		}
	}
}

// El simulador guarda la memoria en la página: el carrito tiene que volver
// entero en el próximo turno, con el paso del cierre.
func TestElCarritoViajaEnLaMemoriaDelSimulador(t *testing.T) {
	cat := nuevoCatalogoDePrueba(t)
	cp := &ConversacionSimulada{Fuente: cat, D: datosDelCaso(ConversacionDelBanco{ID: "mem"})}
	cp.turno([]string{"quiero 3 placas de melamina blanca 18"})
	cp.turno([]string{"listo"})
	b, err := json.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}
	otra := &ConversacionSimulada{}
	if err := json.Unmarshal(b, otra); err != nil {
		t.Fatal(err)
	}
	if !otra.Carrito.abierto() || otra.Carrito.Paso != "entrega" || otra.Carrito.Items[0].Cantidad != 3 {
		t.Fatalf("el carrito no volvió: %+v", otra.Carrito)
	}
	otra.Fuente, otra.D = cat, cp.D
	r := otra.turno([]string{"en el aserradero"})
	if r.pedido == nil || !strings.Contains(strings.Join(r.textos, ""), "/pedido/PED-EJEMPLO?t=ejemplo") {
		t.Fatalf("no armó el pedido de ejemplo: %q", r.textos)
	}
	if otra.Carrito.abierto() {
		t.Error("el carrito tenía que quedar vacío después del pedido")
	}
}

// Con el carrito abierto, «18» después de preguntar la medida de otro
// producto es esa medida, no una corrección de lo último anotado.
func TestLaMedidaPreguntadaNoCorrigeElCarrito(t *testing.T) {
	cat := nuevoCatalogoDePrueba(t)
	cp := &ConversacionSimulada{Fuente: cat, D: datosDelCaso(ConversacionDelBanco{ID: "med"})}
	cp.turno([]string{"quiero 2 placas de fenolico 18"})
	r := cp.turno([]string{"y 3 de mdf"})
	if !strings.Contains(strings.Join(r.textos, ""), "¿") {
		t.Fatalf("tenía que preguntar la medida del MDF: %q", r.textos)
	}
	cp.turno([]string{"18"})
	if len(cp.Carrito.Items) != 2 || cp.Carrito.Items[0].Cantidad != 2 || !strings.Contains(cp.Carrito.Items[1].Descripcion, "MDF") {
		t.Fatalf("el carrito quedó mal: %+v", cp.Carrito.Items)
	}
}
