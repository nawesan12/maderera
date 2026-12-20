package cobros

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/auth"
)

// Un cheque recibido sin cliente que rebota no pasa derecho a «Terminados»
// (17/12/2026): queda a reclamar, con los vivos, hasta que alguien dice si
// se cobró por otra vía o se perdió, con el motivo. Uno con cliente vuelve
// a su cuenta y no se reclama acá; uno informado que no se aceptó tampoco.
func TestChequeSinClienteQueRebotaQuedaAReclamar(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	s := Nuevo(b.pool, silencio)
	ses := &auth.Sesion{UserID: "admin", Nombre: "Admin"}
	cheque := func(numero, estado string, cliente *string) string {
		var id string
		if err := b.pool.QueryRow(ctx, `insert into cheques (sentido, tipo, numero, banco, librador, fecha_pago, importe, estado, circuito, customer_id)
			values ('recibido', 'fisico', $1, 'Nación', 'Un tercero', now(), 120000, $2, 'blanco', $3) returning id`, numero, estado, cliente).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	sinCliente := cheque("00045001", "depositado", nil)
	conCliente := cheque("00045002", "depositado", &b.cliente)
	informado := cheque("00045003", "informado", nil)
	for _, id := range []string{sinCliente, conCliente, informado} {
		if _, err := s.CambiarEstado(ctx, ses, id, "rechazado", "Sin fondos"); err != nil {
			t.Fatal(err)
		}
	}
	reclamo := func(id string) string {
		var r *string
		_ = b.pool.QueryRow(ctx, `select reclamo from cheques where id = $1`, id).Scan(&r)
		if r == nil {
			return ""
		}
		return *r
	}
	if reclamo(sinCliente) != ReclamoPendiente || reclamo(conCliente) != "" || reclamo(informado) != "" {
		t.Fatalf("reclamos: %q %q %q", reclamo(sinCliente), reclamo(conCliente), reclamo(informado))
	}

	// Sigue a la vista con los vivos, no en Terminados.
	vivos, err := Cheques(ctx, b.pool, "vivos", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(vivos) != 1 || vivos[0].ID != sinCliente || vivos[0].Reclamo == nil || *vivos[0].Reclamo != ReclamoPendiente {
		t.Fatalf("vivos: %+v", vivos)
	}
	terminados, total, err := ChequesTerminados(ctx, b.pool, 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(terminados) != 2 {
		t.Fatalf("terminados: %d %+v", total, terminados)
	}

	// Sin motivo, o con un resultado que no existe, no se cierra.
	if _, err := s.ResolverReclamo(ctx, ses, sinCliente, ReclamoPerdido, "  "); err == nil || !strings.Contains(err.Error(), "Revisá") {
		t.Fatalf("sin motivo: %v", err)
	}
	if _, err := s.ResolverReclamo(ctx, ses, sinCliente, "pendiente", "Volvió"); err == nil {
		t.Fatal("aceptó otro resultado")
	}
	// Uno que no está para reclamar, tampoco.
	if _, err := s.ResolverReclamo(ctx, ses, conCliente, ReclamoCobrado, "Pagó en efectivo"); err == nil {
		t.Fatal("cerró el reclamo de uno con cliente")
	}

	m, err := s.ResolverReclamo(ctx, ses, sinCliente, ReclamoCobrado, " Lo pagó en efectivo el 18/12 ")
	if err != nil || !strings.Contains(m, "cobrado por otra vía") {
		t.Fatalf("resolver: %q %v", m, err)
	}
	var motivo, por string
	_ = b.pool.QueryRow(ctx, `select reclamo_motivo, reclamo_resuelto_por from cheques where id = $1 and reclamo_resuelto_at is not null`, sinCliente).Scan(&motivo, &por)
	if reclamo(sinCliente) != ReclamoCobrado || motivo != "Lo pagó en efectivo el 18/12" || por != "admin" {
		t.Fatalf("quedó: %q %q %q", reclamo(sinCliente), motivo, por)
	}
	var bitacora int
	_ = b.pool.QueryRow(ctx, `select count(*) from audit_log where entidad = 'cheque' and entidad_id = $1 and descripcion like '%se cobró por otra vía%'`, sinCliente).Scan(&bitacora)
	if bitacora != 1 {
		t.Fatalf("bitácora: %d", bitacora)
	}
	// Resuelto, pasa a Terminados, y no se resuelve dos veces.
	if _, total, _ := ChequesTerminados(ctx, b.pool, 30, 0); total != 3 {
		t.Fatalf("terminados después: %d", total)
	}
	if _, err := s.ResolverReclamo(ctx, ses, sinCliente, ReclamoPerdido, "Otra vez"); err == nil {
		t.Fatal("se resolvió dos veces")
	}
}

// El contador mira la cartera (17/12/2026) y nunca ve el circuito B: con
// soloBlanco, ni los vivos ni los terminados traen un cheque del B.
func TestElContadorVeSoloLosChequesDelBlanco(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	for _, c := range []struct{ numero, estado, circuito string }{
		{"10000001", "cartera", "blanco"}, {"10000002", "cartera", "negro"},
		{"10000003", "acreditado", "blanco"}, {"10000004", "acreditado", "negro"},
	} {
		if _, err := b.pool.Exec(ctx, `insert into cheques (sentido, tipo, numero, banco, fecha_pago, importe, estado, circuito)
			values ('recibido', 'fisico', $1, 'Nación', now(), 1000, $2, $3)`, c.numero, c.estado, c.circuito); err != nil {
			t.Fatal(err)
		}
	}
	vivos, _ := Cheques(ctx, b.pool, "vivos", "", true)
	terminados, total, _ := ChequesTerminados(ctx, b.pool, 30, 0, true)
	if len(vivos) != 1 || vivos[0].Numero != "10000001" || total != 1 || len(terminados) != 1 || terminados[0].Numero != "10000003" {
		t.Fatalf("el contador vio: %+v / %d %+v", vivos, total, terminados)
	}
	todos, _ := Cheques(ctx, b.pool, "vivos", "")
	if len(todos) != 2 {
		t.Fatalf("el admin ve los dos: %+v", todos)
	}
}
