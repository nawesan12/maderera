package portal

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// usar abre la sesión con el link de una invitación, como /entrar/<token>.
func (e *conInvitaciones) usar(t *testing.T, token string) (*http.Client, error) {
	t.Helper()
	w := httptest.NewRecorder()
	if _, _, err := e.ses.UsarEnlace(context.Background(), w, token, "", ""); err != nil {
		return nil, err
	}
	jar, _ := cookiejar.New(nil)
	u, _ := http.NewRequest("GET", e.srv.URL, nil)
	jar.SetCookies(u.URL, w.Result().Cookies())
	return &http.Client{Jar: jar}, nil
}

func (e *conInvitaciones) token() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ultima.Token
}

// La invitación no da acceso hasta que la persona la acepta con su link
// (revisión de seguridad, 22/12/2026). Antes la fila valía desde que se
// creaba: cualquiera con cuenta sumaba a otro usuario a la suya, y lo que
// ese usuario comprara sin ficha propia quedaba a nombre de la cuenta ajena.
// Cada link acepta su invitación y no otra.
func TestLaInvitacionNoDaAccesoHastaAceptarla(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/cuenta/"
	lopez, cuentaLopez := e.web(t, "lopez@carpinteria.test")
	garcia, cuentaGarcia := e.web(t, "garcia@estudio.test")
	// Ana tiene usuario pero no ficha propia: no compra para ella.
	ana, fichaAna := e.web(t, "ana@ejemplo.test")
	if _, err := e.pool.Exec(ctx, `update customers set user_id = null where id = $1`, fichaAna); err != nil {
		t.Fatal(err)
	}
	invitar := func(c *http.Client) {
		t.Helper()
		if c, b := pedir(t, c, "POST", u+"personas", map[string]any{"nombre": "Ana", "correo": "ana@ejemplo.test"}); c != 200 {
			t.Fatalf("invitar: %d %s", c, b)
		}
	}
	invitar(lopez)
	primerLink := e.token()

	// Sin aceptar, Ana no tiene ninguna cuenta: ni la ve, ni compra a su
	// nombre.
	if _, b := pedir(t, ana, "GET", u+"cuentas", nil); strings.Contains(b, cuentaLopez) {
		t.Fatalf("la cuenta aparece sin aceptar: %s", b)
	}
	if _, b := pedir(t, ana, "GET", u+"ficha", nil); !strings.Contains(b, `"cliente":null`) {
		t.Errorf("ficha sin aceptar: %s", b)
	}
	var usuarioAna string
	_ = e.pool.QueryRow(ctx, `select id from "user" where email = 'ana@ejemplo.test'`).Scan(&usuarioAna)
	if id, err := auth.ClienteDeLaSesion(ctx, e.pool, &auth.Sesion{UserID: usuarioAna}, auth.HacerPedidos); err != nil || id != nil {
		t.Errorf("compraría a nombre de la cuenta sin aceptar: %v %v", id, err)
	}

	// El titular se la manda de nuevo (no «ya tiene acceso»): el link de
	// antes deja de servir.
	invitar(lopez)
	linkLopez := e.token()
	if _, err := e.usar(t, primerLink); !errors.Is(err, auth.ErrEnlaceInvalido) {
		t.Errorf("el primer link sigue sirviendo: %v", err)
	}
	// Otra cuenta la invita: no anula el de López, y el de López acepta
	// solo la de López.
	invitar(garcia)
	linkGarcia := e.token()
	conLopez, err := e.usar(t, linkLopez)
	if err != nil {
		t.Fatal(err)
	}
	_, b := pedir(t, conLopez, "GET", u+"cuentas", nil)
	if !strings.Contains(b, cuentaLopez) || strings.Contains(b, cuentaGarcia) {
		t.Fatalf("con el link de López: %s", b)
	}
	if _, b := pedir(t, conLopez, "GET", u+"ficha", nil); !strings.Contains(b, cuentaLopez) {
		t.Errorf("no entró viendo la de López: %s", b)
	}
	// Aceptada, ya no se reenvía.
	if c, b := pedir(t, lopez, "POST", u+"personas", map[string]any{"nombre": "Ana", "correo": "ana@ejemplo.test"}); c != 422 || !strings.Contains(b, "ya tiene acceso") {
		t.Errorf("reinvitar a quien aceptó: %d %s", c, b)
	}
	if _, err := e.usar(t, linkGarcia); err != nil {
		t.Fatal(err)
	}
	if _, b := pedir(t, conLopez, "GET", u+"cuentas", nil); !strings.Contains(b, cuentaGarcia) {
		t.Errorf("aceptó la de García y no aparece: %s", b)
	}

	// Sacarle el acceso a una invitación sin aceptar anula su link.
	pedro, _ := e.web(t, "pedro@ejemplo.test")
	_ = pedro
	if c, b := pedir(t, lopez, "POST", u+"personas", map[string]any{"nombre": "Pedro", "correo": "pedro@ejemplo.test"}); c != 200 {
		t.Fatalf("invitar a Pedro: %d %s", c, b)
	}
	linkPedro := e.token()
	var persona string
	_ = e.pool.QueryRow(ctx, `select p.id from customer_people p join "user" u on u.id = p.user_id where u.email = 'pedro@ejemplo.test'`).Scan(&persona)
	if c, b := pedir(t, lopez, "DELETE", u+"personas/"+persona, nil); c != 200 {
		t.Fatalf("sacar a Pedro: %d %s", c, b)
	}
	if _, err := e.usar(t, linkPedro); !errors.Is(err, auth.ErrEnlaceInvalido) {
		t.Errorf("el link de una invitación sacada sigue sirviendo: %v", err)
	}
}

// El correo de alguien del personal no se invita, y el mensaje no dice que
// es del personal (revisión de seguridad, 22/12/2026: confirmaba qué correos
// son de la maderera).
func TestInvitarAlPersonalNoLoDelata(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	titular, _ := e.web(t, "lopez@carpinteria.test")
	if _, err := e.ses.AltaDeStaff(ctx, "vendedor@mjbj.test", "una clave larga", "Vendedor", sqlc.StaffRoleVendedor); err != nil {
		t.Fatal(err)
	}
	c, b := pedir(t, titular, "POST", e.srv.URL+"/api/v1/cuenta/personas", map[string]any{"nombre": "Vendedor", "correo": "vendedor@mjbj.test"})
	if c != 422 || strings.Contains(b, "maderera") || strings.Contains(b, "personal") || !strings.Contains(b, "No podemos invitar a ese correo") {
		t.Errorf("invitar al personal: %d %s", c, b)
	}
}

// El tope de invitaciones de todas las cuentas juntas (revisión de
// seguridad, 22/12/2026): con el de cada cuenta solo, abrir cuentas nuevas
// alcanzaba para mandar correos de la maderera en masa.
func TestTopeDeInvitacionesDeTodasLasCuentas(t *testing.T) {
	e := armarConInvitaciones(t)
	antes := InvitacionesPorDiaEnTotal
	InvitacionesPorDiaEnTotal = 3
	t.Cleanup(func() { InvitacionesPorDiaEnTotal = antes })
	u := e.srv.URL + "/api/v1/cuenta/personas"
	for i, correo := range []string{"a", "b", "c", "d"} {
		// Cada invitación desde una cuenta nueva: el tope de la cuenta no
		// las frena.
		cuenta, _ := e.web(t, "cuenta-"+correo+"@ejemplo.test")
		c, b := pedir(t, cuenta, "POST", u, map[string]any{"nombre": "Destino", "correo": "destino-" + correo + "@ejemplo.test"})
		if i < 3 && c != 200 {
			t.Fatalf("invitación %d: %d %s", i, c, b)
		}
		if i == 3 && (c != 429 || !strings.Contains(b, "desde el sitio")) {
			t.Errorf("la cuarta pasó el tope de todas las cuentas: %d %s", c, b)
		}
	}
}
