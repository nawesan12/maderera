package pagos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mjbj/internal/zodjs"
)

// Config son las credenciales de Mercado Pago (lib/pagos/config.ts). Viven
// solo en el entorno: un access token de producción mueve plata.
type Config struct {
	AccessToken   string `env:"MP_ACCESS_TOKEN"`
	WebhookSecret string `env:"MP_WEBHOOK_SECRET"`
	// Proveedor=demo fuerza el de demostración.
	Proveedor string `env:"PAGOS_PROVIDER"`
	// API es la base de la API de Mercado Pago: cambia solo en las pruebas
	// (un simulador).
	API          string `env:"MP_API_URL" envDefault:"https://api.mercadopago.com"`
	Sitio        string `env:"APP_URL"`
	SitioPublico string `env:"NEXT_PUBLIC_APP_URL"`

	// El OAuth con la aplicación «MJBJ Plataforma» (conexion.go): la
	// maderera conecta su cuenta desde /admin/pagos y el token se guarda
	// cifrado con ClaveCifrado.
	ClienteID      string `env:"MP_CLIENT_ID"`
	ClienteSecreto string `env:"MP_CLIENT_SECRET"`
	ClaveCifrado   string `env:"MP_CLAVE_CIFRADO"`
	// OAuthDePrueba pide tokens de prueba (TEST-…) al conectar.
	OAuthDePrueba bool   `env:"MP_OAUTH_PRUEBA"`
	AuthURL       string `env:"MP_AUTH_URL" envDefault:"https://auth.mercadopago.com.ar"`

	// VencenHoras es el plazo de un pedido de la tienda sin pagar (el mismo
	// PEDIDOS_VENCEN_HORAS del worker, pedidos.ConfigVencimiento): el link
	// de Mercado Pago vence con el pedido.
	VencenHoras int `env:"PEDIDOS_VENCEN_HORAS" envDefault:"48"`

	conexion *Conexion
}

// ConConexion devuelve la configuración que cobra también con la cuenta
// conectada por OAuth.
func (c Config) ConConexion(cx *Conexion) Config {
	c.conexion = cx
	return c
}

// Conexion es la cuenta conectada por OAuth, o nil.
func (c Config) Conexion() *Conexion { return c.conexion }

// OAuthConfigurado: hay aplicación y clave para guardar el token.
func (c Config) OAuthConfigurado() bool {
	return c.ClienteID != "" && c.ClienteSecreto != "" && c.conexion != nil
}

// URLVuelta es la redirección registrada en la aplicación de Mercado Pago.
func (c Config) URLVuelta() string { return c.URLBase() + "/api/v1/admin/mercadopago/vuelta" }

// token es con qué se cobra: MP_ACCESS_TOKEN si está puesto (manda sobre la
// cuenta conectada), si no el de la cuenta conectada mientras no venza.
func (c Config) token() string {
	if c.AccessToken != "" {
		return c.AccessToken
	}
	if cu := c.conexion.Vigente(context.Background()); cu != nil && cu.Vence.After(time.Now()) {
		return cu.Token
	}
	return ""
}

// URLBase es urlBase() del TS: la base pública del sitio, para los retornos.
func (c Config) URLBase() string {
	u := c.Sitio
	if u == "" {
		u = c.SitioPublico
	}
	if u == "" {
		u = "http://localhost:3000"
	}
	return strings.TrimSuffix(u, "/")
}

// URLWebhook es a dónde avisa Mercado Pago: la dirección de siempre.
func (c Config) URLWebhook() string { return c.URLBase() + "/api/pagos/webhook" }

// Preferencia es el checkout abierto.
type Preferencia struct {
	ID  string
	URL string
}

// Proveedor es con qué se cobra (lib/pagos/tipos.ts).
type Proveedor interface {
	Nombre() string // mercado_pago | demo
	Real() bool
	CrearPreferencia(ctx context.Context, s SolicitudPreferencia) (Preferencia, error)
	ConsultarPago(ctx context.Context, id string) (*PagoRemoto, error)
	InterpretarAviso(cuerpo any, query url.Values) *AvisoEntrante
}

// ModoDemo: el proveedor de demostración, que aprueba un cobro con un botón,
// **solo con PAGOS_PROVIDER=demo puesto a propósito** (desarrollo, los E2E).
// Antes bastaba con que faltara el token, y un servidor sin credenciales le
// dejaba a cualquiera aprobar su propio pago desde /pago-demo.
func (c Config) ModoDemo() bool { return c.Proveedor == "demo" }

// Elegir es proveedorPagos(): el demo si se pidió, Mercado Pago si hay token
// **y secreto del webhook**, y nil si no hay con qué cobrar (el pago online
// está apagado).
//
// Sin el secreto, FirmaValida da falso y cada aviso se descarta: se cobraba
// y no se acreditaba nunca (revisión del comité, hallazgo 38). Así no se abre
// ningún checkout nuevo; lo que ya quedó pendiente se rescata con
// «Reconsultar», que va por PorNombre y solo necesita el token.
func (c Config) Elegir() Proveedor {
	if c.ModoDemo() {
		return demo{c}
	}
	if t := c.token(); t != "" && c.WebhookSecret != "" {
		return &mercadoPago{c, t, &http.Client{Timeout: 20 * time.Second}}
	}
	return nil
}

// Estados de Mercado Pago para el panel.
const (
	MercadoPagoEncendido  = "encendido"
	MercadoPagoSinSecreto = "sin_secreto"
	MercadoPagoApagado    = "apagado"
	MercadoPagoDemo       = "demo"
)

// EstadoMercadoPago dice si el checkout de Mercado Pago está abierto y, si
// no, por qué: sin token, o con token y sin el secreto del webhook.
func (c Config) EstadoMercadoPago() string {
	if c.ModoDemo() {
		return MercadoPagoDemo
	}
	t := c.token()
	switch {
	case t != "" && c.WebhookSecret != "":
		return MercadoPagoEncendido
	case t != "":
		return MercadoPagoSinSecreto
	}
	return MercadoPagoApagado
}

// PorNombre es proveedorPorNombre: nil si ese proveedor no está encendido.
func (c Config) PorNombre(nombre string) Proveedor {
	switch nombre {
	case "demo":
		if c.ModoDemo() {
			return demo{c}
		}
	case "mercado_pago":
		if t := c.token(); t != "" {
			return &mercadoPago{c, t, &http.Client{Timeout: 20 * time.Second}}
		}
	}
	return nil
}

// --- el de demostración ---

type demo struct{ c Config }

func (demo) Nombre() string { return "demo" }
func (demo) Real() bool     { return false }
func (d demo) CrearPreferencia(_ context.Context, s SolicitudPreferencia) (Preferencia, error) {
	return Preferencia{ID: "pref-demo-" + s.Referencia, URL: d.c.URLBase() + "/pago-demo/" + s.Referencia}, nil
}
func (demo) ConsultarPago(_ context.Context, id string) (*PagoRemoto, error) {
	return ConsultarDemo(id), nil
}
func (demo) InterpretarAviso(cuerpo any, _ url.Values) *AvisoEntrante {
	return InterpretarAvisoDemo(cuerpo)
}

// --- Mercado Pago por HTTP, sin SDK ---

type mercadoPago struct {
	c     Config
	token string
	cli   *http.Client
}

func (*mercadoPago) Nombre() string { return "mercado_pago" }
func (*mercadoPago) Real() bool     { return true }

func (m *mercadoPago) pedir(ctx context.Context, metodo, ruta string, cuerpo any, idempotencia string) ([]byte, error) {
	var b io.Reader
	if cuerpo != nil {
		j, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, err
		}
		b = bytes.NewReader(j)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, strings.TrimSuffix(m.c.API, "/")+ruta, b)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.token)
	req.Header.Set("Content-Type", "application/json")
	// Si la red corta después de que Mercado Pago creó la preferencia, el
	// reintento devuelve la misma.
	if idempotencia != "" {
		req.Header.Set("X-Idempotency-Key", idempotencia)
	}
	res, err := m.cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	texto, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		// Con la cuenta conectada, un 401 es el permiso vencido o revocado:
		// queda anotado para el inicio (casos de la cuarta tanda, 74).
		if m.c.AccessToken == "" && esRechazoDePermiso(res.StatusCode, "") {
			m.c.conexion.anotarRechazo(ctx, "Mercado Pago rechazó el permiso de la cuenta conectada.")
		}
		corto := []rune(string(texto))
		if len(corto) > 400 {
			corto = corto[:400]
		}
		return nil, fmt.Errorf("Mercado Pago respondió %d: %s", res.StatusCode, string(corto))
	}
	return texto, nil
}

func (m *mercadoPago) CrearPreferencia(ctx context.Context, s SolicitudPreferencia) (Preferencia, error) {
	b, err := m.pedir(ctx, http.MethodPost, "/checkout/preferences", ArmarPreferencia(s), "pref-"+s.Referencia)
	if err != nil {
		return Preferencia{}, err
	}
	var r struct {
		ID               any     `json:"id"`
		InitPoint        string  `json:"init_point"`
		SandboxInitPoint *string `json:"sandbox_init_point"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return Preferencia{}, err
	}
	// Con credenciales de prueba, init_point no acepta las tarjetas de prueba.
	u := r.InitPoint
	if strings.HasPrefix(m.token, "TEST-") && r.SandboxInitPoint != nil {
		u = *r.SandboxInitPoint
	}
	return Preferencia{ID: zodjs.TextoJS(r.ID), URL: u}, nil
}

func (m *mercadoPago) ConsultarPago(ctx context.Context, id string) (*PagoRemoto, error) {
	b, err := m.pedir(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(id), nil, "")
	if err != nil {
		return nil, err
	}
	return PagoDeMercadoPago(b), nil
}

func (*mercadoPago) InterpretarAviso(cuerpo any, query url.Values) *AvisoEntrante {
	return InterpretarAvisoMP(cuerpo, query)
}

// BuscarPorReferencia busca en Mercado Pago el pago de un cobro nuestro (la
// external_reference es el id de payments): el aprobado si hay uno, si no el
// último. Nil si la persona no llegó a pagar. Lo usa «Reconsultar» cuando el
// aviso no llegó y no hay id de Mercado Pago que consultar.
func (m *mercadoPago) BuscarPorReferencia(ctx context.Context, ref string) (*PagoRemoto, error) {
	b, err := m.pedir(ctx, http.MethodGet, "/v1/payments/search?sort=date_created&criteria=desc&external_reference="+url.QueryEscape(ref), nil, "")
	if err != nil {
		return nil, err
	}
	var r struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var primero *PagoRemoto
	for _, crudo := range r.Results {
		p := PagoDeMercadoPago(crudo)
		if p == nil || p.Referencia == nil || *p.Referencia != ref {
			continue
		}
		if p.Estado == Aprobado {
			return p, nil
		}
		if primero == nil {
			primero = p
		}
	}
	return primero, nil
}

// buscador es el proveedor que sabe buscar un pago por nuestra referencia.
type buscador interface {
	BuscarPorReferencia(ctx context.Context, ref string) (*PagoRemoto, error)
}
