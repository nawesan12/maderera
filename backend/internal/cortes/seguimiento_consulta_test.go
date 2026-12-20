package cortes

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// Casos, 29: el enlace del corte pedido desde el sitio dice en qué está.
// Recibido → cotizado (lo pone quien atiende) → aceptado (desde el enlace,
// sin sesión) → en el taller (pasado a corte) → listo.
func TestSeguimientoDelCortePedidoEnElSitio(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/cortes/consulta"
	code, b := pedir(t, http.DefaultClient, "POST", u, map[string]any{"variantId": e.melamina, "sucursal": "casa-central",
		"piezas": []any{map[string]any{"largoMm": 900, "anchoMm": 600, "cantidad": 2, "respetaVeta": 0, "cantoLargo": 0, "cantoAncho": 0}}})
	if code != 200 {
		t.Fatalf("guardar: %d %s", code, b)
	}
	var r struct{ Token string }
	_ = json.Unmarshal([]byte(b), &r)
	etapa := func() SeguimientoDeConsulta {
		t.Helper()
		_, b := pedir(t, http.DefaultClient, "GET", u+"/"+r.Token, nil)
		var c ConsultaDeCorte
		_ = json.Unmarshal([]byte(b), &c)
		if c.Seguimiento == nil {
			t.Fatalf("sin seguimiento: %s", b)
		}
		return *c.Seguimiento
	}
	if s := etapa(); s.Etapa != EtapaRecibido || s.Cotizacion != nil {
		t.Fatalf("recibido: %+v", s)
	}
	// Sin precio no se acepta nada.
	if code, _ := pedir(t, http.DefaultClient, "POST", u+"/"+r.Token+"/aceptar", nil); code != 422 {
		t.Fatalf("aceptar sin precio: %d", code)
	}
	// El cliente no cotiza; quien atiende sí.
	if code, _ := pedir(t, http.DefaultClient, "POST", e.srv.URL+"/api/v1/admin/cortes/consulta/"+r.Token+"/cotizar", map[string]any{}); code != 401 {
		t.Fatalf("cotizar sin sesión: %d", code)
	}
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	if code, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes/consulta/"+r.Token+"/cotizar", map[string]any{"total": "125000"}); code != 200 {
		t.Fatalf("cotizar: %d %s", code, b)
	}
	if s := etapa(); s.Etapa != EtapaCotizado || s.Cotizacion == nil || *s.Cotizacion != 125000 {
		t.Fatalf("cotizado: %+v", s)
	}
	for i := 0; i < 2; i++ {
		if code, b := pedir(t, http.DefaultClient, "POST", u+"/"+r.Token+"/aceptar", nil); code != 200 {
			t.Fatalf("aceptar: %d %s", code, b)
		}
	}
	if s := etapa(); s.Etapa != EtapaAceptado || s.AceptadoAt == nil {
		t.Fatalf("aceptado: %+v", s)
	}
	// Aceptado, el precio ya no cambia.
	if code, _ := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes/consulta/"+r.Token+"/cotizar", map[string]any{"total": "1"}); code != 422 {
		t.Fatalf("recotizar aceptado: %d", code)
	}
	alta := map[string]any{"contactoNombre": "Del sitio", "materialDescripcion": "Melamina", "variantId": e.melamina,
		"consulta": r.Token, "piezas": []any{pieza(900, 600, 2)}}
	if code, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes", alta); code != 200 {
		t.Fatalf("pasar a corte: %d %s", code, b)
	}
	if s := etapa(); s.Etapa != EtapaEnTaller || s.Numero == nil {
		t.Fatalf("en el taller: %+v", s)
	}
	if _, err := e.pool.Exec(ctx, `update cutting_orders set estado = 'terminado' where id = (select cutting_order_id from consultas_corte where token = $1)`, r.Token); err != nil {
		t.Fatal(err)
	}
	if s := etapa(); s.Etapa != EtapaListo {
		t.Fatalf("listo: %+v", s)
	}
}
