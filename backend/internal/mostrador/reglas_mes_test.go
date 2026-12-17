package mostrador

import (
	"context"
	"testing"

	"mjbj/internal/fraccion"
	"mjbj/internal/jsmath"
	"mjbj/internal/reglas"
	"mjbj/internal/sqlc"
	"mjbj/internal/zodjs"
)

// El corte chico del mostrador con la regla de la calculadora (auditoría del
// 17/12/2026): tres piezas chicas ya no se llevan el material de regalo. Se
// compra la fracción más chica que alcanza (cortes.ArmarCompra), con su
// presentación y su parte del stock, y todas las pasadas, sea cual sea la
// regla vieja corte_chico_material (H019).
func TestElCorteChicoYSuMaterial(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	if _, err := e.pool.Exec(ctx, `insert into cutting_rates (material, precio_por_pasada, precio_por_metro_canto, activo)
		values ('Placas', 2500, 900, true)`); err != nil {
		t.Fatal(err)
	}
	// El fenólico de prueba se vende en mitad y en cuartos, con la media al 62,5 %.
	if _, err := e.pool.Exec(ctx, `update products set fracciones = '{1/2,1/4}', precio_media_pct = 62.5
		where id = (select product_id from product_variants where id = $1)`, e.placa); err != nil {
		t.Fatal(err)
	}
	pieza := map[string]any{"largoMm": 600, "anchoMm": 300, "cantidad": 3, "respetaVeta": 0, "cantoLargo": 0, "cantoAncho": 0, "etiqueta": nil, "aclaracion": nil}
	corte := map[string]any{
		"variantId": e.placa, "materialDescripcion": "Fenólico 18 mm", "placaLargoMm": 2440, "placaAnchoMm": 1220,
		"mitad": nil, "placas": 1, "pasadas": 0, "acomodoManual": nil, "cantoDescripcion": nil, "piezas": []any{pieza},
	}
	cobro, _ := e.svc.planoDelCorte(ctx, *leerCorte(zodjs.Raiz(aJSON(t, corte))))
	if cobro.Placas != 0 || len(cobro.Fracciones) != 1 || cobro.Pasadas == 0 {
		t.Fatalf("el despiece no sale de una fracción: %+v", cobro)
	}
	var pres string
	for p := range cobro.Fracciones {
		pres = p
	}
	// El precio de la fracción es la misma cuenta que la calculadora.
	precio := fraccion.Precio(45000.5, fraccion.Parte(&pres), 62.5)
	fraccionDeLaPlaca := map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1,
		"precioUnitario": precio, "presentacion": pres}
	pasadas := map[string]any{"variantId": nil, "descripcion": "Corte a medida · 3 piezas", "unidad": "pasada", "cantidad": cobro.Pasadas, "precioUnitario": 2500}
	vender := func(lineas ...map[string]any) (int, map[string]any, string) {
		v := e.venta("transferencia", lineas...)
		v["corte"] = corte
		return pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v)
	}
	noCierra := "El corte de Fenólico 18 mm no cierra con su plano. Tocá «Corregir» en el corte y guardalo."

	// Solo las pasadas, la placa entera o la fracción equivocada: no cierra.
	for _, regla := range []string{"sin_cargo", "cobrar"} {
		if err := reglas.Fijar(ctx, e.pool, reglas.CorteChicoMaterial, regla); err != nil {
			t.Fatal(err)
		}
		if _, m, b := vender(pasadas); m["error"] != noCierra {
			t.Fatalf("%s, sin el material: %s", regla, b)
		}
		if _, m, b := vender(e.lineaPlaca(1), pasadas); m["error"] != noCierra {
			t.Fatalf("%s, con la entera: %s", regla, b)
		}
	}
	otra := map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1,
		"precioUnitario": precio, "presentacion": "1/3-largo"}
	if _, m, b := vender(otra, pasadas); m["error"] != noCierra {
		t.Fatalf("con otra fracción: %s", b)
	}

	// La fracción y todas las pasadas: pasa, y descuenta su parte del stock.
	antes := e.num(t, `select qty::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, e.central)
	st, m, b := vender(fraccionDeLaPlaca, pasadas)
	if st != 200 || m["ok"] != true {
		t.Fatalf("con la fracción: %d %s", st, b)
	}
	if s := e.txt(t, `select string_agg(coalesce(presentacion, '-') || ' ' || precio_unitario::text, ', ' order by orden)
		from order_items where order_id = $1 and variant_id is not null`, m["orderId"]); s != pres+" "+jsmath.Fijo2(precio) {
		t.Errorf("renglón del material: %s", s)
	}
	if f := e.num(t, `select stock_por_unidad::float8 from order_items where order_id = $1 and variant_id is not null`, m["orderId"]); f != fraccion.Parte(&pres) {
		t.Errorf("stock por unidad: %v", f)
	}
	if d := e.num(t, `select qty::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, e.central); d != antes-fraccion.Parte(&pres) {
		t.Errorf("stock: antes %v, después %v", antes, d)
	}
	// El taller sabe qué se vendió de la placa (coherencia del 17/12/2026):
	// el corte guarda la fracción de cada placa del plano.
	clave := e.txt(t, `select array_to_string(fracciones, ',') from cutting_orders where order_id = $1`, m["orderId"])
	if p := fraccion.DeClave(clave); p == nil || *p != pres {
		t.Errorf("fracciones del corte: %q (se vendió %s)", clave, pres)
	}
}
