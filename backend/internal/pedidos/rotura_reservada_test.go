package pedidos

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mjbj/internal/faltantes"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/stock"
)

// La rotura de una placa reservada (decisión del 31/12/2026): el Stock la
// rechazaba si dejaba lo físico por debajo de lo reservado, y la placa
// seguía figurando. Ahora se carga, y lo que falta pasa al último pedido
// que la reservó, con el faltante desde el pedido: la reserva baja, el
// pedido espera mercadería y el aviso del ajuste dice a quién le falta.
func TestRoturaDeUnaPlacaReservada(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	primero := e.pedido(t, ses, 2)
	segundo := e.pedido(t, ses, 2)
	e.exec(t, `update inventory set qty = 4 where variant_id = $1`, e.placa)
	e.exec(t, `update orders set estado = 'listo' where id = $1`, segundo)
	ctx := context.Background()
	st := stock.Nuevo(e.pool, silencio)

	// Otro motivo que baja de lo reservado sigue sin poder.
	if _, err := st.AjustarCon(ctx, admin, stock.Ajuste{Variante: e.placa, Sucursal: "casa-central", Delta: -1, Motivo: "faltante"}); !rechazoPorReservado(err) {
		t.Fatalf("faltante sobre lo reservado: %v", err)
	}

	ok, err := st.AjustarCon(ctx, admin, stock.Ajuste{Variante: e.placa, Sucursal: "casa-central", Delta: -1, Motivo: "rotura"})
	if err != nil {
		t.Fatal(err)
	}
	numero := e.texto(t, `select numero from orders where id = $1`, segundo)
	if !strings.Contains(ok, "4 → 3") || !strings.Contains(ok, "Le falta a "+numero+" (Concurrencia) 1 ") || !strings.Contains(ok, "espera mercadería") {
		t.Errorf("aviso: %s", ok)
	}
	// Físico y reservado bajan juntos: nada queda negativo.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 3 {
		t.Errorf("físico %v, reservado %v", f, r)
	}
	// Al último que reservó le falta una; el primero conserva las dos.
	if s := e.estadoDelFaltante(t, segundo); s != "abierto 1.000" {
		t.Errorf("faltante del segundo: %q", s)
	}
	if n := e.numero(t, `select count(*)::float8 from pedido_faltantes where order_id = $1`, primero); n != 0 {
		t.Errorf("el primero también quedó esperando")
	}
	// Estaba listo: ya no está armado. Y lo dice la ficha.
	if s := e.texto(t, `select estado::text from orders where id = $1`, segundo); s != "preparando" {
		t.Errorf("estado del segundo: %s", s)
	}
	if fs, err := faltantes.Abiertos(ctx, e.pool, segundo); err != nil || len(fs) != 1 || fs[0].Motivo != "rota" {
		t.Errorf("faltantes en la ficha: %+v %v", fs, err)
	}
	if s := e.texto(t, `select nota from order_status_history where order_id = $1 order by created_at desc limit 1`, segundo); !strings.Contains(s, "se cargó la rotura en el Stock") {
		t.Errorf("historial: %s", s)
	}
	if n := e.numero(t, `select count(*)::float8 from trabajos where tipo = $1`, faltantes.TrabajoAnotado); n != 1 {
		t.Errorf("avisos encolados: %v", n)
	}

	// Entra una placa: completa al que esperaba.
	if _, err := st.AjustarCon(ctx, admin, stock.Ajuste{Variante: e.placa, Sucursal: "casa-central", Delta: 1, Motivo: "ingreso"}); err != nil {
		t.Fatal(err)
	}
	if s := e.estadoDelFaltante(t, segundo); !strings.HasPrefix(s, "repuesto") {
		t.Errorf("después del ingreso: %q", s)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 4 || r != 4 {
		t.Errorf("después del ingreso: físico %v, reservado %v", f, r)
	}

	// Lo apartado que está en el camión no se pierde: la rotura no se carga.
	e.exec(t, `update orders set estado = 'en-camino' where id in ($1, $2)`, primero, segundo)
	if _, err := st.AjustarCon(ctx, admin, stock.Ajuste{Variante: e.placa, Sucursal: "casa-central", Delta: -1, Motivo: "rotura"}); !rechazoPorReservado(err) {
		t.Fatalf("rotura de lo que está en camino: %v", err)
	}
}

// rechazoPorReservado: el ajuste se rechazó porque bajaba de lo reservado.
func rechazoPorReservado(err error) bool {
	var p *plataforma.Problema
	return errors.As(err, &p) && strings.Contains(p.Errores["cantidad"], "reservad")
}
