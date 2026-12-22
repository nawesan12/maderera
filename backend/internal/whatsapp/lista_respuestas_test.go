package whatsapp

import (
	"strings"
	"testing"
	"time"
)

// Simulador, 22/12/2026: después de una lista del bot, «la primera» daba «No
// lo encontré», «sí» no tenía respuesta y «la más barata» iba a una persona
// como si pidiera descuento. Cada respuesta a una lista contesta algo, y solo
// «las dos» pasa a una persona (para sumar lo otro al presupuesto).
func TestRespuestasALaLista(t *testing.T) {
	cat := nuevoCatalogoDePrueba(t)
	d := DatosBot{Ahora: time.Date(2026, 12, 22, 10, 0, 0, 0, argentina), Sitio: "https://mjbj.test", NumeroHumano: "5492230000000"}
	respuestas := []string{"la primera", "esa", "la de 18", "la de 15", "la mas barata", "la blanca", "si", "dale la primera",
		"la que dijiste primero", "cualquiera", "la grande", "la mas grande", "18", "la de 2750", "ok la 1", "la opción 2",
		"ninguna", "las dos", "1", "la uno"}
	for _, inicio := range []string{"quiero dos placas de melamina blanca", "precio de la melamina"} {
		for _, r := range respuestas {
			cp := &ConversacionSimulada{Fuente: cat, D: d}
			cp.turno([]string{inicio})
			res := cp.turno([]string{r})
			texto := strings.Join(res.textos, " ")
			if strings.TrimSpace(texto) == "" {
				t.Errorf("%q / %q: el bot no contestó", inicio, r)
			}
			if strings.Contains(texto, "No lo encontré") || strings.Contains(texto, "no lo tenemos cargado") {
				t.Errorf("%q / %q: %q", inicio, r, texto)
			}
			if res.derivo && r != "las dos" {
				t.Errorf("%q / %q: pasó a una persona: %q", inicio, r, texto)
			}
		}
	}

	// Lo que elige, en la lista de medidas (2 placas pedidas).
	elige := map[string]string{"la primera": "18mm", "1": "18mm", "la opción 2": "15mm", "la mas barata": "15mm",
		"la mas grande": "18mm", "cualquiera": "18mm", "dale la primera": "18mm"}
	for r, medida := range elige {
		cp := &ConversacionSimulada{Fuente: cat, D: d}
		cp.turno([]string{"quiero dos placas de melamina blanca"})
		res := cp.turno([]string{r})
		// Con la cantidad dicha va al carrito (22/12/2026).
		if res.carrito == nil || !strings.Contains(res.carrito.Descripcion, medida) || res.carrito.Cantidad != 2 {
			t.Errorf("%q: quería 2 de %s, sumó %+v", r, medida, res.carrito)
		}
	}
}

func TestOpcionDicha(t *testing.T) {
	casos := map[string]int{
		"la primera": 1, "La primera!": 1, "el primero": 1, "la 1": 1, "la 1ra": 1, "la de arriba": 1, "dale la primera": 1,
		"ok la 1": 1, "la que dijiste primero": 1, "la segunda": 2, "el 2": 2, "la opción 2": 2, "dame la segunda": 2,
		"quiero el segundo porfa": 2, "la tercera": 3, "la última": -1, "la de abajo": -1, "el ultimo": -1,
		// No son un lugar en la lista.
		"una": 0, "dos": 0, "tres": 0, "2": 0, "la blanca": 0, "primero quiero saber el precio": 0, "hola": 0, "2 placas": 0,
	}
	for texto, quiero := range casos {
		if got := opcionDicha(texto); got != quiero {
			t.Errorf("%q: %d, quería %d", texto, got, quiero)
		}
	}
}
