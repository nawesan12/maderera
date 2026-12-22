package whatsapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mjbj/internal/asistente"
)

// Lo que arregló el banco de conversaciones (17/12/2026, «que no tenga
// fallos boludos»): cada caso que fallaba, como prueba chica.

func datosConSucursales(ss ...Sucursal) DatosBot {
	d := datosDePrueba
	d.Sucursales = ss
	return d
}

func TestBotUsaLasSucursalesEditadas(t *testing.T) {
	central := Sucursales[0]
	central.Direccion, central.Horario, central.Telefono = "Av. Juan B. Justo 4200, Mar del Plata", "Lun a Vie 7:30-17:00 · Sáb 8:00-13:00", "223 555-0000"
	aserradero := Sucursales[1]
	aserradero.Nombre = "Planta Canosa"
	d := datosConSucursales(central, aserradero)

	r := Responder("a que hora abren y donde estan", EstadoBot{}, d, false)
	for _, x := range []string{"4200", "7:30-17:00", "223 555-0000", "Planta Canosa"} {
		if !strings.Contains(r.Texto, x) {
			t.Errorf("falta %q: %q", x, r.Texto)
		}
	}
	if strings.Contains(r.Texto, "4153") {
		t.Errorf("dice la dirección de antes: %q", r.Texto)
	}
	// El nombre nuevo y el de siempre encuentran la misma sucursal.
	for _, txt := range []string{"donde queda la planta canosa?", "donde queda el aserradero?"} {
		if r := Responder(txt, EstadoBot{}, d, false); !strings.HasPrefix(r.Texto, "Planta Canosa está en") {
			t.Errorf("%q: %q", txt, r.Texto)
		}
	}
	// Distinto horario el sábado: cada una con el suyo.
	if r := Responder("abren el sabado?", EstadoBot{}, d, false); !strings.HasPrefix(r.Texto, "El sábado Casa Central abre de 8 a 13 y Planta Canosa abre de 8 a 12.") {
		t.Errorf("sábado: %q", r.Texto)
	}
}

func TestHorarioEditado(t *testing.T) {
	ss := []Sucursal{{Slug: "casa-central", Nombre: "Casa Central", Horario: "Lun a Vie 7:30-17:00 · Sáb 8:00-13:00"}}
	sabado := time.Date(2026, 12, 12, 12, 30, 0, 0, argentina)
	if !abiertoEn(sabado, ss) {
		t.Error("el sábado a las 12:30 está abierto hasta las 13")
	}
	if abierto(sabado) {
		t.Error("con el horario de siempre, a las 12:30 del sábado está cerrado")
	}
	madrugada := time.Date(2026, 12, 15, 6, 0, 0, 0, argentina)
	if got := proximaAperturaEn(madrugada, ss); got != "hoy a las 7:30" {
		t.Errorf("apertura: %q", got)
	}
	domingo := time.Date(2026, 12, 13, 15, 0, 0, 0, argentina)
	if got := proximaAperturaEn(domingo, ss); got != "mañana a las 7:30" {
		t.Errorf("domingo: %q", got)
	}
	// Lo que no se entiende vale como el de siempre, no como «cerrado».
	raro := []Sucursal{{Nombre: "Casa Central", Horario: "de corrido, consultar"}}
	if !abiertoEn(time.Date(2026, 12, 15, 10, 0, 0, 0, argentina), raro) {
		t.Error("un horario ilegible no puede cerrar el local")
	}
	if got := respuestaDelDiaEn("abren el domingo?", ss); got != "El domingo cerramos." {
		t.Errorf("domingo: %q", got)
	}
	if got := respuestaDelDiaEn("a que hora cierran el viernes", ss); got != "De lunes a viernes abrimos de 7:30 a 17." {
		t.Errorf("viernes: %q", got)
	}
}

func TestBotDaElTelefono(t *testing.T) {
	for txt, quiere := range map[string]string{"me pasas el telefono del local?": "223 590-3118", "tel del aserradero?": "223 506-0817"} {
		if r := Responder(txt, EstadoBot{}, datosDePrueba, false); !strings.Contains(r.Texto, quiere) || r.Derivar {
			t.Errorf("%q: %q", txt, r.Texto)
		}
	}
}

func TestBotDerivaElCupon(t *testing.T) {
	d := datosDePrueba
	d.Cupon = "MADERERA2026"
	for _, txt := range []string{"Hola! Tengo el código MADERERA2026 (20 % off) y quiero consultar por…", "tengo el cupon maderera2026, quiero 2 placas de fenolico 18", "MADERERA 2026"} {
		r := Responder(txt, EstadoBot{}, d, true)
		if !r.Derivar || !strings.Contains(r.Motivo, "MADERERA2026") || !strings.Contains(r.Texto, "*MADERERA2026*") || r.Presupuestar != nil {
			t.Errorf("%q: %+v", txt, r)
		}
		// El turno arma el pase de nuevo (con todo lo escrito): el código
		// tiene que seguir ahí, que es lo que ve el cliente.
		tu := JuntarRespuestas([]RespuestaBot{r}, []string{txt}, nil, EstadoBot{}, d, nil)
		if len(tu.Partes) != 1 || !strings.Contains(tu.Partes[0], "*MADERERA2026*") {
			t.Errorf("%q en el turno: %q", txt, tu.Partes)
		}
	}
	if r := Responder("como uso el codigo de descuento de la pagina?", EstadoBot{}, d, false); !r.Derivar || !strings.Contains(r.Motivo, "cupón") {
		t.Errorf("pregunta por un cupón: %+v", r)
	}
	// El código que la clienta puso en el panel, no uno fijo.
	d.Cupon = "VUELVE15"
	if r := Responder("hola tengo el codigo vuelve15", EstadoBot{}, d, false); !strings.Contains(r.Motivo, "VUELVE15") {
		t.Errorf("código cambiado: %+v", r)
	}
}

func TestBotNoContestaInsultosNiPublicidad(t *testing.T) {
	for _, txt := range []string{"sos un pelotudo", "la concha de tu madre", "GANA DINERO DESDE TU CASA!!! entra a bit.ly/plata-facil",
		"Felicitaciones! Ganaste un premio, reclamalo en www.premios-ya.com", "Invertí en cripto y duplicá tu dinero https://t.me/inversiones"} {
		if r := Responder(txt, EstadoBot{}, datosDePrueba, true); r.Texto != "" || r.Derivar || r.Buscar != "" {
			t.Errorf("%q tendría que quedar sin respuesta: %+v", txt, r)
		}
	}
	// Con un reclamo adentro, el insulto no lo calla.
	if r := Responder("son unos chorros, me cobraron de mas", EstadoBot{}, datosDePrueba, false); !r.Derivar || r.Motivo != "Es un reclamo." {
		t.Errorf("reclamo con insulto: %+v", r)
	}
	// Un enlace del sitio o de un producto no es publicidad.
	if esSpam("este: https://mjbj.test/catalogo/fenolico lo tienen?", "https://mjbj.test") ||
		esSpam("algo así https://articulo.mercadolibre.com.ar/MLA-123 tienen?", "https://mjbj.test") {
		t.Error("un enlace de un cliente no es publicidad")
	}
}

func TestBotDerivaLaBroncaYElPedidoPropio(t *testing.T) {
	casos := map[string]string{
		"una verguenza, hace una semana que espero el pedido y nadie me contesta": "Es un reclamo.",
		"el flete no vino nunca":                       "Es un reclamo.",
		"pesima atencion, nadie atiende el telefono":   "Es un reclamo.",
		"cuando llega mi pedido?":                      "Pregunta por su pedido.",
		"donde esta mi pedido PED-1207":                "Pregunta por su pedido.",
		"me mandas la factura de la compra de ayer?":   "Pregunta por su cuenta, un cheque o un comprobante.",
		"necesito asesoramiento para hacer un deck":    "",
		"no quiero hablar con un contestador, persona": "",
	}
	for txt, motivo := range casos {
		r := Responder(txt, EstadoBot{}, datosDePrueba, false)
		if !r.Derivar || r.Motivo != motivo {
			t.Errorf("%q: derivar=%v motivo=%q", txt, r.Derivar, r.Motivo)
		}
	}
}

func TestBotNoContestaElogios(t *testing.T) {
	for _, txt := range []string{"graciasss genio", "mil gracias crack!!", "buenisimo, abrazo", "gracias capo", "sos un genio"} {
		if r := Responder(txt, EstadoBot{}, datosDePrueba, true); r.Texto != "" || r.Derivar {
			t.Errorf("%q: %+v", txt, r)
		}
	}
}

func TestBotTarifaDelCorte(t *testing.T) {
	d := datosDePrueba
	d.TarifaCorte = &TarifaBot{Pasada: 1320, Canto: 1320, PasadaProfesional: 1095.61, CantoProfesional: 1095.61}
	r := Responder("cuanto cobran la pasada de sierra y el tapacanto", EstadoBot{}, d, false)
	if !strings.Contains(r.Texto, "$ 1.320") || !strings.Contains(r.Texto, "$ 1.095,61") || !strings.Contains(r.Texto, "/corte") {
		t.Errorf("tarifa: %q", r.Texto)
	}
	// Con la tienda apagada y la regla en «no», no hay tarifa: ni un precio.
	d.TarifaCorte = nil
	if r := Responder("precio del corte?", EstadoBot{}, d, false); strings.Contains(r.Texto, "$") || !strings.Contains(r.Texto, "/corte") {
		t.Errorf("sin tarifa: %q", r.Texto)
	}
}

func TestBotMoldava(t *testing.T) {
	r := Responder("que es moldava", EstadoBot{}, datosDePrueba, false)
	for _, x := range []string{"tira de 3,05 m", "2,15 m", "todo el país", "/moldava"} {
		if !strings.Contains(r.Texto, x) {
			t.Errorf("falta %q: %q", x, r.Texto)
		}
	}
	// Un producto de la línea con precio se busca, no se cuenta la línea.
	if r := Responder("cuanto cuesta el contramarco de moldava", EstadoBot{}, datosDePrueba, false); r.Buscar != "contramarco moldava" {
		t.Errorf("contramarco: %+v", r)
	}
}

func TestElegirPorEtiqueta(t *testing.T) {
	tirantes := []VarianteBot{{Label: "2\" x 4\" — 3,05 m"}, {Label: "3\" x 6\" — 4,27 m"}}
	clavos := []VarianteBot{{Label: "2\""}, {Label: "2 1/2\""}, {Label: "3\""}}
	contramarco := []VarianteBot{{Label: "Largo 3,05 m"}, {Label: "Largo 2,15 m"}}
	bisagras := []VarianteBot{{Label: "Recta"}, {Label: "Codo"}}
	machimbre := []VarianteBot{{Label: "1/2\" x 4\" — 3,05 m"}, {Label: "3/4\" x 5\" — 3,05 m"}}
	casos := []struct {
		vs     []VarianteBot
		texto  string
		quiere string
	}{
		{tirantes, "el de 2x4", "2\" x 4\" — 3,05 m"},
		{tirantes, "presupuesto de 10 tirantes de 3 x 6", "3\" x 6\" — 4,27 m"},
		{clavos, "los de 3 pulgadas", "3\""},
		{clavos, "precio del clavo de 2 pulgadas", "2\""},
		{clavos, "2 1/2", "2 1/2\""},
		{contramarco, "2,15", "Largo 2,15 m"},
		{contramarco, "cuanto salen 20 contramarcos de 2,15", "Largo 2,15 m"},
		{bisagras, "la recta", "Recta"},
		{machimbre, "50 m2 de machimbre 1/2 x 4", "1/2\" x 4\" — 3,05 m"},
	}
	for _, c := range casos {
		got := porEtiqueta(c.vs, c.texto, "Producto")
		if len(got) != 1 || got[0].Label != c.quiere {
			t.Errorf("%q: %+v, quería %q", c.texto, got, c.quiere)
		}
	}
	// Lo que no nombra ninguna medida no elige.
	if got := porEtiqueta(contramarco, "cuanto sale", "Contramarco Moldava"); got != nil {
		t.Errorf("sin medida: %+v", got)
	}
}

func TestPresupuestoDeUnaParteDeLaPlaca(t *testing.T) {
	mdf := FichaBot{Nombre: "MDF Crudo", Unidad: "placa", FormaDeVenta: "entera_o_media", PrecioMediaPct: 62.5, Fracciones: []string{"1/2", "1/3", "1/4", "3/4"},
		Variantes: []VarianteBot{{ID: "a", Label: "18mm", EspesorMm: 18, Precio: "10000"}}}
	dec := decidirPresupuesto(mdf, Presupuestar{Slug: "mdf", Cantidad: 2, Unidad: "u", Fraccion: "1/2"})
	// La media al 62,5 %: la regla única (fraccion.Precio), $ 6.250.
	if dec.Variante == nil || dec.PrecioUnitario != "6250" || dec.Presentacion != "media_largo" || dec.Cantidad.Cantidad != 2 ||
		!strings.Contains(dec.Descripcion, "Media placa") || strings.Contains(dec.Texto, "$") {
		t.Errorf("media: %+v", dec)
	}
	if dec := decidirPresupuesto(mdf, Presupuestar{Slug: "mdf", Cantidad: 1, Fraccion: "3/4"}); dec.PrecioUnitario != "9375" {
		t.Errorf("tres cuartos: %+v", dec)
	}
	// El fenólico se vende entero o por la mitad: el tercio lo ve una persona.
	fenolico := FichaBot{Nombre: "Fenólico", Unidad: "placa", FormaDeVenta: "entera_o_media", Fracciones: []string{"1/2"},
		Variantes: []VarianteBot{{Label: "18mm", EspesorMm: 18, Precio: "60000"}}}
	if dec := decidirPresupuesto(fenolico, Presupuestar{Slug: "f", Cantidad: 1, Fraccion: "1/3"}); dec.Variante != nil || !strings.Contains(dec.Motivo, "un tercio de placa") {
		t.Errorf("tercio: %+v", dec)
	}
	for txt, quiere := range map[string]string{"cuanto sale media placa de mdf 18": "1/2", "3/4 de placa de mdf": "3/4", "un tercio de fenolico": "1/3",
		"machimbre 1/2 x 4": "", "media docena de bisagras": ""} {
		if got := fraccionPedida(txt); got != quiere {
			t.Errorf("fraccionPedida(%q) = %q, quería %q", txt, got, quiere)
		}
	}
}

func TestMetrosDeAlgoQueSeVendePorTira(t *testing.T) {
	zocalo := FichaBot{Nombre: "Zócalo Moldava", Unidad: "tira", Variantes: []VarianteBot{{Label: "Largo 3,05 m", LargoMm: 3050, Precio: "6900"}}}
	dec := decidirPresupuesto(zocalo, Presupuestar{Slug: "z", Cantidad: 12, Unidad: "m"})
	if dec.Variante == nil || dec.Cantidad.Cantidad != 4 || !strings.Contains(dec.Texto, "4 tiras enteras cubren 12,2 m") {
		t.Errorf("12 m: %+v", dec)
	}
}

func TestLaMedidaQueNoSeEntiendePasaAPersona(t *testing.T) {
	tirante := FichaBot{Nombre: "Tirante", Unidad: "unidad", Variantes: []VarianteBot{{Label: "2\" x 4\"", Precio: "1"}, {Label: "3\" x 6\"", Precio: "2"}}}
	dec := decidirPresupuesto(tirante, Presupuestar{Slug: "t", Cantidad: 1})
	if dec.Pregunta == "" || dec.Pendiente == nil || !dec.Pendiente.Preguntado {
		t.Fatalf("primero pregunta: %+v", dec)
	}
	// Contesta algo que no es ninguna: se pregunta una vez más, diciendo
	// que no quedó claro (simulador, 22/12/2026: «la de 2750» cuando las
	// dos eran de 2750 pasaba a una persona de entrada).
	q := *dec.Pendiente
	q.Eleccion = "el de pino"
	dec = decidirPresupuesto(tirante, q)
	if !strings.HasPrefix(dec.Pregunta, "No me quedó claro cuál.") || dec.Pendiente == nil || !dec.Pendiente.Repreguntado {
		t.Fatalf("segunda vez: %+v", dec)
	}
	// Y si tampoco: una persona, no la misma pregunta otra vez.
	q = *dec.Pendiente
	q.Eleccion = "el de pino"
	if dec := decidirPresupuesto(tirante, q); dec.Pregunta != "" || !strings.Contains(dec.Motivo, "el de pino") {
		t.Errorf("tercera vez: %+v", dec)
	}
}

func TestBotSaludaUnaVez(t *testing.T) {
	d := datosDePrueba
	d.Productos = []ProductoBot{{Nombre: "Melamina Blanca", Slug: "melamina-blanca"}}
	r := Responder("hola, buen dia. Tienen melamina?", EstadoBot{}, d, true)
	tu := JuntarRespuestas([]RespuestaBot{r}, []string{"hola"}, nil, EstadoBot{}, d, nil)
	if len(tu.Partes) != 1 || !strings.HasPrefix(tu.Partes[0], "¡Hola! Esto tenemos") {
		t.Errorf("con saludo: %q", tu.Partes)
	}
	tu = JuntarRespuestas([]RespuestaBot{r}, []string{"hola"}, nil, EstadoBot{}, d, []string{"¡Hola! Soy el asistente"})
	if strings.HasPrefix(tu.Partes[0], "¡Hola!") {
		t.Errorf("ya saludó: %q", tu.Partes)
	}
	for _, txt := range []string{"holis", "wenas", "que tal", "hola buenas tardes, como andan?", "buenos dias, como estan?"} {
		if e := asistente.Entender(txt); e.Intencion != asistente.Saludo {
			t.Errorf("%q: %s (%q)", txt, e.Intencion, e.Consulta)
		}
	}
}

func TestEditadoYBorradoNoSonConsultas(t *testing.T) {
	for _, tipo := range []string{"edit", "revoke"} {
		if c, _, _ := clasificarEntrante(tipo, "algo", nil, false); c != entranteIgnorar {
			t.Errorf("%s: %v", tipo, c)
		}
		if botAtiende(tipo) {
			t.Errorf("%s pide turno", tipo)
		}
	}
	borrado := map[string]any{"object": "whatsapp_business_account", "entry": []any{map[string]any{"changes": []any{map[string]any{"field": "messages",
		"value": map[string]any{"metadata": map[string]any{"phone_number_id": "1"}, "messages": []any{
			map[string]any{"from": "5492235550123", "id": "wamid.B", "timestamp": "1", "type": "revoke", "revoke": map[string]any{"original_message_id": "wamid.A"}},
			map[string]any{"from": "5492235550123", "id": "wamid.C", "timestamp": "1", "type": "edit",
				"edit": map[string]any{"original_message_id": "wamid.A", "message": map[string]any{"type": "text", "text": map[string]any{"body": "de 18"}}}},
		}}}}}}}
	ev := LeerPayload(borrado)
	if len(ev) != 2 || ev[0].Tipo != "cambio" || ev[0].Cambio != "eliminado" || ev[1].Cambio != "editado" || *ev[1].TextoCambio != "de 18" || ev[1].Original != "wamid.A" {
		t.Errorf("cambios del cliente: %+v", ev)
	}
}

func TestPruebaDeHumo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	mux := http.NewServeMux()
	e.wa.Rutas(mux)
	publico := httptest.NewTLSServer(mux)
	defer publico.Close()
	e.wa.cfg.URLBase = publico.URL
	_, _ = e.pool.Exec(ctx, `insert into site_settings (clave, valor) values ('whatsapp_bot', 'si'), ('whatsapp_numero_humano', '+54 9 223 590-3118')
		on conflict (clave) do update set valor = excluded.valor`)

	estados := func(ps []PuntoDeDiagnostico) map[string]string {
		m := map[string]string{}
		for _, p := range ps {
			m[p.Clave] = p.Estado
		}
		return m
	}
	ps := estados(e.wa.PruebaDeHumo(ctx, publico.Client()))
	for _, clave := range []string{"token", "numero", "waba", "webhook", "alta", "firma-publica", "bot"} {
		if ps[clave] != "ok" {
			t.Errorf("%s: %q (%v)", clave, ps[clave], ps)
		}
	}
	if ps["senal"] != "aviso" {
		t.Errorf("sin avisos de Meta todavía: %q", ps["senal"])
	}
	if ps["url"] != "" {
		t.Errorf("la URL es https: %q", ps["url"])
	}

	// Lo que más se equivoca el día de la conexión: el secreto de la app y el
	// token de verificación que no son los de Meta.
	bueno := e.wa.cfg
	otro := Nuevo(e.pool, bueno, nil, silencio)
	otro.cfg.URLBase = publico.URL
	otro.cfg.WebhookSecret, otro.cfg.AppSecret = "no-es-el-de-meta", "tampoco"
	ps = estados(otro.PruebaDeHumo(ctx, publico.Client()))
	if ps["alta"] != "error" || ps["firma-publica"] != "error" {
		t.Errorf("secretos mal: %v", ps)
	}
	// En demostración, la prueba lo dice primero.
	demo := Nuevo(e.pool, Config{URLBase: "http://localhost:3000"}, nil, silencio)
	ps = estados(demo.PruebaDeHumo(ctx, publico.Client()))
	if ps["credenciales"] != "error" || ps["url"] != "error" {
		t.Errorf("demostración: %v", ps)
	}
}
