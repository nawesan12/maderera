package clientes

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// El límite de cuenta corriente es crédito: lo pone el admin. El vendedor
// da de alta y corrige la ficha, pero no le da ni le cambia el límite
// (manual, 28/11/2026).
func TestElVendedorNoDaCredito(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, silencio)
	vendedor, admin := sqlc.StaffRoleVendedor, sqlc.StaffRoleAdmin
	ven := &auth.Sesion{UserID: "nadie", Nombre: "Diego", Rol: sqlc.UserRoleStaff, RolStaff: &vendedor}
	adm := &auth.Sesion{UserID: "nadie", Nombre: "Laura", Rol: sqlc.UserRoleStaff, RolStaff: &admin}

	if _, _, err := s.GuardarConID(ctx, ven, FormCliente{Nombre: "Carpintería Ledesma", LimiteCredito: "500000"}); err == nil {
		t.Fatal("el vendedor dio de alta con crédito")
	}
	id, _, err := s.GuardarConID(ctx, ven, FormCliente{Nombre: "Carpintería Ledesma"})
	if err != nil {
		t.Fatalf("el alta sin crédito es del vendedor: %v", err)
	}
	if _, _, err := s.GuardarConID(ctx, adm, FormCliente{ID: id, Nombre: "Carpintería Ledesma", LimiteCredito: "500000"}); err != nil {
		t.Fatalf("el admin da crédito: %v", err)
	}
	if _, _, err := s.GuardarConID(ctx, ven, FormCliente{ID: id, Nombre: "Carpintería Ledesma SRL", LimiteCredito: "500000"}); err != nil {
		t.Fatalf("el vendedor corrige la ficha sin tocar el límite: %v", err)
	}
	if _, _, err := s.GuardarConID(ctx, ven, FormCliente{ID: id, Nombre: "Carpintería Ledesma SRL", LimiteCredito: "900000"}); err == nil {
		t.Fatal("el vendedor subió el límite")
	}
}
