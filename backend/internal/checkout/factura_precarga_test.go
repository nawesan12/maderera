package checkout

import (
	"strings"
	"testing"
)

// La compra arranca en «Factura A» solo con una ficha que factura a un CUIT
// (recorrido de la compra web, 31/12/2026): la de un consumidor final con el
// CUIL cargado arrancaba en Factura A como responsable inscripto.
func TestLaPrecargaDeLaFichaSoloConCondicionDeCuit(t *testing.T) {
	e := armar(t)
	u := e.srv.URL + "/api/v1/carrito/factura"

	// Consumidor final con su CUIL en la ficha: sin precarga.
	juan, _ := e.web(t, "juan@prueba.test")
	e.exec(t, `update customers set cuit = '20123456786', condicion_iva = 'consumidor_final' where email = 'juan@prueba.test'`)
	code, b := pedir(t, juan, "GET", u, nil)
	if code != 200 || !strings.Contains(b, `"factura":null`) || !strings.Contains(b, `"cuitDeLaFicha":"20123456786"`) {
		t.Fatalf("consumidor final: %d %s", code, b)
	}

	// Monotributista: arranca a su CUIT, con su condición.
	ana, _ := e.web(t, "ana@prueba.test")
	e.exec(t, `update customers set cuit = '20123456786', condicion_iva = 'monotributista', razon_social = 'Ana Gómez'
		where email = 'ana@prueba.test'`)
	code, b = pedir(t, ana, "GET", u, nil)
	if code != 200 || !strings.Contains(b, `"cuit":"20123456786"`) || !strings.Contains(b, `"condicionIva":"monotributista"`) {
		t.Fatalf("monotributista: %d %s", code, b)
	}
}
