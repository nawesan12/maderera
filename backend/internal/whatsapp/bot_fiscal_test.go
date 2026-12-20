package whatsapp

import "testing"

func TestCuitEnTexto(t *testing.T) {
	casos := []struct {
		texto, cuit string
		valido      bool
	}{
		{"mi cuit es 30-71234567-1", "30712345671", true},
		{"cuit 30 71234567 1 RI", "30712345671", true},
		{"20287654325", "20287654325", true},
		{"cuit 30712345670", "30712345670", false},
		{"mi cel 2235598765", "", false},
		{"+54 9 223 559-8765", "", false},
		{"10 placas de 18", "", false},
	}
	for _, c := range casos {
		got, ok := cuitEnTexto(c.texto)
		if got != c.cuit || ok != c.valido {
			t.Errorf("%q: %q %v, quiero %q %v", c.texto, got, ok, c.cuit, c.valido)
		}
	}
	for texto, quiero := range map[string]string{
		"soy responsable inscripto": "responsable_inscripto",
		"somos RI":                  "responsable_inscripto",
		"monotributo":               "monotributista",
		"es exenta":                 "exento",
		"necesito factura A":        "",
	} {
		if got := condicionDicha(texto); got != quiero {
			t.Errorf("%q: %q, quiero %q", texto, got, quiero)
		}
	}
}

// Casos, 31: el CUIT que mandó queda en el presupuesto del bot y, si la
// ficha no tenía, en la ficha (la factura toma la letra de ahí). Una ficha
// con CUIT no se pisa.
func TestElCuitQuedaEnElPresupuesto(t *testing.T) {
	e := armar(t, false)
	cliente := e.uno(t, `insert into customers (nombre, telefono) values ('Obra Sur', '223 555-0311') returning id::text`)
	conv := e.uno(t, `insert into whatsapp_conversaciones (wa_jid, customer_id) values ('5492235550311', $1) returning id::text`, cliente)
	quote := e.uno(t, `insert into quotes (numero, contacto_nombre, customer_id, estado, origen, subtotal, total, notas)
		values ('P-2026-0101', 'Obra Sur', $1, 'revision', 'whatsapp', 1000, 1000, 'Pidió 10 placas') returning id::text`, cliente)
	df := DatosFiscalesBot{Cuit: "30-71234567-1", Condicion: "responsable_inscripto"}
	for i := 0; i < 2; i++ {
		if err := e.wa.anotarDatosFiscales(e.ctx, conv, "5492235550311@s.whatsapp.net", df); err != nil {
			t.Fatal(err)
		}
	}
	notas := e.uno(t, `select notas from quotes where id = $1`, quote)
	if notas != "Pidió 10 placas\nFactura A: CUIT 30-71234567-1, responsable inscripto" {
		t.Errorf("notas: %q", notas)
	}
	if got := e.uno(t, `select cuit || ' ' || condicion_iva::text from customers where id = $1`, cliente); got != "30-71234567-1 responsable_inscripto" {
		t.Errorf("ficha: %q", got)
	}
	// Con CUIT ya cargado, otro no lo pisa.
	if err := e.wa.anotarDatosFiscales(e.ctx, conv, "5492235550311@s.whatsapp.net", DatosFiscalesBot{Cuit: "20-28765432-5", Condicion: "monotributista"}); err != nil {
		t.Fatal(err)
	}
	if got := e.uno(t, `select cuit from customers where id = $1`, cliente); got != "30-71234567-1" {
		t.Errorf("pisó el CUIT: %q", got)
	}
}
