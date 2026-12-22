package whatsapp

import (
	"strings"
	"testing"
)

// Charla en vivo del 21/12/2026: con el catálogo real hay dos tirantes y el
// 2x4 viene de 3.60m. El bot mostraba los dos y «dame 10» no sabía cuál.
func TestTirantesDeLaCharlaEnVivo(t *testing.T) {
	pino := ProductoBot{Slug: "tirante-pino-tratado", Nombre: "Tirante Pino Tratado",
		Medidas: []string{`2" x 4" x 3.60m`, `2" x 5" x 3.60m`, `2" x 6" x 4.20m`}}
	saligna := ProductoBot{Slug: "tirante-saligna", Nombre: "Tirante Saligna",
		Medidas: []string{`3" x 6" x 4.20m`, `3" x 6" x 4.80m`}}
	texto := "Buenas tardes. Quería saber si tienen tirantes de pleno de 2x4 de 3 metros."

	if !tieneLaSeccionDicha(pino, texto) || tieneLaSeccionDicha(saligna, texto) {
		t.Fatalf("el 2x4 es del pino y no de la saligna")
	}
	p, nota, visto := medidaDichaEnLaLista(pino, texto)
	if len(p.Medidas) != 1 || visto == nil {
		t.Fatalf("tenía que quedar solo el 2x4 y anotarse para el «dame 10»: %v %v", p.Medidas, visto)
	}
	if !strings.Contains(nota, "3,60 m") {
		t.Fatalf("la nota tiene que decir 3,60 m, dijo %q", nota)
	}
}
