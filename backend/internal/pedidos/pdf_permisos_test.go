package pedidos

import (
	"context"
	"net/http"
	"testing"

	"mjbj/internal/auth"
)

// entrarComoPersona da de alta a alguien sin ficha propia que aceptó la
// invitación a `cuenta`, con o sin permiso de ver precios.
func (e *entorno) entrarComoPersona(t *testing.T, correo, cuenta string, precios bool) (*http.Client, *auth.Sesion) {
	t.Helper()
	if _, err := e.ses.AltaDeCliente(context.Background(), correo, "una clave larga", "Persona"); err != nil {
		t.Fatal(err)
	}
	c, ses := e.entrar(t, correo)
	e.exec(t, `update customers set user_id = null where user_id = $1`, ses.UserID)
	e.exec(t, `insert into customer_people (customer_id, user_id, ver_precios, hacer_pedidos, aceptada_at) values ($1, $2, $3, false, now())`,
		cuenta, ses.UserID, precios)
	return c, ses
}

// El PDF de un presupuesto es una lista de precios: lo baja la persona de la
// cuenta que puede ver precios, no la que solo sigue los pedidos (revisión
// de seguridad, 22/12/2026).
func TestElPdfDelPresupuestoPideVerPrecios(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, cuenta := e.web(t, "lopez@carpinteria.test")
	_, ses := e.entrarComoPersona(t, "juan@ejemplo.test", cuenta, false)
	if id, err := e.s.DuenoDeLaSesion(ctx, ses); err != nil || id != nil {
		t.Errorf("sin ver precios baja el presupuesto: %v %v", id, err)
	}
	_, ses = e.entrarComoPersona(t, "ana@ejemplo.test", cuenta, true)
	if id, err := e.s.DuenoDeLaSesion(ctx, ses); err != nil || id == nil || *id != cuenta {
		t.Errorf("con ver precios: %v %v", id, err)
	}
}
