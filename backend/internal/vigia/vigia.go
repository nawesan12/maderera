// Package vigia revisa lo que falla por fuera del código (casos de operación
// y fallas, docs/casos-de-operacion-y-fallas.md): el token de WhatsApp, el
// correo, ARCA, Mercado Pago, los respaldos, el disco, la cola, la base, el
// certificado del sitio, el dominio, whisper y el reloj.
//
// El 22/12/2026 el token de Meta venció y el bot dejó de contestar: nadie se
// enteró hasta correr `mjbj whatsapp prueba` a mano. Ahora el worker corre
// los chequeos cada pocos minutos, guarda cómo está cada servicio
// (servicios_del_sistema, lo que muestra /admin/sistema) y, ante una falla,
// manda UN aviso —al teléfono del admin y por correo a los admins y a quien
// mantiene el sistema— con qué pasó y qué hacer. No lo repite en cada
// vuelta: uno por condición (la Llave), un recordatorio por día si la falla
// sigue, y uno de «volvió a andar» cuando se arregla.
package vigia

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Estado es cómo está un servicio.
type Estado string

const (
	// Bien: anda.
	Bien Estado = "bien"
	// Atencion: anda, pero algo va a pasar si nadie hace nada (el token que
	// vence en dos días, el disco al 85 %).
	Atencion Estado = "atencion"
	// Falla: no anda.
	Falla Estado = "falla"
	// Apagado: no está configurado o es de prueba; no se avisa.
	Apagado Estado = "apagado"
)

// Recordatorio es cada cuánto se vuelve a avisar una falla que sigue.
const Recordatorio = 24 * time.Hour

// Resultado es lo que encontró un chequeo.
type Resultado struct {
	Estado Estado
	// Titulo es lo que pasa, dicho para la dueña: «El bot de WhatsApp no
	// contesta». Es el título del aviso.
	Titulo string
	// Detalle es el porqué: «El token de Meta venció o lo revocaron.»
	Detalle string
	// QueHacer: «Hay que generar uno nuevo…».
	QueHacer string
	// Href es a dónde lleva el aviso en el panel.
	Href string
	// Llave identifica la condición: un aviso por llave. Vacía, el estado y
	// el título.
	Llave string
	// SinAviso: se muestra en la tarjeta pero no se avisa (ya lo avisa otra
	// tarea, o no hay nada urgente que hacer).
	SinAviso bool
}

// Chequeo es un servicio y cómo se revisa.
type Chequeo struct {
	Clave  string
	Nombre string
	// Cada cuánto se revisa (5 minutos si es cero).
	Cada time.Duration
	// Confirmar: cuántas vueltas seguidas en falla antes de avisar, para que
	// un corte de un minuto no despierte a nadie (1 si es cero).
	Confirmar int
	// Revisar devuelve un error solo si no pudo revisar (la base no
	// contestó): entonces no cambia nada.
	Revisar func(ctx context.Context) (Resultado, error)
}

func (c Chequeo) cada() time.Duration {
	if c.Cada <= 0 {
		return 5 * time.Minute
	}
	return c.Cada
}

// Fila es lo guardado de un servicio.
type Fila struct {
	Clave         string     `json:"clave"`
	Nombre        string     `json:"nombre"`
	Estado        Estado     `json:"estado"`
	Titulo        string     `json:"titulo"`
	Detalle       string     `json:"detalle"`
	QueHacer      string     `json:"queHacer"`
	Href          string     `json:"href"`
	Llave         string     `json:"-"`
	Seguidas      int        `json:"-"`
	Desde         time.Time  `json:"desde"`
	UltimoBienAt  *time.Time `json:"ultimoBienAt"`
	ChequeadoAt   time.Time  `json:"chequeadoAt"`
	AvisadoLlave  *string    `json:"-"`
	AvisadoEstado *string    `json:"-"`
	AvisadoAt     *time.Time `json:"avisadoAt"`
}

// Aviso es lo que se manda.
type Aviso struct {
	Clave  string
	Nombre string
	// Volvio: es el aviso de «volvió a andar».
	Volvio bool
	Estado Estado
	Titulo string
	// Parrafos van en el correo; el primero y el segundo, juntos, en el
	// teléfono.
	Parrafos []string
	Href     string
}

// Cuerpo es el texto corto del teléfono.
func (a Aviso) Cuerpo() string {
	n := len(a.Parrafos)
	if n > 2 {
		n = 2
	}
	return cortar(strings.Join(a.Parrafos[:n], " "), 220)
}

// Notificador manda los avisos (push y correo en el worker, uno de mentira
// en las pruebas).
type Notificador interface {
	Notificar(ctx context.Context, a Aviso)
}

// llaveDe es la condición del resultado.
func llaveDe(r Resultado) string {
	if r.Llave != "" {
		return string(r.Estado) + ":" + r.Llave
	}
	return string(r.Estado) + ":" + r.Titulo
}

// Decidir arma la fila nueva a partir de la anterior (nil si es la primera
// vez) y dice si hay que avisar. No toca la base: es la regla de no repetir.
func Decidir(prev *Fila, ch Chequeo, r Resultado, ahora time.Time) (Fila, *Aviso) {
	f := Fila{Clave: ch.Clave, Nombre: ch.Nombre, Estado: r.Estado, Titulo: r.Titulo, Detalle: r.Detalle, QueHacer: r.QueHacer,
		Href: r.Href, Llave: llaveDe(r), Seguidas: 1, Desde: ahora, ChequeadoAt: ahora}
	if prev != nil {
		if prev.Estado == r.Estado {
			f.Seguidas, f.Desde = prev.Seguidas+1, prev.Desde
		}
		f.UltimoBienAt = prev.UltimoBienAt
		f.AvisadoLlave, f.AvisadoEstado, f.AvisadoAt = prev.AvisadoLlave, prev.AvisadoEstado, prev.AvisadoAt
	}
	limpiar := func() { f.AvisadoLlave, f.AvisadoEstado, f.AvisadoAt = nil, nil, nil }
	switch r.Estado {
	case Bien:
		f.UltimoBienAt = &ahora
		if f.AvisadoEstado != nil && *f.AvisadoEstado == string(Falla) && f.AvisadoAt != nil {
			desde := *f.AvisadoAt
			if prev != nil && prev.Estado == Falla {
				desde = prev.Desde
			}
			limpiar()
			return f, avisoVolvio(ch, desde)
		}
		limpiar()
		return f, nil
	case Apagado:
		limpiar()
		return f, nil
	}
	if r.SinAviso {
		return f, nil
	}
	confirmar := ch.Confirmar
	if confirmar < 1 || r.Estado == Atencion {
		confirmar = 1
	}
	if f.Seguidas < confirmar {
		return f, nil
	}
	nueva := f.AvisadoLlave == nil || *f.AvisadoLlave != f.Llave
	recordar := r.Estado == Falla && f.AvisadoAt != nil && ahora.Sub(*f.AvisadoAt) >= Recordatorio
	if !nueva && !recordar {
		return f, nil
	}
	llave, estado := f.Llave, string(r.Estado)
	f.AvisadoLlave, f.AvisadoEstado, f.AvisadoAt = &llave, &estado, &ahora
	return f, avisoDe(ch, r, recordar && !nueva)
}

func avisoDe(ch Chequeo, r Resultado, recordatorio bool) *Aviso {
	titulo := r.Titulo
	if titulo == "" {
		titulo = ch.Nombre + " no anda"
	}
	var ps []string
	for _, p := range []string{r.Detalle, r.QueHacer} {
		if strings.TrimSpace(p) != "" {
			ps = append(ps, p)
		}
	}
	if recordatorio {
		ps = append([]string{"Sigue igual desde ayer."}, ps...)
	} else if r.Estado == Falla {
		ps = append(ps, "Este aviso no se repite: si mañana sigue igual, llega otro. Cuando se arregle, llega uno que lo dice.")
	}
	href := r.Href
	if href == "" {
		href = "/admin/sistema"
	}
	return &Aviso{Clave: ch.Clave, Nombre: ch.Nombre, Estado: r.Estado, Titulo: titulo, Parrafos: ps, Href: href}
}

func avisoVolvio(ch Chequeo, desde time.Time) *Aviso {
	return &Aviso{Clave: ch.Clave, Nombre: ch.Nombre, Volvio: true, Estado: Bien, Titulo: ch.Nombre + " volvió a andar",
		Parrafos: []string{"Estaba con problemas desde el " + DiaYHora(desde) + ". Ya no hay que hacer nada."}, Href: "/admin/sistema"}
}

// Vigia corre los chequeos y guarda lo que vio.
type Vigia struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	notif Notificador
	ahora func() time.Time
	// Plazo de cada chequeo.
	Plazo time.Duration
}

// Nuevo arma la vigía.
func Nuevo(pool *pgxpool.Pool, notif Notificador, log *slog.Logger) *Vigia {
	return &Vigia{pool: pool, log: log, notif: notif, ahora: time.Now, Plazo: 90 * time.Second}
}

// ConReloj cambia la hora (pruebas).
func (v *Vigia) ConReloj(f func() time.Time) *Vigia { v.ahora = f; return v }

// Corrida es lo que hizo una vuelta.
type Corrida struct {
	Revisados int
	Avisos    []Aviso
}

// Correr revisa los chequeos a los que les toca, guarda y avisa.
func (v *Vigia) Correr(ctx context.Context, chequeos []Chequeo) (Corrida, error) {
	var out Corrida
	filas, err := v.Filas(ctx)
	if err != nil {
		return out, err
	}
	previas := map[string]*Fila{}
	for i := range filas {
		previas[filas[i].Clave] = &filas[i]
	}
	for _, ch := range chequeos {
		if ctx.Err() != nil {
			return out, nil
		}
		prev := previas[ch.Clave]
		ahora := v.ahora()
		// Un poco de holgura: la vuelta del worker no cae justo.
		if prev != nil && ahora.Sub(prev.ChequeadoAt) < ch.cada()-30*time.Second {
			continue
		}
		cctx, cancelar := context.WithTimeout(ctx, v.Plazo)
		r, err := revisar(cctx, ch)
		cancelar()
		if err != nil {
			v.log.Warn("vigía: no se pudo revisar", "servicio", ch.Clave, "error", err)
			continue
		}
		f, aviso := Decidir(prev, ch, r, ahora)
		if err := v.guardar(ctx, f); err != nil {
			return out, err
		}
		out.Revisados++
		if aviso != nil {
			v.log.Info("vigía: aviso", "servicio", ch.Clave, "titulo", aviso.Titulo, "volvio", aviso.Volvio)
			out.Avisos = append(out.Avisos, *aviso)
			if v.notif != nil {
				v.notif.Notificar(ctx, *aviso)
			}
		}
	}
	return out, nil
}

// revisar corre un chequeo sin que un pánico tire abajo al worker.
func revisar(ctx context.Context, ch Chequeo) (r Resultado, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New("el chequeo se cayó")
		}
	}()
	return ch.Revisar(ctx)
}

func (v *Vigia) guardar(ctx context.Context, f Fila) error {
	_, err := v.pool.Exec(ctx, `
		INSERT INTO servicios_del_sistema (clave, nombre, estado, titulo, detalle, que_hacer, href, llave, seguidas, desde,
		  ultimo_bien_at, chequeado_at, avisado_llave, avisado_estado, avisado_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (clave) DO UPDATE SET nombre = excluded.nombre, estado = excluded.estado, titulo = excluded.titulo,
		  detalle = excluded.detalle, que_hacer = excluded.que_hacer, href = excluded.href, llave = excluded.llave,
		  seguidas = excluded.seguidas, desde = excluded.desde, ultimo_bien_at = excluded.ultimo_bien_at,
		  chequeado_at = excluded.chequeado_at, avisado_llave = excluded.avisado_llave,
		  avisado_estado = excluded.avisado_estado, avisado_at = excluded.avisado_at`,
		f.Clave, f.Nombre, string(f.Estado), f.Titulo, f.Detalle, f.QueHacer, f.Href, f.Llave, f.Seguidas, f.Desde,
		f.UltimoBienAt, f.ChequeadoAt, f.AvisadoLlave, f.AvisadoEstado, f.AvisadoAt)
	return err
}

// Filas es lo guardado de todos los servicios, en el orden de Orden.
func (v *Vigia) Filas(ctx context.Context) ([]Fila, error) { return Leer(ctx, v.pool) }

// Orden es el de las tarjetas de /admin/sistema: primero lo que toca a los
// clientes.
var Orden = []string{"whatsapp", "correo", "arca", "mercadopago", "respaldos", "disco", "cola", "base", "https", "dominio",
	"whisper", "reloj", "despliegue"}

// Leer es lo guardado, para la pantalla (reportes) y el inicio.
func Leer(ctx context.Context, pool *pgxpool.Pool) ([]Fila, error) {
	rs, err := pool.Query(ctx, `
		SELECT clave, nombre, estado, titulo, detalle, que_hacer, href, llave, seguidas, desde, ultimo_bien_at, chequeado_at,
		  avisado_llave, avisado_estado, avisado_at
		FROM servicios_del_sistema ORDER BY array_position($1::text[], clave), clave`, Orden)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rs, func(r pgx.CollectableRow) (Fila, error) {
		var f Fila
		var estado string
		err := r.Scan(&f.Clave, &f.Nombre, &estado, &f.Titulo, &f.Detalle, &f.QueHacer, &f.Href, &f.Llave, &f.Seguidas, &f.Desde,
			&f.UltimoBienAt, &f.ChequeadoAt, &f.AvisadoLlave, &f.AvisadoEstado, &f.AvisadoAt)
		f.Estado = Estado(estado)
		return f, err
	})
}

var horaAR = time.FixedZone("ART", -3*3600)

// DiaYHora: «22/12 a las 09:15», en hora de Argentina.
func DiaYHora(t time.Time) string {
	l := t.In(horaAR)
	return l.Format("02/01") + " a las " + l.Format("15:04")
}

// Dia: «22/12/2026».
func Dia(t time.Time) string { return t.In(horaAR).Format("02/01/2006") }

func cortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
