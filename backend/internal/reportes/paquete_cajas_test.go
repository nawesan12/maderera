package reportes

import (
	"strings"
	"testing"
	"time"
)

// La planilla de cajas: «Sobrante o faltante» es la diferencia de la
// pantalla de Caja; los ajustes van con su concepto y su fecha en columnas
// propias, sin ocupar las de los turnos.
func TestLaPlanillaDeCajasSeparaLosAjustes(t *testing.T) {
	e := armar(t)
	e.staff(t, "admin@prueba.test", "admin")
	usuario := e.id(t, `select id from "user" limit 1`)
	turno := e.id(t, `insert into cash_sessions (branch_id, abierta_por, abierta_at, cerrada_at, estado, contado) values
		($1, $2, '2026-11-10T11:00:00Z', '2026-11-10T20:00:00Z', 'cerrada', 19500) returning id`, e.central, usuario)
	e.exec(t, `insert into cash_movements (session_id, tipo, monto, created_at) values ($1, 'apertura', 20000, '2026-11-10T11:00:00Z')`, turno)
	// Un gasto del cajón cargado al otro día con la hora del turno: el arqueo
	// no lo cuenta y explica el faltante.
	e.exec(t, `insert into cash_movements (session_id, tipo, monto, motivo, created_at, declarado_at) values
		($1, 'gasto', -500, 'Flete', '2026-11-11T13:00:00Z', '2026-11-10T15:00:00Z')`, turno)
	ahora := time.Date(2026, 12, 20, 12, 0, 0, 0, Argentina)
	filas := planillaDelPaquete(t, e, "2026-11", ahora, "5-cajas")
	if got := strings.Join(filas[0], ";"); got != `"Sucursal";"Abrió el";"Abrió";"Cerró el";"Cerró";"Sobrante o faltante";"En los libros";"Concepto";"Fecha del ajuste"` &&
		got != "Sucursal;Abrió el;Abrió;Cerró el;Cerró;Sobrante o faltante;En los libros;Concepto;Fecha del ajuste" {
		t.Fatalf("encabezado: %s", got)
	}
	if len(filas) != 4 {
		t.Fatalf("un turno, un ajuste y el total: %v", filas)
	}
	sobrante, libros, concepto := columna(t, filas, "Sobrante o faltante"), columna(t, filas, "En los libros"), columna(t, filas, "Concepto")
	if v := celdaNumerica(t, filas[1][sobrante]); v != -500 {
		t.Errorf("el turno faltó %v: %v", v, filas[1])
	}
	ajuste := filas[2]
	for i := 1; i <= sobrante; i++ {
		if ajuste[i] != "" && ajuste[i] != `""` {
			t.Errorf("el ajuste ocupa la columna %q de los turnos: %v", strings.Trim(filas[0][i], `"`), ajuste)
		}
	}
	if !strings.Contains(ajuste[concepto], "Ajuste") || celdaNumerica(t, ajuste[libros]) != 500 || strings.Trim(ajuste[concepto+1], `"`) == "" {
		t.Errorf("el ajuste: %v", ajuste)
	}
	if tot := filas[3]; celdaNumerica(t, tot[sobrante]) != -500 || celdaNumerica(t, tot[libros]) != 0 {
		t.Errorf("el total: %v", tot)
	}
}
