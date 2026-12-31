package clientes

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

func sesionDe(id string, rol sqlc.StaffRole) *auth.Sesion {
	return &auth.Sesion{UserID: id, Nombre: "Marta", Rol: sqlc.UserRoleStaff, RolStaff: &rol}
}

type base struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func (b base) exec(sql string, args ...any) {
	b.t.Helper()
	if _, err := b.pool.Exec(context.Background(), sql, args...); err != nil {
		b.t.Fatalf("%s: %v", sql, err)
	}
}

func (b base) uno(sql string, args ...any) string {
	b.t.Helper()
	var v string
	if err := b.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		b.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (b base) numero(sql string, args ...any) float64 {
	b.t.Helper()
	var v float64
	if err := b.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		b.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// cargarDeTodo le pone a una ficha una fila de cada cosa que cuelga de ella.
func (b base) cargarDeTodo(ficha, sufijo string) {
	b.t.Helper()
	b.exec(`insert into orders (numero, contacto_nombre, customer_id) values ('PED-U`+sufijo+`', 'X', $1)`, ficha)
	b.exec(`insert into quotes (numero, contacto_nombre, customer_id) values ('PRE-U`+sufijo+`', 'X', $1)`, ficha)
	b.exec(`insert into receipts (customer_id, numero, recibido_de, total, origen) values ($1, 'REC-U`+sufijo+`', 'X', 300, 'panel')`, ficha)
	b.exec(`insert into invoices (tipo, punto_venta, numero, receptor_nombre, total, estado, customer_id, fecha_emision)
		values ('factura_b', 9, $2, 'X', 1000, 'borrador', $1, now())`, ficha, len(sufijo)*1000+int(sufijo[0]))
	b.exec(`insert into cheques (sentido, numero, fecha_pago, importe, customer_id) values ('recibido', 'CH-U`+sufijo+`', now() + interval '10 days', 300, $1)`, ficha)
	b.exec(`insert into payments (customer_id, proveedor, monto, asentado_at, estado) values ($1, 'transferencia', 500, now(), 'pendiente')`, ficha)
	b.exec(`insert into customer_follow_ups (customer_id, asunto) values ($1, 'Llamar por la obra')`, ficha)
	ev := b.uno(`insert into events (slug, titulo, inicia) values ('ev-u` + sufijo + `', 'Charla', now() + interval '5 days') returning id::text`)
	b.exec(`insert into event_registrations (event_id, nombre, email, customer_id) values ($1, 'X', 'x@x.test', $2)`, ev, ficha)
	b.exec(`insert into addresses (customer_id, etiqueta, calle) values ($1, 'Obra', 'Calle 1')`, ficha)
	b.exec(`insert into cutting_orders (numero, contacto_nombre, material_descripcion, customer_id) values ('COR-U`+sufijo+`', 'X', 'MDF', $1)`, ficha)
}

var deLaFicha = []string{"orders", "quotes", "account_movements", "receipts", "invoices", "cheques", "payments",
	"customer_follow_ups", "event_registrations", "addresses", "customer_people", "cutting_orders"}

// Decisión de Nahuel (31/12/2026): unir dos fichas cualesquiera del mismo
// cliente. Todo lo de la que sale pasa a la que queda, los saldos se suman
// (también el saldo guardado de la ficha), la que sale queda apagada y dice
// adónde fue, y queda en la bitácora de las dos.
func TestUnirDosFichasDelMostradorMudaTodo(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('admin-u', 'Marta', 'marta@u.test', true, now(), now()), ('persona-u', 'Pedro', 'pedro@u.test', true, now(), now())`)
	queda := b.uno(`insert into customers (nombre, telefono) values ('Carpintería Roble', '2235550000') returning id::text`)
	sale := b.uno(`insert into customers (nombre, cuit, condicion_iva, email, limite_credito, tipo)
		values ('Roble SRL', '30-71234567-1', 'responsable_inscripto', 'roble@u.test', 200000, 'profesional') returning id::text`)
	b.exec(`insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 1500), ($1, 'pago', -400)`, queda)
	b.exec(`insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 1000), ($1, 'pago', -300), ($1, 'compra', 250.5)`, sale)
	b.cargarDeTodo(sale, "S")
	b.exec(`insert into customer_people (customer_id, user_id, ver_precios, aceptada_at) values ($1, 'persona-u', true, now())`, sale)
	antes := map[string]float64{}
	for _, tabla := range deLaFicha {
		antes[tabla] = b.numero(`select count(*)::float8 from `+tabla+` where customer_id = $1`, sale)
		if antes[tabla] == 0 {
			t.Fatalf("la prueba no cargó %s", tabla)
		}
	}

	// Lo que se ve antes de confirmar.
	u, err := s.PrepararUnion(ctx, queda, sale)
	if err != nil || u.Problema != nil || u.Otra.Saldo != 950.5 || u.Esta.Saldo != 1100 || u.Otra.Pedidos != 1 || u.Otra.Movimientos != 3 {
		t.Fatalf("la vista previa: %+v %v", u, err)
	}

	m, err := s.UnirFichas(ctx, sesionDe("admin-u", sqlc.StaffRoleAdmin), queda, sale)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m, "2.050,50") {
		t.Errorf("el mensaje no dice el saldo sumado: %s", m)
	}
	for _, tabla := range deLaFicha {
		if n := b.numero(`select count(*)::float8 from `+tabla+` where customer_id = $1`, sale); n != 0 {
			t.Errorf("%s: quedaron %v en la que sale", tabla, n)
		}
		if n := b.numero(`select count(*)::float8 from `+tabla+` where customer_id = $1`, queda); n < antes[tabla] {
			t.Errorf("%s: pasaron %v de %v", tabla, n, antes[tabla])
		}
	}
	// Los saldos, sumados: el de los movimientos y el guardado en la ficha
	// (cuenta_saldo, que lee el seguimiento y la cartera).
	if v := b.numero(`select coalesce(sum(monto), 0)::float8 from account_movements where customer_id = $1`, queda); v != 2050.5 {
		t.Errorf("saldo de la que queda: %v", v)
	}
	if v := b.numero(`select cuenta_saldo::float8 from customers where id = $1`, queda); v != 2050.5 {
		t.Errorf("saldo guardado de la que queda: %v", v)
	}
	if v := b.numero(`select cuenta_saldo::float8 from customers where id = $1`, sale); v != 0 {
		t.Errorf("saldo guardado de la que sale: %v", v)
	}
	// Lo que la que queda no tenía pasa; el teléfono que tenía se queda.
	var cuitQ, condicion, tipo, tel, notas string
	var limite float64
	var activa bool
	if err := pool.QueryRow(ctx, `select coalesce(q.cuit, ''), q.condicion_iva::text, q.tipo::text, q.telefono, q.limite_credito::float8,
		  s.active, coalesce(s.notas, '')
		from customers q, customers s where q.id = $1 and s.id = $2`, queda, sale).Scan(&cuitQ, &condicion, &tipo, &tel, &limite, &activa, &notas); err != nil {
		t.Fatal(err)
	}
	if cuitQ != "30-71234567-1" || condicion != "responsable_inscripto" || tipo != "profesional" || tel != "2235550000" || limite != 200000 {
		t.Errorf("los datos de la que queda: %s %s %s %s %v", cuitQ, condicion, tipo, tel, limite)
	}
	if activa || !strings.Contains(notas, "Unida a la ficha «Carpintería Roble»") {
		t.Errorf("la que sale: activa %v, notas %q", activa, notas)
	}
	// La persona con acceso sigue entrando, ahora a la que queda.
	if c, err := auth.CuentaDe(ctx, pool, &auth.Sesion{UserID: "persona-u"}); err != nil || c == nil || c.ClienteID != queda {
		t.Errorf("la persona perdió la cuenta: %+v %v", c, err)
	}
	if n := b.numero(`select count(*)::float8 from audit_log where entidad_id in ($1, $2) and descripcion like 'Unió%'`, queda, sale); n != 2 {
		t.Errorf("en la bitácora: %v", n)
	}
	// Una segunda vez no encuentra la que salió.
	if _, err := s.UnirFichas(ctx, sesionDe("admin-u", sqlc.StaffRoleAdmin), queda, sale); err == nil {
		t.Error("se volvió a unir una ficha apagada")
	}
}

// Con dos cuentas web de personas distintas, la de la que queda sigue
// siendo la titular, y la otra persona entra como persona de la cuenta con
// todos los permisos: sus pedidos y su cuenta están ahora ahí.
func TestUnirDosCuentasWeb(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('admin-w2', 'Marta', 'marta@w2.test', true, now(), now()),
		('ana-w2', 'Ana', 'ana@w2.test', true, now(), now()), ('beto-w2', 'Beto', 'beto@w2.test', true, now(), now())`)
	queda := b.uno(`insert into customers (nombre, user_id) values ('Ana', 'ana-w2') returning id::text`)
	sale := b.uno(`insert into customers (nombre, user_id) values ('Beto', 'beto-w2') returning id::text`)
	b.exec(`insert into orders (numero, contacto_nombre, customer_id) values ('PED-W2', 'Beto', $1)`, sale)
	if _, err := s.UnirFichas(ctx, sesionDe("admin-w2", sqlc.StaffRoleAdmin), queda, sale); err != nil {
		t.Fatal(err)
	}
	if u := b.uno(`select coalesce(user_id, '') from customers where id = $1`, queda); u != "ana-w2" {
		t.Fatalf("la titular: %q", u)
	}
	c, err := auth.CuentaDe(ctx, pool, &auth.Sesion{UserID: "beto-w2"})
	if err != nil || c == nil || c.ClienteID != queda || c.Titular || !c.Permisos.Precios || !c.Permisos.Pedidos || !c.Permisos.Cuenta || !c.Permisos.Pagar {
		t.Fatalf("Beto en la cuenta que queda: %+v %v", c, err)
	}
	// Y ve su pedido.
	if n := b.numero(`select count(*)::float8 from orders where customer_id = $1 and numero = 'PED-W2'`, c.ClienteID); n != 1 {
		t.Fatalf("el pedido de Beto: %v", n)
	}
	// Una del mostrador con una web: la cuenta web pasa a la que queda.
	tercera := b.uno(`insert into customers (nombre) values ('Ana del mostrador') returning id::text`)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('caro-w2', 'Caro', 'caro@w2.test', true, now(), now())`)
	web := b.uno(`insert into customers (nombre, user_id) values ('Caro', 'caro-w2') returning id::text`)
	if _, err := s.UnirFichas(ctx, sesionDe("admin-w2", sqlc.StaffRoleAdmin), tercera, web); err != nil {
		t.Fatal(err)
	}
	if u := b.uno(`select coalesce(user_id, '') from customers where id = $1`, tercera); u != "caro-w2" {
		t.Fatalf("la cuenta web no pasó: %q", u)
	}
	_ = tercera
}

// Lo que frena: dos CUIT distintos, una anonimizada, y quien no es admin.
func TestUnirFrena(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin-f', 'Marta', 'marta@f.test', true, now(), now())`)
	adm := sesionDe("admin-f", sqlc.StaffRoleAdmin)
	a := b.uno(`insert into customers (nombre, cuit) values ('Uno', '30711111117') returning id::text`)
	c := b.uno(`insert into customers (nombre, cuit) values ('Dos', '30-71222222-7') returning id::text`)
	mismo := b.uno(`insert into customers (nombre, cuit) values ('Tres', '30-71111111-7') returning id::text`)
	if u, _ := s.PrepararUnion(ctx, a, c); u.Problema == nil || !strings.Contains(*u.Problema, "CUIT distinto") {
		t.Fatalf("la vista previa no avisa: %+v", u.Problema)
	}
	if _, err := s.UnirFichas(ctx, adm, a, c); err == nil || !strings.Contains(err.Error()+detalle(err), "CUIT distinto") {
		t.Fatalf("dos CUIT distintos: %v", err)
	}
	// El mismo CUIT escrito distinto no frena.
	if u, _ := s.PrepararUnion(ctx, a, mismo); u.Problema != nil {
		t.Fatalf("el mismo CUIT con guiones: %s", *u.Problema)
	}
	if _, err := s.UnirFichas(ctx, sesionDe("admin-f", sqlc.StaffRoleVendedor), a, mismo); err == nil {
		t.Fatal("un vendedor unió dos fichas")
	}
	anon := b.uno(`insert into customers (nombre, anonimizado_at) values ('Cliente anonimizado', now()) returning id::text`)
	if _, err := s.UnirFichas(ctx, adm, a, anon); err == nil {
		t.Fatal("se unió una anonimizada")
	}
	if n := b.numero(`select count(*)::float8 from customers where active and id in ($1, $2)`, a, c); n != 2 {
		t.Fatalf("lo que frenó tocó algo: %v", n)
	}
}

func detalle(err error) string {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return p.Detalle
	}
	return ""
}

// Dos admins a la vez: uno une A con B y el otro B con A (cada uno desde la
// ficha que tiene abierta). Las dos fichas se toman antes de mirarlas: uno
// une y el otro se entera de que ya no está; nada queda repartido ni
// apagado de los dos lados.
func TestDosAdminsUnenALaVez(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('admin-1', 'Marta', 'marta@v.test', true, now(), now()), ('admin-2', 'Lucía', 'lucia@v.test', true, now(), now())`)
	for vuelta := range 5 {
		a := b.uno(`insert into customers (nombre) values ('A') returning id::text`)
		c := b.uno(`insert into customers (nombre) values ('B') returning id::text`)
		b.exec(`insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 100), ($2, 'compra', 50)`, a, c)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, par := range [][2]string{{a, c}, {c, a}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = s.UnirFichas(ctx, sesionDe([]string{"admin-1", "admin-2"}[i], sqlc.StaffRoleAdmin), par[0], par[1])
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("vuelta %d: tenía que unir uno solo: %v / %v", vuelta, errs[0], errs[1])
		}
		if n := b.numero(`select count(*)::float8 from customers where active and id in ($1, $2)`, a, c); n != 1 {
			t.Fatalf("vuelta %d: quedaron %v activas", vuelta, n)
		}
		viva := b.uno(`select id::text from customers where active and id in ($1, $2)`, a, c)
		if v := b.numero(`select sum(monto)::float8 from account_movements where customer_id = $1`, viva); v != 150 {
			t.Fatalf("vuelta %d: el saldo quedó %v", vuelta, v)
		}
		if v := b.numero(`select cuenta_saldo::float8 from customers where id = $1`, viva); v != 150 {
			t.Fatalf("vuelta %d: el saldo guardado quedó %v", vuelta, v)
		}
	}
}

// Decisión de Nahuel (31/12/2026): al vincular, el límite de crédito de la
// cuenta web pasa solo si lo hace quien puede dar límites (el admin). Si lo
// hace un vendedor, no pasa y queda un seguimiento para hoy, para que
// administración lo vea.
func TestVincularSinSerAdminNoCopiaElLimite(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('ven-l', 'Vero', 'vero@l.test', true, now(), now()), ('adm-l', 'Marta', 'marta@l.test', true, now(), now()),
		('web-l1', 'Uno', 'uno@l.test', true, now(), now()), ('web-l2', 'Dos', 'dos@l.test', true, now(), now())`)
	panel := b.uno(`insert into customers (nombre, email) values ('Del mostrador', 'uno@l.test') returning id::text`)
	web := b.uno(`insert into customers (nombre, email, user_id, limite_credito) values ('Uno', 'uno@l.test', 'web-l1', 300000) returning id::text`)
	aviso, err := s.VincularCuentaWeb(ctx, sesionDe("ven-l", sqlc.StaffRoleVendedor), panel, web)
	if err != nil {
		t.Fatal(err)
	}
	if v := b.numero(`select limite_credito::float8 from customers where id = $1`, panel); v != 0 {
		t.Fatalf("el vendedor copió el límite: %v", v)
	}
	if !strings.Contains(aviso, "300.000") || !strings.Contains(aviso, "administración") {
		t.Fatalf("el aviso: %q", aviso)
	}
	if n := b.numero(`select count(*)::float8 from customer_follow_ups where customer_id = $1 and asunto = $2
		and etapa <> 'cerrado' and proxima_accion_at is not null and notas like '%300.000%'`, panel, AsuntoDelLimite); n != 1 {
		t.Fatalf("no quedó el seguimiento para administración: %v", n)
	}

	// El admin sí lo copia, sin seguimiento.
	panel2 := b.uno(`insert into customers (nombre, email) values ('Otro del mostrador', 'dos@l.test') returning id::text`)
	web2 := b.uno(`insert into customers (nombre, email, user_id, limite_credito) values ('Dos', 'dos@l.test', 'web-l2', 150000) returning id::text`)
	if aviso, err := s.VincularCuentaWeb(ctx, sesionDe("adm-l", sqlc.StaffRoleAdmin), panel2, web2); err != nil || aviso != "" {
		t.Fatalf("el admin: %q %v", aviso, err)
	}
	if v := b.numero(`select limite_credito::float8 from customers where id = $1`, panel2); v != 150000 {
		t.Fatalf("el admin no copió el límite: %v", v)
	}
	if n := b.numero(`select count(*)::float8 from customer_follow_ups where customer_id = $1`, panel2); n != 0 {
		t.Fatalf("con el admin quedó un seguimiento: %v", n)
	}
}
