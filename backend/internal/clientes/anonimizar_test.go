package clientes

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// Un cliente pide que borren sus datos (Ley 25.326; casos de la dueña, 20):
// la ficha queda «Cliente anonimizado», se cierran sus sesiones y su cuenta
// web no entra más, y la factura sigue intacta, con los datos de receptor
// que tenía, como pide la ley.
func TestAnonimizarConservaLasFacturas(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ses := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-de-anonimizar-32-car", URL: "http://localhost"}, pool)
	if _, err := ses.AltaDeCliente(ctx, "jorge@perez.test", "una clave larga", "Jorge Pérez"); err != nil {
		t.Fatal(err)
	}
	if _, err := ses.Entrar(ctx, httptest.NewRecorder(), "jorge@perez.test", "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	var id, userID string
	if err := pool.QueryRow(ctx, `UPDATE customers SET cuit = '20123456786', telefono = '2235551234', direccion = 'Av. Libertad 1234',
		notas = 'Paga con cheque' WHERE email = 'jorge@perez.test' RETURNING id, user_id`).Scan(&id, &userID); err != nil {
		t.Fatal(err)
	}
	var pedido, factura string
	if err := pool.QueryRow(ctx, `INSERT INTO orders (numero, contacto_nombre, contacto_email, contacto_telefono, direccion_entrega, customer_id, estado)
		VALUES ('PED-9001', 'Jorge Pérez', 'jorge@perez.test', '2235551234', 'Av. Libertad 1234', $1, 'entregado') RETURNING id`, id).Scan(&pedido); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO invoices (tipo, punto_venta, numero, estado, receptor_nombre, receptor_cuit, receptor_domicilio,
		customer_id, order_id, total) VALUES ('factura_b', 3, 77, 'autorizada', 'Jorge Pérez', '20123456786', 'Av. Libertad 1234', $1, $2, 12100)
		RETURNING id`, id, pedido).Scan(&factura); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO addresses (customer_id, etiqueta, calle) VALUES ($1, 'Obra', 'Gascón 2020')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO whatsapp_conversaciones (wa_jid, display_name, customer_id) VALUES ('5492235551234', 'Jorge', $1)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO audit_log (usuario_nombre, accion, entidad, entidad_id, descripcion)
		VALUES ('Marta', 'editar', 'cliente', $1, 'Editó la ficha de Jorge Pérez')`, id); err != nil {
		t.Fatal(err)
	}
	rol := sqlc.StaffRoleAdmin
	admin := &auth.Sesion{UserID: "admin-de-prueba", Nombre: "Marta", Rol: sqlc.UserRoleStaff, RolStaff: &rol}

	// Sin escribir BORRAR no hace nada.
	if _, _, err := s.Anonimizar(ctx, admin, id, "si"); !esInvalido(err) {
		t.Fatalf("sin la palabra: %v", err)
	}
	// Con deuda, tampoco.
	if _, err := pool.Exec(ctx, `INSERT INTO account_movements (customer_id, tipo, monto) VALUES ($1, 'compra', 5000)`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Anonimizar(ctx, admin, id, "BORRAR"); !esInvalido(err) {
		t.Fatalf("con deuda: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO account_movements (customer_id, tipo, monto) VALUES ($1, 'pago', -5000)`, id); err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Anonimizar(ctx, admin, id, " borrar "); err != nil {
		t.Fatal(err)
	}

	var nombre string
	var cuit, correo, telefono, direccion, notas *string
	if err := pool.QueryRow(ctx, `SELECT nombre, cuit, email, telefono, direccion, notas FROM customers WHERE id = $1`, id).
		Scan(&nombre, &cuit, &correo, &telefono, &direccion, &notas); err != nil {
		t.Fatal(err)
	}
	if nombre != NombreAnonimizado || cuit != nil || correo != nil || telefono != nil || direccion != nil || notas != nil {
		t.Errorf("la ficha quedó %q %v %v %v %v %v", nombre, cuit, correo, telefono, direccion, notas)
	}
	// La factura, intacta.
	var receptor, receptorCuit, domicilio, estado string
	if err := pool.QueryRow(ctx, `SELECT receptor_nombre, receptor_cuit, receptor_domicilio, estado::text FROM invoices WHERE id = $1`, factura).
		Scan(&receptor, &receptorCuit, &domicilio, &estado); err != nil {
		t.Fatal(err)
	}
	if receptor != "Jorge Pérez" || receptorCuit != "20123456786" || domicilio != "Av. Libertad 1234" || estado != "autorizada" {
		t.Errorf("la factura cambió: %q %q %q %q", receptor, receptorCuit, domicilio, estado)
	}
	var contacto string
	var envio, telPedido *string
	if err := pool.QueryRow(ctx, `SELECT contacto_nombre, direccion_entrega, contacto_telefono FROM orders WHERE id = $1`, pedido).Scan(&contacto, &envio, &telPedido); err != nil {
		t.Fatal(err)
	}
	if contacto != NombreAnonimizado || envio != nil || telPedido != nil {
		t.Errorf("el pedido quedó %q %v %v", contacto, envio, telPedido)
	}
	cuenta := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := cuenta(`SELECT count(*) FROM session WHERE user_id = $1`, userID); n != 0 {
		t.Errorf("le quedaron %d sesiones", n)
	}
	if n := cuenta(`SELECT count(*) FROM addresses WHERE customer_id = $1`, id); n != 0 {
		t.Errorf("le quedaron %d direcciones", n)
	}
	if n := cuenta(`SELECT count(*) FROM whatsapp_conversaciones WHERE customer_id = $1`, id); n != 0 {
		t.Errorf("le quedaron %d conversaciones", n)
	}
	if n := cuenta(`SELECT count(*) FROM bajas_de_correo WHERE email = 'jorge@perez.test'`); n != 1 {
		t.Error("el correo no quedó en la lista de bajas")
	}
	if n := cuenta(`SELECT count(*) FROM audit_log WHERE descripcion LIKE '%Pérez%'`); n != 0 {
		t.Errorf("la bitácora sigue diciendo el nombre en %d renglones", n)
	}
	if n := cuenta(`SELECT count(*) FROM audit_log WHERE entidad = 'cliente' AND entidad_id = $1 AND accion = 'eliminar'`, id); n != 1 {
		t.Error("no quedó en la bitácora")
	}
	if _, err := ses.Entrar(ctx, httptest.NewRecorder(), "jorge@perez.test", "una clave larga", "", "", true); !errors.Is(err, auth.ErrCredenciales) {
		t.Errorf("la cuenta web sigue entrando: %v", err)
	}
	if _, token, _, err := ses.EnlaceDeIngreso(ctx, "jorge@perez.test"); err != nil || token != "" {
		t.Errorf("el correo viejo todavía pide links: %q %v", token, err)
	}
	// Dos veces no.
	if _, _, err := s.Anonimizar(ctx, admin, id, "BORRAR"); !esInvalido(err) || !strings.Contains(err.(*plataforma.Problema).Errores["confirmacion"], "ya se borraron") {
		t.Errorf("la segunda vez: %v", err)
	}
}

func esInvalido(err error) bool {
	var p *plataforma.Problema
	return errors.As(err, &p) && p.Estado == 422
}
