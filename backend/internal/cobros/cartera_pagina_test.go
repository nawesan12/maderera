package cobros

import (
	"context"
	"testing"
)

// La pantalla abre sin los quietos (depositados o endosados con la fecha de
// pago de hace más de 90 días), que van de a páginas; la búsqueda y el mes
// buscan en toda la cartera, viva o terminada, y la planilla baja un mes.
func TestQuietosBusquedaYMes(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	if _, err := b.pool.Exec(ctx, `insert into cheques (sentido, numero, banco, librador, fecha_pago, importe, estado, customer_id) values
		('recibido', '30000001', 'Nación', null, now() - interval '200 days', 10, 'depositado', null),
		('recibido', '30000002', 'Galicia', null, now() - interval '200 days', 20, 'cartera', null),
		('recibido', '30000003', 'Nación', null, now() - interval '10 days', 30, 'depositado', null),
		('recibido', '30000004', 'Macro', 'Ruiz', '2026-03-15 12:00-03', 40, 'acreditado', $1),
		('recibido', '30000005', 'Macro', null, '2026-03-31 23:30-03', 50, 'entregado', null),
		('recibido', '30000006', 'Macro', null, '2026-04-01 00:30-03', 60, 'acreditado', null)`, b.cliente); err != nil {
		t.Fatal(err)
	}
	numeros := func(cs []ChequeListado) map[string]bool {
		m := map[string]bool{}
		for _, c := range cs {
			m[c.Numero] = true
		}
		return m
	}
	alDia, err := Cheques(ctx, b.pool, "al-dia", "")
	if err != nil {
		t.Fatal(err)
	}
	if n := numeros(alDia); n["30000001"] || !n["30000002"] || !n["30000003"] || n["30000005"] {
		t.Errorf("al día: %v", n)
	}
	quietos, total, suma, err := BuscarCheques(ctx, b.pool, FiltroDeCheques{Grupo: "quietos"})
	if err != nil {
		t.Fatal(err)
	}
	if n := numeros(quietos); total != 2 || suma != 60 || !n["30000001"] || !n["30000005"] {
		t.Errorf("quietos: %d %v %v", total, suma, n)
	}
	// Por el cliente (nombre o razón social), sin tildes, en vivos y terminados.
	if cs, total, _, _ := BuscarCheques(ctx, b.pool, FiltroDeCheques{Grupo: "todos", Busqueda: "perez srl"}); total != 1 || cs[0].Numero != "30000004" {
		t.Errorf("por cliente: %d %v", total, numeros(cs))
	}
	if _, total, _, _ := BuscarCheques(ctx, b.pool, FiltroDeCheques{Grupo: "todos", Busqueda: "nacion"}); total != 2 {
		t.Errorf("por banco: %d", total)
	}
	// El mes es el argentino: el de las 23:30 del 31/3 es de marzo, el de
	// las 0:30 del 1/4, de abril.
	cs, total, _, err := BuscarCheques(ctx, b.pool, FiltroDeCheques{Grupo: "todos", Mes: "2026-03"})
	if err != nil {
		t.Fatal(err)
	}
	if n := numeros(cs); total != 2 || !n["30000004"] || !n["30000005"] {
		t.Errorf("marzo: %d %v", total, n)
	}
	if _, total, _, _ := BuscarCheques(ctx, b.pool, FiltroDeCheques{Grupo: "terminados", Mes: "2026-04"}); total != 1 {
		t.Errorf("terminados de abril: %d", total)
	}
	planilla, err := PlanillaFiltrada(ctx, b.pool, "2026-03", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(planilla) != 2 {
		t.Errorf("planilla de marzo: %v", numeros(planilla))
	}
	if todo, _ := PlanillaFiltrada(ctx, b.pool, "", false); len(todo) != 6 {
		t.Errorf("planilla entera: %d", len(todo))
	}
}
