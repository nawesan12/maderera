package sucursales

import (
	"context"
	"testing"

	"mjbj/internal/pruebas"
)

// Casos de la dueña, 4: el teléfono cambiado en el panel llega también al pie
// de los presupuestos y de los correos (antes quedaba el de siempre).
func TestVigentesConLoEditado(t *testing.T) {
	pool := pruebas.Base(t)
	t.Cleanup(func() { Configurar(nil) })
	Configurar(pool)
	if _, err := pool.Exec(context.Background(), `insert into textos_del_sitio (clave, valor) values
		('sucursal.aserradero.telefono', '223 444-5555'), ('sucursal.casa-central.direccion', 'Av. Juan B. Justo 4200, Mar del Plata')`); err != nil {
		t.Fatal(err)
	}
	v := Vigentes()
	if v[1].Telefono != "223 444-5555" || v[0].Direccion != "Av. Juan B. Justo 4200, Mar del Plata" || v[0].Telefono != Publicadas[0].Telefono {
		t.Errorf("con lo editado: %+v", v)
	}
	if Publicadas[1].Telefono == "223 444-5555" {
		t.Error("se pisó la constante")
	}
	Configurar(nil)
	if Vigentes()[1].Telefono != Publicadas[1].Telefono {
		t.Error("sin base, las de siempre")
	}
}
