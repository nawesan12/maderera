package productos

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/subidas"
)

// **La medida sacada sin querer (casos, 40).** Antes la medida sacada seguía
// en la ficha al volver a abrirla y el próximo «Guardar» la volvía a poner;
// cargarla de nuevo chocaba con su código sin decir por qué. Ahora sale de
// la ficha, queda en «Medidas sacadas» con su precio y su stock, en la
// bitácora, y vuelve con un toque.
func TestLaMedidaSacadaSeVuelveAPoner(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", "admin")
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'admin@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Laura"}
	s := Nuevo(e.pool, nil, silencio)
	ficha := fichaConAtributos(e.cat,
		FormVariante{SKU: "MEL-18", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "18", Color: "Blanco", PrecioGeneral: "84500", StockCentral: "7"},
		FormVariante{SKU: "MEL-15", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "15", Color: "Blanco", PrecioGeneral: "79000", StockCentral: "3"},
	)
	id, err := s.Guardar(ctx, ses, ficha)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := s.Ficha(ctx, id)
	ficha.ID = id
	for i := range ficha.Variantes {
		ficha.Variantes[i].ID = f.Variantes[i].ID
	}
	sacada := f.Variantes[1].ID

	// Saca la de 15 sin querer.
	ficha.Variantes = ficha.Variantes[:1]
	if _, err := s.Guardar(ctx, ses, ficha); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Ficha(ctx, id)
	if len(f.Variantes) != 1 || len(f.DadasDeBaja) != 1 || f.DadasDeBaja[0].ID != sacada {
		t.Fatalf("la ficha: %d medidas, sacadas %+v", len(f.Variantes), f.DadasDeBaja)
	}
	var anotada int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where descripcion like 'Sacó la medida % (MEL-15) de Melamina'`).Scan(&anotada)
	if anotada != 1 {
		t.Fatalf("bitácora: %d", anotada)
	}
	// Otro guardado no la vuelve a poner.
	if _, err := s.Guardar(ctx, ses, ficha); err != nil {
		t.Fatal(err)
	}
	if f, _ = s.Ficha(ctx, id); len(f.Variantes) != 1 {
		t.Fatalf("volvió sola: %d", len(f.Variantes))
	}
	// Cargarla de nuevo dice dónde está.
	otra := ficha
	otra.Variantes = append(append([]FormVariante{}, ficha.Variantes...), FormVariante{SKU: "MEL-15", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "15", Color: "Blanco", PrecioGeneral: "79000"})
	var campo *ErrorDeCampo
	if _, err := s.Guardar(ctx, ses, otra); !errors.As(err, &campo) || !strings.Contains(campo.Mensaje, "volvé a ponerla") {
		t.Fatalf("cargarla de nuevo: %v", err)
	}

	m, err := s.VolverAPonerMedida(ctx, ses, id, sacada)
	if err != nil || !strings.Contains(m, "MEL-15") {
		t.Fatalf("volver a ponerla: %q %v", m, err)
	}
	f, _ = s.Ficha(ctx, id)
	if len(f.Variantes) != 2 || len(f.DadasDeBaja) != 0 || f.Variantes[1].PrecioGeneral != "79000.00" {
		t.Fatalf("de vuelta: %+v", f.Variantes)
	}
	if _, err := s.VolverAPonerMedida(ctx, ses, id, sacada); err == nil {
		t.Fatal("dos veces")
	}
}

// **La foto sacada sin querer (casos, 40).** Antes se borraba del disco en
// el acto y sin bitácora. Ahora queda treinta días: se recupera en su lugar,
// y la limpieza borra el archivo recién después.
func TestLaFotoSacadaSeRecupera(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", "admin")
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'admin@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Laura"}
	carpeta := t.TempDir()
	s := Nuevo(e.pool, subidas.Nuevo(subidas.Config{Carpeta: carpeta}), silencio)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	foto, url, err := s.SubirFotoPendiente(ctx, usuario, png, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	ficha := fichaConAtributos(e.cat, FormVariante{SKU: "MEL-18", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "18", Color: "Blanco", PrecioGeneral: "84500"})
	ficha.Fotos = []FotoDelAlta{{ID: foto}}
	id, err := s.Guardar(ctx, ses, ficha)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := s.Ficha(ctx, id)
	imagen := f.Galeria[0].ID
	archivo := filepath.Join(carpeta, strings.TrimPrefix(url, "/subidas/"))

	if _, err := s.BorrarImagen(ctx, ses, imagen); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Ficha(ctx, id)
	if len(f.Galeria) != 0 || len(f.FotosSacadas) != 1 {
		t.Fatalf("sacada: galería %d, sacadas %d", len(f.Galeria), len(f.FotosSacadas))
	}
	if _, err := os.Stat(archivo); err != nil {
		t.Fatalf("el archivo se borró: %v", err)
	}
	if _, err := s.RecuperarImagen(ctx, ses, imagen); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Ficha(ctx, id)
	if len(f.Galeria) != 1 || f.Galeria[0].ID != imagen || len(f.FotosSacadas) != 0 {
		t.Fatalf("recuperada: %+v %+v", f.Galeria, f.FotosSacadas)
	}
	var anotadas int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where descripcion in ('Sacó una foto de Melamina', 'Recuperó una foto de Melamina')`).Scan(&anotadas)
	if anotadas != 2 {
		t.Fatalf("bitácora: %d", anotadas)
	}

	// Pasados los treinta días, la limpieza la borra con su archivo.
	if _, err := s.BorrarImagen(ctx, ses, imagen); err != nil {
		t.Fatal(err)
	}
	if n, err := s.LimpiarFotosSacadas(ctx, VidaDeFotoSacada); err != nil || n != 0 {
		t.Fatalf("antes de tiempo: %d %v", n, err)
	}
	if _, err := e.pool.Exec(ctx, `update fotos_sacadas set sacada_at = now() - interval '31 days'`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.LimpiarFotosSacadas(ctx, VidaDeFotoSacada); err != nil || n != 1 {
		t.Fatalf("limpieza: %d %v", n, err)
	}
	if _, err := os.Stat(archivo); !os.IsNotExist(err) {
		t.Fatalf("el archivo sigue: %v", err)
	}
	if _, err := s.RecuperarImagen(ctx, ses, imagen); err == nil {
		t.Fatal("se recuperó una borrada")
	}
}
