package fraccion

import (
	"testing"

	"mjbj/internal/jsmath"
)

// La tabla de la clienta (8/12/2026): placa de $10.000 con la media al 62,5 %.
func TestLaTablaDeLaClienta(t *testing.T) {
	casos := []struct {
		pres string
		want float64
	}{
		{"media_largo", 6250}, {"media_ancho", 6250},
		{"1/3-largo", 4167}, {"2/3-ancho", 8333},
		{"1/4-cruz", 3125}, {"1/4-largo", 3125}, {"3/4-ancho", 9375},
	}
	for _, c := range casos {
		p := c.pres
		if got := Precio(10000, Parte(&p), 62.5); got != c.want {
			t.Errorf("%s: %v, quería %v", c.pres, got, c.want)
		}
	}
	if got := Precio(10000, 1, 62.5); got != 10000 {
		t.Errorf("entera: %v", got)
	}
}

// Nunca más que la entera, aunque la media del producto sea cara.
func TestNuncaMasQueLaEntera(t *testing.T) {
	p := "3/4-largo"
	if got := Precio(10000, Parte(&p), 90); got != 10000 {
		t.Errorf("3/4 con media al 90 %%: %v", got)
	}
	if got := Factor(0.75, 90); got != 1 {
		t.Errorf("factor: %v", got)
	}
}

// La media es la cuenta de siempre (ventas.PrecioDeMedia), al peso.
func TestLaMediaComoSiempre(t *testing.T) {
	for _, precio := range []float64{96500, 82300, 31200, 88700, 99800, 134000, 118500, 12345.67, 1, 0.5} {
		for _, pct := range []float64{50, 55, 60, 62.5, 70} {
			want := jsmath.Round(float64(precio*pct) / 100)
			if want > precio {
				want = precio
			}
			if got := Precio(precio, 0.5, pct); got != want {
				t.Errorf("%v al %v %%: %v, quería %v", precio, pct, got, want)
			}
		}
	}
}

func TestPresentaciones(t *testing.T) {
	for _, p := range Presentaciones {
		x := p
		if !Es(&x) || Nombre(&x) == "" || Corto(&x) == "" || Parte(&x) >= 1 {
			t.Errorf("%s incompleta", p)
		}
	}
	otra := "media"
	if Es(&otra) || Es(nil) || Parte(nil) != 1 {
		t.Error("una presentación desconocida no es fracción")
	}
	if p := DeClave("1/2-largo"); p == nil || *p != "media_largo" {
		t.Errorf("1/2-largo: %v", p)
	}
	if p := DeClave("1/4-cruz"); p == nil || *p != "1/4-cruz" {
		t.Errorf("1/4-cruz: %v", p)
	}
	if DeClave("entera") != nil || DeClave("1/5-largo") != nil {
		t.Error("la entera no tiene presentación")
	}
	tercio := "1/3-largo"
	media := "media_ancho"
	if Admitida(&tercio, []string{"1/2"}) || !Admitida(&tercio, []string{"1/2", "1/3"}) {
		t.Error("el tercio se vende solo si el producto lo tiene")
	}
	if !Admitida(&media, nil) {
		t.Error("la media se vende siempre que la placa se venda partida")
	}
}
