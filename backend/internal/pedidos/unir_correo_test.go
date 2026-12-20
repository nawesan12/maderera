package pedidos

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// Lo que se compró sin cuenta pasa a la cuenta que se crea después con el
// mismo correo, **solo cuando ese correo se verifica** (17/12/2026): al
// abrir el link de «Confirmá tu correo» del registro o el link mágico de
// /ingresar. Con el correo sin verificar no se mueve nada: si no, cualquiera
// que se registrara con un correo ajeno se quedaba con los pedidos de otro.
func TestUnirLoDelCorreoAlVerificar(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.ses.ConAlVerificar(UnirLoDelCorreo(silencio))

	// Dos pedidos y un presupuesto anónimos con el correo (uno escrito con
	// mayúsculas y espacios), uno pagado con su recibo, y uno de otro correo.
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, origen) values ('PED-1', 'Juan', ' Juan@Prueba.test ', 'tienda') returning id`)
	pagado := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, origen) values ('PED-2', 'Juan', 'juan@prueba.test', 'tienda') returning id`)
	e.exec(t, `insert into receipts (numero, recibido_de, total, origen, order_id) values ('R-1', 'Juan', 100, 'mercado_pago', $1)`, pagado)
	ajeno := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, origen) values ('PED-3', 'Otro', 'otro@prueba.test', 'tienda') returning id`)
	e.exec(t, `insert into payments (order_id, tipo, proveedor, monto, estado) values ($1, 'pedido', 'mercado_pago', 100, 'iniciado')`, pedido)
	e.exec(t, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, order_id) values ('C-1', 'Juan', 'MDF', 'terminado', $1)`, pedido)
	presu := e.id(t, `insert into quotes (numero, contacto_nombre, contacto_email, origen) values ('P-1', 'Juan (consulta web)', 'juan@prueba.test', 'sitio') returning id`)

	sinCliente := func() float64 {
		return e.numero(t, `select count(*) from orders where customer_id is null and id in ($1, $2, $3)`, pedido, pagado, ajeno) +
			e.numero(t, `select count(*) from quotes where customer_id is null and id = $1`, presu)
	}

	// Se registra con el correo: la cuenta nace sin verificar y no se lleva
	// nada, aunque entre después con la clave.
	ses, verificar, err := e.ses.Registrar(ctx, httptest.NewRecorder(), auth.Alta{Nombre: "Juan Real", Correo: "juan@prueba.test",
		Telefono: "2235551234", Clave: "una-clave-larga"}, "203.0.113.7", "prueba")
	if err != nil || verificar == "" {
		t.Fatalf("registro: %v %q", err, verificar)
	}
	if v, _ := e.ses.CorreoVerificado(ctx, ses.UserID); v {
		t.Fatal("la cuenta nació verificada")
	}
	if _, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "juan@prueba.test", "una-clave-larga", "203.0.113.7", "prueba", false); err != nil {
		t.Fatalf("entrar con la clave: %v", err)
	}
	if n := sinCliente(); n != 4 {
		t.Fatalf("sin verificar se unieron cosas: quedan %v sin cliente", n)
	}

	// Abre el link de «Confirmá tu correo»: lo suyo pasa a su ficha.
	if _, proposito, err := e.ses.UsarEnlace(ctx, httptest.NewRecorder(), verificar, "", ""); err != nil || proposito != auth.EnlaceVerificar {
		t.Fatalf("usar el link: %v %q", err, proposito)
	}
	if v, _ := e.ses.CorreoVerificado(ctx, ses.UserID); !v {
		t.Fatal("el link no verificó el correo")
	}
	ficha := e.texto(t, `select id::text from customers where user_id = $1`, ses.UserID)
	if n := e.numero(t, `select count(*) from orders where id = $1 and customer_id = $2`, pedido, ficha); n != 1 {
		t.Fatal("el pedido no pasó a la cuenta")
	}
	if n := e.numero(t, `select count(*) from payments where order_id = $1 and customer_id = $2`, pedido, ficha); n != 1 {
		t.Fatal("el pago no fue con el pedido")
	}
	if n := e.numero(t, `select count(*) from cutting_orders where order_id = $1 and customer_id = $2`, pedido, ficha); n != 1 {
		t.Fatal("el corte no fue con el pedido")
	}
	if s := e.texto(t, `select customer_id::text || ' ' || contacto_nombre from quotes where id = $1`, presu); s != ficha+" Juan Real" {
		t.Fatalf("presupuesto: %s", s)
	}
	// El que tiene recibo lo mira una persona; el de otro correo, nadie.
	if n := e.numero(t, `select count(*) from orders where customer_id is null and id in ($1, $2)`, pagado, ajeno); n != 2 {
		t.Fatal("se unió el pedido con recibo o el de otro correo")
	}
	if n := e.numero(t, `select count(*) from audit_log where entidad in ('pedido', 'presupuesto') and entidad_id in ($1, $2)
		and descripcion like 'Unió % al confirmar su correo%'`, pedido, presu); n != 2 {
		t.Fatalf("bitácora: %v", n)
	}

	// El link es de un solo uso, y verificar otra vez no vuelve a unir:
	// lo que se compre sin cuenta después ya no se ata solo.
	if _, _, err := e.ses.UsarEnlace(ctx, httptest.NewRecorder(), verificar, "", ""); err == nil {
		t.Fatal("el link sirvió dos veces")
	}
	despues := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, origen) values ('PED-4', 'Juan', 'juan@prueba.test', 'tienda') returning id`)
	_, ingreso, _, err := e.ses.EnlaceDeIngreso(ctx, "juan@prueba.test")
	if err != nil || ingreso == "" {
		t.Fatalf("link de ingreso: %v", err)
	}
	if _, _, err := e.ses.UsarEnlace(ctx, httptest.NewRecorder(), ingreso, "", ""); err != nil {
		t.Fatal(err)
	}
	if n := e.numero(t, `select count(*) from orders where id = $1 and customer_id is null`, despues); n != 1 {
		t.Fatal("un pedido anónimo posterior se ató a la cuenta ya verificada")
	}
}

// El link mágico también prueba el correo: una cuenta vieja, sin verificar,
// que entra con «mandame un link» se lleva lo que compró sin cuenta. El de
// activación no lo prueba (lo copia el panel o va por WhatsApp).
func TestUnirLoDelCorreoConElLinkMagico(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.ses.ConAlVerificar(UnirLoDelCorreo(silencio))

	id, err := auth.CrearCuentaSinClave(ctx, sqlc.New(e.pool), "Ana", "ana@prueba.test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ficha := e.id(t, `insert into customers (nombre, email, user_id) values ('Ana Gómez', 'ana@prueba.test', $1) returning id`, id)
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, contacto_email, origen) values ('PED-9', 'Ana', 'ana@prueba.test', 'tienda') returning id`)

	activacion, _ := auth.NuevoEnlace(ctx, e.pool, id, auth.EnlaceActivacion, auth.VenceActivacion, time.Now())
	if _, _, err := e.ses.UsarEnlace(ctx, httptest.NewRecorder(), activacion, "", ""); err != nil {
		t.Fatal(err)
	}
	if n := e.numero(t, `select count(*) from orders where id = $1 and customer_id is null`, pedido); n != 1 {
		t.Fatal("el link de activación unió el pedido")
	}

	_, token, _, err := e.ses.EnlaceDeIngreso(ctx, "ana@prueba.test")
	if err != nil || token == "" {
		t.Fatalf("link de ingreso: %v", err)
	}
	if _, _, err := e.ses.UsarEnlace(ctx, httptest.NewRecorder(), token, "", ""); err != nil {
		t.Fatal(err)
	}
	if n := e.numero(t, `select count(*) from orders where id = $1 and customer_id = $2`, pedido, ficha); n != 1 {
		t.Fatal("el link mágico no unió el pedido")
	}
}
