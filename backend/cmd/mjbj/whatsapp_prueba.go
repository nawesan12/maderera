package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"mjbj/internal/plataforma"
	"mjbj/internal/whatsapp"
)

type configPruebaWhatsapp struct {
	Base     plataforma.ConfigBase
	WhatsApp whatsapp.Config
}

// mjbj whatsapp prueba: la prueba de humo del día que se conecta el número
// (docs/WHATSAPP.md, «El día de la conexión»). Se corre en el servidor, con
// las mismas variables que la API: `docker compose exec api /mjbj whatsapp
// prueba`. Sale con error si algo no anda.
func correrWhatsapp(args []string) error {
	if len(args) == 0 || args[0] != "prueba" {
		return fmt.Errorf("uso: mjbj whatsapp prueba")
	}
	cfg, err := plataforma.Cargar[configPruebaWhatsapp]()
	if err != nil {
		return err
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelar()
	pool, err := cfg.Base.Pool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	wa := whatsapp.Nuevo(pool, cfg.WhatsApp, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return imprimirPrueba(wa.PruebaDeHumo(ctx, nil))
}

// imprimirPrueba escribe un renglón por punto y devuelve error si alguno falló.
func imprimirPrueba(puntos []whatsapp.PuntoDeDiagnostico) error {
	errores := 0
	for _, p := range puntos {
		marca := map[string]string{"ok": "  bien ", "aviso": " ojo   ", "error": " FALLA "}[p.Estado]
		if marca == "" {
			marca = "  ?    "
		}
		if p.Estado == "error" {
			errores++
		}
		fmt.Printf("[%s] %s: %s\n", marca, p.Titulo, p.Detalle)
	}
	if errores > 0 {
		return fmt.Errorf("%d %s: WhatsApp todavía no está listo", errores, plural(errores, "punto falla", "puntos fallan"))
	}
	fmt.Println(strings.Repeat("-", 60))
	fmt.Println("Todo en orden. Falta escribirle al número desde un celular y ver que conteste.")
	return nil
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return uno
	}
	return varios
}
