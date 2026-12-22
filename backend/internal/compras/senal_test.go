package compras

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// **El pago que se vuelve a tocar (casos sin señal y a la vez, 7).** La
// señal se corta después de que Go guardó el pago: la pantalla dice que no
// salió y se vuelve a tocar «Pagar», o se toca dos veces desde dos pestañas.
// Con la clave del formulario, cinco envíos a la vez son un solo pago, un
// solo certificado de retención y un solo movimiento en la cuenta del
// proveedor, y todos devuelven el mismo pago. Sin la clave (como antes),
// dos envíos eran dos pagos.
func TestElMismoPagoCincoVecesEsUnPago(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	iibb := e.regimen(t, "IIBB-MI", "iibb", 1.5)
	const clave = "7c1e9a52-3b4d-4f6e-8a9b-0c1d2e3f4a5b"
	cuerpo := map[string]any{"supplierId": e.proveedor, "total": 1000, "medio": "transferencia", "clave": clave,
		"retenciones": []any{map[string]any{"regimenId": iibb, "base": 1000}}}
	const n = 5
	ids := make([]string, n)
	oks := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, b := pedir(t, adm, "POST", e.u+"compras/pagos", cuerpo)
			if c != 200 {
				t.Errorf("pago %d: %d %s", i, c, b)
				return
			}
			var r struct {
				ID           string `json:"id"`
				Ok           string `json:"ok"`
				Certificados []any  `json:"certificados"`
			}
			_ = json.Unmarshal([]byte(b), &r)
			if len(r.Certificados) != 1 {
				t.Errorf("pago %d: %d certificados en la respuesta", i, len(r.Certificados))
			}
			ids[i], oks[i] = r.ID, r.Ok
		}()
	}
	wg.Wait()
	if c := e.numero(t, `select count(*)::float8 from supplier_payments where supplier_id = $1`, e.proveedor); c != 1 {
		t.Fatalf("pagos: %v", c)
	}
	if c := e.numero(t, `select count(*)::float8 from retenciones_practicadas`); c != 1 {
		t.Errorf("certificados: %v", c)
	}
	if c := e.numero(t, `select count(*)::float8 from supplier_movements where supplier_id = $1 and tipo = 'pago'`, e.proveedor); c != 1 {
		t.Errorf("movimientos de pago: %v", c)
	}
	repetidos := 0
	for i := range n {
		if ids[i] != ids[0] {
			t.Errorf("ids distintos: %v", ids)
		}
		if strings.Contains(oks[i], "no se pagó dos veces") {
			repetidos++
		}
	}
	if repetidos != n-1 {
		t.Errorf("avisos de repetido: %d (%v)", repetidos, oks)
	}

	// La misma clave con otro proveedor no paga a ciegas.
	var otro string
	if err := e.pool.QueryRow(context.Background(), `insert into suppliers (nombre, cuit, dias_pago) values ('Otro proveedor', '30-71234567-1', 30) returning id`).Scan(&otro); err != nil {
		t.Fatal(err)
	}
	if c, b := pedir(t, adm, "POST", e.u+"compras/pagos", map[string]any{"supplierId": otro, "total": 1000, "medio": "transferencia",
		"clave": clave, "retenciones": []any{}}); c == 200 || !strings.Contains(b, "otros datos") {
		t.Errorf("otra clave, otro proveedor: %d %s", c, b)
	}

	// Sin clave, como antes: cada envío es un pago.
	sin := map[string]any{"supplierId": e.proveedor, "total": 500, "medio": "transferencia", "retenciones": []any{}}
	for range 2 {
		if c, b := pedir(t, adm, "POST", e.u+"compras/pagos", sin); c != 200 {
			t.Fatalf("sin clave: %d %s", c, b)
		}
	}
	if c := e.numero(t, `select count(*)::float8 from supplier_payments where supplier_id = $1`, e.proveedor); c != 3 {
		t.Errorf("pagos sin clave: %v", c)
	}
}

// **Dos gastos en efectivo a la vez (casos sin señal y a la vez, 15).** El
// cajón tiene $ 80.000 y el cambio fijo es de $ 50.000: alcanza para un
// flete de $ 20.000, no para cuatro. Cuatro personas lo anotan al mismo
// tiempo desde el panel: pasa uno solo. (El candado del turno se toma
// antes de contar el cajón, en otra consulta: con la suma en la misma
// consulta del candado, la que espera cuenta con la foto de antes.)
func TestGastosALaVezNoBajanDelCambioFijo(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	var usuario string
	_ = e.pool.QueryRow(context.Background(), `select id from "user" limit 1`).Scan(&usuario)
	e.exec(t, `update branches set fondo_base = 50000 where id = $1`, e.central)
	turno := e.id(t, `insert into cash_sessions (branch_id, abierta_por, abierta_at) values ($1, $2, now() - interval '2 minutes') returning id`, e.central, usuario)
	e.exec(t, `insert into cash_movements (session_id, tipo, monto, creado_por) values ($1, 'apertura', 80000, $2)`, turno, usuario)
	hoy := time.Now().In(zonaArgentina).Format("2006-01-02")
	gasto := map[string]any{"fecha": hoy, "categoria": "flete", "descripcion": "Flete", "importe": 20000, "medio": "efectivo", "branchId": e.central}
	var wg sync.WaitGroup
	listos := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-listos
			pedir(t, adm, "POST", e.u+"compras/gastos", gasto)
		}()
	}
	close(listos)
	wg.Wait()
	if n := e.numero(t, `select count(*)::float8 from cash_movements where session_id = $1 and tipo = 'gasto'`, turno); n != 1 {
		t.Errorf("gastos que salieron del cajón: %v", n)
	}
	if m := e.numero(t, `select sum(monto)::float8 from cash_movements where session_id = $1`, turno); m < 50000 {
		t.Errorf("el cajón quedó en %v con un cambio de 50000", m)
	}
}
