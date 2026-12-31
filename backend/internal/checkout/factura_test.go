package checkout

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/facturacion"
	"mjbj/internal/fiscal"
	"mjbj/internal/sqlc"
)

// «¿Qué factura necesitás?» (29/12): la compra con Factura A, validada en
// Go, guardada en el pedido y facturada A a ese CUIT desde el panel.

const cuitBueno = "30-71234567-1"

func conFacturaA(extra map[string]any) map[string]any {
	m := map[string]any{"factura": "cuit", "facturaCuit": cuitBueno, "facturaRazonSocial": "Carpintería Don Ernesto S.R.L.",
		"facturaCondicionIva": "responsable_inscripto", "facturaCalle": "Av. Colón 1234", "facturaLocalidad": "Mar del Plata",
		"facturaProvincia": "Buenos Aires", "facturaCodigoPostal": "7600", "facturaEmail": "facturas@donernesto.test"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestLeerFacturaDeLaCompra(t *testing.T) {
	base := map[string]any{"nombre": "Juan Pérez", "email": "juan@prueba.test", "telefono": "2235551234", "entrega": "retiro",
		"sucursalId": "8d3f5b7e-1c2a-4e6f-9a0b-1c2d3e4f5a6b", "medioPago": "efectivo"}
	con := func(extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	// Sin el campo, o consumidor final: como siempre.
	for _, m := range []map[string]any{base, con(map[string]any{"factura": "consumidor_final", "facturaCuit": "basura"})} {
		d, e := LeerDatosDeCompra(m)
		if e != nil || d.Factura != nil {
			t.Fatalf("consumidor final: %+v %+v", d.Factura, e)
		}
	}
	casos := []struct {
		cambio map[string]any
		campo  string
		msj    string
	}{
		{map[string]any{"facturaCuit": ""}, "facturaCuit", MsjFacturaCuit},
		{map[string]any{"facturaCuit": "30-71234567-2"}, "facturaCuit", MsjFacturaCuitMal},
		{map[string]any{"facturaCuit": "3071234567"}, "facturaCuit", MsjFacturaCuitLargo},
		{map[string]any{"facturaCuit": "30712345a71"}, "facturaCuit", MsjFacturaCuitLargo},
		{map[string]any{"facturaCuit": "20123456"}, "facturaCuit", MsjFacturaConDni},
		{map[string]any{"facturaRazonSocial": " "}, "facturaRazonSocial", MsjFacturaRazon},
		{map[string]any{"facturaCondicionIva": "consumidor_final"}, "facturaCondicionIva", MsjFacturaCondicion},
		{map[string]any{"facturaCondicionIva": "no_categorizado"}, "facturaCondicionIva", MsjFacturaCondicion},
		{map[string]any{"facturaCalle": ""}, "facturaCalle", MsjFacturaCalle},
		{map[string]any{"facturaLocalidad": ""}, "facturaLocalidad", MsjFacturaLocalidad},
		{map[string]any{"facturaProvincia": "Narnia"}, "facturaProvincia", MsjFacturaProvincia},
		{map[string]any{"facturaCodigoPostal": "76"}, "facturaCodigoPostal", MsjFacturaCodigo},
		{map[string]any{"facturaEmail": "facturas@"}, "facturaEmail", MsjFacturaCorreo},
	}
	for _, c := range casos {
		_, e := LeerDatosDeCompra(con(conFacturaA(c.cambio)))
		if e == nil || e.Campo != c.campo || e.Mensaje != c.msj {
			t.Fatalf("%v: %+v, quería %q en %q", c.cambio, e, c.msj, c.campo)
		}
	}
	// El primer error sigue siendo el de los datos de siempre.
	_, e := LeerDatosDeCompra(con(conFacturaA(map[string]any{"nombre": "J", "facturaCuit": "1"})))
	if e == nil || e.Campo != "nombre" {
		t.Fatalf("el primer error: %+v", e)
	}
	// Bien: los dígitos, el CPA en mayúsculas y, sin correo propio, el de la compra.
	d, e := LeerDatosDeCompra(con(conFacturaA(map[string]any{"facturaCodigoPostal": "b7600abc", "facturaEmail": ""})))
	if e != nil {
		t.Fatal(e)
	}
	if d.Factura.Cuit != "30712345671" || d.Factura.CodigoPostal != "B7600ABC" || d.Factura.Email != "juan@prueba.test" {
		t.Fatalf("%+v", d.Factura)
	}
	if got := d.Factura.Domicilio(); got != "Av. Colón 1234, Mar del Plata (B7600ABC), Buenos Aires" {
		t.Fatalf("domicilio: %q", got)
	}
}

func TestCompraConFacturaACuitInvalido(t *testing.T) {
	e := armar(t)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 1})
	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(conFacturaA(map[string]any{"facturaCuit": "30-71234567-2"})))
	if code != 422 || !strings.Contains(b, MsjFacturaCuitMal) || !strings.Contains(b, `"facturaCuit"`) {
		t.Fatalf("un CUIT con el verificador mal pasó: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from orders`); n != 0 {
		t.Fatalf("quedaron %v pedidos", n)
	}
	// El carrito sigue vivo: se corrige y se confirma.
	code, b = pedir(t, c, "POST", u+"/confirmar", e.compra(conFacturaA(nil)))
	if code != 200 {
		t.Fatalf("con el CUIT bien: %d %s", code, b)
	}
}

func TestCompraConFacturaASaleFacturaA(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 2})
	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(conFacturaA(nil)))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	compra := leer[Compra](t, b)
	// El pedido queda marcado para facturar A, con los datos tal cual.
	var cond, cuit, razon, calle, cp, correo string
	var cliente *string
	if err := e.pool.QueryRow(ctx, `select factura_condicion_iva::text, factura_cuit, factura_razon_social, factura_calle,
		factura_codigo_postal, factura_email, customer_id::text from orders where id = $1`, compra.PedidoID).
		Scan(&cond, &cuit, &razon, &calle, &cp, &correo, &cliente); err != nil {
		t.Fatal(err)
	}
	if cond != "responsable_inscripto" || cuit != "30712345671" || razon != "Carpintería Don Ernesto S.R.L." ||
		calle != "Av. Colón 1234" || cp != "7600" || correo != "facturas@donernesto.test" || cliente != nil {
		t.Fatalf("el pedido: %s %s %s %s %s %s %v", cond, cuit, razon, calle, cp, correo, cliente)
	}

	// El panel lo factura: sale A, al CUIT y la razón social pedidos, sin
	// ficha de cliente.
	fac := facturacion.Nuevo(e.pool, silencio).ConEntorno(func(string) string { return "" })
	if _, err := fac.ObtenerEmisor(ctx); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `update configuracion_fiscal set cuit = '30589445259', condicion_iva = 'responsable_inscripto', razon_social = 'Maderera',
		ingresos_brutos = '901-123456-7', inicio_actividades = '1981-03-01'`)
	e.exec(t, `insert into puntos_venta (numero, nombre, numero_inicial) values (3, 'Web', 0)`)
	if _, err := e.ses.AltaDeStaff(ctx, "admin@prueba.test", "una clave larga", "Admin", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: e.id(t, `select id from "user" where email = 'admin@prueba.test'`), Rol: sqlc.UserRoleStaff, RolStaff: &admin}

	datos, err := fac.PedidoParaFacturar(ctx, compra.PedidoID)
	if err != nil {
		t.Fatal(err)
	}
	if p := datos.Pedido; p.ClienteCondicionIva == nil || *p.ClienteCondicionIva != fiscal.ResponsableInscripto ||
		p.ClienteCuit == nil || *p.ClienteCuit != "30712345671" {
		t.Fatalf("lo que confirma el panel: %+v", p)
	}
	id, err := fac.FacturarPedido(ctx, ses, compra.PedidoID)
	if err != nil {
		t.Fatalf("facturar: %v (%s)", err, facturacion.Mensaje(err))
	}
	var tipo, rCuit, rNombre, rCond, rDom string
	if err := e.pool.QueryRow(ctx, `select tipo::text, receptor_cuit, receptor_nombre, receptor_condicion_iva::text, receptor_domicilio
		from invoices where id = $1`, id).Scan(&tipo, &rCuit, &rNombre, &rCond, &rDom); err != nil {
		t.Fatal(err)
	}
	if tipo != "factura_a" || rCuit != "30712345671" || rNombre != "Carpintería Don Ernesto S.R.L." || rCond != "responsable_inscripto" ||
		rDom != "Av. Colón 1234, Mar del Plata (7600), Buenos Aires" {
		t.Fatalf("la factura: %s %s %s %s %q", tipo, rCuit, rNombre, rCond, rDom)
	}
}

func TestFacturaALaFichaSinPisar(t *testing.T) {
	e := armar(t)
	u := e.srv.URL + "/api/v1/carrito"
	// Una ficha sin CUIT: la compra se lo deja cargado.
	juan, _ := e.web(t, "juan@prueba.test")
	ficha := e.id(t, `select id from customers where email = 'juan@prueba.test'`)
	pedir(t, juan, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	if code, b := pedir(t, juan, "POST", u+"/confirmar", e.compra(conFacturaA(nil))); code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from customers where id = $1 and cuit = '30712345671' and condicion_iva = 'responsable_inscripto'
		and razon_social = 'Carpintería Don Ernesto S.R.L.' and direccion = 'Av. Colón 1234, Mar del Plata (7600), Buenos Aires'`, ficha); n != 1 {
		t.Fatal("la ficha sin CUIT no quedó con los datos de la factura")
	}
	// La precarga trae lo pedido, con la dirección en partes.
	code, b := pedir(t, juan, "GET", u+"/factura", nil)
	if code != 200 || !strings.Contains(b, `"localidad":"Mar del Plata"`) || !strings.Contains(b, `"cuitDeLaFicha":"30712345671"`) ||
		!strings.Contains(b, `"responsable_inscripto":"A"`) {
		t.Fatalf("precarga: %d %s", code, b)
	}

	// Con otro CUIT: la ficha no cambia, el pedido sale al pedido.
	pedir(t, juan, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	otro := conFacturaA(map[string]any{"facturaCuit": "20-12345678-6", "facturaRazonSocial": "Juan Pérez", "facturaCondicionIva": "monotributista"})
	code, b = pedir(t, juan, "POST", u+"/confirmar", e.compra(otro))
	if code != 200 {
		t.Fatalf("confirmar con otro CUIT: %d %s", code, b)
	}
	segundo := leer[Compra](t, b)
	if n := e.numero(t, `select count(*) from customers where id = $1 and cuit = '30712345671'`, ficha); n != 1 {
		t.Fatal("otro CUIT pisó la ficha")
	}
	if n := e.numero(t, `select count(*) from orders where id = $1 and factura_cuit = '20123456786' and factura_condicion_iva = 'monotributista'`,
		segundo.PedidoID); n != 1 {
		t.Fatal("el pedido no guardó el CUIT pedido")
	}

	// Consumidor final elegido a propósito con la ficha de inscripto: el
	// pedido lo dice (la factura no sale A con la ficha).
	pedir(t, juan, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	code, b = pedir(t, juan, "POST", u+"/confirmar", e.compra(map[string]any{"factura": "consumidor_final"}))
	if code != 200 {
		t.Fatalf("confirmar como consumidor final: %d %s", code, b)
	}
	tercero := leer[Compra](t, b)
	if n := e.numero(t, `select count(*) from orders where id = $1 and factura_condicion_iva = 'consumidor_final' and factura_cuit is null`,
		tercero.PedidoID); n != 1 {
		t.Fatal("el consumidor final elegido no quedó en el pedido")
	}

	// Una ficha que ya facturó: lo fiscal lo cambia la casa.
	ana, _ := e.web(t, "ana@prueba.test")
	fichaAna := e.id(t, `select id from customers where email = 'ana@prueba.test'`)
	e.exec(t, `update customers set limite_credito = 100000 where id = $1`, fichaAna)
	pedir(t, ana, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	if code, b := pedir(t, ana, "POST", u+"/confirmar", e.compra(conFacturaA(map[string]any{"facturaEmail": ""}))); code != 200 {
		t.Fatalf("confirmar de Ana: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from customers where id = $1 and cuit is null`, fichaAna); n != 1 {
		t.Fatal("la ficha con lo fiscal fijo cambió")
	}
}

func TestDatosParaFacturarSinSesion(t *testing.T) {
	e := armar(t)
	e.exec(t, `insert into site_settings (clave, valor) values ('factura_al_monotributista', 'b')
		on conflict (clave) do update set valor = excluded.valor`)
	code, b := pedir(t, e.anonimo(), "GET", e.srv.URL+"/api/v1/carrito/factura", nil)
	if code != 200 || !strings.Contains(b, `"factura":null`) || !strings.Contains(b, `"monotributista":"B"`) ||
		!strings.Contains(b, `"responsable_inscripto":"A"`) || !strings.Contains(b, `"Tierra del Fuego"`) {
		t.Fatalf("%d %s", code, b)
	}
}

// Un dato mal escrito en la tienda se corrige desde el panel antes de
// facturar (recorrido de la compra web, 31/12/2026): la factura sale con lo
// corregido. Con un CUIT inválido no se guarda nada, y facturado ya no se
// toca.
func TestCorregirLaFacturaPedidaAntesDeFacturar(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 1})
	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(conFacturaA(map[string]any{"facturaRazonSocial": "Carpinteria Don Ernsto"})))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	compra := leer[Compra](t, b)
	fac := facturacion.Nuevo(e.pool, silencio).ConEntorno(func(string) string { return "" })
	if _, err := fac.ObtenerEmisor(ctx); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `update configuracion_fiscal set cuit = '30589445259', condicion_iva = 'responsable_inscripto', razon_social = 'Maderera',
		ingresos_brutos = '901-123456-7', inicio_actividades = '1981-03-01'`)
	e.exec(t, `insert into puntos_venta (numero, nombre, numero_inicial) values (3, 'Web', 0)`)
	if _, err := e.ses.AltaDeStaff(ctx, "admin@prueba.test", "una clave larga", "Admin", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: e.id(t, `select id from "user" where email = 'admin@prueba.test'`), Rol: sqlc.UserRoleStaff, RolStaff: &admin}

	// Un CUIT con el verificador mal: no cambia nada.
	if _, err := fac.CorregirFacturaPedida(ctx, ses, compra.PedidoID, conFacturaA(map[string]any{"facturaCuit": "30-71234567-2"})); err == nil ||
		!strings.Contains(err.Error(), "Revisá los datos") {
		t.Fatalf("un CUIT mal pasó: %v", err)
	}
	if n := e.numero(t, `select count(*) from orders where id = $1 and factura_razon_social = 'Carpinteria Don Ernsto'`, compra.PedidoID); n != 1 {
		t.Fatal("el rechazo cambió el pedido")
	}
	// La razón social bien escrita y otro domicilio.
	bien := conFacturaA(map[string]any{"facturaCalle": "Juan B. Justo 4500", "facturaCodigoPostal": "7602"})
	msj, err := fac.CorregirFacturaPedida(ctx, ses, compra.PedidoID, bien)
	if err != nil || !strings.Contains(msj, "Carpintería Don Ernesto S.R.L.") {
		t.Fatalf("corregir: %q %v", msj, err)
	}
	if n := e.numero(t, `select count(*) from audit_log where entidad = 'pedido' and entidad_id = $1`, compra.PedidoID); n != 1 {
		t.Fatalf("la bitácora: %v", n)
	}
	id, err := fac.FacturarPedido(ctx, ses, compra.PedidoID)
	if err != nil {
		t.Fatalf("facturar: %v (%s)", err, facturacion.Mensaje(err))
	}
	var tipo, rNombre, rDom string
	if err := e.pool.QueryRow(ctx, `select tipo::text, receptor_nombre, receptor_domicilio from invoices where id = $1`, id).
		Scan(&tipo, &rNombre, &rDom); err != nil {
		t.Fatal(err)
	}
	if tipo != "factura_a" || rNombre != "Carpintería Don Ernesto S.R.L." || rDom != "Juan B. Justo 4500, Mar del Plata (7602), Buenos Aires" {
		t.Fatalf("la factura: %s %q %q", tipo, rNombre, rDom)
	}
	// Facturado: ya no se toca.
	if _, err := fac.CorregirFacturaPedida(ctx, ses, compra.PedidoID, map[string]any{"factura": "consumidor_final"}); facturacion.Mensaje(err) != facturacion.MsjFacturaPedidaFacturado {
		t.Fatalf("facturado: %v", err)
	}

	// Un pedido de consumidor final pide la A después: sale A.
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 1})
	code, b = pedir(t, c, "POST", u+"/confirmar", e.compra(map[string]any{"factura": "consumidor_final"}))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	otro := leer[Compra](t, b)
	if _, err := fac.CorregirFacturaPedida(ctx, ses, otro.PedidoID, conFacturaA(nil)); err != nil {
		t.Fatal(err)
	}
	if id, err = fac.FacturarPedido(ctx, ses, otro.PedidoID); err != nil {
		t.Fatalf("facturar: %v (%s)", err, facturacion.Mensaje(err))
	}
	if tipo := e.id(t, `select tipo::text from invoices where id = $1`, id); tipo != "factura_a" {
		t.Fatalf("el segundo salió %s", tipo)
	}
}
