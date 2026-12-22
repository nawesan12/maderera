package planilla

import (
	"reflect"
	"testing"
)

// Lo copiado de un PDF (casos de compras, 1): código adelante, precio al
// final, con o sin el signo pegado; lo que no tiene número no entra.
func TestGrillaDeTextoPegado(t *testing.T) {
	texto := "LISTA NOVIEMBRE\r\n" +
		"Cód.  Descripción  Precio\n" +
		"FEN18 Fenólico 18 mm 1,22x2,44 $ 21.344,40\n" +
		"TOR\tTornillo 6x40\t$1.452\n" +
		"HER-2 Bisagra cazoleta US$12,50\n" +
		"SOLO\n" +
		"MDF-3 MDF 3 mm 1,83x2,60 sin precio\n"
	quiero := [][]string{
		{PegadoCodigo, PegadoDescripcion, PegadoPrecio},
		{"FEN18", "Fenólico 18 mm 1,22x2,44", "21.344,40"},
		{"TOR", "Tornillo 6x40", "$1.452"},
		{"HER-2", "Bisagra cazoleta", "US$12,50"},
		// «3» es el último número: se ve en la vista previa y no se aparea a ciegas.
		{"MDF-3", "MDF", "3"},
	}
	if g := GrillaDeTextoPegado(texto); !reflect.DeepEqual(g, quiero) {
		t.Errorf("grilla:\n%q\nquería\n%q", g, quiero)
	}
	if g := GrillaDeTextoPegado("   \n\n"); len(g) != 1 {
		t.Errorf("vacío: %q", g)
	}
}
