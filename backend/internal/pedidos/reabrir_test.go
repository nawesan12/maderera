package pedidos

import (
	"context"
	"testing"

	"mjbj/internal/sqlc"
)

// **El presupuesto rechazado sin querer (casos, 40).** Vuelve al estado que
// tenía (enviado), sin mandarle otro aviso al cliente y sin el motivo del
// rechazo. Uno que no está rechazado no se «reabre».
func TestElPresupuestoRechazadoSeVuelveAAbrir(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.presupuesto(t, ses, 1)
	avisos := func() float64 {
		return e.numero(t, `select count(*) from trabajos where tipo = 'presupuesto.enviado' and carga->>'quoteId' = $1`, id)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, "enviado"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.CambiarEstadoPresupuestoConMotivo(ctx, ses, id, "rechazado", "Precio"); err != nil {
		t.Fatal(err)
	}
	r, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, EstadoReabrir)
	if err != nil || r.Estado != "enviado" {
		t.Fatalf("reabrir: %+v %v", r, err)
	}
	if est := e.texto(t, `select estado::text || '|' || coalesce(motivo_rechazo, '') from quotes where id = $1`, id); est != "enviado|" {
		t.Fatalf("quedó %s", est)
	}
	if n := avisos(); n != 1 {
		t.Fatalf("le volvió a avisar al cliente: %v", n)
	}
	if n := e.numero(t, `select count(*) from audit_log where entidad_id = $1 and descripcion like 'Volvió a abrir%'`, id); n != 1 {
		t.Fatalf("bitácora: %v", n)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, EstadoReabrir); err == nil {
		t.Fatal("reabrió uno que no estaba rechazado")
	}
}
