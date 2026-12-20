package db_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"mjbj/db"
	"mjbj/internal/pruebas"
)

// La 00720 siembra las tres zonas del brief en una base que no las tiene, y
// no toca la que ya existe con ese nombre: una zona apagada o con otra
// tarifa desde el panel queda como la dejaron. Correrla dos veces no
// duplica nada.
func TestMigracion00720(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	crudo, err := fs.ReadFile(db.Migraciones, "migraciones/00720_zonas_de_envio_del_brief.sql")
	if err != nil {
		t.Fatal(err)
	}
	texto := string(crudo)
	up, _, _ := strings.Cut(texto[strings.Index(texto, "-- +goose Up"):], "-- +goose Down")

	if _, err := pool.Exec(ctx, `DELETE FROM shipping_zones`); err != nil {
		t.Fatal(err)
	}
	// Tandil la apagó el admin y le puso tarifa: se queda así.
	if _, err := pool.Exec(ctx, `INSERT INTO shipping_zones (nombre, costo, activa) VALUES ('Tandil', 5000, false)`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	filas, err := pool.Query(ctx, `SELECT nombre, activa, a_cotizar, costo::float8 FROM shipping_zones ORDER BY nombre`)
	if err != nil {
		t.Fatal(err)
	}
	defer filas.Close()
	var vistas []string
	for filas.Next() {
		var nombre string
		var activa, aCotizar bool
		var costo float64
		if err := filas.Scan(&nombre, &activa, &aCotizar, &costo); err != nil {
			t.Fatal(err)
		}
		vistas = append(vistas, nombre)
		switch nombre {
		case "Tandil":
			if activa || costo != 5000 {
				t.Errorf("Tandil cambió: activa=%v costo=%v", activa, costo)
			}
		default:
			if !activa || !aCotizar || costo != 0 {
				t.Errorf("%s: activa=%v aCotizar=%v costo=%v", nombre, activa, aCotizar, costo)
			}
		}
	}
	if strings.Join(vistas, "|") != "Mar del Plata|Necochea|Tandil" {
		t.Fatalf("zonas: %v", vistas)
	}
}
