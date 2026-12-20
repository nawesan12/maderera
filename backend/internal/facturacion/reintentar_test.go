package facturacion

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/fiscal"
)

func ventaDeMostrador(t *testing.T, e *entorno, precio float64) ResultadoComprobante {
	t.Helper()
	r, err := e.s.EmitirParaLaVenta(context.Background(), PedidoDeComprobante{ReceptorNombre: "Mostrador", UsuarioID: "u",
		Lineas: []LineaDeVenta{{Descripcion: "Clavos", Unidad: "kg", Cantidad: 1, PrecioUnitario: precio}}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// **ARCA caído al facturar (casos, 36).** La venta sale con su factura
// numerada y pendiente, el vendedor lee que se autoriza sola, y mientras ARCA
// siga caído el reintento no toca nada. Cuando vuelve, el worker autoriza las
// dos en orden, sin saltear un número, y le manda a cada cliente la suya.
// Antes quedaban «emitida» hasta que alguien tocara Autorizar.
func TestARCACaidoSeAutorizaSolo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	e.sim.Caer(true)

	uno := ventaDeMostrador(t, e, 1500)
	dos := ventaDeMostrador(t, e, 2500)
	for _, r := range []ResultadoComprobante{uno, dos} {
		if r.Autorizado || r.InvoiceID == nil || r.Aviso != AvisoSinConexion {
			t.Fatalf("con ARCA caído: %+v", r)
		}
	}
	var numeros []int64
	filas, _ := e.pool.Query(ctx, `SELECT numero FROM invoices WHERE estado = 'emitida' AND cae IS NULL ORDER BY numero`)
	for filas.Next() {
		var n int64
		_ = filas.Scan(&n)
		numeros = append(numeros, n)
	}
	filas.Close()
	if len(numeros) != 2 || numeros[1] != numeros[0]+1 {
		t.Fatalf("la numeración: %v", numeros)
	}

	r, err := e.s.ReintentarPendientes(ctx)
	if err != nil || !r.SinConexion || r.Autorizados != 0 || r.Pendientes != 2 {
		t.Fatalf("todavía caído: %+v %v", r, err)
	}

	e.sim.Caer(false)
	e.exec(t, `DELETE FROM trabajos WHERE tipo = 'factura.aviso'`)
	r, err = e.s.ReintentarPendientes(ctx)
	if err != nil || r.SinConexion || r.Autorizados != 2 || r.Pendientes != 0 {
		t.Fatalf("al volver: %+v %v", r, err)
	}
	var conCAE, avisos, anotadas int
	e.uno(t, `SELECT count(*)::int FROM invoices WHERE cae IS NOT NULL AND estado = 'autorizada'`, &conCAE)
	e.uno(t, `SELECT count(DISTINCT carga->>'invoiceId')::int FROM trabajos WHERE tipo = 'factura.aviso'`, &avisos)
	e.uno(t, `SELECT count(*)::int FROM audit_log WHERE descripcion LIKE '%al reintentar solo'`, &anotadas)
	if conCAE != 2 || avisos != 2 || anotadas != 2 {
		t.Fatalf("%d con CAE, %d avisos, %d en la bitácora", conCAE, avisos, anotadas)
	}
	if e.sim.Ultimo(3, 6) != numeros[1] {
		t.Fatalf("ARCA quedó en el %d y la base en el %d", e.sim.Ultimo(3, 6), numeros[1])
	}
	// Otra vuelta no hace nada.
	if r, _ := e.s.ReintentarPendientes(ctx); r.Autorizados != 0 || r.Pendientes != 0 {
		t.Fatalf("la segunda vuelta: %+v", r)
	}
}

// ARCA caído desde el sábado a la tarde y vuelto el lunes: lo del sábado sale
// con su fecha (es del mismo mes y de menos de cinco días), sin mover nada ni
// pedirle nada a nadie. Lo de hace diez días sigue esperando que alguien lo
// decida desde Facturación, y frena su serie.
func TestElReintentoRespetaLaFecha(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	lunes := time.Date(2026, 12, 21, 10, 0, 0, 0, fiscal.Argentina)
	e.s.ahora = func() time.Time { return lunes }
	e.sim.Ahora = func() time.Time { return lunes }
	e.sim.Caer(true)
	sabado := ventaDeMostrador(t, e, 1500)
	e.exec(t, `UPDATE invoices SET fecha_emision = $2 WHERE id = $1`, *sabado.InvoiceID, lunes.Add(-42*time.Hour))
	e.sim.Caer(false)

	r, err := e.s.ReintentarPendientes(ctx)
	if err != nil || r.Autorizados != 1 {
		t.Fatalf("lo del sábado: %+v %v", r, err)
	}
	var movida int
	var fecha time.Time
	e.uno(t, `SELECT count(*)::int FROM invoices WHERE fecha_emision_original IS NOT NULL`, &movida)
	e.uno(t, `SELECT fecha_emision FROM invoices WHERE id = $1`, &fecha, *sabado.InvoiceID)
	if movida != 0 || fecha.In(fiscal.Argentina).Format("02/01") != "19/12" {
		t.Fatalf("se movió la fecha: %d movidas, %s", movida, fecha)
	}
	if dado, ok := e.sim.Emitido(3, 6, 1); !ok || dado.CbteFch != "20261219" {
		t.Fatalf("ARCA lo tiene con %+v", dado)
	}

	// Uno de hace diez días adelante de uno de hoy: el viejo no sale solo y
	// el de hoy espera detrás.
	e.sim.Caer(true)
	viejo := ventaDeMostrador(t, e, 1000)
	hoy := ventaDeMostrador(t, e, 2000)
	e.exec(t, `UPDATE invoices SET fecha_emision = $2 WHERE id = $1`, *viejo.InvoiceID, lunes.AddDate(0, 0, -10))
	e.sim.Caer(false)
	if r, err := e.s.ReintentarPendientes(ctx); err != nil || r.Autorizados != 0 || r.Pendientes != 1 {
		t.Fatalf("con uno viejo adelante: %+v %v", r, err)
	}
	var sinCAE int
	e.uno(t, `SELECT count(*)::int FROM invoices WHERE cae IS NULL AND id IN ($1, $2)`, &sinCAE, *viejo.InvoiceID, *hoy.InvoiceID)
	if sinCAE != 2 {
		t.Fatalf("salió sin que nadie lo decida: %d sin CAE", sinCAE)
	}
}
