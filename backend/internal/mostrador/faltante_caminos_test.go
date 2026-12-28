package mostrador

import (
	"context"
	"testing"

	"mjbj/internal/facturacion"
	"mjbj/internal/faltantes"
	"mjbj/internal/ventas"
)

// Lo que vuelve al galpón desde el mostrador (27/12/2026): la devolución
// facturada con la mercadería al stock y la anulación de la venta pasan por
// faltantes.Reponer, como la recepción.

// esperando deja un acopio de `placas` al que le faltan `faltan`, con todo
// lo demás del físico ya apartado: lo disponible queda en cero.
func (e *entorno) esperando(t *testing.T, usuario string, placas, faltan float64) string {
	t.Helper()
	pedido := e.ventaEnAcopio(t, usuario, placas)
	e.exec(t, `update orders set estado = 'preparando' where id = $1`, pedido)
	e.exec(t, `update inventory set qty = reservado where variant_id = $1 and branch_id = $2`, e.placa, e.central)
	if _, err := faltantes.Nuevo(e.pool, silencio).Anotar(context.Background(), comoAdmin(usuario), pedido,
		faltantes.Pedido{OrderItemID: e.primerRenglon(t, pedido), Cantidad: faltan, Motivo: "no_esta"}); err != nil {
		t.Fatal(err)
	}
	return pedido
}

// La devolución con factura, con la mercadería al stock: completa al acopio
// que esperaba esa placa.
func TestDevolucionFacturadaAlStockCompletaAlQueEspera(t *testing.T) {
	e := armar(t)
	c := e.vendidaYFacturada(t, "devuelve@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 4, 100)})
	espera := e.esperando(t, c.usuario, 3, 2)
	if q, r := e.fisicoYReservado(t); q != 1 || r != 1 {
		t.Fatalf("antes: físico %v, reservado %v", q, r)
	}
	if _, err := c.devolver(2, facturacion.DevolverPorCaja); err != nil {
		t.Fatal(err)
	}
	if q, r := e.fisicoYReservado(t); q != 3 || r != 3 {
		t.Errorf("después: físico %v, reservado %v (quería 3 y 3)", q, r)
	}
	if s := e.txt(t, `select estado || ' · ' || resolucion from pedido_faltantes where order_id = $1`, espera); s != "repuesto · Llegó con la devolución de "+c.numero {
		t.Errorf("faltante: %s", s)
	}
	if n := e.num(t, `select count(*)::float8 from trabajos where tipo = 'pedido.repuesto'`); n != 1 {
		t.Errorf("aviso al depósito: %v", n)
	}
}

// La que no vuelve al stock (se rompió) no le da nada a nadie.
func TestDevolucionFacturadaRotaNoReponeNada(t *testing.T) {
	e := armar(t)
	c := e.vendidaYFacturada(t, "rota@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 4, 100)})
	espera := e.esperando(t, c.usuario, 3, 2)
	rota := func(p *facturacion.PedidoDeDevolucion) { p.Renglones[0].AlStock, p.SinStock = false, "rota" }
	if _, err := c.devolver(2, facturacion.DevolverPorCaja, rota); err != nil {
		t.Fatal(err)
	}
	if s := e.txt(t, `select estado from pedido_faltantes where order_id = $1`, espera); s != "abierto" {
		t.Errorf("faltante: %s", s)
	}
	if q, r := e.fisicoYReservado(t); q != 1 || r != 1 {
		t.Errorf("después: físico %v, reservado %v (quería 1 y 1)", q, r)
	}
}

// Se anula otra venta en acopio: lo que libera completa al que esperaba, y
// los faltantes de la anulada se cierran.
func TestAnularLaVentaLiberaParaElQueEspera(t *testing.T) {
	e := armar(t)
	ses := e.sesionDe(t, "anula@prueba.test")
	otra := e.ventaEnAcopio(t, ses.UserID, 2)
	espera := e.esperando(t, ses.UserID, 3, 2)
	if q, r := e.fisicoYReservado(t); q != 3 || r != 3 {
		t.Fatalf("antes: físico %v, reservado %v", q, r)
	}
	an, err := e.svc.Anular(context.Background(), comoAdmin(ses.UserID), otra, PedidoDeAnulacion{Motivo: "se arrepintió", VolvioLaMercaderia: true})
	if err != nil || !an.Ok {
		t.Fatalf("anular: %v %+v", err, an)
	}
	if s := e.txt(t, `select estado from pedido_faltantes where order_id = $1`, espera); s != "repuesto" {
		t.Errorf("faltante: %s", s)
	}
	if q, r := e.fisicoYReservado(t); q != 3 || r != 3 {
		t.Errorf("después: físico %v, reservado %v (quería 3 y 3)", q, r)
	}
}

// «Sacar lo que falta» de un pedido facturado y cobrado: la devolución
// desde el pedido sabe de qué renglón del pedido es cada uno de la factura,
// y lo que falta se saca sin tocar lo que sí está apartado.
func TestSacarLoQueFaltaDeUnaFacturada(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	c := e.vendidaYFacturada(t, "facturada@prueba.test", VentaPedida{MedioPago: ventas.Transferencia, Acopio: true, Lineas: placas(e, 3, 100)})
	e.exec(t, `update orders set estado = 'preparando' where id = $1`, c.pedido)
	e.exec(t, `update inventory set qty = reservado where variant_id = $1 and branch_id = $2`, e.placa, e.central)
	if _, err := faltantes.Nuevo(e.pool, silencio).Anotar(ctx, comoAdmin(c.usuario), c.pedido,
		faltantes.Pedido{OrderItemID: e.primerRenglon(t, c.pedido), Cantidad: 2, Motivo: "rota"}); err != nil {
		t.Fatal(err)
	}
	d, err := c.fac.ParaDevolverDesdeElPedido(ctx, c.pedido)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Renglones) != 1 || d.Renglones[0].OrderItemID == nil || *d.Renglones[0].OrderItemID != e.primerRenglon(t, c.pedido) || d.Renglones[0].EnAcopio != 3 {
		t.Fatalf("renglones: %+v", d.Renglones)
	}
	if _, err := c.fac.DevolverDesdeElPedidoPor(ctx, c.usuario, c.pedido, claveDeDevolucion(), "Se rompieron",
		[]facturacion.RenglonDelPedidoADevolver{{ItemID: c.renglon, Cantidad: 2}}, nil, facturacion.DevolverPorAfuera); err != nil {
		t.Fatal(err)
	}
	if s := e.txt(t, `select estado from pedido_faltantes where order_id = $1`, c.pedido); s != "sacado" {
		t.Errorf("faltante: %s", s)
	}
	if q, r := e.fisicoYReservado(t); q != 1 || r != 1 {
		t.Errorf("después: físico %v, reservado %v (quería 1 y 1)", q, r)
	}
}
