package catalogo

import (
	"context"
	"testing"

	"mjbj/internal/pruebas"
)

// El presupuesto en PDF sale con la vista de la ficha (2/1/2027): la misma
// regla que ve el cliente en el sitio. Lista propia o responsable inscripto,
// sin IVA; la general o consumidor final, el final con IVA.
func TestLaVistaDeLaFicha(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool)
	uno := func(sql string, args ...any) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	general := uno(`insert into price_lists (slug, name, is_default) values ('general-v', 'General', true) returning id::text`)
	pro := uno(`insert into price_lists (slug, name) values ('pro-v', 'Profesional') returning id::text`)
	conLista := uno(`insert into customers (nombre, tipo, price_list_id) values ('Con lista', 'profesional', $1) returning id::text`, pro)
	enLaGeneral := uno(`insert into customers (nombre, tipo, price_list_id) values ('En la general', 'particular', $1) returning id::text`, general)
	inscripto := uno(`insert into customers (nombre, tipo, condicion_iva) values ('Inscripto', 'particular', 'responsable_inscripto') returning id::text`)
	final := uno(`insert into customers (nombre, tipo) values ('Final', 'particular') returning id::text`)
	casos := map[string]string{conLista: "neto", enLaGeneral: "final", inscripto: "neto", final: "final"}
	for id, quiere := range casos {
		got, err := s.VistaDeLaFicha(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if got != quiere {
			t.Errorf("%s: %q, quería %q", id, got, quiere)
		}
	}
	// La lista apagada no es propia.
	if _, err := pool.Exec(ctx, `update price_lists set active = false where id = $1`, pro); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.VistaDeLaFicha(ctx, conLista); got != "final" {
		t.Errorf("con la lista apagada: %q", got)
	}
}
