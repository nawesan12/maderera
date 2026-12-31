// mjbj es el único binario del backend. El primer argumento dice qué parte
// corre: así hay una sola imagen de Docker y cada servicio del compose elige
// su papel.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
	// La base de zonas horarias adentro del binario: la imagen es distroless y
	// diez paquetes piden America/Argentina/Buenos_Aires.
	_ "time/tzdata"

	"context"

	"mjbj/db"
	"mjbj/internal/correo"
	"mjbj/internal/migrar"
	"mjbj/internal/plataforma"
	webcorreo "mjbj/web/correo"
)

func main() {
	if len(os.Args) < 2 {
		uso()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "correo":
		err = correrCorreo()
	case "api":
		err = correrAPI()
	case "worker":
		err = correrWorker()
	case "usuario":
		err = correrUsuario(os.Args[2:])
	case "migrar":
		err = correrMigrar()
	case "salud":
		err = salud(os.Args[2:])
	case "privados":
		err = correrPrivados()
	case "repartos":
		err = correrRepartos()
	case "fotos":
		err = correrFotos(os.Args[2:])
	case "moldava":
		err = correrMoldava(os.Args[2:])
	case "whatsapp":
		err = correrWhatsapp(os.Args[2:])
	case "arca":
		err = correrArca(os.Args[2:])
	case "volumen":
		// Oculto: llena una base de pruebas con un año de datos (docs/volumen.md).
		err = correrVolumen()
	default:
		uso()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mjbj:", err)
		os.Exit(1)
	}
}

func uso() {
	fmt.Fprintln(os.Stderr, `Uso: mjbj <servicio>

  api             la API (/api/v1), detrás de Caddy
  worker          la cola de trabajos y las tareas periódicas
  correo          el webmail (correo.<dominio>)
  migrar          aplica las migraciones de la base (y adopta las de drizzle)
  usuario         alta a mano: «usuario staff …» o «usuario cliente …»
  repartos        fija una vez el reparto entre circuitos de los recibos de
                  antes (los que no lo tienen); repetible
  privados        pasa a la carpeta privada los comprobantes de transferencia
                  y los documentos técnicos que quedaron en /subidas/
                  (repetible; ver docs/go/progreso.md)
  fotos cargar <carpeta>
                  revisa y copia a la biblioteca (CARPETA_BIBLIOTECA) las
                  fotos de producto por código (docs/fotos.md)
  fotos adjuntar [--probar]
                  les pone su foto a los productos sin ninguna foto que
                  tengan una medida con código de la biblioteca
  moldava importar [--probar] [--apagar-fuera]
  arca probar     pregunta a ARCA sin emitir nada: certificado, puntos de
                  venta y último número de cada tipo
                  carga el catálogo Moldava 2026 (perfiles, rubros y tiras);
                  repetible: la clave es el código de cada perfil
  whatsapp prueba la prueba de humo del día que se conecta el número: Meta
                  (token, número registrado, cuenta, webhook suscripto), la
                  URL pública del webhook (alta y firma) y el bot; sale con
                  error si algo no anda (docs/WHATSAPP.md)
  salud <url>     pide la URL y sale con error si no responde 200 (para el
                  healthcheck de Docker: la imagen no tiene curl)`)
}

func correrCorreo() error {
	log := plataforma.Registro("correo")
	cfg, err := plataforma.Cargar[correo.Config]()
	if err != nil {
		return err
	}
	app, err := correo.Nueva(cfg, webcorreo.Archivos(), log)
	if err != nil {
		return err
	}
	// La base es opcional: sin ella (o caída) el correo anda igual, sin las
	// fichas de clientes.
	erp, err := correo.AbrirERP(cfg.ERP, log)
	if err != nil {
		log.Warn("correo sin ERP: DATABASE_URL no sirve", "error", err)
	} else if erp != nil {
		defer erp.Cerrar()
		app.ConERP(erp)
	}
	go func() {
		for range time.Tick(10 * time.Minute) {
			app.Barrer()
		}
	}()
	return plataforma.Servir(cfg.Escuchar, app.Rutas(), log)
}

func salud(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("uso: mjbj salud <url>")
	}
	cliente := &http.Client{Timeout: 5 * time.Second}
	r, err := cliente.Get(args[0])
	if err != nil {
		return err
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("respondió %d", r.StatusCode)
	}
	return nil
}

func correrMigrar() error {
	log := plataforma.Registro("migrar")
	cfg, err := plataforma.Cargar[plataforma.ConfigBase]()
	if err != nil {
		return err
	}
	base, err := cfg.SQL()
	if err != nil {
		return err
	}
	defer base.Close()
	version, err := migrar.Correr(context.Background(), base, db.Migraciones, log)
	if err != nil {
		return err
	}
	log.Info("base al día", "version", version)
	return nil
}
