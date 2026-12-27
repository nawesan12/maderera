package cuadre

import (
	"context"
	"fmt"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// reloj es la hora de la maderera simulada, la misma de los dos lados: la
// de Go (los servicios con ConReloj) y la de la base. En la base, `now()` y
// `clock_timestamp()` sin calificar son los de `public`, que suman el
// desfase guardado en reloj_de_prueba: la base de la prueba tiene
// `search_path = public, pg_catalog` (pg_catalog al final: así lo que está
// en public gana), y los valores por omisión de las columnas, que guardaron
// el de pg_catalog al crearse, se reescriben con el de public. Las
// funciones de plpgsql (los triggers) resuelven `now()` al correr, con el
// search_path de la conexión.
//
// Así la venta de las 10 de un martes de septiembre queda con su fecha en
// cada tabla, como la habría dejado la maderera ese martes, y el mes se
// cierra con las mismas consultas que en producción.
type reloj struct {
	pool    *pgxpool.Pool
	desfase atomic.Int64 // nanosegundos
	andando bool
}

func (r *reloj) ahora() time.Time { return time.Now().Add(time.Duration(r.desfase.Load())) }

// fijar pone el reloj en `cuando`. Nunca para atrás: lo de la maderera pasa
// en orden.
func (r *reloj) fijar(t *testing.T, cuando time.Time) {
	t.Helper()
	if a := r.ahora(); r.andando && cuando.Before(a) {
		cuando = a.Add(time.Millisecond)
	}
	r.andando = true
	d := cuando.Sub(time.Now())
	r.desfase.Store(int64(d))
	if _, err := r.pool.Exec(context.Background(), `UPDATE reloj_de_prueba SET desfase = make_interval(secs => $1::float8 / 1e6)`, d.Microseconds()); err != nil {
		t.Fatalf("el reloj: %v", err)
	}
}

var conReloj = regexp.MustCompile(`(pg_catalog\.)?now\(\)|CURRENT_TIMESTAMP|(pg_catalog\.)?clock_timestamp\(\)`)

// instalarReloj deja la base con el reloj de la prueba.
func instalarReloj(t *testing.T, pool *pgxpool.Pool) *reloj {
	t.Helper()
	ctx := context.Background()
	for _, sql := range []string{
		`CREATE TABLE reloj_de_prueba (desfase interval NOT NULL)`,
		`INSERT INTO reloj_de_prueba VALUES ('0')`,
		`CREATE FUNCTION public.now() RETURNS timestamptz LANGUAGE sql STABLE
		   AS $$ SELECT pg_catalog.now() + (SELECT desfase FROM public.reloj_de_prueba) $$`,
		`CREATE FUNCTION public.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
		   AS $$ SELECT pg_catalog.clock_timestamp() + (SELECT desfase FROM public.reloj_de_prueba) $$`,
		`DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET search_path = public, pg_catalog', current_database()); END $$`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	filas, err := pool.Query(ctx, `
		SELECT c.relname, a.attname, pg_get_expr(d.adbin, d.adrelid)
		FROM pg_attrdef d
		JOIN pg_class c ON c.oid = d.adrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
		JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum
		WHERE c.relkind = 'r'`)
	if err != nil {
		t.Fatal(err)
	}
	type def struct{ tabla, col, expr string }
	var defs []def
	for filas.Next() {
		var d def
		if err := filas.Scan(&d.tabla, &d.col, &d.expr); err != nil {
			t.Fatal(err)
		}
		if conReloj.MatchString(d.expr) {
			defs = append(defs, d)
		}
	}
	filas.Close()
	for _, d := range defs {
		nueva := conReloj.ReplaceAllStringFunc(d.expr, func(m string) string {
			if regexp.MustCompile(`clock_timestamp`).MatchString(m) {
				return "public.clock_timestamp()"
			}
			return "public.now()"
		})
		if _, err := pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE %q ALTER COLUMN %q SET DEFAULT %s`, d.tabla, d.col, nueva)); err != nil {
			t.Fatalf("%s.%s: %v", d.tabla, d.col, err)
		}
	}
	// Las conexiones que ya estaban abiertas tienen el search_path de antes.
	pool.Reset()
	r := &reloj{pool: pool}
	var sp string
	if err := pool.QueryRow(ctx, `SHOW search_path`).Scan(&sp); err != nil || sp != "public, pg_catalog" {
		t.Fatalf("el search_path de la prueba: %q %v", sp, err)
	}
	t.Logf("reloj instalado: %d valores por omisión con la hora", len(defs))
	return r
}
