package reportes

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// Lo comprado contra lo vendido en el mes (casos de compras, proveedores y
// precios, 22): las recepciones confirmadas del mes al costo neto, sin las
// del borrador ni las de otro mes; lo vendido, lo mismo que Reportes «Por
// producto». El vendedor y el contador no entran.
func TestCompradoYVendidoDelMes(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	cont := e.staff(t, "contador@prueba.test", "contador")
	placa, tirante := e.catalogo(t)
	sur := e.id(t, `insert into suppliers (nombre) values ('Maderas del Sur') returning id`)
	recepcion := func(estado string, fecha time.Time, variante string, cantidad, costo float64) {
		r := e.id(t, `insert into goods_receipts (supplier_id, branch_id, fecha, estado) values ($1, $2, $3, $4::estado_recepcion) returning id`,
			sur, e.central, fecha, estado)
		e.exec(t, `insert into goods_receipt_items (receipt_id, variant_id, cantidad, costo_unitario) values ($1, $2, $3, $4)`, r, variante, cantidad, costo)
	}
	recepcion("confirmada", time.Date(2026, 10, 3, 9, 0, 0, 0, Argentina), placa, 20, 400)
	recepcion("confirmada", time.Date(2026, 10, 20, 9, 0, 0, 0, Argentina), placa, 10, 420)
	recepcion("borrador", time.Date(2026, 10, 21, 9, 0, 0, 0, Argentina), placa, 99, 1)
	// El 30/9 a las 22 (hora argentina) es septiembre aunque en UTC sea octubre.
	recepcion("confirmada", time.Date(2026, 9, 30, 22, 0, 0, 0, Argentina), tirante, 50, 100)
	e.pedido(t, "P-1", e.central, "entregado", "mostrador", time.Date(2026, 10, 5, 10, 0, 0, 0, Argentina), nil,
		[4]any{placa, 12.0, 7260.0, 400.0}, [4]any{tirante, 3.0, 363.0, 100.0})

	v, err := e.s.CompradoYVendidoDelMes(t.Context(), PeriodoDelCierre("2026-10", ahoraDePrueba), "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Mes != "2026-10" || len(v.Filas) != 2 || v.HayMas {
		t.Fatalf("el mes: %+v", v)
	}
	p := v.Filas[0]
	if p.VariantID != placa || p.Comprado != 30 || p.CostoComprado != 12200 || p.Vendido != 12 || p.VentaNeta != 6000 || p.Producto != "Fenólico" || p.Medida != "18 mm" {
		t.Errorf("la placa: %+v", p)
	}
	ti := v.Filas[1]
	if ti.VariantID != tirante || ti.Comprado != 0 || ti.Vendido != 3 || ti.VentaNeta != 300 {
		t.Errorf("el tirante (comprado en septiembre): %+v", ti)
	}
	if v.CostoComprado != 12200 || v.VentaNeta != 6300 {
		t.Errorf("totales: %+v", v)
	}
	// Septiembre trae el tirante comprado y nada vendido.
	if s, _ := e.s.CompradoYVendidoDelMes(t.Context(), PeriodoDelCierre("2026-09", ahoraDePrueba), ""); len(s.Filas) != 1 || s.Filas[0].Comprado != 50 {
		t.Errorf("septiembre: %+v", s)
	}
	// Buscar acota, también los totales.
	if b, _ := e.s.CompradoYVendidoDelMes(t.Context(), PeriodoDelCierre("2026-10", ahoraDePrueba), "tirante"); len(b.Filas) != 1 || b.CostoComprado != 0 || b.VentaNeta != 300 {
		t.Errorf("buscar: %+v", b)
	}
	// Por la API: el admin sí; el vendedor y el contador, no.
	c, cuerpo, _ := pedir(t, adm, e.u+"reportes/compras-y-ventas?periodo=2026-10&buscar=fen")
	var r CompradoYVendido
	if c != 200 || json.Unmarshal([]byte(cuerpo), &r) != nil || len(r.Filas) != 1 || r.Filas[0].Comprado != 30 {
		t.Errorf("api: %d %s", c, cuerpo)
	}
	for i, c := range []*http.Client{ven, cont} {
		if codigo, _, _ := pedir(t, c, e.u+"reportes/compras-y-ventas"); codigo != 403 {
			t.Errorf("%d entra: %d", i, codigo)
		}
	}
}
