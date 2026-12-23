package reportes

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// La foto del cierre con la base de `mjbj volumen` (MJBJ_VOLUMEN_CIERRE):
// todo lo que el cierre le da al estudio —los asientos del mes (los
// guardados si está cerrado y los calculados), los pendientes, el paquete
// planilla por planilla, los deudores y las cuentas a pagar— para varios
// meses, byte a byte. Con MJBJ_VOLUMEN_FOTO_ESCRIBIR=1 la saca (con el código
// de antes) en MJBJ_VOLUMEN_FOTO; sin él, compara. El «ahora» queda en la
// foto, así las dos corridas cortan igual. Es la prueba de que un cambio de
// rendimiento no mueve un centavo (docs/volumen.md).
func TestVolumenFotoDelCierre(t *testing.T) {
	s := volumenDelCierre(t)
	dir := os.Getenv("MJBJ_VOLUMEN_FOTO")
	if dir == "" {
		t.Skip("sin MJBJ_VOLUMEN_FOTO")
	}
	escribir := os.Getenv("MJBJ_VOLUMEN_FOTO_ESCRIBIR") == "1"
	ctx := context.Background()
	ahora := time.Now().UTC().Truncate(time.Second)
	if escribir {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ahora"), []byte(ahora.Format(time.RFC3339)), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		b, err := os.ReadFile(filepath.Join(dir, "ahora"))
		if err != nil {
			t.Fatal(err)
		}
		if ahora, err = time.Parse(time.RFC3339, strings.TrimSpace(string(b))); err != nil {
			t.Fatal(err)
		}
	}
	s.ahora = func() time.Time { return ahora }
	meses := strings.Fields(os.Getenv("MJBJ_VOLUMEN_MESES"))
	if len(meses) == 0 {
		hoy := ahora.In(Argentina)
		meses = []string{hoy.AddDate(0, -11, 0).Format("2006-01"), hoy.AddDate(0, -4, 0).Format("2006-01"),
			hoy.AddDate(0, -3, 0).Format("2006-01"), hoy.AddDate(0, -1, 0).Format("2006-01"), hoy.Format("2006-01")}
	}
	archivos := map[string]string{}
	t0 := time.Now()
	for _, mes := range meses {
		p := PeriodoDelCierre(mes, ahora)
		a, _, err := s.AsientosDelMes(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		archivos["asientos-"+mes+".csv"] = CsvAsientos(a, "blanco")
		archivos["asientos-B-"+mes+".csv"] = CsvAsientos(a, CircuitoNegro)
		a, err = s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
		if err != nil {
			t.Fatal(err)
		}
		archivos["calculados-"+mes+".csv"] = CsvAsientos(a, "blanco")
		archivos["calculados-B-"+mes+".csv"] = CsvAsientos(a, CircuitoNegro)
		pend, err := s.PendientesDelCierre(ctx, p.Desde, p.Hasta)
		if err != nil {
			t.Fatal(err)
		}
		j, _ := json.MarshalIndent(pend, "", "  ")
		archivos["pendientes-"+mes+".json"] = string(j)
		paq, err := s.archivosDelPaquete(ctx, p, ahora)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range paq {
			archivos["paquete-"+mes+"-"+x.nombre+".csv"] = x.csv
		}
	}
	for _, blanco := range []bool{false, true} {
		d, err := s.CsvDeudores(ctx, ahora, blanco)
		if err != nil {
			t.Fatal(err)
		}
		if blanco {
			archivos["deudores-contador.csv"] = d
		} else {
			archivos["deudores.csv"] = d
		}
	}
	t.Logf("armado en %v", time.Since(t0).Round(time.Millisecond))
	nombres := make([]string, 0, len(archivos))
	for n := range archivos {
		nombres = append(nombres, n)
	}
	sort.Strings(nombres)
	if escribir {
		for _, n := range nombres {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(archivos[n]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("foto escrita en %s: %d archivos, meses %v", dir, len(archivos), meses)
		return
	}
	for _, n := range nombres {
		antes, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Errorf("falta la foto %s: %v", n, err)
			continue
		}
		if string(antes) != archivos[n] && strings.Contains(n, "deudores") && mismasLineas(string(antes), archivos[n]) {
			// El listado de deudores ya salía con las filas empatadas en
			// otro orden de una corrida a otra (vienen de un mapa): mismo
			// contenido, otro orden, también con el código de antes.
			t.Logf("%s: las mismas filas en otro orden", n)
			continue
		}
		if string(antes) != archivos[n] && (strings.Contains(n, "asientos") || strings.HasPrefix(n, "calculados")) {
			if asientosSinOrden(string(antes)) == asientosSinOrden(archivos[n]) {
				// Los mismos asientos, con los empatados (el mismo día y el
				// mismo instante) en otro orden: el de los cobros sin recibo
				// era el físico de la tabla y ahora es fijo.
				t.Logf("%s: los mismos asientos, los empatados en otro orden", n)
				continue
			}
		}
		if string(antes) != archivos[n] {
			t.Errorf("%s cambió (%d bytes antes, %d ahora)", n, len(antes), len(archivos[n]))
			_ = os.WriteFile(filepath.Join(dir, n+".ahora"), []byte(archivos[n]), 0o644)
		}
	}
	t.Logf("foto: %d archivos comparados, meses %v", len(archivos), meses)
}

// TestVolumenCerrarMeses cierra (o, con MJBJ_VOLUMEN_REABRIR=1, reabre) los
// meses de MJBJ_VOLUMEN_CERRAR en la base de volumen, como el botón del
// cierre: para sacar la foto con meses cerrados en el medio.
func TestVolumenCerrarMeses(t *testing.T) {
	s := volumenDelCierre(t)
	meses := strings.Fields(os.Getenv("MJBJ_VOLUMEN_CERRAR"))
	if len(meses) == 0 {
		t.Skip("sin MJBJ_VOLUMEN_CERRAR")
	}
	ctx := context.Background()
	var admin string
	if err := s.pool.QueryRow(ctx, `SELECT id FROM "user" WHERE email = 'volumen-admin@prueba.local'`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	for _, mes := range meses {
		t0 := time.Now()
		if _, err := s.CerrarElMes(ctx, mes, os.Getenv("MJBJ_VOLUMEN_REABRIR") != "1", admin, "Volumen"); err != nil {
			t.Fatal(mes, err)
		}
		t.Logf("%s en %v", mes, time.Since(t0).Round(time.Millisecond))
	}
}

// asientosSinOrden es el CSV de asientos sin el número de cada uno y con
// los asientos ordenados: dos archivos dan lo mismo si tienen los mismos
// asientos, renglón por renglón, y los mismos totales.
func asientosSinOrden(csv string) string {
	lineas := strings.Split(csv, "\n")
	var bloques []string
	actual, numero := []string{}, ""
	for _, l := range lineas {
		n, resto, _ := strings.Cut(l, ";")
		if n != numero && len(actual) > 0 {
			bloques = append(bloques, strings.Join(actual, "\n"))
			actual = nil
		}
		numero = n
		actual = append(actual, resto)
	}
	bloques = append(bloques, strings.Join(actual, "\n"))
	sort.Strings(bloques)
	return strings.Join(bloques, "\n--\n")
}

func mismasLineas(a, b string) bool {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	sort.Strings(x)
	sort.Strings(y)
	return strings.Join(x, "\n") == strings.Join(y, "\n")
}
