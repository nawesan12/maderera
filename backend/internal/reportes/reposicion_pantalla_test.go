package reportes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"mjbj/internal/plataforma"
)

// reposicionPedida pide la pantalla de Reposición por HTTP y devuelve el
// reporte entero que la arma, comprobando que lo que viajó es su parte
// (PantallaReposicion): las pruebas de la cuenta miran las filas de todas
// las medidas, y la pantalla solo trae las que muestra.
func reposicionPedida(t *testing.T, e *entorno, c *http.Client, consulta string) (ReporteDeReposicion, string) {
	t.Helper()
	_, b, _ := pedir(t, c, e.u+"reportes/reposicion?"+consulta)
	q, _ := url.ParseQuery(consulta)
	numero := func(k string) float64 { n, _ := strconv.ParseFloat(q.Get(k), 64); return n }
	rep, err := e.s.Reposicion(context.Background(), OpcionesDeReposicion{DiasDelPeriodo: LeerDias(numero("dias")),
		CoberturaObjetivo: LeerObjetivo(numero("objetivo")), Categoria: q.Get("cat"), Rubro: q.Get("rubro"), Sucursal: q.Get("sucursal")})
	if err != nil {
		t.Fatal(err)
	}
	quiero, _ := json.Marshal(plataforma.SinNulos(PantallaReposicion(rep, "", 30, 0)))
	var vino, esperado any
	_ = json.Unmarshal([]byte(b), &vino)
	_ = json.Unmarshal(quiero, &esperado)
	if !reflect.DeepEqual(vino, esperado) {
		t.Fatalf("la pantalla no es la parte del reporte:\n%s\n%s", b, quiero)
	}
	todo, _ := json.Marshal(rep)
	return rep, string(todo)
}

func TestPantallaReposicion(t *testing.T) {
	prov := func(s string) *string { return &s }
	sku := "FEN-18"
	filas := []FilaDeReposicion{
		{StockDeVariante: StockDeVariante{VariantID: "a", Producto: "Fenólico", Medida: "18 mm", Sku: &sku, ProveedorID: prov("p1"), Proveedor: prov("Placas")}, Sugerido: 5},
		{StockDeVariante: StockDeVariante{VariantID: "b", Producto: "Tornillo", Medida: "6x1", ProveedorID: prov("p2"), Proveedor: prov("Bulones")}, Sugerido: 3},
		{StockDeVariante: StockDeVariante{VariantID: "c", Producto: "Bisagra", Medida: "35"}, Sugerido: 2},
		{StockDeVariante: StockDeVariante{VariantID: "d", Producto: "Tornillo", Medida: "8x2", ProveedorID: prov("p2"), Proveedor: prov("Bulones")}, Sugerido: 1},
		{StockDeVariante: StockDeVariante{VariantID: "e", Producto: "MDF", Medida: "15 mm"}, TrasladoACentral: 4},
		{StockDeVariante: StockDeVariante{VariantID: "f", Producto: "Pino", Medida: "2x4"}, Vendido: 10},
		{StockDeVariante: StockDeVariante{VariantID: "g", Producto: "Fenolico", Medida: "12 mm"}},
	}
	r := ReporteDeReposicion{Filas: filas, PorCategoria: []VendidoPorCategoria{{"Maderas", 1}}, DiasDelPeriodo: 30, CoberturaObjetivo: 30}

	p := PantallaReposicion(r, "", 2, 2)
	if p.ParaComprar.Total != 5 || len(p.ParaComprar.Filas) != 2 || p.ParaComprar.Filas[0].VariantID != "c" {
		t.Errorf("para comprar, segunda página: %+v", p.ParaComprar)
	}
	if p.SeMueven.Total != 1 || p.SinVentas.Total != 1 || len(p.SinVentas.Filas) != 0 {
		t.Errorf("se mueven %+v, sin ventas %+v", p.SeMueven, p.SinVentas)
	}
	// La de más medidas primero, la sin proveedor al final; el traslado no
	// es una compra.
	if len(p.Ordenes) != 3 || *p.Ordenes[0].Proveedor != "Bulones" || p.Ordenes[0].Cantidad != 2 ||
		p.Ordenes[2].ProveedorID != nil || p.Ordenes[2].Cantidad != 1 || p.Ordenes[0].Sugeridos[1] != (SugeridoDeOrden{"d", 1}) {
		t.Errorf("órdenes: %+v", p.Ordenes)
	}

	// Sin tildes, en el producto, la medida o el código; buscando, lo que no
	// se vendió también viene.
	b := PantallaReposicion(r, "fenolico", 30, 0)
	if b.ParaComprar.Total != 1 || b.SinVentas.Total != 1 || len(b.SinVentas.Filas) != 1 || b.SinVentas.Filas[0].VariantID != "g" {
		t.Errorf("buscando: %+v / %+v", b.ParaComprar, b.SinVentas)
	}
	if c := PantallaReposicion(r, "fen-18", 30, 0); c.ParaComprar.Total != 1 || c.SinVentas.Total != 0 {
		t.Errorf("por código: %+v", c.ParaComprar)
	}
	if len(b.PorCategoria) != 1 {
		t.Errorf("el gráfico es del período entero: %+v", b.PorCategoria)
	}
	if f := PantallaReposicion(r, "", 30, 99); len(f.ParaComprar.Filas) != 0 || f.ParaComprar.Total != 5 {
		t.Errorf("más allá del final: %+v", f.ParaComprar)
	}
}
