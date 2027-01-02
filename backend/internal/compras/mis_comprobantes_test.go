package compras

import (
	"context"
	"testing"
)

// El archivo de Mis Comprobantes recibidos (con el título de ARCA arriba)
// contra lo cargado: una coincide, una con otro total, una falta cargar acá
// y una cargada acá que ARCA no tiene.
func TestCruzarMisComprobantes(t *testing.T) {
	e := armar(t)
	factura := func(pv, numero int, total float64) {
		e.exec(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, neto, iva21, iva105, iva27, percepciones, total, fecha_emision, fecha_vencimiento)
			values ($1, 'factura_a', $2, $3, $4 / 1.21, $4 - $4 / 1.21, 0, 0, 0, $4, '2026-10-10', '2026-11-10')`, e.proveedor, pv, numero, total)
	}
	factura(4, 8812, 121000)
	factura(4, 8813, 60500)
	factura(4, 9000, 12100) // no está en ARCA

	csv := "Mis Comprobantes Recibidos - CUIT 30712345674\n" +
		"Fecha;Tipo;Punto de Venta;Número Desde;Número Hasta;Cód. Autorización;Tipo Doc. Emisor;Nro. Doc. Emisor;Denominación Emisor;Imp. Total\n" +
		"10/10/2026;1 - Factura A;4;8812;8812;76000000000001;80;30123456789;MADERAS DEL SUR SA;121.000,00\n" +
		"10/10/2026;1 - Factura A;00004;00008813;00008813;76000000000002;80;30123456789;MADERAS DEL SUR SA;65.000,00\n" +
		"12/10/2026;1 - Factura A;4;8814;8814;76000000000003;80;30123456789;MADERAS DEL SUR SA;24.200,00\n" +
		"12/10/2026;11 - Factura C;2;15;15;76000000000004;80;20111111112;FLETES PÉREZ;8.000,00\n"
	c, err := Nuevo(e.pool, silencio).CruzarMisComprobantes(context.Background(), []byte(csv))
	if err != nil || c.Error != "" {
		t.Fatalf("cruce: %v %q", err, c.Error)
	}
	if c.Coinciden != 2 || c.Desde != "2026-10-10" || c.Hasta != "2026-10-12" {
		t.Fatalf("coinciden %d, %s a %s", c.Coinciden, c.Desde, c.Hasta)
	}
	if len(c.FaltanAca) != 2 || c.FaltanAca[1].Numero != "0004-00008814" || c.FaltanAca[1].Total != 24200 || c.FaltanAca[0].Emisor != "FLETES PÉREZ" {
		t.Fatalf("faltan acá: %+v", c.FaltanAca)
	}
	if len(c.NoEstanEnArca) != 1 || c.NoEstanEnArca[0].Numero != "0004-00009000" {
		t.Fatalf("no están en ARCA: %+v", c.NoEstanEnArca)
	}
	// Con el total de ARCA al lado (recorrido del contador, 2/1/2027).
	if len(c.DistintoTotal) != 1 || c.DistintoTotal[0].Numero != "0004-00008813" || c.DistintoTotal[0].TotalArca == nil || *c.DistintoTotal[0].TotalArca != 65000 {
		t.Fatalf("distinto total: %+v", c.DistintoTotal)
	}
	if c, _ := Nuevo(e.pool, silencio).CruzarMisComprobantes(context.Background(), []byte("Nombre;Precio\nPlaca;100\n")); c.Error == "" {
		t.Fatal("un archivo que no es de ARCA tiene que decirlo")
	}
}

// La factura del último día del archivo, cargada con hora, coincide: con
// «fecha_emision <= hasta» (la medianoche de ese día) quedaba afuera y el
// cruce la daba como «falta cargar acá» (la jornada del contador, 27/12).
func TestCruzarMisComprobantesIncluyeElUltimoDia(t *testing.T) {
	e := armar(t)
	e.exec(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, neto, iva21, iva105, iva27, percepciones, total, fecha_emision, fecha_vencimiento)
		values ($1, 'factura_a', 4, 8820, 100000, 21000, 0, 0, 0, 121000, '2026-10-12 16:35:00+00', '2026-11-12')`, e.proveedor)
	csv := "Fecha;Tipo;Punto de Venta;Número Desde;Número Hasta;Cód. Autorización;Tipo Doc. Emisor;Nro. Doc. Emisor;Denominación Emisor;Imp. Total\n" +
		"10/10/2026;1 - Factura A;4;8819;8819;76000000000001;80;30123456789;MADERAS DEL SUR SA;10.000,00\n" +
		"12/10/2026;1 - Factura A;4;8820;8820;76000000000002;80;30123456789;MADERAS DEL SUR SA;121.000,00\n"
	c, err := Nuevo(e.pool, silencio).CruzarMisComprobantes(context.Background(), []byte(csv))
	if err != nil || c.Error != "" {
		t.Fatalf("cruce: %v %q", err, c.Error)
	}
	if c.Coinciden != 1 || len(c.NoEstanEnArca) != 0 {
		t.Fatalf("coinciden %d, no están en ARCA %+v", c.Coinciden, c.NoEstanEnArca)
	}
	if len(c.FaltanAca) != 1 || c.FaltanAca[0].Numero != "0004-00008819" {
		t.Fatalf("faltan acá: %+v", c.FaltanAca)
	}
}
