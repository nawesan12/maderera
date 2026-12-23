package cortes

import (
	"context"
	"testing"
)

// El tablero trae lo retirado y lo cancelado de hoy, no el de toda la
// historia (comité final): lo viejo se encuentra filtrando por estado.
func TestElTableroNoJuntaLosCanceladosViejos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, updated_at) values
		('C-1', 'A', 'MDF', 'cancelado', now()),
		('C-2', 'B', 'MDF', 'cancelado', now() - interval '3 days'),
		('C-3', 'C', 'MDF', 'retirado', now() - interval '3 days'),
		('C-4', 'D', 'MDF', 'en-cola', now() - interval '3 days')`); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(e.pool, silencio)
	numeros := func(estado string) map[string]bool {
		cs, err := s.Listar(ctx, "", estado)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, c := range cs {
			m[c.Numero] = true
		}
		return m
	}
	tablero := numeros("")
	if !tablero["C-1"] || !tablero["C-4"] || tablero["C-2"] || tablero["C-3"] {
		t.Errorf("tablero: %v", tablero)
	}
	if cancelados := numeros("cancelado"); !cancelados["C-1"] || !cancelados["C-2"] {
		t.Errorf("filtrando por cancelado: %v", cancelados)
	}
}

// Un corte sin sucursal sale en un solo taller, el de la primera sucursal
// activa (la que pone el alta), no en los dos (tercera prueba del mes).
func TestElCorteSinSucursalVaAUnSoloTaller(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var primera, otra string
	if err := e.pool.QueryRow(ctx, `insert into branches (slug, name, active, sort_order) values ('t-uno', 'Uno', true, -20) returning id::text`).Scan(&primera); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `insert into branches (slug, name, active, sort_order) values ('t-dos', 'Dos', true, -10) returning id::text`).Scan(&otra); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id) values
		('S-1', 'A', 'MDF', 'en-cola', null),
		('S-2', 'B', 'MDF', 'en-cola', $1::uuid),
		('S-3', 'C', 'MDF', 'en-cola', $2::uuid)`, primera, otra); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(e.pool, silencio)
	numeros := func(sucursal string) map[string]bool {
		cs, err := s.Listar(ctx, "", "", sucursal)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, c := range cs {
			m[c.Numero] = true
		}
		return m
	}
	if uno := numeros(primera); !uno["S-1"] || !uno["S-2"] || uno["S-3"] {
		t.Errorf("primera sucursal: %v", uno)
	}
	if dos := numeros(otra); dos["S-1"] || dos["S-2"] || !dos["S-3"] {
		t.Errorf("otra sucursal: %v", dos)
	}
}

// Buscando o pidiendo los retirados, de lo cerrado llegan los últimos
// TopeDeCerrados, y lo que está en la cola sale entero (docs/volumen.md:
// «CRT» traía los 1.500 cortes del año).
func TestLoCerradoLlegaConTope(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, updated_at)
		select 'R-' || i, 'Pérez', 'MDF', 'retirado', now() - make_interval(days => i) from generate_series(1, $1::int + 5) i`, TopeDeCerrados); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, updated_at)
		select 'Q-' || i, 'Pérez', 'MDF', 'en-cola', now() - make_interval(days => 400 + i) from generate_series(1, 3) i`); err != nil {
		t.Fatal(err)
	}
	s := Nuevo(e.pool, silencio)
	contar := func(busqueda, estado string) (cola, cerrados int, masViejo bool) {
		cs, err := s.Listar(ctx, busqueda, estado)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.Estado == "retirado" {
				cerrados++
				// Los más recientes: R-1 a R-50; R-51 en adelante, no.
				if c.Numero == "R-51" {
					masViejo = true
				}
			} else {
				cola++
			}
		}
		return
	}
	if cola, cerrados, viejo := contar("perez", ""); cola != 3 || cerrados != TopeDeCerrados || viejo {
		t.Errorf("buscando: cola %d, cerrados %d, R-51 %v", cola, cerrados, viejo)
	}
	if _, cerrados, viejo := contar("", "retirado"); cerrados != TopeDeCerrados || viejo {
		t.Errorf("retirados: %d, R-51 %v", cerrados, viejo)
	}
	if _, cerrados, _ := contar("R-53", ""); cerrados != 1 {
		t.Errorf("buscando uno viejo por su número: %d", cerrados)
	}
}
