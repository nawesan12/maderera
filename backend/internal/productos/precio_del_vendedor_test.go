package productos

import (
	"context"
	"errors"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// El vendedor da de alta un producto con su precio, pero el de una medida que
// ya existe lo cambia administración: desde la ficha cambiaba la lista
// aunque Precios es solo del admin (manual, 28/11/2026).
func TestElVendedorNoCambiaElPrecioDeUnaMedida(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	vendedor, admin := sqlc.StaffRoleVendedor, sqlc.StaffRoleAdmin
	e.staff(t, "vendedor@prueba.test", vendedor)
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'vendedor@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Diego", Rol: sqlc.UserRoleStaff, RolStaff: &vendedor}
	s := Nuevo(e.pool, nil, silencio)

	ficha := FormProducto{Name: "Placa MDF", Slug: "placa-mdf", CategoryID: e.cat, Unit: "placa",
		FormaDeVenta: "entera", PrecioMediaPct: "50", AlicuotaIva: "21", Active: true,
		Variantes: []FormVariante{{SKU: "MDF18", Label: "18 mm", PrecioGeneral: "89000", StockCentral: "1", StockAserradero: "0"}}}
	id, err := s.Guardar(ctx, ses, ficha)
	if err != nil {
		t.Fatalf("el alta con precio es del vendedor: %v", err)
	}
	var variante string
	if err := e.pool.QueryRow(ctx, `select id from product_variants where product_id = $1`, id).Scan(&variante); err != nil {
		t.Fatal(err)
	}
	ficha.ID, ficha.Variantes[0].ID = id, variante
	ficha.Name = "Placa MDF blanca"
	if _, err := s.Guardar(ctx, ses, ficha); err != nil {
		t.Fatalf("el resto de la ficha lo cambia: %v", err)
	}
	ficha.Variantes[0].PrecioGeneral = "91000"
	var campo *ErrorDeCampo
	if _, err := s.Guardar(ctx, ses, ficha); !errors.As(err, &campo) || campo.Campo != "variantes.0.precioGeneral" {
		t.Fatalf("el vendedor cambió el precio: %v", err)
	}
	ses.RolStaff = &admin
	if _, err := s.Guardar(ctx, ses, ficha); err != nil {
		t.Fatalf("el admin sí: %v", err)
	}
}
