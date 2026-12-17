package cortes

import (
	"context"
	"testing"
)

// La regla del corte chico y su material (H019) se retiró el 17/12/2026
// (00610): con «Se cobra» dejaba las pasadas de la placa del cliente en cero
// y el corte salía gratis. La placa que trae el cliente cobra sus pasadas y
// su canto con la tarifa de siempre, sin excepción, y la fila ya no está.
func TestLaPlacaDelClienteCobraSiempreSusPasadas(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if n := e.txt(t, `select count(*)::text from site_settings where clave = 'corte_chico_material'`); n != "0" {
		t.Fatalf("la regla retirada sigue en site_settings: %s", n)
	}
	// Una base que todavía tuviera la fila en «cobrar» no cambia nada.
	if _, err := e.pool.Exec(ctx, `insert into site_settings (clave, valor) values ('corte_chico_material', 'cobrar')`); err != nil {
		t.Fatal(err)
	}
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	id := alta(t, e, ven, map[string]any{"contactoNombre": "Rodolfo", "materialDescripcion": "MDF 18 que trae el cliente",
		"placaLargoMm": "2600", "placaAnchoMm": "1830", "piezas": []any{pieza(600, 300, 3)}})
	f := leerFicha(t, e, ven, id)
	c := f["cuenta"].(map[string]any)
	if f["modo"] != "suelto" || f["pasadasACobrar"].(float64) == 0 || c["subtotalCorte"].(float64) <= 0 ||
		c["subtotalPlacas"].(float64) != 0 || f["retalesDelCliente"] != false {
		t.Errorf("la placa del cliente salió sin pasadas: %v %v %v", f["pasadasACobrar"], c, f["retalesDelCliente"])
	}
}
