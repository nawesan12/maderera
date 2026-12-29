package main

import (
	"reflect"
	"testing"

	"mjbj/internal/conector"
	"mjbj/internal/sqlc"
)

// TestHerramientasConElPermisoDelPanel: cada herramienta de lectura del
// conector de Claude aparece para un rol si y solo si el handler de su ruta
// lo deja entrar. Si no coinciden, Claude ofrecería algo que da 403 (o
// escondería algo que el panel muestra). El permiso de verdad lo pone el
// handler en los dos casos.
func TestHerramientasConElPermisoDelPanel(t *testing.T) {
	contratos, err := todosLosContratos()
	if err != nil {
		t.Fatal(err)
	}
	s := (&conector.Servicio{}).ConContratos(contratos)
	if f := s.Faltan(); len(f) > 0 {
		t.Fatalf("herramientas sin su ruta en los contratos: %v", f)
	}
	metodos := map[string]reflect.Value{}
	for _, api := range apisDePrueba(t) {
		v := reflect.ValueOf(api)
		for i := 0; i < v.NumMethod(); i++ {
			metodos[v.Type().Method(i).Name] = v.Method(i)
		}
	}
	for _, h := range conector.Lecturas {
		m, ok := metodos[h.Operacion]
		if !ok {
			t.Errorf("%s: no encontré el handler de %s", h.Nombre, h.Operacion)
			continue
		}
		for _, rol := range sqlc.AllStaffRoleValues() {
			entro := entra(m, sesionDe(string(rol))) == 200
			if ve := conector.Visible(h, rol); ve != entro {
				t.Errorf("%s (%s, pantalla %s): %s la ve=%v y el handler lo deja=%v", h.Nombre, h.Operacion, h.Pantalla, rol, ve, entro)
			}
		}
		if entra(m, sesionDe("cliente")) == 200 {
			t.Errorf("%s: un cliente entra a %s", h.Nombre, h.Operacion)
		}
	}
}
