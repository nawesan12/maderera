package productos

import (
	"context"
	"errors"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// **El cero de más desde la ficha (casos, 39).** Igual que en la tabla de
// Precios: pregunta antes de guardar, y lo confirmado queda en el historial
// de precios (antes la ficha no lo anotaba y «Últimos cambios» no lo
// mostraba, así que no había cómo volverlo atrás).
func TestLaFichaPreguntaUnCeroDeMas(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := sqlc.StaffRoleAdmin
	e.staff(t, "duena@prueba.test", admin)
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'duena@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Laura", Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := Nuevo(e.pool, nil, silencio)
	ficha := FormProducto{Name: "Placa MDF", Slug: "placa-mdf", CategoryID: e.cat, Unit: "placa",
		FormaDeVenta: "entera", PrecioMediaPct: "50", AlicuotaIva: "21", Active: true,
		Variantes: []FormVariante{{SKU: "MDF18", Label: "18 mm", PrecioGeneral: "89000", StockCentral: "1", StockAserradero: "0"}}}
	id, err := s.Guardar(ctx, ses, ficha)
	if err != nil {
		t.Fatal(err)
	}
	var variante string
	if err := e.pool.QueryRow(ctx, `select id from product_variants where product_id = $1`, id).Scan(&variante); err != nil {
		t.Fatal(err)
	}
	ficha.ID, ficha.Variantes[0].ID = id, variante

	ficha.Variantes[0].PrecioGeneral = "890000"
	var p *plataforma.Problema
	if _, err := s.Guardar(ctx, ses, ficha); !errors.As(err, &p) || p.Errores["confirmar"] == "" || p.Errores["variantes.0.precioGeneral"] == "" {
		t.Fatalf("sin preguntar: %v", err)
	}
	var precio string
	_ = e.pool.QueryRow(ctx, `select price::text from price_list_items where variant_id = $1`, variante).Scan(&precio)
	if precio != "89000.00" {
		t.Fatalf("se guardó: %s", precio)
	}
	ficha.ConfirmarPrecios = true
	if _, err := s.Guardar(ctx, ses, ficha); err != nil {
		t.Fatalf("confirmado: %v", err)
	}
	var anotados int
	_ = e.pool.QueryRow(ctx, `select count(*) from price_history where variant_id = $1 and precio_anterior = 89000 and precio_nuevo = 890000
		and motivo = 'Desde la ficha del producto'`, variante).Scan(&anotados)
	if anotados != 1 {
		t.Fatalf("en el historial: %d", anotados)
	}
}
