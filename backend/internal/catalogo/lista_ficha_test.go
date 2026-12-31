package catalogo

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/pruebas"
)

// Recorrido de los profesionales (31/12): la aprobación copia la lista al
// perfil y el perfil ganaba siempre. La casa le pasaba la ficha a la general
// (o a otra lista) y el sitio le seguía mostrando, y cobrando en el carrito,
// la profesional. Ahora manda la ficha de la cuenta; el perfil, solo sin
// cuenta.
func TestLaFichaMandaSobreLaListaDelPerfil(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool)
	uno := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	general := uno(`insert into price_lists (slug, name, is_default) values ('general-f', 'General', true) returning id::text`)
	pro := uno(`insert into price_lists (slug, name) values ('pro-f', 'Profesional') returning id::text`)
	otra := uno(`insert into price_lists (slug, name) values ('otra-f', 'Otra') returning id::text`)
	if _, err := pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('u-ficha', 'Martín', 'martin@ficha.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	ficha := uno(`insert into customers (nombre, user_id, tipo, price_list_id) values ('Martín', 'u-ficha', 'profesional', $1) returning id::text`, pro)
	ses := &auth.Sesion{UserID: "u-ficha", ListaPrecio: &pro}
	lista := func() string {
		t.Helper()
		l, err := s.Vigente(ctx, ses)
		if err != nil {
			t.Fatal(err)
		}
		if l.ID == nil {
			return ""
		}
		return *l.ID
	}
	if got := lista(); got != pro {
		t.Fatalf("aprobado: %s", got)
	}
	// La casa lo pasa a la general.
	if _, err := pool.Exec(ctx, `update customers set price_list_id = null where id = $1`, ficha); err != nil {
		t.Fatal(err)
	}
	if got := lista(); got != general {
		t.Fatalf("con la ficha en la general sigue viendo %s", got)
	}
	// Y a otra lista.
	if _, err := pool.Exec(ctx, `update customers set price_list_id = $2 where id = $1`, ficha, otra); err != nil {
		t.Fatal(err)
	}
	if got := lista(); got != otra {
		t.Fatalf("con otra lista en la ficha ve %s", got)
	}
	// Sin cuenta de cliente, la del perfil.
	sinCuenta := &auth.Sesion{UserID: "u-sin-ficha", ListaPrecio: &pro}
	if l, err := s.Vigente(ctx, sinCuenta); err != nil || l.ID == nil || *l.ID != pro {
		t.Fatalf("sin cuenta: %+v %v", l, err)
	}
}

// Decisión de Nahuel (31/12/2026): un cliente dado de baja ve la lista
// general en el sitio (y en el carrito, que pide la misma lista), él y las
// personas de su cuenta. Volver a activarlo le devuelve la suya.
func TestElDadoDeBajaVeLaGeneral(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool)
	uno := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	general := uno(`insert into price_lists (slug, name, is_default) values ('general-b', 'General', true) returning id::text`)
	pro := uno(`insert into price_lists (slug, name) values ('pro-b', 'Profesional') returning id::text`)
	uno(`insert into "user" (id, name, email, email_verified, created_at, updated_at)
		values ('u-baja', 'Rita', 'rita@baja.test', true, now(), now()), ('u-emp-baja', 'Juan', 'juan@baja.test', true, now(), now()) returning id`)
	ficha := uno(`insert into customers (nombre, user_id, tipo, price_list_id) values ('Rita', 'u-baja', 'profesional', $1) returning id::text`, pro)
	uno(`insert into customer_people (customer_id, user_id, ver_precios, aceptada_at) values ($1, 'u-emp-baja', true, now()) returning id::text`, ficha)
	lista := func(usuario string) string {
		t.Helper()
		// Con la lista en el perfil también: no la rescata.
		l, err := s.Vigente(ctx, &auth.Sesion{UserID: usuario, ListaPrecio: &pro})
		if err != nil || l.ID == nil {
			t.Fatalf("%+v %v", l, err)
		}
		return *l.ID
	}
	if lista("u-baja") != pro || lista("u-emp-baja") != pro {
		t.Fatal("activo, ve la suya")
	}
	uno(`update customers set baja_at = now(), estado = 'inactivo' where id = $1 returning id::text`, ficha)
	if got := lista("u-baja"); got != general {
		t.Fatalf("dado de baja ve %s", got)
	}
	if got := lista("u-emp-baja"); got != general {
		t.Fatalf("su empleado ve %s", got)
	}
	uno(`update customers set baja_at = null, estado = 'activo' where id = $1 returning id::text`, ficha)
	if lista("u-baja") != pro {
		t.Fatal("reactivado, vuelve a la suya")
	}
}
