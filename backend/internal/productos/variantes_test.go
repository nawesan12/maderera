package productos

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/subidas"
)

// Los números con coma en todos los campos de la ficha (la clienta,
// 8/12/2026: «2,15», «18,5», «0,75»). «1.830» en una medida es 1830.
func TestNumeroDelCampo(t *testing.T) {
	for texto, quiero := range map[string]float64{
		"2,15": 2.15, "18,5": 18.5, "0,75": 0.75, "12.5": 12.5, "1.830": 1830, "1.250,5": 1250.5,
		" 2600 ": 2600, "3,05": 3.05,
	} {
		if got := NumeroDelCampo(texto); got != quiero {
			t.Errorf("NumeroDelCampo(%q) = %v, quería %v", texto, got, quiero)
		}
	}
	for _, malo := range []string{"", "abc", "12,5,3"} {
		if n := NumeroDelCampo(malo); n == n {
			t.Errorf("NumeroDelCampo(%q) = %v, quería NaN", malo, n)
		}
	}
}

func fichaConAtributos(cat string, vs ...FormVariante) FormProducto {
	return FormProducto{Name: "Melamina", Slug: "melamina", CategoryID: cat, Unit: "placa", FormaDeVenta: "entera",
		AlicuotaIva: "21", Active: true, Atributos: []string{"color", "espesor", "medida"}, Variantes: vs}
}

func TestValidarConAtributos(t *testing.T) {
	cat := "7b0e6f4e-1d2a-4c1b-9a51-2f3c4d5e6f70"
	p, e := Validar(fichaConAtributos(cat,
		FormVariante{SKU: "MEL-1", LargoMm: "2.600", AnchoMm: "1830", EspesorMm: "18,5", Color: "Blanco", PrecioGeneral: "84.500,50",
			Stocks: []FormStock{{Sucursal: cat, Stock: "1,5", Minimo: "0,75"}}},
	))
	if e != nil {
		t.Fatal(e)
	}
	v := p.Variantes[0]
	if !slices.Equal(p.Atributos, []string{"medida", "espesor", "color"}) {
		t.Errorf("atributos = %v", p.Atributos)
	}
	if v.Label != "2600 x 1830 mm · 18,5 mm · Blanco" {
		t.Errorf("etiqueta = %q", v.Label)
	}
	if *v.LargoMm != 2600 || *v.EspesorMm != 18.5 || v.PrecioGeneral != "84500.5" {
		t.Errorf("números: largo %v espesor %v precio %v", *v.LargoMm, *v.EspesorMm, v.PrecioGeneral)
	}
	if *v.Stocks[0].Stock != 1.5 || *v.Stocks[0].Minimo != 0.75 {
		t.Errorf("stock %v mínimo %v", *v.Stocks[0].Stock, *v.Stocks[0].Minimo)
	}

	// Dos variantes iguales no se pueden elegir en el sitio.
	_, e = Validar(fichaConAtributos(cat,
		FormVariante{SKU: "MEL-1", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "18", Color: "Blanco"},
		FormVariante{SKU: "MEL-2", LargoMm: "2600", AnchoMm: "1830", EspesorMm: "18", Color: "Blanco"},
	))
	if e == nil || e.Campo != "variantes.1.largoMm" || !strings.Contains(e.Mensaje, "igual a la 1") {
		t.Errorf("repetida: %+v", e)
	}

	// El libre necesita su nombre.
	f := fichaConAtributos(cat, FormVariante{SKU: "TOR-1", ValorLibre: `#12 x 2 1/2"`})
	f.Atributos = []string{"libre"}
	if _, e = Validar(f); e == nil || e.Campo != "atributoLibre" {
		t.Errorf("libre sin nombre: %+v", e)
	}
	f.AtributoLibre = "Medida"
	if p, e = Validar(f); e != nil || p.Variantes[0].Label != `#12 x 2 1/2"` || *p.AtributoLibre != "Medida" {
		t.Errorf("libre: %+v %+v", e, p)
	}
}

// El alta con atributos, espesor con decimales y fotos subidas antes de
// guardar: las fotos pasan al producto (la primera, principal; otra, atada a
// su variante), y la que nadie reclamó la borra la limpieza con su archivo.
func TestAltaConAtributosYFotosPendientes(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", "admin")
	var usuario string
	if err := e.pool.QueryRow(ctx, `select id from "user" where email = 'admin@prueba.test'`).Scan(&usuario); err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Persona"}
	carpeta := t.TempDir()
	s := Nuevo(e.pool, subidas.Nuevo(subidas.Config{Carpeta: carpeta}), silencio)

	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	subir := func() (string, string) {
		id, url, err := s.SubirFotoPendiente(ctx, usuario, png, "image/png")
		if err != nil {
			t.Fatal(err)
		}
		return id, url
	}
	principal, _ := subir()
	deVariante, _ := subir()
	huerfana, urlHuerfana := subir()

	uno := 1
	ficha := fichaConAtributos(e.cat,
		FormVariante{SKU: "PY-125", LargoMm: "2400", AnchoMm: "1200", EspesorMm: "12,5", Color: "Blanco", PrecioGeneral: "1000"},
		FormVariante{SKU: "PY-95", LargoMm: "2400", AnchoMm: "1200", EspesorMm: "9,5", Color: "Blanco", PrecioGeneral: "900"},
	)
	ficha.Fotos = []FotoDelAlta{{ID: principal}, {ID: deVariante, Variante: &uno}}
	id, err := s.Guardar(ctx, ses, ficha)
	if err != nil {
		t.Fatal(err)
	}

	f, err := s.Ficha(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Atributos, []string{"medida", "espesor", "color"}) {
		t.Errorf("atributos = %v", f.Atributos)
	}
	if got := *f.Variantes[0].EspesorMm; got != 12.5 {
		t.Errorf("espesor = %v", got)
	}
	var entero int
	if err := e.pool.QueryRow(ctx, `select espesor_mm from product_variants where sku = 'PY-95'`).Scan(&entero); err != nil || entero != 10 {
		t.Errorf("espesor_mm del 9,5 = %d (%v): el disparador lo redondea", entero, err)
	}
	if f.Variantes[1].Label != "2400 x 1200 mm · 9,5 mm · Blanco" {
		t.Errorf("etiqueta = %q", f.Variantes[1].Label)
	}
	if len(f.Galeria) != 2 || f.Imagen == "" || f.Galeria[0].VarianteID != nil ||
		f.Galeria[1].VarianteID == nil || *f.Galeria[1].VarianteID != f.Variantes[1].ID {
		t.Fatalf("galería: %+v", f.Galeria)
	}

	// La foto se suelta de su variante y se vuelve a atar.
	if _, err := s.FotoDeVariante(ctx, f.Galeria[1].ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FotoDeVariante(ctx, f.Galeria[1].ID, &f.Variantes[0].ID); err != nil {
		t.Fatal(err)
	}
	otro := "7b0e6f4e-1d2a-4c1b-9a51-2f3c4d5e6f70"
	if _, err := s.FotoDeVariante(ctx, f.Galeria[1].ID, &otro); err == nil {
		t.Error("ató la foto a una variante de otro producto")
	}

	// La huérfana: nadie la reclamó. Con un día de vida sigue; vencida, se va.
	if n, err := s.LimpiarFotosPendientes(ctx, VidaDeFotoPendiente); err != nil || n != 0 {
		t.Fatalf("limpió %d (%v) antes de tiempo", n, err)
	}
	if _, err := e.pool.Exec(ctx, `update fotos_pendientes set created_at = now() - interval '2 days' where id = $1`, huerfana); err != nil {
		t.Fatal(err)
	}
	if n, err := s.LimpiarFotosPendientes(ctx, VidaDeFotoPendiente); err != nil || n != 1 {
		t.Fatalf("limpió %d (%v)", n, err)
	}
	if _, err := os.Stat(filepath.Join(carpeta, strings.TrimPrefix(urlHuerfana, "/subidas/"))); !os.IsNotExist(err) {
		t.Errorf("el archivo de la huérfana sigue: %v", err)
	}
	// Borrar una que ya no está no es error.
	if err := s.BorrarFotoPendiente(ctx, huerfana); err != nil {
		t.Error(err)
	}
}
