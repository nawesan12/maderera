package fiscal

import (
	"testing"
	"time"
)

// Una B sin documento que llega al umbral no se numera: ARCA la rechazaría y
// trabaría la serie. El borde es «llega», no «pasa».
func TestUmbralDeLaB(t *testing.T) {
	hoy := time.Date(2026, 11, 18, 12, 0, 0, 0, Argentina)
	umbral := MontoIdentificarConsumidorFinal(hoy)
	dni, cuit, vacio := "30123456", "20123456786", ""
	casos := []struct {
		tipo  string
		total float64
		doc   *string
		frena bool
	}{
		{"factura_b", umbral - 0.01, nil, false},
		{"factura_b", umbral, nil, true},
		{"factura_b", umbral, &vacio, true},
		{"nota_debito_b", umbral + 1, nil, true},
		{"factura_b", umbral, &dni, false},
		{"factura_b", umbral, &cuit, false},
		{"factura_a", umbral * 2, nil, false},
	}
	for _, c := range casos {
		m := FaltaIdentificarComprador(c.tipo, c.total, c.doc, hoy)
		if (m != "") != c.frena {
			t.Errorf("%s por %v con %v: %q", c.tipo, c.total, c.doc, m)
		}
	}
	if m := FaltaIdentificarComprador("factura_b", umbral, nil, hoy); m != "Desde $\u00a010.000.000 hay que cargar el DNI o CUIT del comprador." {
		t.Errorf("mensaje: %q", m)
	}
}

// El monto editable (casos, 45) se escribe como lo escribe una persona, y un
// cero de más o de menos no se guarda.
func TestParsearUmbral(t *testing.T) {
	bien := map[string]float64{"10.000.000": 10_000_000, "$ 12000000": 12_000_000, "15.000.000,00": 15_000_000, " 8000000 ": 8_000_000}
	for texto, quiere := range bien {
		if n, ok := ParsearUmbral(texto); !ok || n != quiere {
			t.Errorf("%q: %v %v", texto, n, ok)
		}
	}
	for _, mal := range []string{"", "diez", "999999", "1.000.000.001", "-10000000", "10.5"} {
		if _, ok := ParsearUmbral(mal); ok {
			t.Errorf("%q se aceptó", mal)
		}
	}
	if m := FaltaIdentificarDesde("factura_b", 8_000_000, nil, 8_000_000); m != "Desde $\u00a08.000.000 hay que cargar el DNI o CUIT del comprador." {
		t.Errorf("con otro umbral: %q", m)
	}
}
