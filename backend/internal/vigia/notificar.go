package vigia

import (
	"context"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// Avisador es el Notificador del worker: el aviso al teléfono de los admins
// y el correo a los admins y a quien mantiene el sistema (AVISOS_SISTEMA).
type Avisador struct {
	Pool  *pgxpool.Pool
	Push  *push.Avisador
	Envio *avisos.Servicio
	// Sitio es la URL pública, para los enlaces del correo.
	Sitio string
	// Extra son los correos de quien mantiene el sistema.
	Extra []string
	// AvisarAdmins: el push y el correo también van a los admins (la
	// dueña). Apagado hasta entregar el sistema (22/12/2026): mientras se
	// prueba —el número de WhatsApp de prueba, Mercado Pago sin conectar—
	// los avisos son para quien mantiene el sistema y quedan en
	// /admin/sistema; a la clienta no le llega nada de lo que estamos
	// probando nosotros.
	AvisarAdmins bool
	Log          *slog.Logger
}

// Config es a quién más le llega el correo de los avisos del sistema.
type Config struct {
	// Correos separados por coma: los de quien mantiene el sistema.
	Correos string `env:"AVISOS_SISTEMA"`
	// AvisarAdmins («si»): los admins (la dueña) también reciben el push y
	// el correo. Se prende al entregar el sistema.
	AvisarAdmins string `env:"VIGIA_AVISAR_ADMINS" envDefault:"no"`
	// RDAP es dónde se pregunta cuándo vence el dominio.
	RDAP string `env:"VIGIA_RDAP" envDefault:"https://rdap.org"`
	// Hora es el servidor de afuera con el que se compara el reloj.
	Hora string `env:"VIGIA_HORA" envDefault:"https://rdap.org/"`
}

// ConAdmins dice si los avisos también van a los admins.
func (c Config) ConAdmins() bool {
	return strings.EqualFold(strings.TrimSpace(c.AvisarAdmins), "si")
}

// Lista son los correos de la configuración, limpios.
func (c Config) Lista() []string {
	var out []string
	for _, p := range strings.Split(c.Correos, ",") {
		if p = strings.TrimSpace(p); strings.Contains(p, "@") {
			out = append(out, p)
		}
	}
	return out
}

// Notificar manda el aviso. Nunca falla para afuera.
func (a *Avisador) Notificar(ctx context.Context, av Aviso) {
	if a.Push != nil && a.AvisarAdmins {
		a.Push.Avisar(ctx, push.Aviso{Titulo: av.Titulo, Cuerpo: av.Cuerpo(), URL: av.Href, Etiqueta: "sistema-" + av.Clave,
			Pantalla: "/admin/sistema", Roles: []sqlc.StaffRole{sqlc.StaffRoleAdmin}})
	}
	// Si lo que se cayó es el correo, el correo no va a salir: queda el
	// teléfono. El de «volvió a andar» sí sale.
	if a.Envio == nil || (av.Clave == "correo" && !av.Volvio) {
		return
	}
	para, err := a.destinatarios(ctx)
	if err != nil {
		a.Log.Error("vigía: los correos de los admins", "error", err)
	}
	html, texto := CorreoDelAviso(a.Sitio, av)
	for _, p := range para {
		a.Envio.Despachar(ctx, avisos.Despacho{Evento: "sistema", Para: p, AsuntoPropio: true,
			Correo: avisos.Correo{Asunto: av.Titulo, HTML: html, Texto: texto}})
	}
}

// CorreoDelAviso es el correo a los admins de algo que se cayó o volvió.
func CorreoDelAviso(sitio string, av Aviso) (html, texto string) {
	return email.Envolver(sitio, email.Opciones{
		Titulo:   av.Titulo,
		Adelanto: av.Cuerpo(),
		Parrafos: append([]string{}, av.Parrafos...),
		CTA:      &email.Enlace{Texto: "Ver el estado del sistema", URL: strings.TrimRight(sitio, "/") + "/admin/sistema"},
	})
}

// destinatarios son los admins activos más los de la configuración, sin
// repetir.
func (a *Avisador) destinatarios(ctx context.Context) ([]string, error) {
	visto := map[string]bool{}
	var out []string
	sumar := func(e string) {
		k := strings.ToLower(strings.TrimSpace(e))
		if k != "" && !visto[k] {
			visto[k] = true
			out = append(out, e)
		}
	}
	var err error
	if a.Pool != nil && a.AvisarAdmins {
		var filas []string
		rs, e := a.Pool.Query(ctx, `
			SELECT DISTINCT u.email FROM "user" u JOIN profiles p ON p.user_id = u.id
			WHERE p.role = 'staff' AND p.staff_role = 'admin' AND p.personal_baja_at IS NULL AND u.email <> ''
			ORDER BY u.email`)
		if e == nil {
			for rs.Next() {
				var s string
				if e = rs.Scan(&s); e != nil {
					break
				}
				filas = append(filas, s)
			}
			rs.Close()
			if e == nil {
				e = rs.Err()
			}
		}
		err = e
		for _, f := range filas {
			sumar(f)
		}
	}
	for _, e := range a.Extra {
		sumar(e)
	}
	return out, err
}
