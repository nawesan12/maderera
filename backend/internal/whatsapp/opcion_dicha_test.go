package whatsapp

import "testing"

// La lista de productos («¿De cuál te paso el presupuesto?») y «el segundo».
func TestElSegundoDeLaListaDeProductos(t *testing.T) {
	est := EstadoBot{Eligiendo: true, Consulta: "melamina", Opciones: []string{"melamina-blanca", "melamina-negra", "melamina-roble"}}
	r := Responder("el segundo", est, DatosBot{Sitio: "https://mjbj.test"}, true)
	if r.Presupuestar == nil || r.Presupuestar.Slug != "melamina-negra" {
		t.Fatalf("«el segundo» tenía que pedir la melamina negra: %+v", r.Presupuestar)
	}
	if r := Responder("la última", est, DatosBot{}, true); r.Presupuestar == nil || r.Presupuestar.Slug != "melamina-roble" {
		t.Fatalf("«la última»: %+v", r.Presupuestar)
	}
}
