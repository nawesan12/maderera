package precios

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// El aumento del 1.º (casos, 56): se programa, se ve como «programado», no
// toca nada antes de hora, entra una sola vez aunque dos workers lo corran a
// la vez y, si se cancela antes, no entra.
func TestAjusteProgramado(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/admin/precios/ajuste/programados"
	s := Nuevo(e.pool, silencio)

	ahora := time.Now()
	para := ahora.Add(48 * time.Hour).In(zonaArgentina).Format("2006-01-02T15:04")

	// En el pasado, no.
	pasado := ahora.Add(-time.Hour).In(zonaArgentina).Format("2006-01-02T15:04")
	if c, b := pedir(t, adm, "POST", u, map[string]string{"porcentaje": "8", "listaSlug": "general", "para": pasado}); c != 422 ||
		!strings.Contains(b, "todavía no pasaron") {
		t.Fatalf("en el pasado: %d %s", c, b)
	}
	c, b := pedir(t, adm, "POST", u, map[string]string{"porcentaje": "8", "listaSlug": "general", "para": para, "motivo": "Aumento de enero"})
	if c != 200 || !strings.Contains(b, "«Aumento de enero» queda programado para") {
		t.Fatalf("programar: %d %s", c, b)
	}
	c, b = pedir(t, adm, "GET", u, nil)
	var lista []AjusteProgramado
	_ = json.Unmarshal([]byte(b), &lista)
	if c != 200 || len(lista) != 1 || lista[0].Estado != "programado" || lista[0].Texto != "Aumento de enero" {
		t.Fatalf("lista: %d %s", c, b)
	}
	id := lista[0].ID

	// Antes de hora no entra.
	if n, err := s.AplicarProgramados(ctx, ahora); err != nil || n != 0 {
		t.Fatalf("antes de hora: %d %v", n, err)
	}
	if p := e.precio(t, e.fen18, e.general); p != "84500.00" {
		t.Fatalf("cambió antes de hora: %s", p)
	}

	// A la hora, dos workers a la vez: entra una vez.
	despues := ahora.Add(49 * time.Hour)
	var wg sync.WaitGroup
	cuantos := make([]int, 2)
	for i := range cuantos {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			n, err := s.AplicarProgramados(ctx, despues)
			if err != nil {
				t.Errorf("worker %d: %v", i, err)
			}
			cuantos[i] = n
		}(i)
	}
	wg.Wait()
	if cuantos[0]+cuantos[1] != 1 {
		t.Fatalf("entró %d veces", cuantos[0]+cuantos[1])
	}
	if p := e.precio(t, e.fen18, e.general); p != "91260.00" {
		t.Fatalf("no entró el 8 %%: %s", p)
	}
	if n, _ := s.AplicarProgramados(ctx, despues.Add(time.Hour)); n != 0 {
		t.Fatalf("entró otra vez")
	}
	var estado string
	var lote *string
	_ = e.pool.QueryRow(ctx, `select estado, lote_id::text from ajustes_programados where id = $1`, id).Scan(&estado, &lote)
	if estado != "aplicado" || lote == nil {
		t.Fatalf("estado %s", estado)
	}
	// Se deshace como cualquier ajuste.
	if c, b := pedir(t, adm, "DELETE", e.srv.URL+"/api/v1/admin/precios/ajuste/ultimo", nil); c != 200 {
		t.Fatalf("deshacer: %d %s", c, b)
	}
	if p := e.precio(t, e.fen18, e.general); p != "84500.00" {
		t.Fatalf("no volvió: %s", p)
	}
	// Ya entrado, no se cancela.
	if c, b := pedir(t, adm, "POST", u+"/"+id+"/cancelar", nil); c != 422 || !strings.Contains(b, "Ya entró") {
		t.Fatalf("cancelar lo entrado: %d %s", c, b)
	}

	// Otro, cancelado antes: no entra nunca.
	c, b = pedir(t, adm, "POST", u, map[string]string{"porcentaje": "5", "listaSlug": "general", "para": para})
	if c != 200 {
		t.Fatalf("programar otro: %d %s", c, b)
	}
	var otro string
	_ = e.pool.QueryRow(ctx, `select id::text from ajustes_programados where estado = 'programado'`).Scan(&otro)
	if c, b := pedir(t, adm, "POST", u+"/"+otro+"/cancelar", nil); c != 200 || !strings.Contains(b, "Se canceló") {
		t.Fatalf("cancelar: %d %s", c, b)
	}
	if n, _ := s.AplicarProgramados(ctx, despues); n != 0 {
		t.Fatalf("entró el cancelado")
	}
	if p := e.precio(t, e.fen18, e.general); p != "84500.00" {
		t.Fatalf("el cancelado tocó el precio: %s", p)
	}
	// El vendedor no programa.
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	if c, _ := pedir(t, ven, "POST", u, map[string]string{"porcentaje": "5", "para": para}); c != 403 {
		t.Fatalf("vendedor: %d", c)
	}
}
