package pagos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/limites"
	"mjbj/internal/sqlc"
)

// Recorrido de los profesionales (31/12): el empleado de la carpintería, con
// la sesión abierta y sin el permiso de pagar, leía «Iniciá sesión para
// informar un pago». Ahora le dice que el titular no se lo dio, y no se
// informa nada.
func TestInformarSinPermisoDePagarLoDice(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	if _, err := e.ses.AltaDeCliente(ctx, "titular-pago@prueba.test", "una clave larga", "Carpintería Roble"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ses.AltaDeCliente(ctx, "empleado-pago@prueba.test", "una clave larga", "Pedro"); err != nil {
		t.Fatal(err)
	}
	titular, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "titular-pago@prueba.test", "una clave larga", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	empleado, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "empleado-pago@prueba.test", "una clave larga", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	cuenta := e.id(t, `select id from customers where user_id = $1`, titular.UserID)
	// El empleado entra solo por la cuenta del titular: sin ficha propia.
	if _, err := e.pool.Exec(ctx, `delete from customers where user_id = $1`, empleado.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into customer_people (customer_id, user_id, ver_precios, hacer_pedidos, ver_cuenta, pagar, aceptada_at)
		values ($1, $2, true, true, false, false, now())`, cuenta, empleado.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 100000, 'PED-9')`, cuenta); err != nil {
		t.Fatal(err)
	}
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	archivo := &Archivo{Datos: []byte("%PDF-1.4 transferencia"), Tipo: "application/pdf"}

	_, err = e.s.SubirComprobanteDeDeuda(ctx, x, empleado, archivo, "1000", "transferencia", true)
	if estadoDelError(err) != http.StatusForbidden || textoDelError(err) != textoDelError(auth.ErrSinPermiso) {
		t.Fatalf("transferencia sin permiso: %d %q", estadoDelError(err), textoDelError(err))
	}
	_, err = e.s.InformarCheques(ctx, x, empleado, `[]`)
	if estadoDelError(err) != http.StatusForbidden {
		t.Fatalf("cheques sin permiso: %d %q", estadoDelError(err), textoDelError(err))
	}
	if n := e.numero(t, `select count(*)::float8 from payments where customer_id = $1`, cuenta); n != 0 {
		t.Fatalf("se informaron %v pagos sin permiso", n)
	}

	// Sin sesión, sigue pidiendo que entre.
	_, err = e.s.SubirComprobanteDeDeuda(ctx, x, nil, archivo, "1000", "transferencia", true)
	if !strings.Contains(textoDelError(err), "Iniciá sesión") {
		t.Fatalf("sin sesión: %q", textoDelError(err))
	}

	// Con el permiso, informa.
	if _, err := e.pool.Exec(ctx, `update customer_people set pagar = true, ver_cuenta = true where user_id = $1`, empleado.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SubirComprobanteDeDeuda(ctx, x, empleado, archivo, "1000", "transferencia", true); err != nil {
		t.Fatalf("con permiso: %v", err)
	}
}
