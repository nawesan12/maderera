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
