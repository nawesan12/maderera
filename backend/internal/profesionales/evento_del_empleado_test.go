package profesionales

import (
	"testing"
	"time"

	"mjbj/internal/sqlc"
)

// Decisión de Nahuel (31/12/2026): el empleado de un profesional sin el
// permiso de ver precios sí se anota en los eventos para profesionales. La
// regla miraba «es profesional» por la lista que ve, y sin precios era como
// el público: no podía anotarse en la capacitación de su propio taller.
// Sigue sin ver la lista ni el límite, y la inscripción queda en la ficha de
// la cuenta.
func TestElEmpleadoSinPreciosSeAnotaEnElEventoProfesional(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, _, taller := e.web(t, "taller@prueba.test")
	e.uno(t, `update customers set tipo = 'profesional' where id = $1 returning id`, taller)
	emp, empleado, propia := e.web(t, "empleado@prueba.test")
	// La persona invitada no tiene ficha propia: entra por la del taller.
	e.uno(t, `delete from customers where id = $1 returning id`, propia)
	e.uno(t, `insert into customer_people (customer_id, user_id, ver_precios, hacer_pedidos, aceptada_at)
		values ($1, $2, false, true, now()) returning id`, taller, empleado)

	inicia := time.Now().In(Zona).AddDate(0, 0, 2).Format("2006-01-02") + "T18:00"
	if st, p := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/eventos", map[string]any{"titulo": "Capacitación de herrajes", "inicia": inicia,
		"cupo": "10", "precio": "", "soloProfesionales": true, "lugar": "Casa Central"}); st != 200 {
		t.Fatalf("crear: %d %v", st, p)
	}
	id := e.uno(t, `select id from events where slug = 'capacitacion-de-herrajes'`)
	if st, p := pedir(t, ven, "PUT", e.srv.URL+"/api/v1/admin/eventos/estado", map[string]any{"id": id, "estado": "publicado"}); st != 200 {
		t.Fatalf("publicar: %d %v", st, p)
	}

	// Lo que ve el sitio: puede anotarse, pero no es «profesional con
	// precios» (sin lista ni límite).
	if st, p := pedir(t, emp, "GET", e.srv.URL+"/api/v1/profesionales/estado", nil); st != 200 || p["eventosProfesionales"] != true ||
		p["aprobado"] != false || p["priceListId"] != nil {
		t.Fatalf("estado del empleado: %d %v", st, p)
	}
	anotar := map[string]any{"eventId": id, "slug": "capacitacion-de-herrajes", "nombre": "Pedro Gómez", "email": "empleado@prueba.test"}
	if st, p := pedir(t, emp, "POST", e.srv.URL+"/api/v1/eventos/inscripcion", anotar); st != 200 {
		t.Fatalf("el empleado no pudo anotarse: %d %v", st, p)
	}
	if c := e.uno(t, `select coalesce(customer_id::text, '') from event_registrations where email = 'empleado@prueba.test'`); c != taller {
		t.Fatalf("la inscripción quedó en %q, no en la ficha del taller", c)
	}

	// Un particular sigue sin poder.
	cl, _, _ := e.web(t, "otro@prueba.test")
	anotar["email"], anotar["nombre"] = "otro@prueba.test", "Otro"
	if st, p := pedir(t, cl, "POST", e.srv.URL+"/api/v1/eventos/inscripcion", anotar); st != 422 {
		t.Fatalf("un particular se anotó al evento para profesionales: %d %v", st, p)
	}
	// Y el empleado de un profesional dado de baja, tampoco.
	e.uno(t, `update customers set baja_at = now(), estado = 'inactivo' where id = $1 returning id`, taller)
	e.uno(t, `update event_registrations set estado = 'cancelada' where email = 'empleado@prueba.test' returning id`)
	anotar["email"], anotar["nombre"] = "empleado@prueba.test", "Pedro Gómez"
	if st, _ := pedir(t, emp, "POST", e.srv.URL+"/api/v1/eventos/inscripcion", anotar); st != 422 {
		t.Fatalf("con el taller dado de baja: %d", st)
	}
}
