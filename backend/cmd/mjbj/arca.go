package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"mjbj/internal/facturacion"
	"mjbj/internal/plataforma"
)

// mjbj arca probar: lo que contesta ARCA con el certificado cargado, sin
// pedir CAE ni tocar la numeración (para conectar el de producción).
func correrArca(args []string) error {
	if len(args) == 0 || args[0] != "probar" {
		return errors.New("uso: mjbj arca probar")
	}
	base, err := plataforma.Cargar[plataforma.ConfigBase]()
	if err != nil {
		return err
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelar()
	pool, err := base.Pool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	p, err := facturacion.Nuevo(pool, log).ProbarArca(ctx)
	if err != nil {
		return err
	}
	fmt.Print(p.Texto())
	return nil
}
