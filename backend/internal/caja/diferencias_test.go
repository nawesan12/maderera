package caja

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// «Al cerrar la caja faltan $ 5.000» (casos de la dueña, 14): las
// diferencias de cada persona en el mes, los turnos de una persona y, desde
// cada turno, sus ventas.
func TestDiferenciasPorPersonaYVentasDelTurno(t *testing.T) {
	e := armar(t)
	adm, idAdm := e.staff(t, "admin@prueba.test", "admin")
	_, idVen := e.staff(t, "vendedor@prueba.test", "vendedor")
	ctx := context.Background()

	abre := time.Date(2026, 10, 20, 9, 0, 0, 0, Argentina)
	cierra := abre.Add(9 * time.Hour)
	// El de la vendedora: tendría que haber 15.000 y contó 10.000.
	contado := 10_000.0
	t1 := e.turno(t, e.central, idVen, abre, &cierra, &contado)
	v1 := e.venta(t, "V-1", e.central, "efectivo", 5000, abre.Add(time.Hour), nil, true)
	v2 := e.venta(t, "V-2", e.central, "debito", 3000, abre.Add(2*time.Hour), nil, true)
	e.pool.Exec(ctx, `insert into cash_movements (session_id, tipo, monto, order_id, created_at) values
		($1, 'apertura', 10000, null, $2), ($1, 'venta', 5000, $3, $4)`, t1, abre, v1, abre.Add(time.Hour))
	e.pool.Exec(ctx, `update cash_sessions set cerrada_por = $2 where id = $1`, t1, idVen)
	// El del admin al día siguiente, en Aserradero: cuadra, y otro con 200 de más.
	cierra2 := cierra.Add(24 * time.Hour)
	cero, sobra := 0.0, 200.0
	e.turno(t, e.aserradero, idAdm, abre.Add(24*time.Hour), &cierra2, &cero)
	cierra3 := cierra.Add(48 * time.Hour)
	e.turno(t, e.aserradero, idAdm, abre.Add(48*time.Hour), &cierra3, &sobra)

	_, b := pedir(t, adm, "GET", e.u+"turnos-cerrados?periodo=2026-10", nil)
	var r struct {
		Filas    []TurnoCerrado        `json:"filas"`
		Total    int                   `json:"total"`
		Personas []DiferenciaDePersona `json:"personas"`
	}
	_ = json.Unmarshal([]byte(b), &r)
	if r.Total != 3 || len(r.Personas) != 2 {
		t.Fatalf("turnos: %s", b)
	}
	// Primero quien más faltó.
	if p := r.Personas[0]; p.ID != idVen || p.Turnos != 1 || p.ConDiferencia != 1 || p.Faltante != 5000 || p.Sobrante != 0 {
		t.Errorf("la vendedora: %+v", p)
	}
	if p := r.Personas[1]; p.ID != idAdm || p.Turnos != 2 || p.ConDiferencia != 1 || p.Faltante != 0 || p.Sobrante != 200 {
		t.Errorf("el admin: %+v", p)
	}

	// Solo los de la vendedora, con sus dos ventas (la del débito también).
	_, b = pedir(t, adm, "GET", e.u+"turnos-cerrados?periodo=2026-10&persona="+idVen, nil)
	r.Filas = nil
	_ = json.Unmarshal([]byte(b), &r)
	if r.Total != 1 || len(r.Filas) != 1 || r.Filas[0].ID != t1 || r.Filas[0].AbiertaPorID != idVen {
		t.Fatalf("de la vendedora: %s", b)
	}
	ventas := r.Filas[0].VentasDelTurno
	if len(ventas) != 2 || ventas[0].ID != v1 || ventas[0].Total != 5000 || ventas[1].ID != v2 || ventas[1].Medios[0] != "debito" {
		t.Errorf("ventas del turno: %+v", ventas)
	}
	if d := DiferenciaDelTurno(r.Filas[0]); d == nil || *d != -5000 {
		t.Errorf("diferencia: %v", d)
	}
}
