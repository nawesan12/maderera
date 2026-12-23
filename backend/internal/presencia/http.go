package presencia

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/api/presenciaapi"
	"mjbj/internal/auth"
	"mjbj/internal/contenido"
	"mjbj/internal/email"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/push"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// API son las rutas de api/presencia.yaml.
type API struct {
	s        *Servicio
	lim      *limites.Limitador
	panel    *push.Avisador
	envio    email.Proveedor
	contacto contenido.ConfigContacto
}

// NuevaAPI arma los handlers. El aviso al panel y el correo a la casilla son
// opcionales (nil): la consulta queda igual en la bandeja.
func NuevaAPI(s *Servicio, lim *limites.Limitador, panel *push.Avisador, envio email.Proveedor, contacto contenido.ConfigContacto) *API {
	return &API{s: s, lim: lim, panel: panel, envio: envio, contacto: contacto}
}

var _ presenciaapi.StrictServerInterface = (*API)(nil)

type respuesta struct {
	codigo int
	v      any
}

func (o respuesta) escribir(w http.ResponseWriter) error {
	if o.codigo == http.StatusNoContent {
		w.WriteHeader(o.codigo)
		return nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func ok(v any) respuesta { return respuesta{http.StatusOK, v} }

func (o respuesta) VisitAnotarVisitaResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitPedirQueLoConsigamosResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitVisitasDelSitioResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitVentasPorOrigenResponse(w http.ResponseWriter) error    { return o.escribir(w) }
func (o respuesta) VisitListarConsultasWebResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitMarcarConsultaWebResponse(w http.ResponseWriter) error  { return o.escribir(w) }
func (o respuesta) VisitMiLetraResponse(w http.ResponseWriter) error            { return o.escribir(w) }
func (o respuesta) VisitCambiarMiLetraResponse(w http.ResponseWriter) error     { return o.escribir(w) }

// AnotarVisita siempre contesta 204, se cuente o no: el sitio no espera
// nada y un robot no aprende qué se descarta.
func (a *API) AnotarVisita(ctx context.Context, r presenciaapi.AnotarVisitaRequestObject) (presenciaapi.AnotarVisitaResponseObject, error) {
	p := plataforma.PedidoDe(ctx)
	if r.Body != nil && p != nil {
		v := Visita{Ruta: r.Body.Ruta, Resultados: r.Body.Resultados}
		if r.Body.Nueva != nil {
			v.Nueva = *r.Body.Nueva
		}
		if r.Body.Origen != nil {
			v.Origen = *r.Body.Origen
		}
		if r.Body.Busqueda != nil {
			v.Busqueda = *r.Body.Busqueda
		}
		// Un prefetch no es alguien mirando.
		if p.Header.Get("Sec-Purpose") == "" && p.Header.Get("Purpose") == "" {
			a.s.Anotar(ctx, plataforma.IPDelCliente(p), p.UserAgent(), v)
		}
	}
	return respuesta{codigo: http.StatusNoContent}, nil
}

// PedirQueLoConsigamos anota la consulta, le avisa al panel y manda el
// correo a la casilla de siempre (como Contacto). Cuenta en el mismo freno
// que Contacto: por IP y por correo o WhatsApp.
func (a *API) PedirQueLoConsigamos(ctx context.Context, r presenciaapi.PedirQueLoConsigamosRequestObject) (presenciaapi.PedirQueLoConsigamosResponseObject, error) {
	c := Conseguir{Nombre: r.Body.Nombre, Busqueda: r.Body.Busqueda}
	if r.Body.Telefono != nil {
		c.Telefono = *r.Body.Telefono
	}
	if r.Body.Email != nil {
		c.Email = *r.Body.Email
	}
	if r.Body.Mensaje != nil {
		c.Mensaje = *r.Body.Mensaje
	}
	if err := c.Validar(); err != nil {
		return nil, err
	}
	ip := plataforma.IPDelCliente(plataforma.PedidoDe(ctx))
	nombre, valor := "correo", c.Email
	if valor == "" {
		nombre, valor = "telefono", c.Telefono
	}
	if v := a.lim.PorAmbos(ctx, limites.Contacto, ip, nombre, valor); !v.Permitido {
		return nil, plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
	}
	numero, err := a.s.PedirConseguir(ctx, c)
	if err != nil {
		return nil, err
	}
	if a.panel != nil {
		a.panel.Avisar(ctx, push.Aviso{
			Titulo:   "Te piden que consigas algo",
			Cuerpo:   c.Nombre + " busca «" + c.Busqueda + "»",
			URL:      "/admin/consultas",
			Etiqueta: "consulta-web-" + strconv.Itoa(numero),
			Pantalla: "/admin/consultas",
		})
	}
	if a.envio != nil && a.contacto.Casilla != "" {
		asunto, html, texto := CorreoDeConseguir(a.contacto.URLDelSitio(), c)
		// El correo no frena nada: la consulta ya quedó en la bandeja.
		go func() {
			ctx, cancelar := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancelar()
			a.envio.Enviar(ctx, email.Mensaje{
				Para: a.contacto.Casilla, Asunto: asunto, HTML: html, Texto: texto, ResponderA: c.Email,
			})
		}()
	}
	return ok(map[string]int{"numero": numero}), nil
}

// CorreoDeConseguir es el aviso a la casilla de la maderera de alguien que
// buscó algo en el sitio y no lo encontró.
func CorreoDeConseguir(sitio string, c Conseguir) (asunto, html, texto string) {
	datos := []email.Bloque{{Etiqueta: "Nombre", Valor: c.Nombre}, {Etiqueta: "Busca", Valor: c.Busqueda}}
	if c.Telefono != "" {
		datos = append(datos, email.Bloque{Etiqueta: "WhatsApp", Valor: c.Telefono})
	}
	if c.Email != "" {
		datos = append(datos, email.Bloque{Etiqueta: "Correo", Valor: c.Email})
	}
	parrafos := []email.HTML{email.HTML(email.Escapar(c.Nombre) + " buscó en el sitio y no lo encontró. Está en el panel, en Consultas del sitio.")}
	if c.Mensaje != "" {
		parrafos = append(parrafos, email.HTML(strings.ReplaceAll(email.Escapar(c.Mensaje), "\n", "<br>")))
	}
	// Sin saludo: Envolver lo arma como «Hola …,» y el que había
	// («¿Me consiguen…?») llegaba como «Hola ¿Me consiguen…?,».
	html, texto = email.Envolver(sitio, email.Opciones{
		Titulo:       "Te piden que consigas algo",
		Adelanto:     c.Nombre + " busca «" + c.Busqueda + "»",
		ParrafosHTML: parrafos,
		Datos:        datos,
		CTA:          &email.Enlace{Texto: "Ver en el panel", URL: strings.TrimSuffix(sitio, "/") + "/admin/consultas"},
	})
	return "¿Me lo consiguen? — " + c.Nombre, html, texto
}

func tablero(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/sitio")...)
}

func bandeja(ctx context.Context) (*auth.Sesion, error) {
	return auth.Exigir(ctx, roles.QuienEntra("/admin/consultas")...)
}

// VisitasDelSitio es el tablero de la pantalla «Visitas del sitio».
func (a *API) VisitasDelSitio(ctx context.Context, r presenciaapi.VisitasDelSitioRequestObject) (presenciaapi.VisitasDelSitioResponseObject, error) {
	if _, err := tablero(ctx); err != nil {
		return nil, err
	}
	dias := 30
	if r.Params.Dias != nil {
		dias = *r.Params.Dias
	}
	t, err := a.s.Tablero(ctx, dias)
	if err != nil {
		return nil, err
	}
	return ok(t), nil
}

// VentasPorOrigen es el bloque «De dónde vienen» de Reportes. Sin fechas,
// el mes en curso.
func (a *API) VentasPorOrigen(ctx context.Context, r presenciaapi.VentasPorOrigenRequestObject) (presenciaapi.VentasPorOrigenResponseObject, error) {
	// Solo el admin: mezcla los dos circuitos, y el contador ve en Reportes
	// solo lo facturado entero.
	if _, err := auth.Exigir(ctx, sqlc.StaffRoleAdmin); err != nil {
		return nil, err
	}
	zona, _ := time.LoadLocation("America/Argentina/Buenos_Aires")
	ahora := a.s.ahora().In(zona)
	desde := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, time.UTC)
	hasta := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, time.UTC)
	if r.Params.Desde != nil {
		desde = r.Params.Desde.Time
	}
	if r.Params.Hasta != nil {
		hasta = r.Params.Hasta.Time
	}
	f, err := a.s.PorOrigen(ctx, desde, hasta)
	if err != nil {
		return nil, err
	}
	return ok(f), nil
}

// ListarConsultasWeb es la bandeja de Consultas del sitio.
func (a *API) ListarConsultasWeb(ctx context.Context, r presenciaapi.ListarConsultasWebRequestObject) (presenciaapi.ListarConsultasWebResponseObject, error) {
	if _, err := bandeja(ctx); err != nil {
		return nil, err
	}
	estado := "nueva"
	if r.Params.Estado != nil {
		estado = string(*r.Params.Estado)
	}
	cs, nuevas, err := a.s.Consultas(ctx, estado)
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"consultas": cs, "nuevas": nuevas}), nil
}

// MarcarConsultaWeb la da por contestada, descartada o la vuelve a nueva.
func (a *API) MarcarConsultaWeb(ctx context.Context, r presenciaapi.MarcarConsultaWebRequestObject) (presenciaapi.MarcarConsultaWebResponseObject, error) {
	ses, err := bandeja(ctx)
	if err != nil {
		return nil, err
	}
	c, err := a.s.Marcar(ctx, r.Id.String(), string(r.Body.Estado), ses.UserID)
	if errors.Is(err, ErrNoExiste) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "Esa consulta ya no está.")
	}
	if err != nil {
		return nil, err
	}
	return ok(c), nil
}

// MiLetra es el tamaño de letra de quien pide (todo el personal).
func (a *API) MiLetra(ctx context.Context, _ presenciaapi.MiLetraRequestObject) (presenciaapi.MiLetraResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.TodoElPersonal...)
	if err != nil {
		return nil, err
	}
	t, err := a.s.Letra(ctx, ses.UserID)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"tamano": t}), nil
}

// CambiarMiLetra la guarda para esa persona: le sigue en cualquier aparato.
func (a *API) CambiarMiLetra(ctx context.Context, r presenciaapi.CambiarMiLetraRequestObject) (presenciaapi.CambiarMiLetraResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.TodoElPersonal...)
	if err != nil {
		return nil, err
	}
	if err := a.s.CambiarLetra(ctx, ses.UserID, string(r.Body.Tamano)); err != nil {
		return nil, err
	}
	return ok(map[string]string{"tamano": string(r.Body.Tamano)}), nil
}
