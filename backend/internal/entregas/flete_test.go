package entregas

import (
	"context"
	"errors"
	"testing"
	"time"

	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El flete del viaje (casos de la cuarta tanda, 80): propio o de afuera con
// el fletero y lo que se le paga; con el gasto anotado, no cambia.
func TestFleteDelViaje(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	s := Nuevo(e.pool, silencio)
	ahora := time.Now().UTC()
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day()+1, 0, 0, 0, 0, time.UTC)
	tercerizado, fletero, costo := "tercerizado", " Fletes Pérez ", 45000.0
	id, err := s.GuardarViaje(ctx, ses, FormViaje{Fecha: hoy, Flete: &tercerizado, Fletero: &fletero, CostoFlete: &costo})
	if err != nil {
		t.Fatal(err)
	}
	vs, _ := s.Viajes(ctx)
	if len(vs) != 1 || vs[0].Flete != "tercerizado" || vs[0].Fletero != "Fletes Pérez" || vs[0].CostoFlete == nil || *vs[0].CostoFlete != 45000 || vs[0].GastoID != nil {
		t.Fatalf("el flete de afuera: %+v", vs)
	}
	// Cambiar el chofer sin mandar el flete lo deja como estaba.
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: hoy, Chofer: "Hugo"}); err != nil {
		t.Fatal(err)
	}
	if vs, _ = s.Viajes(ctx); vs[0].Flete != "tercerizado" || *vs[0].CostoFlete != 45000 {
		t.Fatalf("sin tocar el flete: %+v", vs[0])
	}
	var gasto string
	if err := e.pool.QueryRow(ctx, `insert into expenses (categoria, descripcion, importe, medio) values ('flete', 'Flete', 45000, 'transferencia') returning id`).Scan(&gasto); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `update viajes_de_reparto set gasto_id = $1 where id = $2`, gasto, id)
	otro := 50000.0
	var p *plataforma.Problema
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: hoy, CostoFlete: &otro}); !errors.As(err, &p) || p.Estado != 422 {
		t.Fatalf("con el gasto anotado no cambia: %v", err)
	}
	// Anulado el gasto, sí.
	e.exec(t, `update expenses set anulado_at = now() where id = $1`, gasto)
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: hoy, CostoFlete: &otro}); err != nil {
		t.Fatal(err)
	}
	propio := "propio"
	if _, err := s.GuardarViaje(ctx, ses, FormViaje{ID: id, Fecha: hoy, Flete: &propio}); err != nil {
		t.Fatal(err)
	}
	if vs, _ = s.Viajes(ctx); vs[0].Flete != "propio" || vs[0].CostoFlete != nil || vs[0].GastoID != nil {
		t.Fatalf("propio, sin costo: %+v", vs[0])
	}
}
