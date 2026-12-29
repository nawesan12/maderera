package entregas

import (
	"context"
	"errors"
	"testing"
	"time"

	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// La hoja de ruta: un viaje guarda sus paradas en orden, un pedido va en un
// solo viaje y solo los pedidos con envío (manual, 28/11/2026).
func TestViajesDeReparto(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	s := Nuevo(e.pool, silencio)
	a, _, _ := e.pedido(t, "PED-1", "listo", nil)
	b, _, _ := e.pedido(t, "PED-2", "listo", nil)
	retiro, _, _ := e.pedido(t, "PED-3", "listo", nil)
	e.exec(t, `update orders set tipo_entrega = 'envio' where id in ($1, $2)`, a, b)
	e.exec(t, `update orders set tipo_entrega = 'retiro' where id = $1`, retiro)
	// Mañana de verdad: los viajes que se listan son los de hoy en adelante,
	// y con una fecha fija la prueba vencía sola.
	ahora := time.Now().UTC()
	manana := time.Date(ahora.Year(), ahora.Month(), ahora.Day()+1, 0, 0, 0, 0, time.UTC)

	id, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: manana, Chofer: " Hugo ", Vehiculo: "F-100", Pedidos: []string{b, a}})
	if err != nil {
		t.Fatal(err)
	}
	vs, err := s.Viajes(ctx)
	if err != nil || len(vs) != 1 || vs[0].Chofer != "Hugo" || len(vs[0].Pedidos) != 2 || vs[0].Pedidos[0] != b {
		t.Fatalf("el viaje con las paradas en orden: %+v %v", vs, err)
	}
	// Reordenar: las paradas se reemplazan.
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: []string{a, b}}); err != nil {
		t.Fatal(err)
	}
	if vs, _ = s.Viajes(ctx); vs[0].Pedidos[0] != a {
		t.Fatalf("reordenado: %+v", vs)
	}
	var p *plataforma.Problema
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: manana, Pedidos: []string{a}}); !errors.As(err, &p) || p.Estado != 409 {
		t.Fatalf("un pedido en dos viajes: %v", err)
	}
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: manana, Pedidos: []string{retiro}}); !errors.As(err, &p) || p.Estado != 422 {
		t.Fatalf("un retiro no va al viaje: %v", err)
	}
	if err := s.BorrarViaje(ctx, ses, id); err != nil {
		t.Fatal(err)
	}
	if vs, _ = s.Viajes(ctx); len(vs) != 0 {
		t.Fatalf("borrado: %+v", vs)
	}
}

// Dos personas con el mismo viaje (recorrido del reparto, 29/12/2026): la
// pantalla manda la lista entera de paradas. Con la pantalla vieja, el pedido
// que el chofer devolvió con «No se entregó» volvía al viaje al reordenar.
// Con `antes`, Go contesta 409. Y un pedido cancelado o entregado no se suma.
func TestViajeConLaPantallaVieja(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	s := Nuevo(e.pool, silencio)
	a, _, _ := e.pedido(t, "PED-1", "listo", nil)
	b, _, _ := e.pedido(t, "PED-2", "listo", nil)
	c, _, _ := e.pedido(t, "PED-3", "listo", nil)
	cancelado, _, _ := e.pedido(t, "PED-4", "cancelado", nil)
	e.exec(t, `update orders set tipo_entrega = 'envio' where id in ($1, $2, $3, $4)`, a, b, c, cancelado)
	ahora := time.Now().UTC()
	manana := time.Date(ahora.Year(), ahora.Month(), ahora.Day()+1, 0, 0, 0, 0, time.UTC)

	id, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: manana, Pedidos: []string{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	vista := []string{a, b}
	// El chofer devuelve B: sale del viaje.
	if _, err := s.NoSeEntrego(ctx, ses, id, b, "No había nadie"); err != nil {
		t.Fatal(err)
	}
	// La oficina, con la pantalla de antes, reordena: B no vuelve.
	var p *plataforma.Problema
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: []string{b, a}, Antes: &vista}); !errors.As(err, &p) || p.Estado != 409 {
		t.Fatalf("con la pantalla vieja: %v", err)
	}
	if n := e.uno(t, `select count(*)::text from paradas_de_reparto where order_id = $1`, b); n != "0" {
		t.Fatal("B volvió al viaje")
	}
	// Con lo que hay ahora, sí.
	vista = []string{a}
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: []string{a, c}, Antes: &vista}); err != nil {
		t.Fatal(err)
	}
	// Un cancelado no se suma; uno que ya iba y se entregó queda.
	vista = []string{a, c}
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: []string{a, c, cancelado}, Antes: &vista}); !errors.As(err, &p) || p.Estado != 422 {
		t.Fatalf("un cancelado al viaje: %v", err)
	}
	e.exec(t, `update orders set estado = 'entregado' where id = $1`, a)
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Chofer: "Hugo", Pedidos: []string{a, c}, Antes: &vista}); err != nil {
		t.Fatalf("el entregado que ya iba sigue en su parada: %v", err)
	}
	// Con el camión en la calle, la parada no se saca a mano ni el viaje se
	// borra.
	e.exec(t, `update orders set estado = 'en-camino' where id = $1`, c)
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: []string{a}, Antes: &vista}); !errors.As(err, &p) || p.Estado != 422 {
		t.Fatalf("sacar a mano lo que salió: %v", err)
	}
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: manana, Pedidos: nil, Antes: &vista}); !errors.As(err, &p) || p.Estado != 422 {
		t.Fatalf("vaciar el viaje con lo que salió: %v", err)
	}
	if err := s.BorrarViaje(ctx, ses, id); !errors.As(err, &p) || p.Estado != 409 {
		t.Fatalf("borrar con el camión en la calle: %v", err)
	}
	e.exec(t, `update orders set estado = 'listo' where id = $1`, c)
	if err := s.BorrarViaje(ctx, ses, id); err != nil {
		t.Fatal(err)
	}
}
