package pedidos

import (
	"context"
	"testing"
)

// Jornada del vendedor, 6: el presupuesto recién emitido quedaba abajo de
// los aceptados y había que buscarlo. Los de la última media hora encabezan
// la lista de los que esperan, el más nuevo primero; después, el orden de
// siempre (aceptados sin pedido primero).
func TestPresupuestoRecienHechoArriba(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.exec(t, `insert into quotes (numero, contacto_nombre, estado, created_at) values
		('P-VIEJO-ACEPTADO', 'A', 'aceptado', now() - interval '3 days'),
		('P-VIEJO', 'B', 'pendiente', now() - interval '2 days'),
		('P-NUEVO', 'C', 'pendiente', now() - interval '2 minutes'),
		('P-NUEVISIMO', 'D', 'pendiente', now() - interval '10 seconds')`)
	p, err := e.s.ListarPresupuestos(ctx, Filtros{Estado: "abiertos"}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var orden []string
	for _, f := range p.Filas {
		orden = append(orden, f.Numero)
	}
	quiero := []string{"P-NUEVISIMO", "P-NUEVO", "P-VIEJO-ACEPTADO", "P-VIEJO"}
	if len(orden) != len(quiero) {
		t.Fatalf("orden %v, quería %v", orden, quiero)
	}
	for i := range quiero {
		if orden[i] != quiero[i] {
			t.Fatalf("orden %v, quería %v", orden, quiero)
		}
	}
	// Los cerrados siguen por fecha, sin parámetro de más.
	if _, err := e.s.ListarPresupuestos(ctx, Filtros{Estado: "cerrados"}, 0, 0); err != nil {
		t.Fatal(err)
	}
}

// La ficha decía «Teléfono —» aunque el cliente tenía: sin el suyo, el de
// la ficha del cliente (como el pedido y el aviso por WhatsApp).
func TestPresupuestoTelefonoDeLaFicha(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	c := e.id(t, `insert into customers (nombre, telefono) values ('María', '2235550102') returning id`)
	sinTel := e.id(t, `insert into quotes (numero, contacto_nombre, customer_id, estado, contacto_telefono) values ('P-1', 'María', $1, 'pendiente', '') returning id`, c)
	conTel := e.id(t, `insert into quotes (numero, contacto_nombre, customer_id, estado, contacto_telefono) values ('P-2', 'María', $1, 'pendiente', '2235559999') returning id`, c)
	p, err := e.s.Presupuesto(ctx, sinTel)
	if err != nil {
		t.Fatal(err)
	}
	if p.Telefono == nil || *p.Telefono != "2235550102" {
		t.Fatalf("sin teléfono propio: %v", p.Telefono)
	}
	p, err = e.s.Presupuesto(ctx, conTel)
	if err != nil {
		t.Fatal(err)
	}
	if p.Telefono == nil || *p.Telefono != "2235559999" {
		t.Fatalf("con teléfono propio: %v", p.Telefono)
	}
}
