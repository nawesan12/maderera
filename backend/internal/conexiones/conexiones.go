// Package conexiones es lo que vence o se corta (casos de la cuarta tanda,
// N): el estado de cada conexión con afuera en un solo lugar (Mercado Pago,
// WhatsApp, el correo y el certificado de ARCA), los avisos del inicio con
// su «Volver a conectar», el aviso del certificado de ARCA a 30, 7 y 1 días,
// los correos enviados a una dirección con su estado y el reenvío, y la
// exportación completa de los datos.
package conexiones

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/fiscal"
	"mjbj/internal/pagos"
	"mjbj/internal/sqlc"
	"mjbj/internal/whatsapp"
)

// Servicio es lo de este paquete.
type Servicio struct {
	pool    *pgxpool.Pool
	q       *sqlc.Queries
	log     *slog.Logger
	pagos   pagos.Config
	mp      *pagos.Conexion
	wa      whatsapp.Config
	correo  email.Proveedor
	avisos  *avisos.Servicio
	entorno fiscal.Entorno
	// privada es la carpeta privada (CARPETA_PRIVADA): las exportaciones.
	privada string
	ahora   func() time.Time
}

// Opciones arma el servicio.
type Opciones struct {
	Pool     *pgxpool.Pool
	Log      *slog.Logger
	Pagos    pagos.Config
	MP       *pagos.Conexion
	WhatsApp whatsapp.Config
	Correo   email.Proveedor
	Avisos   *avisos.Servicio
	Entorno  fiscal.Entorno
	Privada  string
}

// Nuevo arma el servicio.
func Nuevo(o Opciones) *Servicio {
	if o.Entorno == nil {
		o.Entorno = fiscal.DelProceso
	}
	return &Servicio{pool: o.Pool, q: sqlc.New(o.Pool), log: o.Log, pagos: o.Pagos, mp: o.MP, wa: o.WhatsApp, correo: o.Correo,
		avisos: o.Avisos, entorno: o.Entorno, privada: o.Privada, ahora: time.Now}
}

// Estados de una conexión.
const (
	Conectada    = "conectada"
	Desconectada = "desconectada"
	PorVencer    = "por_vencer"
	SinConectar  = "sin_conectar"
	DePrueba     = "de_prueba"
)

// Accion es el botón de una conexión: dice a dónde lleva.
type Accion struct {
	Texto string `json:"texto"`
	Href  string `json:"href"`
}

// Conexion es una conexión con afuera y cómo está.
type Conexion struct {
	Clave   string  `json:"clave"`
	Nombre  string  `json:"nombre"`
	Estado  string  `json:"estado"`
	Detalle string  `json:"detalle"`
	Accion  *Accion `json:"accion"`
	// Aviso es la línea del inicio cuando hay que hacer algo; vacía si no.
	Aviso string `json:"aviso"`
}

// RutaConectarMP empieza el OAuth de Mercado Pago (pagos/conexion_http.go).
const RutaConectarMP = "/api/v1/admin/mercadopago/conectar"

// GuiaCertificado es la página del manual para renovar el certificado.
const GuiaCertificado = "/admin/ayuda/renovar-certificado-arca"

var fechaAR = time.FixedZone("ART", -3*3600)

func dia(t time.Time) string { return t.In(fechaAR).Format("02/01/2006") }

// Estado es el de todas las conexiones, en el orden en que se muestran.
func (s *Servicio) Estado(ctx context.Context) ([]Conexion, error) {
	mp, err := s.mercadoPago(ctx)
	if err != nil {
		return nil, err
	}
	wa, err := s.whatsapp(ctx)
	if err != nil {
		return nil, err
	}
	correo, err := s.correoSaliente(ctx)
	if err != nil {
		return nil, err
	}
	return []Conexion{mp, wa, correo, s.arca()}, nil
}

// Avisos son las conexiones que piden algo: las del inicio.
func (s *Servicio) Avisos(ctx context.Context) ([]Conexion, error) {
	todas, err := s.Estado(ctx)
	if err != nil {
		return nil, err
	}
	out := []Conexion{}
	for _, c := range todas {
		if c.Aviso != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

// MercadoPago y Arca son las conexiones de a una: las revisa la vigía del
// worker (internal/vigia) para avisar cuando se cortan.
func (s *Servicio) MercadoPago(ctx context.Context) (Conexion, error) { return s.mercadoPago(ctx) }

// Arca es el certificado de ARCA.
func (s *Servicio) Arca() Conexion { return s.arca() }

func (s *Servicio) mercadoPago(ctx context.Context) (Conexion, error) {
	c := Conexion{Clave: "mercadopago", Nombre: "Mercado Pago"}
	conectar := &Accion{Texto: "Conectar Mercado Pago", Href: RutaConectarMP}
	if s.pagos.ModoDemo() {
		c.Estado, c.Detalle = DePrueba, "Los cobros en línea son de prueba: no entra plata."
		return c, nil
	}
	if s.pagos.AccessToken != "" {
		c.Estado, c.Detalle = Conectada, "Cobra con la cuenta configurada en el servidor."
		return c, nil
	}
	cu := s.mp.Vigente(ctx)
	if cu == nil {
		c.Estado, c.Detalle = SinConectar, "No hay una cuenta conectada: los clientes no pueden pagar en línea."
		if s.pagos.OAuthConfigurado() {
			c.Accion = conectar
		}
		return c, nil
	}
	cuenta := cu.Cuenta
	if cuenta == "" {
		cuenta = "Usuario " + cu.UserID
	}
	rechazo, err := s.mp.UltimoRechazo(ctx)
	if err != nil {
		return c, err
	}
	volver := &Accion{Texto: "Volver a conectar", Href: RutaConectarMP}
	switch {
	case rechazo != nil:
		c.Estado, c.Detalle, c.Accion = Desconectada, rechazo.Motivo+" Desde el "+dia(rechazo.Desde)+".", volver
		c.Aviso = "Mercado Pago está desconectado"
	case !cu.Vence.After(s.ahora()):
		c.Estado, c.Detalle, c.Accion = Desconectada, "El permiso de "+cuenta+" venció el "+dia(cu.Vence)+".", volver
		c.Aviso = "Mercado Pago está desconectado"
	case cu.Vence.Sub(s.ahora()) < 15*24*time.Hour:
		// Se renueva solo 60 días antes: si faltan 15, la renovación viene
		// fallando.
		c.Estado, c.Detalle, c.Accion = PorVencer, "El permiso de "+cuenta+" vence el "+dia(cu.Vence)+" y no se pudo renovar solo.", volver
		c.Aviso = "Mercado Pago se desconecta el " + dia(cu.Vence)
	default:
		c.Estado, c.Detalle = Conectada, "Cobra con "+cuenta+"."
	}
	return c, nil
}

func (s *Servicio) whatsapp(ctx context.Context) (Conexion, error) {
	c := Conexion{Clave: "whatsapp", Nombre: "WhatsApp"}
	ver := &Accion{Texto: "Revisar la conexión de WhatsApp", Href: "/admin/whatsapp/configuracion"}
	if !s.wa.HayCloud() || s.wa.Proveedor == "demo" {
		c.Estado, c.Detalle, c.Accion = DePrueba, "Los mensajes no salen a WhatsApp: falta conectar el número.", ver
		return c, nil
	}
	// El último error de token (190) sin un mensaje que haya salido después,
	// o el último diagnóstico con el token rechazado.
	var tokenCaido bool
	var desde *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT m.created_at FROM whatsapp_mensajes m
		WHERE m.direccion = 'saliente' AND m.estado = 'fallido' AND m.error_codigo = 190
		  AND m.created_at > now() - interval '7 days'
		  AND NOT EXISTS (SELECT 1 FROM whatsapp_mensajes o WHERE o.direccion = 'saliente'
		                  AND o.estado IN ('enviado', 'entregado', 'leido') AND o.created_at > m.created_at)
		ORDER BY m.created_at DESC LIMIT 1`).Scan(&desde)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	tokenCaido = desde != nil
	if !tokenCaido {
		var punto *string
		err := s.pool.QueryRow(ctx, `
			SELECT p->>'detalle' FROM whatsapp_sesion, jsonb_array_elements(diagnostico->'puntos') p
			WHERE p->>'clave' = 'token' AND p->>'estado' = 'error' AND diagnostico_at > now() - interval '2 days'
			LIMIT 1`).Scan(&punto)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return c, err
		}
		tokenCaido = punto != nil
	}
	if tokenCaido {
		c.Estado, c.Accion = Desconectada, &Accion{Texto: "Volver a conectar", Href: "/admin/whatsapp/configuracion"}
		c.Detalle = "Meta no acepta el permiso del número: los mensajes no salen."
		c.Aviso = "WhatsApp está desconectado"
		return c, nil
	}
	c.Estado, c.Detalle = Conectada, "Los mensajes salen por el número de la maderera."
	return c, nil
}

func (s *Servicio) correoSaliente(ctx context.Context) (Conexion, error) {
	c := Conexion{Clave: "correo", Nombre: "Correo"}
	if s.correo == nil || !s.correo.Real() {
		c.Estado, c.Detalle = DePrueba, "Los correos se arman y quedan anotados, pero no salen."
		return c, nil
	}
	// Tres rechazos que no son de una dirección (el servidor caído, la
	// clave cambiada) sin uno bueno después: el correo no está saliendo.
	var fallas int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM notifications_log f
		WHERE f.canal = 'email' AND f.estado = 'fallida' AND f.rebotado_at IS NULL AND f.created_at > now() - interval '1 day'
		  AND NOT EXISTS (SELECT 1 FROM notifications_log o WHERE o.canal = 'email' AND o.estado = 'enviada' AND o.created_at > f.created_at)`).Scan(&fallas)
	if err != nil {
		return c, err
	}
	if fallas >= 3 {
		c.Estado, c.Accion = Desconectada, &Accion{Texto: "Ver los correos que no salieron", Href: "/admin/correos"}
		c.Detalle = strconv.Itoa(fallas) + " correos no salieron en el último día."
		c.Aviso = "Los correos no están saliendo"
		return c, nil
	}
	c.Estado, c.Detalle = Conectada, "Los correos salen por el correo de la maderera."
	return c, nil
}

func (s *Servicio) arca() Conexion {
	c := Conexion{Clave: "arca", Nombre: "Certificado de ARCA"}
	guia := &Accion{Texto: "Cómo renovarlo", Href: GuiaCertificado}
	vence, err := s.entorno.VenceElCertificado()
	switch {
	case err != nil:
		c.Estado, c.Detalle, c.Accion = Desconectada, err.Error(), guia
		c.Aviso = "El certificado de ARCA no se puede leer"
		return c
	case vence == nil:
		c.Estado, c.Detalle = SinConectar, "Todavía no hay certificado: las facturas salen con el comprobante interno."
		c.Accion = &Accion{Texto: "Ver qué falta", Href: "/admin/arca/configuracion"}
		return c
	}
	d := fiscal.DiasParaVencer(*vence, s.ahora())
	switch {
	case d <= 0:
		c.Estado, c.Detalle, c.Accion = Desconectada, "Venció el "+dia(*vence)+": ARCA no autoriza facturas.", guia
		c.Aviso = "El certificado de ARCA venció"
	case d <= 30:
		c.Estado, c.Detalle, c.Accion = PorVencer, "Vence el "+dia(*vence)+".", guia
		c.Aviso = "El certificado de ARCA vence en " + plural(d, "día", "días")
	default:
		c.Estado, c.Detalle = Conectada, "Vale hasta el "+dia(*vence)+"."
	}
	return c
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return strconv.Itoa(n) + " " + varios
}
