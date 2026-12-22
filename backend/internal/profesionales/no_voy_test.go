package profesionales

import (
	"net/http"
	"testing"
)

// Se anotó y no va (casos del portal y el reparto, 8): con su cuenta libera
// el lugar y otra persona entra al último; otra cuenta no cancela la suya;
// sin sesión, 401; empezado, ya no.
func TestNoVoyLiberaElLugar(t *testing.T) {
	e := armar(t)
	ana, _, _ := e.web(t, "ana@prueba.test")
	beto, _, _ := e.web(t, "beto@prueba.test")
	evento := e.uno(t, `insert into events (slug, titulo, inicia, cupo, estado) values ('taller', 'Taller', now() + interval '5 days', 1, 'publicado') returning id`)
	anotar := func(c *http.Client, correo string) (int, map[string]any) {
		return pedir(t, c, "POST", e.srv.URL+"/api/v1/eventos/inscripcion", map[string]any{"eventId": evento, "slug": "taller",
			"nombre": "Persona Uno", "email": correo, "telefono": "0223 474-3328"})
	}
	if st, p := anotar(ana, "ana@prueba.test"); st != 200 {
		t.Fatalf("ana se anota: %d %v", st, p)
	}
	if st, p := anotar(beto, "beto@prueba.test"); st != 422 {
		t.Fatalf("sin lugar: %d %v", st, p)
	}
	u := e.srv.URL + "/api/v1/eventos/" + evento + "/no-voy"
	if st, _ := pedir(t, &http.Client{}, "POST", u, nil); st != 401 {
		t.Fatalf("sin sesión: %d", st)
	}
	if st, p := pedir(t, beto, "POST", u, nil); st != 422 || primerError(p) != "No estás anotado en este evento." {
		t.Fatalf("otra cuenta: %d %v", st, p)
	}
	if st, p := pedir(t, ana, "POST", u, nil); st != 200 {
		t.Fatalf("no voy: %d %v", st, p)
	}
	if st, p := pedir(t, ana, "POST", u, nil); st != 422 || primerError(p) != "Ya nos avisaste que no venís." {
		t.Fatalf("dos veces: %d %v", st, p)
	}
	if st, p := anotar(beto, "beto@prueba.test"); st != 200 {
		t.Fatalf("el lugar quedó libre: %d %v", st, p)
	}

	// Ya empezó: no se cambia.
	if _, err := e.pool.Exec(t.Context(), `update events set inicia = now() - interval '1 hour' where id = $1`, evento); err != nil {
		t.Fatal(err)
	}
	if st, p := pedir(t, beto, "POST", u, nil); st != 422 || primerError(p) != "El evento ya empezó." {
		t.Fatalf("empezado: %d %v", st, p)
	}
}
