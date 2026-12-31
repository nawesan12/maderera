package clientes

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
)

// Recorrido de los profesionales (31/12): un seguimiento para una ficha que
// ya no está daba 500 (la clave foránea); ahora 404 y con qué hacer.
func TestSeguimientoDeUnaFichaQueNoEsta(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('u-at2', 'Atención', 'at2@prueba.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ses := &auth.Sesion{UserID: "u-at2"}
	err := s.CrearGestion(ctx, ses, "00000000-0000-4000-8000-000000000000", "Llamar por el saldo", "", "")
	var p *plataforma.Problema
	if !errors.As(err, &p) || p.Estado != http.StatusNotFound {
		t.Fatalf("una ficha que no está: %v", err)
	}
}

// M4-033: el mismo seguimiento abierto dos veces (un doble envío) no deja
// dos tarjetas; cerrado el primero, se puede abrir otro igual.
func TestSeguimientoNoSeDuplica(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('u-at', 'Atención', 'at@prueba.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	var cliente string
	if err := pool.QueryRow(ctx, `insert into customers (nombre) values ('Sim Constructora del Sur') returning id::text`).Scan(&cliente); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ses := &auth.Sesion{UserID: "u-at"}
	if err := s.CrearGestion(ctx, ses, cliente, "Llamar por el saldo", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CrearGestion(ctx, ses, cliente, " llamar por el saldo ", "", ""); err == nil {
		t.Fatal("la segunda igual entró")
	}
	if _, err := pool.Exec(ctx, `update customer_follow_ups set etapa = 'cerrado'`); err != nil {
		t.Fatal(err)
	}
	if err := s.CrearGestion(ctx, ses, cliente, "Llamar por el saldo", "", ""); err != nil {
		t.Fatalf("con la anterior cerrada: %v", err)
	}
}
