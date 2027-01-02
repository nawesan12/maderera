package entregas

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/sqlc"
)

// **Reprogramar un envío en otro viaje deja la fecha nueva.** El pedido
// pactado para mañana no salió y va en el viaje de pasado mañana: el pedido
// seguía con el día viejo al lado del nuevo (y lo daba por atrasado). Ahora el
// día comprometido pasa al del viaje, también si se le cambia el día al
// viaje; el viejo queda en la bitácora. El pedido sin día no toma uno
// (recorrido del contador, 2/1/2027).
func TestReprogramarEnOtroViajeDejaLaFechaNueva(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	s := Nuevo(e.pool, silencio)
	a, _, _ := e.pedido(t, "PED-1", "listo", nil)
	b, _, _ := e.pedido(t, "PED-2", "listo", nil)
	ahora := time.Now().UTC()
	dia := func(n int) time.Time {
		return time.Date(ahora.Year(), ahora.Month(), ahora.Day()+n, 0, 0, 0, 0, time.UTC)
	}
	e.exec(t, `update orders set tipo_entrega = 'envio' where id in ($1, $2)`, a, b)
	e.exec(t, `update orders set entregar_el = $2 where id = $1`, a, dia(1))
	entregarEl := func(id string) string {
		return e.uno(t, `select coalesce(to_char(entregar_el, 'YYYY-MM-DD'), '') from orders where id = $1`, id)
	}
	trabajos := e.uno(t, `select count(*)::text from trabajos`)

	primero, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: dia(1), Pedidos: []string{a}})
	if err != nil {
		t.Fatal(err)
	}
	if got := entregarEl(a); got != dia(1).Format("2006-01-02") {
		t.Fatalf("en el viaje de su día no cambia: %s", got)
	}
	// No sale mañana: se saca del viaje y va en el de pasado mañana.
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: primero, Fecha: dia(1), Pedidos: []string{}}); err != nil {
		t.Fatal(err)
	}
	otro, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: dia(2), Pedidos: []string{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	if got := entregarEl(a); got != dia(2).Format("2006-01-02") {
		t.Fatalf("la fecha que vale es la del viaje nuevo: %s", got)
	}
	if got := entregarEl(b); got != "" {
		t.Fatalf("el pedido sin día no toma uno: %s", got)
	}
	// Se le cambia el día al viaje: el pedido lo sigue.
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: otro, Fecha: dia(3), Pedidos: []string{a, b}}); err != nil {
		t.Fatal(err)
	}
	if got := entregarEl(a); got != dia(3).Format("2006-01-02") {
		t.Fatalf("con el viaje pasado de día: %s", got)
	}
	// La vieja queda en la bitácora del pedido.
	if n := e.uno(t, `select count(*)::text from audit_log where entidad_id = $1 and descripcion like $2`, a,
		"La entrega de PED-1 pasó del "+dia(1).Format("02/01/2006")+" al "+dia(2).Format("02/01/2006")+"%"); n != "1" {
		t.Fatalf("la bitácora: %s", n)
	}
	// Sin aviso al cliente.
	if n := e.uno(t, `select count(*)::text from trabajos`); n != trabajos {
		t.Fatalf("no se avisa nada: %s trabajos (antes %s)", n, trabajos)
	}
}

// **Editar un viaje viejo no mueve la fecha pactada al pasado.** Al viaje de
// anteayer se le corrige el chofer; el pedido que no salió ya tiene otro día
// pactado (pasado mañana) y lo conserva. El viaje de hoy, en hora argentina,
// sí la mueve (revisión, 2/1/2027).
func TestEditarUnViajeViejoNoMueveLaFecha(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	s := Nuevo(e.pool, silencio)
	a, _, _ := e.pedido(t, "PED-1", "listo", nil)
	e.exec(t, `update orders set tipo_entrega = 'envio' where id = $1`, a)
	hoy := e.uno(t, `select to_char((now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date, 'YYYY-MM-DD')`)
	base, err := time.Parse("2006-01-02", hoy)
	if err != nil {
		t.Fatal(err)
	}
	dia := func(n int) time.Time { return base.AddDate(0, 0, n) }
	entregarEl := func() string {
		return e.uno(t, `select coalesce(to_char(entregar_el, 'YYYY-MM-DD'), '') from orders where id = $1`, a)
	}
	viejo, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: dia(-2), Pedidos: []string{a}})
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `update orders set entregar_el = $2 where id = $1`, a, dia(2))
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: viejo, Fecha: dia(-2), Chofer: "Rubén", Pedidos: []string{a}}); err != nil {
		t.Fatal(err)
	}
	if got := entregarEl(); got != dia(2).Format("2006-01-02") {
		t.Fatalf("el viaje viejo le movió la fecha pactada: %s", got)
	}
	// Pasado a hoy, la mueve.
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: viejo, Fecha: dia(0), Chofer: "Rubén", Pedidos: []string{a}}); err != nil {
		t.Fatal(err)
	}
	if got := entregarEl(); got != hoy {
		t.Fatalf("el viaje de hoy: %s", got)
	}
}
