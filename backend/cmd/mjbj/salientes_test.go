package main

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/campanas"
	"mjbj/internal/conexiones"
	"mjbj/internal/contenido"
	"mjbj/internal/email"
	"mjbj/internal/mayorista"
	"mjbj/internal/portal"
	"mjbj/internal/presencia"
	"mjbj/internal/profesionales"
	"mjbj/internal/vigia"
)

// Lo que sale hacia afuera, visto por quien lo recibe
// (docs/lo-que-sale-hacia-afuera.md): todos los correos armados con datos
// de verdad, sin mandar nada. La prueba falla si queda una variable sin
// reemplazar, un «Hola Hola», un importe «A consultar» donde va plata, un
// enlace a una pantalla que no existe, un link de entrar sin token o un dato
// personal a la vista en una URL, o si el texto plano pierde un enlace del
// HTML.
//
// Con MJBJ_SALIENTES=<carpeta> además escribe cada correo (.html y .txt) y
// un índice, para mirarlos en el navegador (scripts en el documento).

const sitioDePrueba = "https://mjbj.com.ar"

type saliente struct {
	Archivo string // nombre del archivo, sin extensión
	Evento  string
	AQuien  string
	Asunto  string
	HTML    string
	Texto   string
}

func f(v float64) *float64 { return &v }
func s(v string) *string   { return &v }

var (
	tokenPedido = "6f1c2a9e-4b7d-4e0a-9d3f-2c8b1a7e5d40"
	tokenLink   = "Yk3pQ9wZr2LmT8vXc1NbH4sJ"
	ar          = func() *time.Location { l, _ := time.LoadLocation("America/Argentina/Buenos_Aires"); return l }()
)

func lineasDePedido() []email.LineaCorreo {
	return []email.LineaCorreo{
		avisos.LineaDeCorreo("Placa MDF 18 mm 1,83 × 2,60 m", 4, s("u"), s("187600")),
		avisos.LineaDeCorreo("Tirante de pino cepillado 2″ × 4″ × 3,05 m", 12, s("u"), s("118440.5")),
		avisos.LineaDeCorreo("Corte de placa (servicio)", 18, s("corte"), s("21600")),
	}
}

func salientes() []saliente {
	sitio := sitioDePrueba
	var out []saliente
	add := func(archivo, evento, aQuien string, c avisos.Correo) {
		out = append(out, saliente{archivo, evento, aQuien, c.Asunto, c.HTML, c.Texto})
	}
	addP := func(archivo, evento, aQuien string, c profesionales.Correo) {
		add(archivo, evento, aQuien, avisos.Correo(c))
	}
	addH := func(archivo, evento, aQuien, asunto, h, t string) {
		out = append(out, saliente{archivo, evento, aQuien, asunto, h, t})
	}
	vence := time.Date(2027, 1, 5, 23, 59, 0, 0, ar)

	// Pedidos y entregas.
	add("pedido-recibido", "pedido_recibido", "cliente", avisos.PedidoRecibido(sitio, "Marta", "PED-1207", tokenPedido, 327640.5,
		"Envío · Zona Sur", "Transferencia bancaria", "", lineasDePedido()))
	for _, e := range []string{"preparando", "listo", "listo-envio", "en-camino", "entregado", "cancelado", "vencido"} {
		add("pedido-"+e, e, "cliente", avisos.PedidoCambioDeEstado(sitio, "Marta", "PED-1207", tokenPedido, e, "", "", "Casa Central (Av. Juan B. Justo 4153), Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"))
	}
	add("pago-acreditado-pedido", "pago_acreditado", "cliente", avisos.PagoAcreditado(sitio, "Marta", 327640.5, "Mercado Pago", "PED-1207", tokenPedido, false))
	add("pago-acreditado-deuda", "pago_acreditado", "cliente", avisos.PagoAcreditado(sitio, "Marta", 150000, "Transferencia bancaria", "Cuenta corriente", "", true))
	add("pago-rechazado", "pago_rechazado", "cliente", avisos.PagoRechazado(sitio, "Marta", "PED-1207", tokenPedido, "El importe del comprobante no coincide con el del pedido"))
	responde := time.Date(2026, 12, 23, 12, 0, 0, 0, ar)
	add("presupuesto-recibido", "presupuesto_recibido", "cliente", avisos.PresupuestoRecibido(sitio, "Marta", "P-388", false, &responde))
	add("presupuesto-recibido-express", "presupuesto_recibido", "profesional", avisos.PresupuestoRecibido(sitio, "Julián", "P-389", true, &responde))
	add("presupuesto-listo", "presupuesto_listo", "cliente", avisos.PresupuestoListo(sitio, "Marta", "P-388", 327640.5, &vence, lineasDePedido()))
	add("remito-para-firmar", "remito_para_firmar", "cliente", avisos.PedidoParaFirmar(sitio, "Marta", "PED-1207", "REM-0043", sitio+"/firmar/"+tokenLink))
	add("remito-para-firmar-envio", "remito_para_firmar", "cliente", avisos.PedidoParaFirmarLaEntrega(sitio, "Marta", "PED-1207", "REM-0043", sitio+"/firmar/"+tokenLink))
	remito := []email.LineaCorreo{
		avisos.LineaDeCorreo("Placa MDF 18 mm 1,83 × 2,60 m", 2, s("u"), nil),
		avisos.LineaDeCorreo("Tirante de pino cepillado 2″ × 4″ × 3,05 m", 12, s("u"), nil),
	}
	add("remito-firmado-parcial", "remito_firmado", "cliente", avisos.RemitoFirmado(sitio, "Marta", "REM-0043", "PED-1207", tokenPedido, "22/12/2026 10:42", remito, true))
	add("remito-firmado-completo", "remito_firmado", "cliente", avisos.RemitoFirmado(sitio, "Marta", "REM-0044", "PED-1207", "", "22/12/2026 10:42", remito, false))

	// Cobros y facturación.
	add("recibo-con-saldo", "recibo_emitido", "cliente", avisos.ReciboEmitido(sitio, "Marta", "REC-0042", 150000.5, "Transferencia, Efectivo", f(212400)))
	add("recibo-saldo-cero", "recibo_emitido", "cliente", avisos.ReciboEmitido(sitio, "Marta", "REC-0043", 212400, "Cheque", f(0)))
	add("recibo-a-favor", "recibo_emitido", "cliente", avisos.ReciboEmitido(sitio, "Marta", "REC-0044", 250000, "Transferencia", f(-37600)))
	add("cheque-no-tomado", "cheque_rechazado", "cliente", avisos.ChequeRechazado(sitio, "Marta", "Cheque Banco Provincia N° 00123456", 230000, "Fecha de pago fuera de plazo", false))
	add("cheque-rechazado-banco", "cheque_rechazado", "cliente", avisos.ChequeRechazado(sitio, "Marta", "e-Cheq Banco Nación N° 7781", 230000, "Sin fondos", true))
	add("cheque-devuelto", "cheque_rechazado", "cliente", avisos.ChequeDevuelto(sitio, "Marta", "Cheque Banco Provincia N° 00123456", 230000, true))
	add("transferencia-rechazada", "transferencia_rechazada", "cliente", avisos.TransferenciaRechazada(sitio, "Marta", 150000, "No figura en el extracto del banco"))
	add("factura-emitida", "factura_emitida", "cliente", avisos.FacturaEmitida(sitio, "Marta", "Factura B 0003-00001234", 327640.5, true))
	add("factura-sin-cae", "factura_emitida", "cliente", avisos.FacturaEmitida(sitio, "Marta", "Factura B 0003-00001235", 327640.5, false))
	add("comprobante-renumerado", "comprobante_renumerado", "cliente", avisos.ComprobanteRenumerado(sitio, "Marta", "Factura B 0003-00001236", "Factura B 0003-00001235", 98400))
	add("comprobante-de-baja", "comprobante_dado_de_baja", "cliente", avisos.ComprobanteDadoDeBaja(sitio, "Marta", "Factura B 0003-00001236", 98400))

	// Cuentas y accesos.
	for _, tipo := range []string{auth.EnlaceIngreso, auth.EnlaceVerificar, auth.EnlaceClavePersonal} {
		ruta := "/entrar/"
		if tipo == auth.EnlaceClavePersonal {
			ruta = "/entrar/clave/"
		}
		evento, c := correoDeEnlace(sitio, tipo, "Marta", sitio+ruta+tokenLink)
		add("enlace-"+tipo, evento, "quien lo pidió", c)
	}
	add("invitacion-portal", "invitacion_portal", "cliente del panel", correoDeInvitacionAlPortal(sitio, "Marta", sitio+"/entrar/"+tokenLink))
	add("alta-personal", "clave_personal", "personal", correoDeClaveDelPersonal(sitio, "Lucía", sitio+"/entrar/clave/"+tokenLink))
	add("invitacion-cuenta", "invitacion_cuenta", "persona invitada", correoDeInvitacion(sitio, portal.Invitacion{
		Correo: "obra@ejemplo.com", Nombre: "Diego", InvitadoPor: "Julián Pereyra", Cuenta: "Pereyra Construcciones", Token: tokenLink}))

	// Profesionales y eventos.
	addP("profesional-acuse", "solicitud_profesional", "profesional", profesionales.AcuseDeRecibo(sitio, "Julián"))
	addP("profesional-aprobado", "profesional_aprobado", "profesional", profesionales.Bienvenida(sitio, "Julián", s("Profesionales"), 1500000, ""))
	addP("profesional-aprobado-sin-cuenta", "profesional_aprobado", "profesional", profesionales.Bienvenida(sitio, "Julián", s("Profesionales"), 0, sitio+"/entrar/"+tokenLink))
	addP("profesional-rechazo", "profesional_rechazado", "profesional", profesionales.Rechazo(sitio, "Julián", s("No pudimos verificar la matrícula")))
	ev := profesionales.DatosDelEvento{Nombre: "Julián", Evento: "Charla: herrajes ocultos para muebles de cocina",
		Cuando: profesionales.CuandoSeLee(time.Date(2027, 1, 14, 18, 30, 0, 0, ar)), Slug: "herrajes-ocultos", Lugar: s("Casa Central, Av. Juan B. Justo 4153"), Precio: 0}
	addP("evento-anotado", "inscripcion_evento", "profesional", profesionales.Confirmacion(sitio, ev))
	addP("evento-recordatorio", "recordatorio_evento", "profesional", profesionales.Recordatorio(sitio, ev))

	// Reseña y campaña (con la baja).
	add("resena-pedida", portal.EventoResenaPedida, "cliente", portal.CorreoDeResena(sitio, "secreto-de-prueba", "marta.gomez@ejemplo.com", "Marta Gómez", "PED-1207", tokenPedido))
	camp := campanas.ArmarCorreo(sitio, "secreto-de-prueba", campanas.ParaArmar{
		Asunto: "Llegaron las placas de melamina Egger", Cuerpo: "Hola {{nombre}},\n\nYa tenemos en stock los diseños nuevos de Egger en 18 mm.\n\nPasá por Casa Central a verlos.",
		BotonTexto: s("Ver el catálogo"), BotonURL: s("/catalogo"),
	}, "marta.gomez@ejemplo.com", "Marta Gómez")
	addH("campana", "campana", "clientes con novedades", camp.Asunto, camp.HTML, camp.Texto)

	// Mayorista.
	add("lista-moldava", "lista_moldava", "cliente mayorista", mayorista.CorreoDeLaLista(sitio, "Marta Gómez", time.Date(2026, 12, 22, 10, 0, 0, 0, ar)))

	// A la casilla de la maderera.
	a, h, t := contenido.CorreoDeConsulta(sitio, contenido.Consulta{Nombre: "Marta Gómez", Email: "marta.gomez@ejemplo.com", Telefono: "223 155-1234",
		Motivo: "presupuesto", Mensaje: "Hola, necesito 6 placas de MDF de 18 cortadas a medida.\nLas paso a buscar el sábado."})
	addH("casilla-consulta", "consulta_web", "la maderera", a, h, t)
	a, h, t = contenido.CorreoDelCatalogo(sitio, "Julián Pereyra", "2235551234", time.Date(2026, 12, 22, 10, 5, 0, 0, ar))
	addH("casilla-catalogo", "catalogo_moldava", "la maderera", a, h, t)
	lunes := time.Date(2026, 12, 14, 0, 0, 0, 0, ar)
	h, t = contenido.CorreoDelReporte(sitio, contenido.Semana{Desde: lunes, Hasta: lunes.AddDate(0, 0, 7)}, []contenido.PedidoDelCatalogo{
		{Nombre: "Julián Pereyra", Telefono: "2235551234", CreatedAt: lunes.Add(50 * time.Hour)},
		{Nombre: "Carpintería Los Andes", Telefono: "2234998877", CreatedAt: lunes.Add(26 * time.Hour)},
	}, 2)
	addH("casilla-reporte-catalogo", contenido.EventoDelReporte, "la maderera", "Catálogo Moldava: 2 personas lo bajaron la semana pasada", h, t)
	a, h, t = presencia.CorreoDeConseguir(sitio, presencia.Conseguir{Nombre: "Marta Gómez", Busqueda: "bisagra cazoleta 35 mm cierre suave",
		Telefono: "223 155-1234", Email: "marta.gomez@ejemplo.com", Mensaje: "Necesito 20."})
	addH("casilla-conseguir", "consulta_conseguir", "la maderera", a, h, t)

	// A los admins.
	h, t = conexiones.CorreoDelCertificado(sitio, "El certificado de ARCA vence en 7 días", "Sin certificado, ARCA no autoriza las facturas.", time.Date(2026, 12, 29, 12, 0, 0, 0, ar), 7)
	addH("admin-certificado", "certificado_arca", "admins", "El certificado de ARCA vence en 7 días", h, t)
	h, t = conexiones.CorreoDelCertificado(sitio, "El certificado de ARCA venció el 20/12/2026", "Sin certificado, ARCA no autoriza las facturas.", time.Date(2026, 12, 20, 12, 0, 0, 0, ar), -2)
	addH("admin-certificado-vencido", "certificado_arca", "admins", "El certificado de ARCA venció el 20/12/2026", h, t)
	h, t = vigia.CorreoDelAviso(sitio, vigia.Aviso{Clave: "respaldo", Titulo: "El respaldo de anoche no se hizo",
		Parrafos: []string{"El respaldo de la base no corrió a las 3:00.", "Si mañana tampoco sale, avisale a quien mantiene el sistema."}})
	addH("admin-vigia", "sistema", "admins", "El respaldo de anoche no se hizo", h, t)
	return out
}

// rutasDeNext son las pantallas de app/ como expresiones: los grupos
// «(public)» no cuentan y «[x]» es un tramo cualquiera. El comodín de la
// raíz (app/[...resto]) no cuenta: es la página de «no existe».
func rutasDeNext(t *testing.T) []*regexp.Regexp {
	t.Helper()
	raiz := "../../../app"
	var out []*regexp.Regexp
	err := filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (d.Name() != "page.tsx" && d.Name() != "route.ts") {
			return nil
		}
		rel, _ := filepath.Rel(raiz, filepath.Dir(p))
		var tramos []string
		for _, tr := range strings.Split(filepath.ToSlash(rel), "/") {
			switch {
			case tr == "." || tr == "":
			case strings.HasPrefix(tr, "(") && strings.HasSuffix(tr, ")"):
			case strings.HasPrefix(tr, "[..."):
				tramos = append(tramos, ".+")
			case strings.HasPrefix(tr, "["):
				tramos = append(tramos, "[^/]+")
			default:
				tramos = append(tramos, regexp.QuoteMeta(tr))
			}
		}
		if len(tramos) == 1 && tramos[0] == ".+" {
			return nil
		}
		out = append(out, regexp.MustCompile("^/"+strings.Join(tramos, "/")+"$"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 50 {
		t.Fatalf("pocas pantallas en app/: %d", len(out))
	}
	return out
}

// Las de Go que se abren desde un correo (Caddy las manda a la API).
var rutasDeGo = []*regexp.Regexp{regexp.MustCompile(`^/api/baja$`)}

var (
	reHref       = regexp.MustCompile(`href="([^"]*)"`)
	reSinLlenar  = regexp.MustCompile(`\{\{|\}\}|%[sdvq!]|\bundefined\b|\bnull\b|\bNaN\b|<nil>|\[object|\$ ?-?Infinity`)
	reHolaDoble  = regexp.MustCompile(`(?i)hola\s+hola|,,|Hola [^,<\n]*[?!.…],`)
	reLlaveSuela = regexp.MustCompile(`\{[a-zA-Z_]+\}`)
	reCorreoURL  = regexp.MustCompile(`[A-Za-z0-9._%+-]+(@|%40)[A-Za-z0-9.-]+\.[a-z]{2,}`)
)

// tokenQuePide es lo que tiene que traer cada enlace que entra sin sesión.
func tokenQuePide(u *url.URL) string {
	switch {
	case strings.HasPrefix(u.Path, "/entrar/clave/"), strings.HasPrefix(u.Path, "/entrar/"), strings.HasPrefix(u.Path, "/firmar/"):
		if len(strings.TrimRight(u.Path[strings.LastIndex(u.Path, "/")+1:], "/")) < 16 {
			return "el token del link"
		}
	case strings.HasPrefix(u.Path, "/pedido/"):
		if len(u.Query().Get("t")) < 16 {
			return "?t= con el token del pedido"
		}
	case u.Path == "/baja" || u.Path == "/api/baja":
		if u.Query().Get("e") == "" || u.Query().Get("t") == "" {
			return "e= y t= firmados"
		}
	}
	return ""
}

func TestLoQueSaleHaciaAfuera(t *testing.T) {
	rutas := append(rutasDeNext(t), rutasDeGo...)
	existe := func(p string) bool {
		for _, r := range rutas {
			if r.MatchString(p) {
				return true
			}
		}
		return false
	}
	// Que el mapa de pantallas sirva: una que existe y una que no.
	if !existe("/mi-cuenta/movimientos") || !existe("/pedido/PED-1") || existe("/mi-cuenta/no-existe") || existe("/nada") {
		t.Fatal("el mapa de pantallas de app/ no anda")
	}
	todos := salientes()
	for _, c := range todos {
		t.Run(c.Archivo, func(t *testing.T) {
			for nombre, v := range map[string]string{"asunto": c.Asunto, "html": c.HTML, "texto": c.Texto} {
				if m := reSinLlenar.FindString(v); m != "" {
					t.Errorf("%s: queda %q sin reemplazar", nombre, m)
				}
				if m := reLlaveSuela.FindString(v); m != "" {
					t.Errorf("%s: queda la llave %q", nombre, m)
				}
				if m := reHolaDoble.FindString(v); m != "" {
					t.Errorf("%s: saludo raro %q", nombre, m)
				}
			}
			if strings.TrimSpace(c.Asunto) == "" {
				t.Error("sin asunto")
			}
			if strings.Contains(c.Asunto, "\n") {
				t.Error("el asunto tiene un salto de línea")
			}
			// La plata: un saldo cero no es «A consultar».
			if strings.Contains(c.HTML, "A consultar") || strings.Contains(c.Texto, "A consultar") {
				t.Error("un importe dice «A consultar»")
			}
			// Mayúsculas de un enum interno («FACTURA_B»).
			if m := regexp.MustCompile(`\b[A-Z]+_[A-Z]+\b`).FindString(c.Asunto + c.Texto); m != "" {
				t.Errorf("un nombre interno a la vista: %q", m)
			}
			// Los enlaces.
			for _, m := range reHref.FindAllStringSubmatch(c.HTML, -1) {
				crudo := html.UnescapeString(m[1])
				if strings.HasPrefix(crudo, "mailto:") || strings.HasPrefix(crudo, "tel:") {
					continue
				}
				u, err := url.Parse(crudo)
				if err != nil {
					t.Errorf("enlace roto %q: %v", crudo, err)
					continue
				}
				if u.Host == "wa.me" {
					continue
				}
				if u.Scheme != "https" {
					t.Errorf("enlace sin https: %q", crudo)
				}
				if u.Host != "mjbj.com.ar" {
					t.Errorf("enlace a otro sitio: %q", crudo)
					continue
				}
				if p := strings.TrimSuffix(u.Path, "/"); p != "" && !existe(p) {
					t.Errorf("enlace a una pantalla que no existe: %s", u.Path)
				}
				if falta := tokenQuePide(u); falta != "" {
					t.Errorf("al enlace %q le falta %s", crudo, falta)
				}
				if reCorreoURL.MatchString(crudo) {
					t.Errorf("un correo a la vista en la URL: %q", crudo)
				}
				// La versión en texto lleva los mismos enlaces (el pie, la
				// home, es el único que no).
				if u.Path != "" && u.Path != "/" && !strings.Contains(c.Texto, crudo) {
					t.Errorf("el texto plano no trae %q", crudo)
				}
			}
			if !strings.Contains(c.Texto, "223 590-3118") {
				t.Error("el texto plano no trae el pie con las sucursales")
			}
		})
	}
	escribirSalientes(t, todos)
}

func escribirSalientes(t *testing.T, todos []saliente) {
	dir := os.Getenv("MJBJ_SALIENTES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var indice strings.Builder
	indice.WriteString("archivo\tevento\ta quién\tasunto\n")
	for _, c := range todos {
		if err := os.WriteFile(filepath.Join(dir, c.Archivo+".html"), []byte(c.HTML), 0o644); err != nil {
			t.Fatal(err)
		}
		txt := "Asunto: " + c.Asunto + "\n\n" + c.Texto + "\n"
		if err := os.WriteFile(filepath.Join(dir, c.Archivo+".txt"), []byte(txt), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&indice, "%s\t%s\t%s\t%s\n", c.Archivo, c.Evento, c.AQuien, c.Asunto)
	}
	if err := os.WriteFile(filepath.Join(dir, "indice.tsv"), []byte(indice.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
