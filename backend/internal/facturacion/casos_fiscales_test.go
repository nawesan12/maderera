package facturacion

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
	"mjbj/internal/sqlc"
)

// Los casos fiscales de ARCA (docs/casos-fiscales-arca.md).

// cuitConVerificadorMal es un CUIT de once números con el último cambiado.
func cuitConVerificadorMal(diez string) string {
	bueno := cuit.DigitoVerificador(diez)
	return diez + strconv.Itoa((bueno+1)%10)
}

// Caso 1: la B a consumidor final desde el umbral, con el DNI del comprador
// cargado en la factura manual. El esquema solo dejaba pasar un CUIT: con un
// DNI respondía «El CUIT tiene que tener 11 dígitos» y la B grande a quien
// no tiene CUIT no había cómo hacerla.
func TestLaBGrandeConDNIEnLaFacturaManual(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)
	umbral := fiscal.MontoIdentificarConsumidorFinal(time.Now())
	precio := strconv.FormatFloat(umbral, 'f', 0, 64)

	// Sin documento no se numera.
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes",
		manual(consumidor(), [4]string{"Galpón de madera", "1", precio, "21"}))
	if st == 200 || !strings.Contains(string(b), "DNI o CUIT") {
		t.Fatalf("sin documento: %d %s", st, b)
	}
	// Con el DNI, con puntos como lo dicta el cliente.
	conDni := consumidor()
	conDni["receptorCuit"] = "30.123.456"
	st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes",
		manual(conDni, [4]string{"Galpón de madera", "1", precio, "21"}))
	if st != 200 {
		t.Fatalf("con DNI: %d %s", st, b)
	}
	id := leerJSON[map[string]string](t, b)["invoiceId"]
	if _, err := e.s.Autorizar(ctx, id); err != nil {
		t.Fatalf("autorizar con DNI: %v", err)
	}
	var n int64
	e.uno(t, `SELECT numero FROM invoices WHERE id = $1`, &n, id)
	x, ok := e.sim.Emitido(3, 6, n)
	if !ok || x.DocTipo != fiscal.DocDni || x.DocNro != "30123456" {
		t.Fatalf("a ARCA le llegó %+v", x)
	}
	// Un DNI mal escrito no pasa.
	conDni["receptorCuit"] = "1111111"
	if st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes",
		manual(conDni, [4]string{"Tabla", "1", "1000", "21"})); st == 200 {
		t.Fatalf("DNI de unos: %d %s", st, b)
	}
}

// Caso 1 (la corrección): ARCA rechazó la B porque faltaba el documento. La
// pantalla de corregir dice «CUIT o DNI», y con un DNI respondía que el CUIT
// tiene once dígitos.
func TestElRechazadoSeCorrigeConElDNI(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	id, err := e.s.EmitirComprobante(ctx, DatosEmision{ReceptorNombre: "Consumidor", ReceptorCondicionIva: "consumidor_final",
		Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Tirante", Cantidad: 2, PrecioFinalUnitario: 15000}}}})
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE invoices SET estado = 'rechazada' WHERE id = $1`, id)
	if err := e.s.CorregirReceptor(ctx, id, map[string]string{"receptorNombre": "Ana Gómez", "receptorCuit": "30.123.456",
		"receptorCondicionIva": "consumidor_final"}); err != nil {
		t.Fatalf("corregir con DNI: %v", err)
	}
	if _, err := e.s.Autorizar(ctx, id); err != nil {
		t.Fatal(err)
	}
	var n int64
	e.uno(t, `SELECT numero FROM invoices WHERE id = $1`, &n, id)
	if x, _ := e.sim.Emitido(3, 6, n); x.DocTipo != fiscal.DocDni || x.DocNro != "30123456" {
		t.Fatalf("a ARCA le llegó %+v", x)
	}
}

// Caso 2: un documento que no es uno (un CUIT con el verificador mal, nueve
// números) no llega a numerarse en ninguna letra. La B iba a ARCA con
// DocTipo 80 y se rechazaba con el número tomado; la de nueve números salía
// como consumidor final sin documento.
func TestElDocumentoMalNoSeNumera(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	for _, doc := range []string{cuitConVerificadorMal("2012345678"), "123456789"} {
		d := doc
		_, err := e.s.EmitirComprobante(ctx, DatosEmision{ReceptorNombre: "Viejo de ISIS", ReceptorCondicionIva: "consumidor_final",
			ReceptorCuit: &d, Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Machimbre", Cantidad: 1, PrecioFinalUnitario: 5000}}}})
		if !strings.Contains(Mensaje(err), "no sirve para facturar") {
			t.Fatalf("%s: %v", doc, err)
		}
	}
	var numerados int
	e.uno(t, `SELECT count(*)::int FROM invoices`, &numerados)
	if numerados != 0 {
		t.Fatalf("quemó %d números", numerados)
	}
}

// Caso 2 (lo de antes): una B emitida antes de que se frenara el documento
// raro, con nueve o diez números, salió a ARCA como consumidor final sin
// documento. Su nota de crédito hereda ese documento y el chequeo nuevo la
// frenaba: la factura quedaba sin cómo anularse. La nota sale, y a ARCA le
// llega el documento como le llegó el original.
func TestLaNotaDeUnaFacturaViejaConDocumentoRaro(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	for _, doc := range []string{"123456789", "1234567890"} {
		id, err := e.s.EmitirComprobante(ctx, DatosEmision{ReceptorNombre: "Viejo de ISIS", ReceptorCondicionIva: "consumidor_final",
			Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Machimbre", Cantidad: 1, PrecioFinalUnitario: 5000}}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.s.Autorizar(ctx, id); err != nil {
			t.Fatal(err)
		}
		// Así quedó la de antes: el documento raro guardado en la factura.
		e.exec(t, `UPDATE invoices SET receptor_cuit = $2 WHERE id = $1`, id, doc)
		nota, err := e.s.NotaDeCredito(ctx, id, "Anulación", nil, nil, true)
		if err != nil {
			t.Fatalf("%s: la nota no salió: %v", doc, Mensaje(err))
		}
		if _, err := e.s.Autorizar(ctx, nota); err != nil {
			t.Fatalf("%s: autorizar la nota: %v", doc, err)
		}
		var n, nOrig int64
		e.uno(t, `SELECT numero FROM invoices WHERE id = $1`, &n, nota)
		e.uno(t, `SELECT numero FROM invoices WHERE id = $1`, &nOrig, id)
		orig, _ := e.sim.Emitido(3, 6, nOrig)
		x, ok := e.sim.Emitido(3, 8, n)
		if !ok || x.Cae == "" || x.DocTipo != orig.DocTipo || x.DocNro != orig.DocNro || x.DocTipo != fiscal.DocConsumidorFinal {
			t.Fatalf("%s: a ARCA le llegó %+v (el original, %+v)", doc, x, orig)
		}
	}
}

// Caso 10: el punto de venta mal configurado. El estado de ARCA compara los
// puntos activos con los que ARCA tiene dados de alta para web service
// (FEParamGetPtosVenta) y dice cuál no va a autorizar nada, antes de la
// primera venta.
func TestElPuntoDeVentaQueArcaNoTiene(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	e.exec(t, `INSERT INTO puntos_venta (numero, nombre, numero_inicial) VALUES (4, 'Aserradero', 0)`)
	detalle := func() string {
		// Lo que contestó ARCA se guarda unos minutos: acá cambia el
		// simulador entre una pregunta y otra.
		e.s.olvidarPuntosDeArca()
		d := e.s.Estado(ctx).Detalle
		if d == nil {
			return ""
		}
		return *d
	}
	// Sin ninguno de alta (ARCA contesta 602): los dos.
	if d := detalle(); !strings.Contains(d, "Los puntos de venta 3, 4 no están dados de alta") {
		t.Fatalf("sin puntos: %q", d)
	}
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3})
	if d := detalle(); !strings.Contains(d, "El punto de venta 4 no está dado de alta") || strings.Contains(d, " 3") {
		t.Fatalf("falta el 4: %q", d)
	}
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3, Bloqueado: true}, fiscal.PuntoDeArca{Numero: 4})
	if d := detalle(); !strings.Contains(d, "El punto de venta 3 está bloqueado o dado de baja") {
		t.Fatalf("bloqueado: %q", d)
	}
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3}, fiscal.PuntoDeArca{Numero: 4}, fiscal.PuntoDeArca{Numero: 9})
	if d := detalle(); d != "" {
		t.Fatalf("todo bien y dice %q", d)
	}
	// Uno desactivado en el sistema no se mira.
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3})
	e.exec(t, `UPDATE puntos_venta SET activo = false WHERE numero = 4`)
	if d := detalle(); d != "" {
		t.Fatalf("el inactivo: %q", d)
	}
}

// El estado de ARCA guarda unos minutos lo que contestó de los puntos de
// venta (revisión del 23/12): cada vez que se abría la pantalla se pedían el
// ticket y FEParamGetPtosVenta. Con un punto que se activa, o pasado el
// rato, se pregunta de nuevo.
func TestElEstadoDeArcaNoPreguntaCadaVez(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	ahora := time.Now()
	e.s.ahora = func() time.Time { return ahora }
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3})
	for range 4 {
		if d := e.s.Estado(ctx).Detalle; d != nil && *d != "" {
			t.Fatalf("todo bien y dice %q", *d)
		}
	}
	if n := e.sim.Llamadas("FEParamGetPtosVenta"); n != 1 {
		t.Fatalf("cuatro aperturas, %d preguntas", n)
	}
	// Un punto nuevo en el sistema: se vuelve a preguntar, y se ve.
	e.exec(t, `INSERT INTO puntos_venta (numero, nombre, numero_inicial) VALUES (4, 'Aserradero', 0)`)
	if d := e.s.Estado(ctx).Detalle; d == nil || !strings.Contains(*d, "El punto de venta 4 no está dado de alta") {
		t.Fatalf("el punto nuevo: %v", d)
	}
	if n := e.sim.Llamadas("FEParamGetPtosVenta"); n != 2 {
		t.Fatalf("con el punto nuevo, %d preguntas", n)
	}
	// Arreglado en ARCA: se ve cuando vence lo guardado.
	e.sim.HabilitarPuntos(fiscal.PuntoDeArca{Numero: 3}, fiscal.PuntoDeArca{Numero: 4})
	if d := e.s.Estado(ctx).Detalle; d == nil || *d == "" {
		t.Fatalf("antes de vencer ya cambió: %v", d)
	}
	ahora = ahora.Add(DuracionPuntosDeArca + time.Second)
	if d := e.s.Estado(ctx).Detalle; d != nil && *d != "" {
		t.Fatalf("vencido, sigue diciendo %q", *d)
	}
	if n := e.sim.Llamadas("FEParamGetPtosVenta"); n != 3 {
		t.Fatalf("vencido, %d preguntas", n)
	}
}

// Caso 9: ARCA contesta con errores del pedido, sin mirar el comprobante (el
// token no vale, su base de datos se cae). No es un rechazo: el comprobante
// sigue «emitida», con el motivo, y el reintento solo lo vuelve a mandar.
// Antes quedaba «rechazada», afuera del reintento, y la pantalla pedía
// corregir los datos del cliente.
func TestARCASinProcesarNoEsUnRechazo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	emitir := func() string {
		id, err := e.s.EmitirComprobante(ctx, DatosEmision{ReceptorNombre: "CF", ReceptorCondicionIva: "consumidor_final",
			Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Fenólico", Cantidad: 1, PrecioFinalUnitario: 12100}}}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if _, err := e.s.Autorizar(ctx, emitir()); err != nil {
		t.Fatal(err)
	}
	var token string
	e.uno(t, `SELECT token FROM arca_tokens LIMIT 1`, &token)
	e.exec(t, `UPDATE arca_tokens SET token = 'vencido-del-lado-de-arca'`)
	id := emitir()
	_, err := e.s.Autorizar(ctx, id)
	if !strings.Contains(Mensaje(err), "no procesó") || !strings.Contains(Mensaje(err), "[600]") {
		t.Fatalf("sin procesar: %v", err)
	}
	var estado string
	var obs *string
	if err := e.pool.QueryRow(ctx, `SELECT estado::text, observaciones_arca FROM invoices WHERE id = $1`, id).Scan(&estado, &obs); err != nil {
		t.Fatal(err)
	}
	if estado != "emitida" || obs == nil || !strings.Contains(*obs, "[600]") {
		t.Fatalf("quedó %s %v", estado, obs)
	}
	// El token vuelve a valer: el reintento solo lo autoriza.
	e.exec(t, `UPDATE arca_tokens SET token = $1`, token)
	r, err := e.s.ReintentarPendientes(ctx)
	if err != nil || r.Autorizados != 1 {
		t.Fatalf("reintento: %+v %v", r, err)
	}
	// Un rechazo de verdad (un dato del comprobante) sigue siendo rechazo.
	id = emitir()
	e.sim.Caer(false)
	e.exec(t, `UPDATE invoices SET receptor_cuit = $2 WHERE id = $1`, id, cuitConVerificadorMal("2012345678"))
	if _, err := e.s.Autorizar(ctx, id); !strings.Contains(Mensaje(err), "10015") {
		t.Fatalf("rechazo: %v", err)
	}
	e.uno(t, `SELECT estado::text FROM invoices WHERE id = $1`, &estado, id)
	if estado != "rechazada" {
		t.Fatalf("el rechazo quedó %s", estado)
	}
}
