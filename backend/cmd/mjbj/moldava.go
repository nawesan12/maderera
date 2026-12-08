package main

import (
	"context"
	"fmt"
	"strings"

	"mjbj/internal/moldava"
	"mjbj/internal/plataforma"
)

type configMoldava struct {
	Base plataforma.ConfigBase
}

// mjbj moldava importar [--probar] [--apagar-fuera]: carga el catálogo
// Moldava 2026 (internal/moldava). Repetible: la clave es el código.
func correrMoldava(args []string) error {
	const usoMoldava = "uso: mjbj moldava importar [--probar] [--apagar-fuera]"
	if len(args) == 0 || args[0] != "importar" {
		return fmt.Errorf(usoMoldava)
	}
	var op moldava.Opciones
	for _, a := range args[1:] {
		switch a {
		case "--probar":
			op.Probar = true
		case "--apagar-fuera":
			op.ApagarFuera = true
		default:
			return fmt.Errorf("no conozco «%s»; %s", a, usoMoldava)
		}
	}
	cfg, err := plataforma.Cargar[configMoldava]()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := cfg.Base.Pool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	r, err := moldava.Importar(ctx, pool, op)
	if err != nil {
		return err
	}
	if op.Probar {
		fmt.Println("Con --probar no se guardó nada. Esto es lo que haría:")
	}
	fmt.Printf("Rubros: %d nuevos, %d al día.\n", r.RubrosCreados, r.RubrosActualizados)
	fmt.Printf("Productos: %d nuevos, %d actualizados.\n", r.ProductosCreados, r.ProductosActualizados)
	fmt.Printf("Medidas: %d nuevas, %d actualizadas.\n", r.MedidasCreadas, r.MedidasActualizadas)
	if len(r.FueraDelCatalogo) > 0 {
		que := "siguen activos (con --apagar-fuera se dan de baja)"
		if op.ApagarFuera {
			que = fmt.Sprintf("dados de baja: %d", r.Apagados)
		}
		fmt.Printf("De Moldava y fuera del catálogo, %s:\n  %s\n", que, strings.Join(r.FueraDelCatalogo, "\n  "))
	}
	fmt.Println("Sin precios: el catálogo no los trae. Se cargan desde el panel (Precios).")
	return nil
}
