package clientes

import (
	"context"
	"errors"
	"testing"

	"mjbj/internal/fichas"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// 31/12/2026: la ficha que se unió con otra dice a cuál (la ficha la
// enlaza), y no recibe movimientos ni precio especial. Vale también para la
// ficha web que se vinculó con la del mostrador.
func TestLaFichaUnidaDiceAdondeFueYNoSeUsa(t *testing.T) {
	pool := pruebas.Base(t)
	b := base{t, pool}
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	b.exec(`insert into "user" (id, name, email, email_verified, created_at, updated_at) values
		('admin-a', 'Marta', 'marta@a.test', true, now(), now()), ('web-a', 'Ana', 'ana@a.test', true, now(), now())`)
	adm := sesionDe("admin-a", sqlc.StaffRoleAdmin)
	queda := b.uno(`insert into customers (nombre) values ('Obra Norte') returning id::text`)
	sale := b.uno(`insert into customers (nombre) values ('Obra Norte (repetida)') returning id::text`)
	if _, err := s.UnirFichas(ctx, adm, queda, sale); err != nil {
		t.Fatal(err)
	}
	f, err := s.Obtener(ctx, sale)
	if err != nil || f.UnidaA == nil || f.UnidaA.ID != queda || f.UnidaA.Nombre != "Obra Norte" {
		t.Fatalf("la que salió no dice adónde fue: %+v %v", f.UnidaA, err)
	}
	if v, _ := s.Obtener(ctx, queda); v.UnidaA != nil {
		t.Fatalf("la que queda dice que se unió: %+v", v.UnidaA)
	}
	if err := s.Movimiento(ctx, adm, sale, "ajuste", "1000", "Prueba"); !errors.Is(err, fichas.ErrApagada) {
		t.Fatalf("movimiento en la ficha unida: %v", err)
	}
	pct := 10.0
	if _, err := s.PrecioEspecial(ctx, adm, sale, nil, &pct); !errors.Is(err, fichas.ErrApagada) {
		t.Fatalf("precio especial en la ficha unida: %v", err)
	}
	// Si la que quedó se une después con una tercera, la primera lleva a la
	// última.
	tercera := b.uno(`insert into customers (nombre) values ('Obra Norte SRL') returning id::text`)
	if _, err := s.UnirFichas(ctx, adm, tercera, queda); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.Obtener(ctx, sale); f.UnidaA == nil || f.UnidaA.ID != tercera {
		t.Fatalf("la cadena no llega a la última: %+v", f.UnidaA)
	}

	// La ficha web vinculada con la del mostrador.
	panel := b.uno(`insert into customers (nombre, email) values ('Ana del mostrador', 'ana@a.test') returning id::text`)
	web := b.uno(`insert into customers (nombre, email, user_id) values ('Ana', 'ana@a.test', 'web-a') returning id::text`)
	if _, err := s.VincularCuentaWeb(ctx, adm, panel, web); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.Obtener(ctx, web); f.UnidaA == nil || f.UnidaA.ID != panel {
		t.Fatalf("la ficha web no dice adónde fue: %+v", f.UnidaA)
	}
	// Una inactiva que no se unió con nada: sin enlace, y tampoco se usa.
	sola := b.uno(`insert into customers (nombre, active) values ('Vieja', false) returning id::text`)
	if f, _ := s.Obtener(ctx, sola); f.UnidaA != nil {
		t.Fatalf("una inactiva suelta dice que se unió: %+v", f.UnidaA)
	}
	if err := s.Movimiento(ctx, adm, sola, "ajuste", "1000", ""); !errors.Is(err, fichas.ErrApagada) {
		t.Fatalf("movimiento en una inactiva: %v", err)
	}
}
