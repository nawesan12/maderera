package moldava

import (
	"context"
	"testing"

	"mjbj/internal/pruebas"
)

func TestPerfilesDelCatalogo(t *testing.T) {
	ps, err := Perfiles()
	if err != nil {
		t.Fatal(err)
	}
	// 36 molduras (grilla de la pág. 5) y 35 listones (págs. 21 y 22).
	if len(ps) != 71 {
		t.Fatalf("perfiles: %d, el catálogo tiene 71", len(ps))
	}
	porRubro := map[string]int{}
	for _, p := range ps {
		porRubro[p.Rubro.Slug]++
	}
	for rubro, n := range map[string]int{"contramarcos": 6, "zocalos": 6, "listoneria": 35, "rinconeros": 5, "mediacanas": 3} {
		if porRubro[rubro] != n {
			t.Errorf("%s: %d, van %d", rubro, porRubro[rubro], n)
		}
	}

	var contramarco, zocalo Perfil
	for _, p := range ps {
		switch p.Codigo {
		case "9061":
			contramarco = p
		case "9076":
			zocalo = p
		}
	}
	if got := contramarco.Medidas(); len(got) != 2 || got[0].SKU != "9061" || got[0].Etiqueta != "Tira de 3,05 m" ||
		got[1].SKU != "9061-215" || got[1].LargoMm != 2150 {
		t.Errorf("medidas del contramarco: %+v", got)
	}
	if got := zocalo.Medidas(); len(got) != 1 || got[0].SKU != "9076" || got[0].LargoMm != 3050 {
		t.Errorf("medidas del zócalo: %+v", got)
	}
	if zocalo.Nombre() != "Zócalo 14x68 mm · 9076" || zocalo.Slug() != "moldava-zocalo-9076" {
		t.Errorf("zócalo: %q %q", zocalo.Nombre(), zocalo.Slug())
	}
	if want := `Contramarco Moldava de pino finger joint, sin nudos. Sección de 9 × 56 mm (1/2" × 2 1/2"). Se vende por tira de 3,05 m o de 2,15 m.`; contramarco.Descripcion() != want {
		t.Errorf("descripción: %q", contramarco.Descripcion())
	}
}

func TestImportarEsRepetible(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()

	// Lo que puede haber antes: un producto de ejemplo de la marca, de 2,40 m,
	// y el código 9076 cargado a mano en otro producto con su precio.
	if _, err := pool.Exec(ctx, `
		INSERT INTO categories (slug, name) VALUES ('molduras', 'Molduras');
		INSERT INTO products (slug, name, category_id, brand, unit)
			SELECT 'moldura-zocalo-moldava', 'Moldura Zócalo Moldava', id, 'Moldava', 'metro_lineal' FROM categories WHERE slug = 'molduras';
		INSERT INTO product_variants (product_id, sku, label, largo_mm)
			SELECT id, 'MOL-ZOC-070', '7cm x 2.40m', 2400 FROM products WHERE slug = 'moldura-zocalo-moldava';
		INSERT INTO products (slug, name, category_id, unit, description)
			SELECT 'zocalo-9076-viejo', 'ZOCALO PINO FINGUER', id, 'unidad', 'Escrita a mano' FROM categories WHERE slug = 'molduras';
		INSERT INTO product_variants (product_id, sku, label)
			SELECT id, '9076', 'x 3.05' FROM products WHERE slug = 'zocalo-9076-viejo';`); err != nil {
		t.Fatal(err)
	}

	// Probando no queda nada.
	r, err := Importar(ctx, pool, Opciones{Probar: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.ProductosCreados != 70 || r.ProductosActualizados != 1 {
		t.Fatalf("probando: %+v", r)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE unit = 'tira'`).Scan(&n)
	if n != 0 {
		t.Fatalf("--probar guardó %d productos", n)
	}

	r, err = Importar(ctx, pool, Opciones{})
	if err != nil {
		t.Fatal(err)
	}
	// 71 perfiles: 70 nuevos y el 9076, que ya estaba. 77 medidas: 71 de
	// 3,05 y 6 de 2,15 (una ya existía).
	if r.RubrosCreados != 13 || r.ProductosCreados != 70 || r.ProductosActualizados != 1 ||
		r.MedidasCreadas != 76 || r.MedidasActualizadas != 1 {
		t.Fatalf("primera vez: %+v", r)
	}
	if len(r.FueraDelCatalogo) != 1 || r.Apagados != 0 {
		t.Fatalf("fuera del catálogo: %+v", r)
	}

	// El 9076 se quedó con su producto (y su descripción escrita a mano),
	// ahora con el nombre, la unidad y el rubro del catálogo.
	var nombre, unidad, rubro, desc string
	if err := pool.QueryRow(ctx, `SELECT p.name, p.unit::text, s.slug, p.description FROM products p
		JOIN subcategories s ON s.id = p.subcategory_id WHERE p.slug = 'zocalo-9076-viejo'`).Scan(&nombre, &unidad, &rubro, &desc); err != nil {
		t.Fatal(err)
	}
	if nombre != "Zócalo 14x68 mm · 9076" || unidad != "tira" || rubro != "zocalos" || desc != "Escrita a mano" {
		t.Errorf("9076: %q %q %q %q", nombre, unidad, rubro, desc)
	}

	// La segunda vez no crea nada.
	r, err = Importar(ctx, pool, Opciones{ApagarFuera: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.RubrosCreados != 0 || r.ProductosCreados != 0 || r.MedidasCreadas != 0 ||
		r.ProductosActualizados != 71 || r.MedidasActualizadas != 77 || r.Apagados != 1 {
		t.Fatalf("segunda vez: %+v", r)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE unit = 'tira' AND brand = 'Moldava' AND active`).Scan(&n)
	if n != 71 {
		t.Errorf("productos por tira: %d", n)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM product_variants v JOIN products p ON p.id = v.product_id
		JOIN subcategories s ON s.id = p.subcategory_id WHERE s.slug = 'contramarcos' AND v.largo_mm = 2150`).Scan(&n)
	if n != 6 {
		t.Errorf("contramarcos de 2,15: %d", n)
	}
	var activo bool
	_ = pool.QueryRow(ctx, `SELECT active FROM products WHERE slug = 'moldura-zocalo-moldava'`).Scan(&activo)
	if activo {
		t.Error("el de ejemplo de 2,40 m sigue activo con --apagar-fuera")
	}
}
