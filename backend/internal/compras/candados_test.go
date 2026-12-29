package compras

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

// enFila larga las operaciones de a una con la fila `id` de `tabla` tomada
// por la prueba: cada una arranca recién cuando la anterior quedó esperando
// el candado, y al soltarlo pasan en ese orden. Devuelve los códigos.
func (e *entorno) enFila(t *testing.T, tabla, id string, ops ...func() int) []int {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT 1 FROM `+tabla+` WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	codigos := make([]int, len(ops))
	var wg sync.WaitGroup
	for i, op := range ops {
		wg.Add(1)
		go func() { defer wg.Done(); codigos[i] = op() }()
		hasta := time.Now().Add(10 * time.Second)
		for {
			n := e.numero(t, `SELECT count(*)::float8 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
			if int(n) == i+1 {
				break
			}
			if time.Now().After(hasta) {
				t.Fatalf("la operación %d no llegó a esperar el candado (%v esperando)", i, n)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	return codigos
}

// Revisión del 29/12: el saldo de la factura se leía en la misma sentencia
// que la tomaba (FOR UPDATE). En READ COMMITTED, la que esperaba el candado
// no veía lo que la otra había grabado en otras tablas, y una nota de
// crédito y un pago de $121.000 a la vez pagaban dos veces la factura.
func TestNotaYPagoALaVezNoPaganDosVeces(t *testing.T) {
	type puerta struct {
		nombre string
		armar  func(e *entorno, adm *http.Client, factura string) func() int
	}
	puertas := []puerta{
		{"aplicar una nota a favor", func(e *entorno, adm *http.Client, factura string) func() int {
			nota := e.facturaDeCompra(t, adm, 900, map[string]any{"tipo": "nota_credito_a"})
			return func() int {
				c, _ := pedir(t, adm, "POST", e.u+"compras/facturas/"+nota+"/aplicar", map[string]string{"facturaId": factura})
				return c
			}
		}},
		{"nota con aplicaA", func(e *entorno, adm *http.Client, factura string) func() int {
			return func() int {
				c, _ := pedir(t, adm, "POST", e.u+"compras/facturas", map[string]any{"supplierId": e.proveedor, "tipo": "nota_credito_a", "puntoVenta": 3,
					"numero": 901, "fechaEmision": "2026-10-20", "neto": 100000, "iva21": 21000, "iva105": 0, "iva27": 0, "exento": 0, "percepciones": 0,
					"aplicaA": factura})
				return c
			}
		}},
		{"ajuste que baja", func(e *entorno, adm *http.Client, factura string) func() int {
			return func() int {
				c, _ := pedir(t, adm, "POST", e.u+"proveedores/"+e.proveedor+"/movimientos", map[string]any{"tipo": "ajuste", "sentido": "baja",
					"monto": 121000, "detalle": "Bonificación", "aplicaA": factura})
				return c
			}
		}},
	}
	for _, p := range puertas {
		for _, pagoPrimero := range []bool{false, true} {
			nombre := p.nombre + ", la nota primero"
			if pagoPrimero {
				nombre = p.nombre + ", el pago primero"
			}
			t.Run(nombre, func(t *testing.T) {
				e := armar(t)
				adm := e.staff(t, "admin@prueba.test", "admin")
				factura := e.facturaDeCompra(t, adm, 1, nil)
				nota := p.armar(e, adm, factura)
				pago := func() int {
					c, _ := pedir(t, adm, "POST", e.u+"compras/pagos", map[string]any{"supplierId": e.proveedor, "total": 121000, "medio": "transferencia",
						"retenciones":  []any{},
						"imputaciones": []any{map[string]any{"purchaseInvoiceId": factura, "importe": 121000}}})
					return c
				}
				ops := []func() int{nota, pago}
				if pagoPrimero {
					ops = []func() int{pago, nota}
				}
				codigos := e.enFila(t, "purchase_invoices", factura, ops...)
				if codigos[0] != 200 || codigos[1] != 422 {
					t.Errorf("la primera pasa y la segunda se frena: %v", codigos)
				}
				if a := e.numero(t, `SELECT `+AplicadoA("f")+`::float8 FROM purchase_invoices f WHERE f.id = $1`, factura); a != 121000 {
					t.Errorf("la factura de 121.000 quedó con %v aplicado", a)
				}
			})
		}
	}
}

// Lo mismo con un ajuste que subió la deuda: un pago que lo cancela y un
// ajuste que baja aplicado a él, a la vez.
func TestAjusteYPagoALaVezNoCubrenDosVeces(t *testing.T) {
	for _, pagoPrimero := range []bool{false, true} {
		t.Run(map[bool]string{false: "el ajuste primero", true: "el pago primero"}[pagoPrimero], func(t *testing.T) {
			e := armar(t)
			adm := e.staff(t, "admin@prueba.test", "admin")
			if c, b := pedir(t, adm, "POST", e.u+"proveedores/"+e.proveedor+"/movimientos", map[string]any{"tipo": "ajuste", "sentido": "sube",
				"monto": 5000, "detalle": "Saldo inicial"}); c != 200 {
				t.Fatalf("ajuste: %d %s", c, b)
			}
			var sube string
			if err := e.pool.QueryRow(context.Background(), `SELECT id FROM supplier_movements WHERE supplier_id = $1 AND monto > 0`, e.proveedor).Scan(&sube); err != nil {
				t.Fatal(err)
			}
			baja := func() int {
				c, _ := pedir(t, adm, "POST", e.u+"proveedores/"+e.proveedor+"/movimientos", map[string]any{"tipo": "ajuste", "sentido": "baja",
					"monto": 5000, "detalle": "Se compensa", "aplicaA": sube})
				return c
			}
			pago := func() int {
				c, _ := pedir(t, adm, "POST", e.u+"compras/pagos", map[string]any{"supplierId": e.proveedor, "total": 5000, "medio": "transferencia",
					"retenciones": []any{},
					"ajustes":     []any{map[string]any{"movimientoId": sube, "importe": 5000}}})
				return c
			}
			ops := []func() int{baja, pago}
			if pagoPrimero {
				ops = []func() int{pago, baja}
			}
			codigos := e.enFila(t, "supplier_movements", sube, ops...)
			if codigos[0] != 200 || codigos[1] != 422 {
				t.Errorf("la primera pasa y la segunda se frena: %v", codigos)
			}
			if a := e.numero(t, `SELECT `+ImputadoAlAjuste("m")+`::float8 FROM supplier_movements m WHERE m.id = $1`, sube); a != 5000 {
				t.Errorf("el ajuste de 5.000 quedó con %v cubierto", a)
			}
		})
	}
}
