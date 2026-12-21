package mayorista

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

type entorno struct {
	s                  *Servicio
	general, variante  string
	sinPrecio, cliente string
	ses                *auth.Sesion
}

func (e *entorno) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.s.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (e *entorno) uno(t *testing.T, sql string, dest any, args ...any) {
	t.Helper()
	if err := e.s.pool.QueryRow(context.Background(), sql, args...).Scan(dest); err != nil {
		t.Fatal(err)
	}
}

// armar: la línea Moldava con dos medidas (una sin precio), la lista general
// y un revendedor con cuenta web y su ficha.
func armar(t *testing.T) *entorno {
	pool := pruebas.Base(t)
	e := &entorno{s: Nuevo(pool, silencio).ConCorreo(avisos.Nuevo(pool, email.Elegir(email.Config{}, silencio), "", silencio), "http://localhost")}
	var cat, prod string
	e.exec(t, `INSERT INTO branches (slug, name, sort_order) VALUES ('casa-central', 'Casa Central', 0), ('aserradero', 'Aserradero', 1) ON CONFLICT (slug) DO NOTHING`)
	e.uno(t, `INSERT INTO price_lists (slug, name, is_default) VALUES ('general', 'Lista general', true) RETURNING id`, &e.general)
	e.uno(t, `INSERT INTO categories (slug, name, description) VALUES ('molduras', 'Molduras', '') RETURNING id`, &cat)
	e.uno(t, `INSERT INTO products (slug, name, category_id, description, brand) VALUES ('contramarco', 'Contramarco 14x68', $1, '', 'Moldava') RETURNING id`, &prod, cat)
	e.uno(t, `INSERT INTO product_variants (product_id, sku, label) VALUES ($1, '10181', 'Tira de 3,05 m') RETURNING id`, &e.variante, prod)
	e.uno(t, `INSERT INTO product_variants (product_id, sku, label) VALUES ($1, '10182', 'Tira de 2,15 m') RETURNING id`, &e.sinPrecio, prod)
	e.exec(t, `INSERT INTO price_list_items (price_list_id, variant_id, price) VALUES ($1, $2, 10000)`, e.general, e.variante)
	e.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('u-revendedor', 'Maderas del Sur', 'sur@prueba.test')`)
	e.exec(t, `INSERT INTO profiles (user_id, role) VALUES ('u-revendedor', 'cliente')`)
	e.uno(t, `INSERT INTO customers (nombre, user_id, direccion, email) VALUES ('Maderas del Sur', 'u-revendedor', 'Av. Independencia 2450, Mar del Plata', 'sur@prueba.test') RETURNING id`, &e.cliente)
	e.ses = &auth.Sesion{UserID: "u-revendedor", Nombre: "Maderas del Sur", Rol: sqlc.UserRoleCliente}
	return e
}

func estado(err error) int {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return p.Estado
	}
	return 0
}

// Casos de la cuarta tanda, 66: la lista mayorista se asigna al revendedor,
// él ve Moldava con esos precios y el mínimo, y su pedido llega marcado.
func TestElRevendedorPideConSuListaYElMinimo(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := &auth.Sesion{UserID: "u-admin", Rol: sqlc.UserRoleStaff}
	e.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('u-admin', 'Admin', 'admin@prueba.test')`)

	// Sin lista mayorista no hay catálogo: ni con la general, ni con una
	// lista que no es mayorista.
	if _, err := e.s.CatalogoDe(ctx, e.ses); estado(err) != 404 {
		t.Fatalf("sin lista: %v", err)
	}
	if _, err := e.s.CrearLista(ctx, admin, FormLista{Nombre: " ", PedidoMinimo: 1}); estado(err) != 422 {
		t.Fatalf("sin nombre: %v", err)
	}
	menos := -20.0
	lista, err := e.s.CrearLista(ctx, admin, FormLista{Nombre: "Revendedores", Porcentaje: &menos, PedidoMinimo: 50000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.CrearLista(ctx, admin, FormLista{Nombre: "revendedores", PedidoMinimo: 1}); estado(err) != 422 {
		t.Fatalf("nombre repetido: %v", err)
	}
	e.exec(t, `UPDATE customers SET price_list_id = $1 WHERE id = $2`, lista, e.cliente)

	c, err := e.s.CatalogoDe(ctx, e.ses)
	if err != nil {
		t.Fatal(err)
	}
	if c.PedidoMinimo != 50000 || c.Lista != "Revendedores" || len(c.Productos) != 2 {
		t.Fatalf("catálogo: %+v", c)
	}
	var conPrecio, aConsultar *Producto
	for i := range c.Productos {
		if c.Productos[i].VarianteID == e.variante {
			conPrecio = &c.Productos[i]
		} else {
			aConsultar = &c.Productos[i]
		}
	}
	if conPrecio == nil || conPrecio.Precio == nil || *conPrecio.Precio != 8000 || aConsultar == nil || aConsultar.Precio != nil {
		t.Fatalf("el precio de la lista (general −20 %%) y la medida sin precio: %+v", c.Productos)
	}

	// Debajo del mínimo no pasa, y dice cuánto falta.
	_, err = e.s.Pedir(ctx, e.ses, FormPedido{Renglones: []Renglon{{e.variante, 5}}})
	if estado(err) != 422 {
		t.Fatalf("bajo el mínimo: %v", err)
	}
	var p *plataforma.Problema
	errors.As(err, &p)
	if !strings.Contains(p.Errores["renglones"], "te faltan") || !strings.Contains(p.Errores["renglones"], "10.000") {
		t.Fatalf("cuánto falta: %+v", p.Errores)
	}
	// Lo que no tiene precio, cantidades raras y productos de afuera, tampoco.
	for nombre, f := range map[string]FormPedido{
		"sin precio": {Renglones: []Renglon{{e.variante, 10}, {e.sinPrecio, 1}}},
		"fracción":   {Renglones: []Renglon{{e.variante, 6.5}}},
		"cero":       {Renglones: []Renglon{{e.variante, 0}}},
		"ajeno":      {Renglones: []Renglon{{"00000000-0000-4000-8000-000000000000", 10}}},
		"repetido":   {Renglones: []Renglon{{e.variante, 5}, {e.variante, 5}}},
	} {
		if _, err := e.s.Pedir(ctx, e.ses, f); estado(err) != 422 {
			t.Errorf("%s: %v", nombre, err)
		}
	}

	// Llega al mínimo: el pedido nace mayorista, con el precio de la lista,
	// a la dirección de la ficha, desde el aserradero y con la mercadería
	// reservada.
	ped, err := e.s.Pedir(ctx, e.ses, FormPedido{Renglones: []Renglon{{e.variante, 7}}, Notas: "Por la mañana"})
	if err != nil {
		t.Fatal(err)
	}
	if ped.Total != 56000 || !strings.HasPrefix(ped.Numero, "PED-") {
		t.Fatalf("pedido: %+v", ped)
	}
	var mayorista bool
	var entrega, direccion, sucursal, precio string
	if err := e.s.pool.QueryRow(ctx, `SELECT o.mayorista, o.tipo_entrega::text, o.direccion_entrega, b.slug, i.precio_unitario::text
		FROM orders o JOIN branches b ON b.id = o.branch_id JOIN order_items i ON i.order_id = o.id WHERE o.id = $1`, ped.ID).
		Scan(&mayorista, &entrega, &direccion, &sucursal, &precio); err != nil {
		t.Fatal(err)
	}
	if !mayorista || entrega != "envio" || !strings.Contains(direccion, "Independencia") || sucursal != "aserradero" || precio != "8000.00" {
		t.Fatalf("el pedido: %v %s %s %s %s", mayorista, entrega, direccion, sucursal, precio)
	}
	var avisos int
	e.uno(t, `SELECT count(*) FROM trabajos WHERE tipo = 'pedido.recibido'`, &avisos)
	if avisos != 1 {
		t.Fatalf("el aviso del pedido nuevo: %d", avisos)
	}
	panel, err := e.s.DelPanel(ctx)
	if err != nil || len(panel.Listas) != 1 || len(panel.Listas[0].Revendedores) != 1 || len(panel.Pedidos) != 1 {
		t.Fatalf("panel: %+v %v", panel, err)
	}

	// Cambiar el mínimo lo cambia para el próximo pedido.
	if err := e.s.GuardarLista(ctx, admin, lista, FormLista{Nombre: "Revendedores", Porcentaje: &menos, PedidoMinimo: 100000}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Pedir(ctx, e.ses, FormPedido{Renglones: []Renglon{{e.variante, 7}}}); estado(err) != 422 {
		t.Fatalf("el mínimo nuevo: %v", err)
	}
	if err := e.s.GuardarLista(ctx, admin, e.general, FormLista{Nombre: "x"}); estado(err) != 404 {
		t.Fatalf("la general no es mayorista: %v", err)
	}
}

// Casos de la cuarta tanda, 68: el PDF de Moldava sale con la lista que
// corresponde, y por correo al revendedor con el PDF adjunto.
func TestElPdfDeMoldavaConLaListaYPorCorreo(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := &auth.Sesion{UserID: "u-admin", Rol: sqlc.UserRoleStaff}
	e.exec(t, `INSERT INTO "user" (id, name, email) VALUES ('u-admin', 'Admin', 'admin@prueba.test')`)
	menos := -20.0
	lista, err := e.s.CrearLista(ctx, admin, FormLista{Nombre: "Revendedores", Porcentaje: &menos})
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.s.PdfDeLista(ctx, lista)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a.Datos, []byte("%PDF")) || !strings.HasPrefix(a.Nombre, "moldava-revendedores-") {
		t.Fatalf("PDF: %s %d", a.Nombre, len(a.Datos))
	}
	if _, err := e.s.PdfDeLista(ctx, "00000000-0000-4000-8000-000000000000"); estado(err) != 404 {
		t.Fatalf("lista que no existe: %v", err)
	}
	// El cliente sin lista recibe la general.
	g, err := e.s.PdfDelCliente(ctx, e.cliente)
	if err != nil || !strings.HasPrefix(g.Nombre, "moldava-lista-general-") {
		t.Fatalf("PDF de la general: %s %v", g.Nombre, err)
	}
	e.exec(t, `UPDATE customers SET price_list_id = $1 WHERE id = $2`, lista, e.cliente)
	para, err := e.s.MandarPorCorreo(ctx, admin, e.cliente)
	if err != nil || para != "sur@prueba.test" {
		t.Fatalf("correo: %s %v", para, err)
	}
	var evento, estadoLog string
	if err := e.s.pool.QueryRow(ctx, `SELECT evento, estado::text FROM notifications_log WHERE destinatario = 'sur@prueba.test'`).Scan(&evento, &estadoLog); err != nil {
		t.Fatal(err)
	}
	if evento != "lista_moldava" || estadoLog != "simulada" {
		t.Fatalf("registro: %s %s", evento, estadoLog)
	}
	e.exec(t, `UPDATE customers SET email = NULL WHERE id = $1`, e.cliente)
	e.exec(t, `UPDATE "user" SET email = 'otro@prueba.test' WHERE id = 'u-revendedor'`)
	if para, err := e.s.MandarPorCorreo(ctx, admin, e.cliente); err != nil || para != "otro@prueba.test" {
		t.Fatalf("sin correo en la ficha, el de la cuenta: %s %v", para, err)
	}
}
