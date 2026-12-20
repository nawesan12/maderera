package pedidos

import "testing"

// «Quién retira» propone a una persona, nunca a la empresa: el presupuesto
// del panel pone la razón social como contacto y el remito salía con el DNI
// de una SRL.
func TestReceptorSugerido(t *testing.T) {
	p := func(s string) *string { return &s }
	casos := []struct {
		contacto     string
		ficha, razon *string
		quiero       string
	}{
		// El contacto es la razón social: va el nombre de la ficha.
		{"RF Construcciones SRL", p("Roberto Fernández"), p("RF Construcciones SRL"), "Roberto Fernández"},
		// Igual aunque esté escrita con puntos o en minúscula.
		{"rf construcciones s.r.l.", p("Roberto Fernández"), p("RF Construcciones SRL"), "Roberto Fernández"},
		// Una persona de contacto manda sobre la ficha.
		{"Mariana López", p("Roberto Fernández"), p("RF Construcciones SRL"), "Mariana López"},
		// Sin ficha y con forma de sociedad: vacío, y el campo se pide.
		{"Maderas del Sur S.A.", nil, nil, ""},
		{"Constructora Costa Atlántica SRL", nil, nil, ""},
		{"Aberturas Mar SAS", nil, nil, ""},
		{"Cooperativa de Trabajo El Pino", nil, nil, ""},
		{"Industrias Delta SACIF", nil, nil, ""},
		// La ficha también es la empresa: vacío.
		{"Constructora del Sur SA", p("Constructora del Sur SA"), p("Constructora del Sur SA"), ""},
		// La ficha se llama como la razón social (migrada de ISIS) y el
		// contacto es la persona.
		{"Laura Gómez", p("López & Asociados"), p("López & Asociados"), "Laura Gómez"},
		// Un particular.
		{"  Jorge   Ruiz ", nil, nil, "Jorge Ruiz"},
		// Nombres que terminan parecido a una sigla no son empresas.
		{"Rosa", nil, nil, "Rosa"},
		{"Ana Lisa", nil, nil, "Ana Lisa"},
		{"", p("Silvia Domínguez"), nil, "Silvia Domínguez"},
		{"", nil, nil, ""},
	}
	for _, c := range casos {
		if got := ReceptorSugerido(c.contacto, c.ficha, c.razon); got != c.quiero {
			t.Errorf("ReceptorSugerido(%q) = %q, quiero %q", c.contacto, got, c.quiero)
		}
	}
}
