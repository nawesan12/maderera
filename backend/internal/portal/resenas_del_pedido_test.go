package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"mjbj/internal/avisos"
)

type despachosDePrueba struct {
	mu    sync.Mutex
	lista []avisos.Despacho
}

func (d *despachosDePrueba) Despachar(_ context.Context, x avisos.Despacho) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lista = append(d.lista, x)
}

// Casos, 34: entregado el pedido, el correo que pide la reseña sale una sola
// vez (aunque la tarea corra dos veces), no a quien se dio de baja, y desde
// el enlace del pedido se opina sin cuenta; la reseña queda pendiente.
func TestLaResenaDespuesDeComprar(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	q := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cat := q(`insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	prod := q(`insert into products (slug, name, category_id, description) values ('fenolico', 'Fenólico', $1, '') returning id`, cat)
	variante := q(`insert into product_variants (product_id, sku, label) values ($1, 'F18', '18 mm') returning id`, prod)
	pedido := func(numero, correo string, hace time.Duration) (string, string) {
		id := q(`insert into orders (numero, contacto_nombre, contacto_email, total, subtotal, medio_pago, estado, estado_pago, public_token, entregado_at)
			values ($1, 'Ana Gómez', $2, 1000, 1000, 'transferencia', 'entregado', 'pagado', gen_random_uuid(), now() - $3::interval) returning id`,
			numero, correo, hace.String())
		q(`insert into order_items (order_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
			values ($1, $2, 'Fenólico 18 mm', 'unidad', 1, 1000, 1000, 0) returning id`, id, variante)
		return id, q(`select public_token::text from orders where id = $1`, id)
	}
	listo, token := pedido("PED-3001", "ana@prueba.test", 72*time.Hour)
	pedido("PED-3002", "reciente@prueba.test", 2*time.Hour) // todavía no
	pedido("PED-3003", "baja@prueba.test", 72*time.Hour)    // se dio de baja
	q(`insert into bajas_de_correo (email, origen) values ('baja@prueba.test', 'enlace') returning email`)

	d := &despachosDePrueba{}
	s := Nuevo(e.pool)
	for i := 0; i < 2; i++ {
		if _, err := s.PedirResenas(ctx, d, "https://mjbj.test", "secreto", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.lista) != 1 || d.lista[0].Para != "ana@prueba.test" || d.lista[0].EntidadID != listo ||
		!strings.Contains(d.lista[0].Correo.HTML, "/pedido/PED-3001?t="+token+"#opinar") || !strings.Contains(d.lista[0].Correo.HTML, "/baja?e=") {
		t.Fatalf("despachos: %+v", d.lista)
	}

	// Desde el enlace: el producto aparece para opinar; sin token, nada.
	_, cuerpo := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/pedidos/PED-3001/seguimiento?t="+token, nil)
	var seg Seguimiento
	_ = json.Unmarshal([]byte(cuerpo), &seg)
	if len(seg.ParaOpinar) != 1 || seg.ParaOpinar[0].YaOpino {
		t.Fatalf("para opinar: %s", cuerpo)
	}
	u := e.srv.URL + "/api/v1/pedidos/PED-3001/resenas"
	if c, _ := pedir(t, http.DefaultClient, "POST", u, map[string]any{"productId": prod, "estrellas": 5}); c != 404 {
		t.Fatalf("sin token: %d", c)
	}
	if c, b := pedir(t, http.DefaultClient, "POST", u, map[string]any{"t": token, "productId": prod, "estrellas": 5, "texto": "Llegó perfecto"}); c != 200 {
		t.Fatalf("opinar: %d %s", c, b)
	}
	if c, _ := pedir(t, http.DefaultClient, "POST", u, map[string]any{"t": token, "productId": prod, "estrellas": 4}); c != 409 {
		t.Fatalf("dos veces: %d", c)
	}
	var estado, nombre string
	if err := e.pool.QueryRow(ctx, `select estado::text, nombre from product_reviews where order_id = $1`, listo).Scan(&estado, &nombre); err != nil {
		t.Fatal(err)
	}
	if estado != "pendiente" || nombre != "Ana G." {
		t.Fatalf("reseña: %s %s", estado, nombre)
	}
}
