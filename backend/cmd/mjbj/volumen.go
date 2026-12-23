package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"mjbj/db"
	"mjbj/internal/auth"
	"mjbj/internal/migrar"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// volumenSQL son las etapas del año de datos (docs/volumen.md).
//
//go:embed volumen.sql
var volumenSQL string

// ClaveDeVolumen es la clave de los usuarios de prueba de la base de
// volumen: es una base descartable, sin nada de nadie.
const ClaveDeVolumen = "Volumen123"

// Las etapas que se cortan en tandas (`{{PARTE}}` de `{{PARTES}}`).
var partesDeVolumen = map[string]int{"stock": 6, "whatsapp_mensajes": 6, "bitacora": 10}

// correrVolumen llena una base NUEVA con un año de datos de una maderera de
// este tamaño, para medir las pantallas con volumen real. Es un subcomando
// oculto (no sale en el uso): solo corre sobre una base cuyo nombre diga
// «volumen» y que no tenga ventas, para que un DATABASE_URL equivocado no
// le meta 28.000 pedidos a nadie.
//
//	DATABASE_URL=postgres://…/mjbj_volumen mjbj volumen
func correrVolumen() error {
	cfg, err := plataforma.Cargar[plataforma.ConfigBase]()
	if err != nil {
		return err
	}
	ctx := context.Background()
	base, err := cfg.SQL()
	if err != nil {
		return err
	}
	defer base.Close()
	var nombre string
	if err := base.QueryRowContext(ctx, `SELECT current_database()`).Scan(&nombre); err != nil {
		return err
	}
	if !strings.Contains(nombre, "volumen") {
		return fmt.Errorf("la base se llama %q: el volumen solo va a una base cuyo nombre diga «volumen»", nombre)
	}
	if _, err := migrar.Correr(ctx, base, db.Migraciones, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		return err
	}
	var hay bool
	if err := base.QueryRowContext(ctx, `SELECT exists(SELECT 1 FROM orders)`).Scan(&hay); err != nil {
		return err
	}
	if hay {
		return errors.New("la base ya tiene pedidos: el volumen va a una base recién creada")
	}

	pool, err := cfg.Pool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	s := auth.Nuevo(auth.Config{}, pool)
	for _, u := range []struct {
		email string
		rol   sqlc.StaffRole
	}{
		{"volumen-admin@prueba.local", "admin"},
		{"volumen-vendedor1@prueba.local", "vendedor"},
		{"volumen-vendedor2@prueba.local", "vendedor"},
		{"volumen-vendedor3@prueba.local", "vendedor"},
		{"volumen-deposito@prueba.local", "deposito"},
		{"volumen-aserradero@prueba.local", "aserradero"},
		{"volumen-contador@prueba.local", "contador"},
	} {
		n := strings.TrimSuffix(strings.TrimPrefix(u.email, "volumen-"), "@prueba.local")
		if _, err := s.AltaDeStaff(ctx, u.email, ClaveDeVolumen, "Volumen "+n, u.rol); err != nil {
			return fmt.Errorf("usuario %s: %w", u.email, err)
		}
	}

	for _, e := range etapasDeVolumen(volumenSQL) {
		partes := partesDeVolumen[e.nombre]
		if partes == 0 {
			partes = 1
		}
		for p := range partes {
			sentencia := strings.NewReplacer("{{PARTE}}", strconv.Itoa(p), "{{PARTES}}", strconv.Itoa(partes)).Replace(e.sql)
			t := time.Now()
			// Sin argumentos, pgx la manda como una sola consulta simple: Postgres
			// corre todas las sentencias en una transacción implícita, y un
			// error deshace la etapa entera.
			if _, err := pool.Exec(ctx, sentencia); err != nil {
				return fmt.Errorf("etapa %s (%d/%d): %w", e.nombre, p+1, partes, err)
			}
			fmt.Printf("%-20s %d/%d  %v\n", e.nombre, p+1, partes, time.Since(t).Round(time.Millisecond))
			// Una pausa entre tandas: la máquina respira.
			time.Sleep(300 * time.Millisecond)
		}
	}
	t := time.Now()
	if _, err := pool.Exec(ctx, `VACUUM (ANALYZE)`); err != nil {
		return err
	}
	fmt.Printf("%-20s %v\n", "vacuum analyze", time.Since(t).Round(time.Millisecond))
	return nil
}

type etapaDeVolumen struct{ nombre, sql string }

// etapasDeVolumen corta el archivo en las etapas marcadas con «-- etapa: x».
func etapasDeVolumen(texto string) []etapaDeVolumen {
	var etapas []etapaDeVolumen
	for _, bloque := range strings.Split(texto, "\n-- etapa: ")[1:] {
		nombre, cuerpo, _ := strings.Cut(bloque, "\n")
		etapas = append(etapas, etapaDeVolumen{strings.TrimSpace(nombre), cuerpo})
	}
	return etapas
}
