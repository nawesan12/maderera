package migracion

import (
	"context"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos de la primera semana, 25: la guía para dejar el sistema listo dice
// qué falta en una base recién entregada y va tildando lo que se hace. Solo
// la ve administración.
func TestPuestaEnMarcha(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	vend := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/admin/migracion/puesta-en-marcha"

	leer := func() (PuestaEnMarcha, map[string]bool) {
		t.Helper()
		var p PuestaEnMarcha
		if s := pedir(t, adm, "GET", u, nil, &p); s != 200 {
			t.Fatalf("puesta en marcha: %d", s)
		}
		hecho := map[string]bool{}
		for _, x := range p.Pasos {
			hecho[x.Clave] = x.Hecho
			if x.Titulo == "" || x.Href == "" {
				t.Errorf("paso sin título o sin destino: %+v", x)
			}
		}
		return p, hecho
	}

	p, hecho := leer()
	// La base recién entregada: dos usuarios (la dueña y un vendedor) y nada más.
	if len(p.Pasos) != 11 || p.Faltan != 10 || !hecho["empleados"] {
		t.Errorf("base vacía: faltan %d de %d, %v", p.Faltan, len(p.Pasos), hecho)
	}
	if s := pedir(t, vend, "GET", u, nil, nil); s != 403 {
		t.Errorf("el vendedor la vio: %d", s)
	}

	migrar(t, e, adm, "clientes", "c.csv", []byte("Código;Nombre\r\nC-1;Sim Juan\r\n"))
	migrar(t, e, adm, "saldos", "s.csv", []byte("Código;Saldo\r\nC-1;1000\r\n"))
	if _, err := e.pool.Exec(ctx, `UPDATE configuracion_fiscal SET cuit = '30-71234567-1', domicilio = 'Sim Juan B. Justo 1',
		ingresos_brutos = '123', inicio_actividades = now();
		INSERT INTO configuracion_fiscal (cuit, domicilio, ingresos_brutos, inicio_actividades)
		SELECT '30-71234567-1', 'Sim Juan B. Justo 1', '123', now() WHERE NOT EXISTS (SELECT 1 FROM configuracion_fiscal);
		INSERT INTO puntos_venta (numero, nombre) VALUES (3, 'Mostrador');
		UPDATE "user" SET pin_autorizacion = 'x' WHERE email = 'admin@prueba.test'`); err != nil {
		t.Fatal(err)
	}
	p, hecho = leer()
	for _, c := range []string{"clientes", "saldos", "fiscales", "punto-de-venta", "pin"} {
		if !hecho[c] {
			t.Errorf("%s no quedó listo: %v", c, hecho)
		}
	}
	if p.Faltan != 5 || hecho["productos"] || hecho["stock"] || hecho["proveedores"] {
		t.Errorf("después: faltan %d, %v", p.Faltan, hecho)
	}
}
