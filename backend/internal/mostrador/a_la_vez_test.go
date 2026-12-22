package mostrador

import (
	"context"
	"sync"
	"testing"

	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// **Dos vendedores y la última placa (casos sin señal y a la vez, 9).** Queda
// una placa libre (lo demás está apartado para otro pedido) y Marina y Rubén
// la venden al mismo tiempo desde dos cajas. El mostrador vende a pedido a
// propósito (H218), así que las dos ventas pasan; lo que no puede pasar es
// que ninguna se entere. Con el candado de la medida, una ve la placa y la
// otra sale con «Se vendió más de lo que hay», para que alguien la pida.
// Diez veces, para que el orden cambie.
func TestDosVendedoresYLaUltimaPlaca(t *testing.T) {
	e := armar(t)
	ses := e.sesionDe(t, "ultima@prueba.test")
	p := e.placa
	ctx := context.Background()
	for vuelta := range 10 {
		if _, err := e.pool.Exec(ctx, `update inventory set qty = reservado + 1 where variant_id = $1 and branch_id = $2`, p, e.central); err != nil {
			t.Fatal(err)
		}
		avisos := make([]string, 2)
		var wg sync.WaitGroup
		listos := make(chan struct{})
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-listos
				r, err := e.svc.RegistrarVenta(ctx, VentaPedida{Clave: claveDeStock(), BranchID: e.central, ContactoNombre: "Mostrador",
					MedioPago: ventas.Transferencia, Acopio: true,
					Lineas: []ventas.LineaDeVenta{{VariantID: &p, Descripcion: "Fenólico", Unidad: "placa", Cantidad: 1, PrecioUnitario: 100}}},
					comoAdmin(ses.UserID), ses.UserID)
				if err != nil || !r.Ok {
					t.Errorf("vuelta %d, venta %d: %v %+v", vuelta, i, err, r)
					return
				}
				avisos[i] = r.AvisoStock
			}()
		}
		close(listos)
		wg.Wait()
		con := 0
		for _, a := range avisos {
			if a != "" {
				con++
			}
		}
		if con != 1 {
			t.Errorf("vuelta %d: %d ventas avisaron (%q)", vuelta, con, avisos)
		}
		if _, r := e.fisicoYReservado(t); r <= 0 {
			t.Fatalf("reservado %v", r)
		}
	}
}

// **Se cierra la caja mientras otra cobra en ella (casos sin señal y a la
// vez, 14).** TestCasoCierreMientrasOtraCobra lo prueba en orden; esto, al
// mismo tiempo, diez veces: el cierre contra la cifra vista y una venta en
// efectivo salen juntos. O la venta entra y el cierre se rechaza con
// «Mientras contabas…», o el cierre pasa y la venta no cae en el turno ya
// cerrado. Nunca un turno cerrado con plata adentro que no contó nadie.
func TestCierreYVentaEnEfectivoALaVez(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	otra := e.staff(t, "vendedora@prueba.test", sqlc.StaffRoleVendedor)
	for vuelta := range 10 {
		e.abrir(t, ven, e.central, 1000)
		sesion := e.txt(t, `select id::text from cash_sessions where estado = 'abierta'`)
		visto := e.num(t, `select sum(monto)::float8 from cash_movements where session_id = $1`, sesion)
		v := e.venta("efectivo", map[string]any{"variantId": e.tornillo, "descripcion": "Tornillo", "unidad": "unidad", "cantidad": 10, "precioUnitario": 150})
		var wg sync.WaitGroup
		listos := make(chan struct{})
		var cerro int
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-listos
			pedir(t, otra, "POST", e.u+"/api/v1/mostrador/ventas", v)
		}()
		go func() {
			defer wg.Done()
			<-listos
			cerro, _, _ = pedir(t, ven, "POST", e.u+"/api/v1/mostrador/caja/cerrar", map[string]any{"sessionId": sesion, "contado": visto, "notas": "", "esperado": visto})
		}()
		close(listos)
		wg.Wait()
		estado := e.txt(t, `select estado::text from cash_sessions where id = $1`, sesion)
		adentro := e.num(t, `select sum(monto)::float8 from cash_movements where session_id = $1`, sesion)
		switch {
		case cerro == 200 && estado == "cerrada" && adentro == visto:
		case cerro == 422 && estado == "abierta":
			// La venta entró: se cuenta de nuevo y se cierra.
			if st, _, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/caja/cerrar", map[string]any{"sessionId": sesion, "contado": adentro, "notas": "", "esperado": adentro}); st != 200 {
				t.Fatalf("vuelta %d, cerrar de nuevo: %s", vuelta, b)
			}
		default:
			t.Fatalf("vuelta %d: cierre %d, turno %s, adentro %v (contó %v)", vuelta, cerro, estado, adentro, visto)
		}
	}
}
