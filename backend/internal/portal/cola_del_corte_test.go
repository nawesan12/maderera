package portal

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/cortes"
	"mjbj/internal/sqlc"
)

// Diciembre, el taller desbordado (casos, 55): el cliente ve en el
// seguimiento cuántos trabajos tiene adelante y qué día sale; cuando el
// mostrador marca otro corte urgente, el suyo se corre y lo ve al volver a
// abrir el enlace.
func TestElClienteVeElDiaDeSuCorte(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var central string
	if err := e.pool.QueryRow(ctx, `insert into branches (slug, name, sort_order) values ('central-cola', 'Central', 0) returning id`).Scan(&central); err != nil {
		t.Fatal(err)
	}
	var pedido, token string
	if err := e.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, total, subtotal, medio_pago, estado, estado_pago, tipo_entrega, public_token)
		values ('PED-3001', 'Pérez', 1000, 1000, 'efectivo', 'preparando', 'pagado', 'retiro', gen_random_uuid()) returning id, public_token::text`).Scan(&pedido, &token); err != nil {
		t.Fatal(err)
	}
	alta := func(numero string, orden any, haceHoras int) string {
		var id string
		if err := e.pool.QueryRow(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, order_id, created_at)
			values ($1, 'X', 'MDF 18', 'en-cola', $2, $3, now() - $4 * interval '1 hour') returning id`, numero, central, orden, haceHoras).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	_ = alta("CRT-A", nil, 30)
	_ = alta("CRT-PEREZ", pedido, 20)
	otro := alta("CRT-URG", nil, 1)
	// Doce terminados en dos semanas: uno por día.
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, terminado_at)
		select 'CRT-T' || g, 'Otro', 'MDF', 'retirado', $1, now() - g * interval '1 day' from generate_series(1, 12) g`, central); err != nil {
		t.Fatal(err)
	}
	ver := func() CorteSeguido {
		t.Helper()
		c, b := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/pedidos/PED-3001/seguimiento?t="+token, nil)
		var s Seguimiento
		if err := json.Unmarshal([]byte(b), &s); c != 200 || err != nil || len(s.Cortes) != 1 || s.Cortes[0].Cola == nil {
			t.Fatalf("seguimiento: %d %s", c, b)
		}
		return s.Cortes[0]
	}
	antes := ver()
	if antes.Numero != "CRT-PEREZ" || antes.Cola.Antes != 1 || antes.Cola.SaleAprox == nil {
		t.Fatalf("antes: %+v %+v", antes, antes.Cola)
	}
	// El mostrador sube el otro: el de Pérez pasa a tener dos adelante.
	rol := sqlc.StaffRoleVendedor
	usuario, err := e.ses.AltaDeStaff(ctx, "vendedora-cola@prueba.test", "una clave larga", "Vendedora", rol)
	if err != nil {
		t.Fatal(err)
	}
	ses := &auth.Sesion{UserID: usuario, Nombre: "Vendedora", Rol: sqlc.UserRoleStaff, RolStaff: &rol}
	m, err := cortes.Nuevo(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil))).AlternarUrgente(ctx, ses, otro)
	if err != nil || m != "CRT-URG pasó al principio de la cola: es el próximo." {
		t.Fatalf("urgente: %q %v", m, err)
	}
	despues := ver()
	if despues.Cola.Antes != 2 || *despues.Cola.SaleAprox < *antes.Cola.SaleAprox {
		t.Fatalf("no se corrió: %+v", despues.Cola)
	}
}
