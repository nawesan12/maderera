package mostrador

import (
	"context"
	"testing"
)

// La jornada del vendedor (27/12): el buscador decía «sin stock acá» y no si
// había en la otra sucursal. Dice cuánto hay disponible en cada otra, solo
// donde hay, sin lo reservado.
func TestBuscarDiceLoDeLaOtraSucursal(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `insert into inventory (variant_id, branch_id, qty, reservado) values ($1, $2, 12, 2)`, e.placa, e.otra); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Buscar(ctx, "fenolico", e.central, nil)
	if err != nil || len(r) == 0 || r[0].VariantID != e.placa {
		t.Fatalf("fenólico: %+v %v", r, err)
	}
	if len(r[0].EnOtras) != 1 || r[0].EnOtras[0].Sucursal != "Aserradero" || r[0].EnOtras[0].Disponible != 10 {
		t.Fatalf("en la otra: %+v", r[0].EnOtras)
	}
	// El tornillo no está en la otra: lista vacía, no nula.
	r, err = e.svc.Buscar(ctx, "tornillo", e.central, nil)
	if err != nil || len(r) == 0 || r[0].EnOtras == nil || len(r[0].EnOtras) != 0 {
		t.Fatalf("tornillo: %+v %v", r, err)
	}
}
