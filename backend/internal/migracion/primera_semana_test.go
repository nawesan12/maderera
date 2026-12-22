package migracion

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/formato"
	"mjbj/internal/sqlc"
)

// Casos de la primera semana, 3: ISIS exporta las existencias con tres
// decimales («2,500» metros de zócalo) y cada valor, leído solo, era mil veces
// más grande. La columna entera decide, y el lote lee lo mismo que la vista
// previa aunque sus 200 filas solo traigan «1,500».
func TestNumerosConComaSeLeenPorColumna(t *testing.T) {
	def := definicion(t, "stock")
	criolla := [][]string{{"Z-1", "Casa Central", "2,500"}, {"Z-2", "Casa Central", "10,75"}, {"Z-3", "Casa Central", "1.200"}, {"Z-4", "Casa Central", "1,500"}}
	a := Analizar(def, "existencias.csv", []byte("Artículo;Depósito;Existencia\r\nZ-1;Casa Central;2,500\r\nZ-2;Casa Central;10,75\r\nZ-3;Casa Central;1.200\r\nZ-4;Casa Central;1,500\r\n"))
	if a.Error != "" || a.Mapeo[PrefijoComa+"2"] != 1 || a.Mapeo[PrefijoComa+"0"] != 0 {
		t.Fatalf("analizar: %q %v", a.Error, a.Mapeo)
	}
	got := []string{}
	for _, f := range NormalizarFilas(def, a.Mapeo, a.Filas) {
		got = append(got, f.Datos["cantidad"])
	}
	if strings.Join(got, " ") != "2.50 10.75 1200.00 1.50" {
		t.Errorf("columna criolla: %v", got)
	}

	// Un lote que solo trae la fila ambigua lee lo que dijo el archivo entero.
	lote := NormalizarFilas(def, a.Mapeo, criolla[3:])
	if lote[0].Datos["cantidad"] != "1.50" {
		t.Errorf("el lote leyó %s", lote[0].Datos["cantidad"])
	}

	// La columna con punto decimal: «1,500» son mil quinientos.
	yanqui := [][]string{{"Z-1", "Casa Central", "1,500.25"}, {"Z-2", "Casa Central", "1,500"}}
	m := Mapeo{"sku": 0, "sucursal": 1, "cantidad": 2}
	got = got[:0]
	for _, f := range NormalizarFilas(def, m, yanqui) {
		got = append(got, f.Datos["cantidad"])
	}
	if strings.Join(got, " ") != "1500.25 1500.00" {
		t.Errorf("columna con punto: %v", got)
	}
	// Sin nada que lo distinga, como antes: miles.
	if f := NormalizarFilas(def, m, [][]string{{"Z-1", "Casa Central", "1,500"}}); f[0].Datos["cantidad"] != "1500.00" {
		t.Errorf("solo «1,500»: %s", f[0].Datos["cantidad"])
	}
}

// Casos de la primera semana, 2: el mismo cliente dos veces en el archivo.
func TestFilasRepetidasAvisan(t *testing.T) {
	clientes := NormalizarFilas(definicion(t, "clientes"), Mapeo{"codigo": 0, "nombre": 1, "cuit": 2}, [][]string{
		{"00012", "Pérez Juan", "20-12345678-6"},
		{"00012", "Perez Juan Carlos", "20-12345678-6"},
		{"00450", "Juan Pérez", "20123456786"},
		{"00451", "Otra", ""},
	})
	if a := strings.Join(clientes[1].Avisos, "|"); a != "El código 00012 ya está en la línea 2: la ficha queda con los datos de esta línea." {
		t.Errorf("código repetido: %q", a)
	}
	if a := strings.Join(clientes[2].Avisos, "|"); !strings.Contains(a, "El CUIT 20123456786 ya está en la línea 3: se toma como el mismo cliente") {
		t.Errorf("CUIT repetido con otro código: %q", a)
	}
	if len(clientes[0].Avisos) != 0 || len(clientes[3].Avisos) != 0 {
		t.Errorf("avisos de más: %v %v", clientes[0].Avisos, clientes[3].Avisos)
	}

	stock := NormalizarFilas(definicion(t, "stock"), Mapeo{"sku": 0, "sucursal": 1, "cantidad": 2}, [][]string{
		{"Z-1", "Casa Central", "3"}, {"Z-1", "Aserradero", "4"}, {"Z-1", "casa central", "5"},
	})
	if len(stock[1].Avisos) != 0 || !strings.Contains(strings.Join(stock[2].Avisos, ""), "queda la existencia de esta línea, no se suman") {
		t.Errorf("stock repetido: %v %v", stock[1].Avisos, stock[2].Avisos)
	}

	saldos := NormalizarFilas(definicion(t, "saldos"), Mapeo{"codigo": 0, "saldo": 1}, [][]string{{"C-1", "100"}, {"C-1", "200"}})
	if !strings.Contains(strings.Join(saldos[1].Avisos, ""), "juntalos en una línea por cliente") {
		t.Errorf("saldo repetido: %v", saldos[1].Avisos)
	}
}

// Casos de la primera semana, 13: el saldo de un cliente entró mal. Volver a
// subir el archivo corregido deja la diferencia, el mismo archivo otra vez no
// cambia nada, la vista previa lo dice antes y el informe cuadra.
func TestElSaldoMalMigradoSeCorrigeVolviendoASubir(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/admin/migracion/"
	migrar(t, e, adm, "clientes", "c.csv", []byte("Código;Nombre\r\nC-1;Sim Juan\r\nC-2;Sim Ana\r\n"))

	saldo := func(codigo string) (string, int) {
		t.Helper()
		var s string
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT coalesce(sum(m.monto), 0)::text, count(*)::int FROM account_movements m
			JOIN customers c ON c.id = m.customer_id WHERE c.codigo_legacy = $1`, codigo).Scan(&s, &n); err != nil {
			t.Fatal(err)
		}
		return s, n
	}

	tot, _, _ := migrar(t, e, adm, "saldos", "s.csv", []byte("Código;Saldo\r\nC-1;10.000,00\r\nC-2;500\r\n"))
	if tot.creados != 2 {
		t.Fatalf("primera: %+v", tot)
	}

	// El de Juan era 12.000. La vista previa dice qué cambia antes de tocar.
	corregido := []byte("Código;Saldo\r\nC-1;12.000,00\r\nC-2;500\r\n")
	var a ArchivoAnalizado
	if s := subir(t, adm, u+"analizar", "saldos", "s.csv", corregido, &a); s != 200 || a.Error != "" {
		t.Fatalf("analizar: %d %q", s, a.Error)
	}
	var v VistaPrevia
	if s := pedir(t, adm, "POST", u+"previa", map[string]any{"entidad": "saldos", "mapeo": a.Mapeo, "filas": a.Filas}, &v); s != 200 || v.Muestra == nil {
		t.Fatalf("previa: %d %+v", s, v)
	}
	var cambios []string
	for _, f := range *v.Muestra {
		cambios = append(cambios, f.Cambios...)
	}
	if strings.Join(cambios, "|") != "Saldo inicial: "+formato.Moneda(10000)+" → "+formato.Moneda(12000) || v.Actualizan == nil || *v.Actualizan != 2 {
		t.Errorf("la vista previa: %v %v", cambios, v.Actualizan)
	}

	tot, _, controles := migrar(t, e, adm, "saldos", "s.csv", corregido)
	if tot.creados != 0 || tot.actualizados != 1 || tot.omitidos != 1 {
		t.Errorf("corrección: %+v", tot)
	}
	if s, n := saldo("C-1"); s != "12000.00" || n != 2 {
		t.Errorf("Juan quedó en %s con %d movimientos", s, n)
	}
	var detalle string
	_ = e.pool.QueryRow(ctx, `SELECT detalle FROM account_movements ORDER BY created_at DESC, id LIMIT 1`).Scan(&detalle)
	if !strings.HasPrefix(detalle, "Corrección del saldo inicial migrado: era ") {
		t.Errorf("detalle: %q", detalle)
	}
	if len(controles) != 2 || !controles[0].Ok || !controles[1].Ok || controles[1].EnElSistema != "2" {
		t.Errorf("informe: %+v", controles)
	}

	// El mismo archivo otra vez no cambia nada.
	antes := foto(t, e.pool)
	if tot, _, _ := migrar(t, e, adm, "saldos", "s.csv", corregido); tot.creados != 0 || tot.actualizados != 0 {
		t.Errorf("tercera: %+v", tot)
	}
	if despues := foto(t, e.pool); despues != antes {
		t.Errorf("repetir cambió la base")
	}
	var estado Estado
	if s := pedir(t, adm, "GET", u+"estado", nil, &estado); s != 200 || estado.SaldosMigrados != 2 {
		t.Errorf("estado: %+v", estado)
	}

	// Ana ya compró en el sistema nuevo: la vista previa avisa que este
	// archivo no ve esa venta.
	if _, err := e.pool.Exec(ctx, `INSERT INTO account_movements (customer_id, tipo, monto, detalle)
		SELECT id, 'ajuste', 300, 'Venta' FROM customers WHERE codigo_legacy = 'C-2'`); err != nil {
		t.Fatal(err)
	}
	if s := pedir(t, adm, "POST", u+"previa", map[string]any{"entidad": "saldos", "mapeo": a.Mapeo, "filas": a.Filas}, &v); s != 200 {
		t.Fatalf("previa: %d", s)
	}
	avisos := ""
	for _, f := range *v.Muestra {
		avisos += strings.Join(f.Avisos, "|")
	}
	if !strings.Contains(avisos, "ya tiene movimientos en el sistema nuevo") {
		t.Errorf("sin el aviso de la doble carga: %q", avisos)
	}
}

// Casos de la primera semana, 14: volver a subir los proveedores con otra
// exportación (sin el correo ni la condición) los dejaba sin correo y en
// responsable inscripto; el saldo inicial no se podía corregir.
func TestProveedoresReMigrarNoBorraYCorrigeElSaldo(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ctx := context.Background()
	migrar(t, e, adm, "proveedores", "p.csv", []byte("Código;Proveedor;CUIT;Situación IVA;Correo;Teléfono;Saldo\r\nP1;Sim Aserradero del Sur;30-60000000-6;Exento;ventas@sur.test;223 555-0101;1.000,00\r\n"))
	migrar(t, e, adm, "proveedores", "p.csv", []byte("Código;Proveedor\r\nP1;Sim Aserradero del Sur SA\r\n"))

	var nombre, condicion, correo, telefono, cuit, saldo string
	leer := func() {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `SELECT nombre, condicion_iva::text, coalesce(email, ''), coalesce(telefono, ''), coalesce(cuit, ''),
			(SELECT coalesce(sum(monto), 0)::text FROM supplier_movements m WHERE m.supplier_id = s.id) FROM suppliers s`).
			Scan(&nombre, &condicion, &correo, &telefono, &cuit, &saldo); err != nil {
			t.Fatal(err)
		}
	}
	leer()
	if nombre != "Sim Aserradero del Sur SA" || condicion != "exento" || correo != "ventas@sur.test" || telefono != "223 555-0101" || cuit == "" || saldo != "1000.00" {
		t.Errorf("re-migrar borró: %s %s %q %q %q %s", nombre, condicion, correo, telefono, cuit, saldo)
	}

	migrar(t, e, adm, "proveedores", "p.csv", []byte("Código;Proveedor;Saldo\r\nP1;Sim Aserradero del Sur SA;1.250,50\r\n"))
	leer()
	if saldo != "1250.50" {
		t.Errorf("saldo corregido: %s", saldo)
	}
	if n := contarFilas(t, e.pool, `SELECT count(*) FROM supplier_movements WHERE referencia = $1`, ReferenciaSaldoProveedor); n != 2 {
		t.Errorf("movimientos de saldo inicial: %d", n)
	}
}
