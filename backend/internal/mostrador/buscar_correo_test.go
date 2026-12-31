package mostrador

import (
	"context"
	"testing"

	"mjbj/internal/pruebas"
)

// Recorrido de los profesionales (31/12): el alta de un cliente busca si ya
// hay una ficha con ese correo (el profesional aprobado desde el sitio ya
// tiene la suya). El buscador del mostrador no miraba el correo.
func TestBuscarClientePorCorreo(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into customers (nombre, email) values ('Lucía Arquitecta', 'lucia@estudio.test'), ('Otra', 'otra@estudio.test')`); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(pool, silencio)
	got, err := s.BuscarClientes(ctx, "Lucia@Estudio.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Nombre != "Lucía Arquitecta" {
		t.Fatalf("por correo: %+v", got)
	}
}
