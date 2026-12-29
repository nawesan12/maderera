package pdf

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Revisión del 29/12, punto 6: el recibo de un cheque de $ 150.000 por un
// pedido de $ 100.000 no decía adónde fueron los $ 50.000. Con algo a favor
// (receipts.a_favor), debajo del total van lo aplicado al pedido y lo que
// quedó a favor. Sin eso, el recibo es el de siempre (los golden no cambian:
// ninguno trae aFavor).
func TestElReciboDiceLoAplicadoYLoAFavor(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("falta pdftotext (brew install poppler)")
	}
	b, err := os.ReadFile(dirGolden + "/recibo/minimo.json")
	if err != nil {
		t.Fatal(err)
	}
	var caso struct {
		Datos DatosRecibo `json:"datos"`
	}
	if err := json.Unmarshal(b, &caso); err != nil {
		t.Fatal(err)
	}
	d := caso.Datos
	d.Recibo.Estado = "emitido"
	d.Recibo.Total = 150000
	d.Recibo.Partes = []ParteDelRecibo{{Medio: "transferencia", Importe: 150000}}
	sin, err := Recibo(d, d.Recibo.Fecha)
	if err != nil {
		t.Fatal(err)
	}
	if texto := textoDelPDF(t, sin); strings.Contains(texto, "A favor en la cuenta") || strings.Contains(texto, "Aplicado a") {
		t.Errorf("sin nada a favor, el recibo dice lo aplicado:\n%s", texto)
	}

	d.Recibo.AFavor, d.Recibo.Pedido = 50000, "PED-1"
	con, err := Recibo(d, d.Recibo.Fecha)
	if err != nil {
		t.Fatal(err)
	}
	texto := textoDelPDF(t, con)
	for _, quiere := range []string{"Aplicado a PED-1", "$ 100.000,00", "A favor en la cuenta", "$ 50.000,00"} {
		if !strings.Contains(strings.ReplaceAll(texto, "\u00a0", " "), quiere) {
			t.Errorf("falta %q:\n%s", quiere, texto)
		}
	}

	// Todo a favor (la transferencia que llegó con el pedido ya cobrado): un
	// solo renglón.
	if r := RenglonesDeLoAplicado(30000, 30000, ""); len(r) != 1 || r[0][0] != "A favor en la cuenta" {
		t.Errorf("todo a favor: %v", r)
	}
}
