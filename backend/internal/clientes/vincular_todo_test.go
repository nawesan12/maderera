package clientes

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/pruebas"
)

// Recorrido de los profesionales (31/12): vincular la cuenta web de un
// profesional aprobado en el sitio con la ficha que ya tenía en el mostrador
// mudaba los pedidos y la cuenta, y dejaba en la ficha apagada la
// transferencia que esperaba conciliarse, los recibos, el seguimiento y las
// personas con acceso (que lo perdían). La lista profesional, el límite y el
// CUIT tampoco pasaban: quedaba particular, sin crédito y facturado B.
func TestVincularMudaTodoLoDeLaFicha(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	ses := &auth.Sesion{UserID: "nadie", Nombre: "Vendedora"}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('titular-v', 'Martín', 'martin@roble.test', true, now(), now()),
		('empleado-v', 'Pedro', 'pedro@roble.test', true, now(), now())`)
	lista := id(`insert into price_lists (slug, name) values ('profesional-v', 'Profesional V') returning id::text`)
	panel := id(`insert into customers (nombre, email, tipo, limite_credito) values ('Carpintería Roble', 'martin@roble.test', 'particular', 0) returning id::text`)
	web := id(`insert into customers (nombre, email, user_id, tipo, price_list_id, limite_credito, cuit, condicion_iva, rubro)
		values ('Martín Roble', 'martin@roble.test', 'titular-v', 'profesional', $1, 500000, '30712345671', 'responsable_inscripto', 'carpintero')
		returning id::text`, lista)
	exec(`insert into customer_people (customer_id, user_id, ver_precios, aceptada_at) values ($1, 'empleado-v', true, now())`, web)
	exec(`insert into payments (customer_id, proveedor, monto, asentado_at, estado) values ($1, 'transferencia', 1000, now(), 'pendiente')`, web)
	exec(`insert into receipts (customer_id, numero, recibido_de, total, origen) values ($1, 'REC-V-1', 'Martín Roble', 1000, 'panel')`, web)
	exec(`insert into customer_follow_ups (customer_id, asunto) values ($1, 'Cotizar la obra')`, web)

	if _, err := s.VincularCuentaWeb(ctx, ses, panel, web); err != nil {
		t.Fatal(err)
	}
	for _, tabla := range []string{"payments", "receipts", "customer_follow_ups", "customer_people"} {
		if n := id(`select count(*)::text from `+tabla+` where customer_id = $1`, web); n != "0" {
			t.Errorf("%s: quedaron %s en la ficha apagada", tabla, n)
		}
		if n := id(`select count(*)::text from `+tabla+` where customer_id = $1`, panel); n != "1" {
			t.Errorf("%s: pasaron %s a la del mostrador", tabla, n)
		}
	}
	var tipo, condicion, cuit, rubro string
	var listaDe *string
	var limite float64
	if err := pool.QueryRow(ctx, `select tipo::text, price_list_id::text, limite_credito::float8, coalesce(cuit, ''), condicion_iva::text, coalesce(rubro, '')
		from customers where id = $1`, panel).Scan(&tipo, &listaDe, &limite, &cuit, &condicion, &rubro); err != nil {
		t.Fatal(err)
	}
	if tipo != "profesional" || listaDe == nil || *listaDe != lista || limite != 500000 || cuit != "30712345671" ||
		condicion != "responsable_inscripto" || rubro != "carpintero" {
		t.Errorf("la del mostrador no recibió lo del profesional: %s %v %v %q %s %q", tipo, listaDe, limite, cuit, condicion, rubro)
	}
	// El empleado sigue entrando a la cuenta, ahora la del mostrador.
	c, err := auth.CuentaDe(ctx, pool, &auth.Sesion{UserID: "empleado-v"})
	if err != nil || c == nil || c.ClienteID != panel {
		t.Fatalf("el empleado perdió la cuenta: %+v %v", c, err)
	}
}

// Lo que la ficha del mostrador ya tiene no se pisa: su lista, su límite y
// su CUIT son los que puso la casa.
func TestVincularNoPisaLoDelMostrador(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	ses := &auth.Sesion{UserID: "nadie", Nombre: "Vendedora"}
	if _, err := pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('titular-w', 'Ana', 'ana@w.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	var especial, otra, panel, web string
	_ = pool.QueryRow(ctx, `insert into price_lists (slug, name) values ('especial-w', 'Especial W') returning id::text`).Scan(&especial)
	_ = pool.QueryRow(ctx, `insert into price_lists (slug, name) values ('otra-w', 'Otra W') returning id::text`).Scan(&otra)
	_ = pool.QueryRow(ctx, `insert into customers (nombre, email, tipo, price_list_id, limite_credito, cuit, condicion_iva)
		values ('Constructora W', 'ana@w.test', 'profesional', $1, 900000, '30711111117', 'responsable_inscripto') returning id::text`, especial).Scan(&panel)
	_ = pool.QueryRow(ctx, `insert into customers (nombre, email, user_id, tipo, price_list_id, limite_credito)
		values ('Ana', 'ana@w.test', 'titular-w', 'particular', $1, 100) returning id::text`, otra).Scan(&web)
	if _, err := s.VincularCuentaWeb(ctx, ses, panel, web); err != nil {
		t.Fatal(err)
	}
	var tipo, lista, cuit string
	var limite float64
	if err := pool.QueryRow(ctx, `select tipo::text, price_list_id::text, limite_credito::float8, cuit from customers where id = $1`, panel).
		Scan(&tipo, &lista, &limite, &cuit); err != nil {
		t.Fatal(err)
	}
	if tipo != "profesional" || lista != especial || limite != 900000 || cuit != "30711111117" {
		t.Errorf("pisó lo del mostrador: %s %s %v %s", tipo, lista, limite, cuit)
	}
	// Dos vínculos de la misma cuenta web: el segundo no la encuentra.
	var tercera string
	_ = pool.QueryRow(ctx, `insert into customers (nombre, email) values ('Otra ficha', 'ana@w.test') returning id::text`).Scan(&tercera)
	if _, err := s.VincularCuentaWeb(ctx, ses, tercera, web); err == nil {
		t.Fatal("la ficha apagada se volvió a vincular")
	}
}
