package compras

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Casos de compras, proveedores y precios, 2: la lista en dólares se pasa a
// pesos con la cotización que se escribe; sin cotización no se lee; el
// perfil recuerda la moneda y la lista aplicada guarda el dólar que se usó.
func TestListaDelProveedorEnDolares(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var lista string
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`).Scan(&lista)
	_, _ = e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 25000)`, lista, e.placa)
	_, _ = e.pool.Exec(ctx, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 10, 12500)`, e.placa)

	perfil := map[string]string{"supplierId": e.proveedor, "columnaCodigo": "Código", "columnaPrecio": "Precio US$", "precioEsNeto": "on",
		"margenPorcentaje": "", "moneda": "USD"}
	if v := e.vistaPrevia(t, adm, "Código;Precio US$\nFEN18;12,50\n", perfil); v.Error == nil || !strings.Contains(*v.Error, "dólar") {
		t.Fatalf("sin cotización tenía que pedirla: %+v", v)
	}
	perfil["cotizacion"] = "1.180,50"
	v := e.vistaPrevia(t, adm, "Código;Precio US$\nFEN18;12,50\n", perfil)
	if v.Error != nil || len(v.Filas) != 1 || v.Cotizacion == nil || *v.Cotizacion != 1180.5 {
		t.Fatalf("vista: %+v", v)
	}
	f := v.Filas[0]
	// 12,50 × 1.180,50 = 14.756,25 netos; el margen de hoy (25.000 / 12.500) lo lleva a 29.512,50.
	if f.EnDolares == nil || *f.EnDolares != 12.5 || math.Abs(f.CostoNeto-14756.25) > 0.02 || f.Cambio != CambioSube ||
		math.Abs(f.PrecioSugerido-29512.5) > 0.05 {
		t.Fatalf("la fila: %+v", f)
	}
	aplicar := map[string]string{}
	for k, x := range perfil {
		aplicar[k] = x
	}
	aplicar["filas"] = fmt.Sprintf(`[{"codigo":"FEN18","variantId":%q,"costo":%v,"costoNeto":%v,"precioSugerido":%v}]`, e.placa, f.Costo, f.CostoNeto, f.PrecioSugerido)
	if c, b := pedir(t, adm, "POST", e.u+"compras/lista-proveedor/aplicar", aplicar); c != 200 || !strings.Contains(b, "1 precio actualizado") {
		t.Fatalf("aplicar: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", e.u+"proveedores/"+e.proveedor+"/perfil-lista", nil); c != 200 || !strings.Contains(b, `"moneda":"USD"`) {
		t.Errorf("el perfil no recuerda la moneda: %d %s", c, b)
	}
	if n := e.numero(t, `select cotizacion::float8 from listas_proveedor_aplicadas where supplier_id = $1`, e.proveedor); n != 1180.5 {
		t.Errorf("la lista aplicada no guardó el dólar: %v", n)
	}
	if n := e.numero(t, `select count(*)::float8 from price_history where variant_id = $1 and motivo = 'Lista de Maderas del Sur en dólares (US$ 1 = $ 1.180,5)'`, e.placa); n != 1 {
		var m string
		_ = e.pool.QueryRow(ctx, `select coalesce(max(motivo), '') from price_history`).Scan(&m)
		t.Errorf("el historial no dice el dólar: %q", m)
	}
	// La lista siguiente en pesos vuelve el perfil a pesos.
	delete(aplicar, "moneda")
	delete(aplicar, "cotizacion")
	if c, b := pedir(t, adm, "POST", e.u+"compras/lista-proveedor/aplicar", aplicar); c != 200 {
		t.Fatalf("aplicar en pesos: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", e.u+"proveedores/"+e.proveedor+"/perfil-lista", nil); c != 200 || !strings.Contains(b, `"moneda":"ARS"`) {
		t.Errorf("el perfil siguió en dólares: %s", b)
	}
}

// Casos de compras, 1: la lista que llega en PDF se copia y se pega. Cada
// renglón es código, descripción y el último número; lo que no tiene número
// no entra. Aplicar lo pegado no pisa las columnas del Excel guardadas.
func TestListaPegadaDesdeUnPdf(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var lista string
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`).Scan(&lista)
	_, _ = e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 1000)`, lista, e.tornillo)
	_, _ = e.pool.Exec(ctx, `insert into supplier_price_profiles (supplier_id, columna_codigo, columna_precio) values ($1, 'Art.', 'P. Lista')`, e.proveedor)

	pegado := "LISTA DE PRECIOS NOVIEMBRE\nCódigo   Descripción   Precio\nFEN18 Fenólico 18 mm 1,22x2,44 $ 21.344,40\nTOR\tTornillo 6x40 caja x 100\t$1.452,00\nPágina 1 de 3\n"
	v := e.vistaPrevia(t, adm, "", map[string]string{"supplierId": e.proveedor, "pegado": pegado, "margenPorcentaje": ""})
	if v.Error != nil || len(v.Filas) != 3 || v.Apareadas != 2 {
		t.Fatalf("vista: %+v", v)
	}
	if f := v.Filas[0]; f.Codigo != "FEN18" || f.Descripcion != "Fenólico 18 mm 1,22x2,44" || f.Costo != 21344.4 || f.VariantID == nil {
		t.Errorf("el fenólico: %+v", f)
	}
	if f := v.Filas[1]; f.Codigo != "TOR" || f.Descripcion != "Tornillo 6x40 caja x 100" || f.Costo != 1452 {
		t.Errorf("el tornillo: %+v", f)
	}
	// «Página 1 de 3» queda sin aparear: se ve y no toca nada.
	if f := v.Filas[2]; f.VariantID != nil || f.Codigo != "Página" {
		t.Errorf("la página: %+v", f)
	}
	aplicar := map[string]string{"supplierId": e.proveedor, "origen": "pegado", "margenPorcentaje": "",
		"filas": fmt.Sprintf(`[{"codigo":"TOR","variantId":%q,"costo":1452,"costoNeto":1200,"precioSugerido":0}]`, e.tornillo)}
	if c, b := pedir(t, adm, "POST", e.u+"compras/lista-proveedor/aplicar", aplicar); c != 200 || !strings.Contains(b, "1 costo guardado") {
		t.Fatalf("aplicar: %d %s", c, b)
	}
	var codigo, precio string
	_ = e.pool.QueryRow(ctx, `select columna_codigo, columna_precio from supplier_price_profiles where supplier_id = $1`, e.proveedor).Scan(&codigo, &precio)
	if codigo != "Art." || precio != "P. Lista" {
		t.Errorf("lo pegado pisó las columnas del Excel: %q %q", codigo, precio)
	}
	if v := e.vistaPrevia(t, adm, "", map[string]string{"supplierId": e.proveedor, "pegado": "Sin precios acá\n", "margenPorcentaje": ""}); v.Error == nil {
		t.Errorf("sin renglones tenía que avisar: %+v", v)
	}
}

// Casos de compras, 3 y 4: el código que el proveedor trae nuevo (o cambió)
// no se apareaba nunca. Se aparea una vez desde la vista previa y la
// siguiente ya lo trae; reaparearlo a otra medida no arrastra el costo; una
// medida dada de baja no se aparea; el vendedor no puede.
func TestAparearUnCodigoDelProveedor(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	ctx := context.Background()
	perfil := map[string]string{"supplierId": e.proveedor, "columnaCodigo": "Código", "columnaPrecio": "Precio", "margenPorcentaje": ""}
	if v := e.vistaPrevia(t, adm, "Código;Precio\nMS-0921;1.500\n", perfil); v.SinAparear != 1 {
		t.Fatalf("tenía que venir sin aparear: %+v", v)
	}
	u := e.u + "compras/lista-proveedor/aparear"
	if c, _ := pedir(t, ven, "POST", u, map[string]string{"supplierId": e.proveedor, "codigo": "MS-0921", "variantId": e.tornillo}); c != 403 {
		t.Errorf("el vendedor apareó: %d", c)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"supplierId": e.proveedor, "codigo": " MS-0921 ", "variantId": e.tornillo}); c != 200 ||
		!strings.Contains(b, "Tornillo · 6x40") {
		t.Fatalf("aparear: %d %s", c, b)
	}
	v := e.vistaPrevia(t, adm, "Código;Precio\nMS-0921;1.500\n", perfil)
	if v.Apareadas != 1 || v.Filas[0].VariantID == nil || *v.Filas[0].VariantID != e.tornillo {
		t.Fatalf("la vista siguiente no lo trajo: %+v", v)
	}
	// Con costo, y después el proveedor reusa el código para otra cosa.
	_, _ = e.pool.Exec(ctx, `update supplier_variant_codes set costo_neto = 1239.67, costo_at = now() where codigo = 'MS-0921'`)
	if c, b := pedir(t, adm, "POST", u, map[string]string{"supplierId": e.proveedor, "codigo": "MS-0921", "variantId": e.placa}); c != 200 {
		t.Fatalf("reaparear: %d %s", c, b)
	}
	if n := e.numero(t, `select count(*)::float8 from supplier_variant_codes where codigo = 'MS-0921' and variant_id = $1 and costo_neto is null`, e.placa); n != 1 {
		t.Errorf("el costo del tornillo quedó en la placa")
	}
	if n := e.numero(t, `select count(*)::float8 from audit_log where descripcion like '%antes era Tornillo%'`); n != 1 {
		t.Errorf("la bitácora no dice qué era antes")
	}
	_, _ = e.pool.Exec(ctx, `update product_variants set active = false where id = $1`, e.tornillo)
	if c, b := pedir(t, adm, "POST", u, map[string]string{"supplierId": e.proveedor, "codigo": "OTRO", "variantId": e.tornillo}); c != 422 || !strings.Contains(b, "dado de baja") {
		t.Errorf("apareó una medida dada de baja: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"supplierId": e.proveedor, "codigo": "  ", "variantId": e.placa}); c != 422 {
		t.Errorf("sin código: %d %s", c, b)
	}
}

// Casos de compras, 5: dos proveedores traen lo mismo. «Armar órdenes»
// agrupa por el habitual (el de la última compra) y avisa cuando otro lo
// tiene más barato en su última lista; una diferencia de menos del 1 %, no.
func TestReponerAvisaQuienLoTieneMasBarato(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	otro := e.id(t, `insert into suppliers (nombre) values ('Aglomerados Norte') returning id`)
	baja := e.id(t, `insert into suppliers (nombre, estado) values ('Cerró', 'inactivo') returning id`)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty, min_qty) values ($1, $2, 2, 10), ($3, $2, 1, 10)`, e.placa, e.central, e.tornillo)
	ayer := time.Now().Add(-24 * time.Hour)
	e.exec(t, `insert into supplier_variant_codes (supplier_id, variant_id, codigo, costo_neto, costo_at, created_at) values
		($1, $2, 'N-FEN', 15000, $4, $5), ($3, $2, 'X', 9000, $4, $5),
		($6, $2, 'FEN18', 17640, $4, $4),
		($1, $7, 'N-TOR', 99.5, $4, $5), ($6, $7, 'TOR', 100, $4, $4)`,
		otro, e.placa, baja, ayer, ayer.Add(-time.Hour), e.proveedor, e.tornillo)
	grupos, err := Nuevo(e.pool, silencio).ParaReponer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(grupos) != 1 || grupos[0].ProveedorID == nil || *grupos[0].ProveedorID != e.proveedor || len(grupos[0].Renglones) != 2 {
		t.Fatalf("grupos: %+v", grupos)
	}
	for _, r := range grupos[0].Renglones {
		switch r.VariantID {
		case e.placa:
			// El que cerró (9.000) no cuenta.
			if r.Costo == nil || *r.Costo != 17640 || r.MasBarato == nil || r.MasBarato.ProveedorID != otro || r.MasBarato.Costo != 15000 ||
				r.MasBarato.Proveedor != "Aglomerados Norte" {
				t.Errorf("la placa: %+v %+v", r, r.MasBarato)
			}
		case e.tornillo:
			if r.MasBarato != nil {
				t.Errorf("menos del 1 %% no es más barato: %+v", r.MasBarato)
			}
		}
	}
	if c, b := pedir(t, adm, "GET", e.u+"compras/para-reponer", nil); c != 200 || !strings.Contains(b, `"masBarato":{"proveedorId":"`+otro) {
		t.Errorf("api: %d %s", c, b)
	}
	_ = http.MethodGet
}

// Casos de compras, 6: el proveedor lista la caja de 100 tornillos y se
// venden sueltos. Apareado con «trae 100», el costo y el precio sugerido de
// la vista previa son los de un tornillo, y el margen se mantiene.
func TestLaCajaDeCienSeVendeSuelta(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var lista string
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`).Scan(&lista)
	_, _ = e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 250)`, lista, e.tornillo)
	_, _ = e.pool.Exec(ctx, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 500, 100)`, e.tornillo)
	u := e.u + "compras/lista-proveedor/aparear"
	if c, b := pedir(t, adm, "POST", u, map[string]any{"supplierId": e.proveedor, "codigo": "CAJA-TOR", "variantId": e.tornillo, "unidades": -2}); c != 422 {
		t.Errorf("unidades negativas: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]any{"supplierId": e.proveedor, "codigo": "CAJA-TOR", "variantId": e.tornillo, "unidades": 100}); c != 200 {
		t.Fatalf("aparear: %d %s", c, b)
	}
	perfil := map[string]string{"supplierId": e.proveedor, "columnaCodigo": "Código", "columnaPrecio": "Precio", "precioEsNeto": "on", "margenPorcentaje": ""}
	v := e.vistaPrevia(t, adm, "Código;Precio\nCAJA-TOR;12.000\n", perfil)
	if len(v.Filas) != 1 || v.Filas[0].VariantID == nil {
		t.Fatalf("vista: %+v", v)
	}
	f := v.Filas[0]
	// La caja a 12.000 netos es el tornillo a 120; con el margen de hoy (250 / 100), 300.
	if f.Unidades != 100 || math.Abs(f.CostoNeto-120) > 0.01 || math.Abs(f.PrecioSugerido-300) > 0.01 || f.Cambio != CambioSube {
		t.Errorf("la fila: %+v", f)
	}
	if n := e.numero(t, `select count(*)::float8 from audit_log where descripcion like '%(trae 100)%'`); n != 1 {
		t.Errorf("la bitácora no dice cuántas trae")
	}
}

// Casos de compras, 7: la ficha del producto dice a cuánto se compró y a
// quién, y qué pide hoy cada proveedor activo (el más barato primero). El
// vendedor no ve costos.
func TestLasComprasDelProducto(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	otro := e.id(t, `insert into suppliers (nombre) values ('Aglomerados Norte') returning id`)
	e.recepcionConfirmada(t, adm, "R-1", 10, 15000)
	e.recepcionConfirmada(t, adm, "R-2", 5, 16200)
	ayer := time.Now().Add(-24 * time.Hour)
	e.exec(t, `insert into supplier_variant_codes (supplier_id, variant_id, codigo, costo_neto, costo_at) values
		($1, $3, 'FEN18', 17640, $4), ($2, $3, 'N-FEN', 16900, $4), ($2, $3, 'N-FEN-VIEJO', 12000, $4::timestamptz - interval '90 days')`,
		e.proveedor, otro, e.placa, ayer)
	producto := e.id(t, `select product_id::text from product_variants where id = $1`, e.placa)
	v, err := Nuevo(e.pool, silencio).ComprasDe(context.Background(), producto)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Ultimas) != 2 || v.Ultimas[0].Costo != 16200 || v.Ultimas[0].Cantidad != 5 || v.Ultimas[0].Proveedor != "Maderas del Sur" {
		t.Errorf("últimas: %+v", v.Ultimas)
	}
	// Una fila por proveedor (la de su última lista), la más barata primero.
	if len(v.Listas) != 2 || v.Listas[0].Proveedor != "Aglomerados Norte" || v.Listas[0].Costo != 16900 || v.Listas[1].Costo != 17640 {
		t.Errorf("listas: %+v", v.Listas)
	}
	if c, _ := pedir(t, ven, "GET", e.u+"compras/producto/"+producto, nil); c != 403 {
		t.Errorf("el vendedor ve costos: %d", c)
	}
	if c, b := pedir(t, adm, "GET", e.u+"compras/producto/"+producto, nil); c != 200 || !strings.Contains(b, `"proveedor":"Aglomerados Norte"`) {
		t.Errorf("api: %d %s", c, b)
	}
}

// Casos de compras, 14: un pago partido en dos e-Cheqs propios, a 30 y a 60
// días. Cada uno nace entregado con su fecha (lo que lee «A cubrir» de
// Cheques y del inicio) y el pago dice los dos.
func TestPagoConDosEcheqsA30Y60(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	hoy := time.Now().UTC()
	a30, a60 := hoy.AddDate(0, 0, 30).Format("2006-01-02T15:04:05.000Z"), hoy.AddDate(0, 0, 60).Format("2006-01-02T15:04:05.000Z")
	c, b := pedir(t, adm, "POST", e.u+"compras/pagos", map[string]any{"supplierId": e.proveedor, "total": 200000, "medio": "echeq", "retenciones": []any{},
		"partes": []any{
			map[string]any{"medio": "echeq", "importe": 100000, "cheque": map[string]any{"tipo": "echeq", "numero": "77000001", "fechaPago": a30}},
			map[string]any{"medio": "echeq", "importe": 100000, "cheque": map[string]any{"tipo": "echeq", "numero": "77000002", "fechaPago": a60}},
		}})
	if c != 200 {
		t.Fatalf("pago: %d %s", c, b)
	}
	if n := e.numero(t, `select count(*)::float8 from cheques where sentido = 'entregado' and estado = 'entregado' and tipo = 'echeq'
		and importe = 100000 and fecha_pago::date in ($1::date, $2::date)`, a30[:10], a60[:10]); n != 2 {
		t.Errorf("los dos e-Cheqs con su fecha: %v", n)
	}
	if n := e.numero(t, `select count(*)::float8 from supplier_payment_parts where medio = 'echeq' and cheque_id is not null`); n != 2 {
		t.Errorf("las dos partes: %v", n)
	}
}

// Casos de compras, 18: no se da de baja al proveedor con una orden sin
// recibir o un remito sin factura (después no había dónde cargar la
// factura); dado de baja, se lo vuelve a activar.
func TestBajaYAltaDelProveedor(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	baja := e.u + "proveedores/" + e.proveedor + "/baja"
	orden := e.ordenEnviada(t, adm)
	if c, b := pedir(t, adm, "POST", baja, nil); c != 422 || !strings.Contains(b, "1 orden sin recibir") {
		t.Fatalf("con la orden abierta: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/anular", map[string]string{"motivo": "No la manda más"}); c != 200 {
		t.Fatalf("anular la orden: %d %s", c, b)
	}
	e.recepcionConfirmada(t, adm, "R-0001-00000123", 10, 1000)
	if c, b := pedir(t, adm, "POST", baja, nil); c != 422 || !strings.Contains(b, "1 remito sin factura") {
		t.Fatalf("con el remito sin factura: %d %s", c, b)
	}
	e.exec(t, `update goods_receipts set estado = 'anulada' where supplier_id = $1`, e.proveedor)
	if c, b := pedir(t, adm, "POST", baja, nil); c != 200 || !strings.Contains(b, "quedó inactivo") {
		t.Fatalf("baja: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", e.u+"compras/proveedores-activos", nil); c != 200 || strings.Contains(b, e.proveedor) {
		t.Errorf("sigue en los selectores: %s", b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"proveedores/"+e.proveedor+"/reactivar", nil); c != 200 || !strings.Contains(b, "activo otra vez") {
		t.Fatalf("reactivar: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", e.u+"compras/proveedores-activos", nil); c != 200 || !strings.Contains(b, e.proveedor) {
		t.Errorf("no volvió a los selectores: %s", b)
	}
	if n := e.numero(t, `select count(*)::float8 from audit_log where descripcion = 'Volvió a activar a Maderas del Sur'`); n != 1 {
		t.Errorf("sin bitácora")
	}
}
