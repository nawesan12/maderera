package cortes

import (
	"context"
	"strconv"
	"time"

	"mjbj/internal/reglas"
)

// «¿Cuándo sale el corte de Pérez?» (casos de la dueña, 18): la ficha del
// corte y la del pedido decían «En cola» y nada más. LugarEnLaCola dice
// cuántos trabajos tiene adelante en su taller y qué día sale más o menos
// (cómo se cuenta: estimacion.go). Es la única cuenta del día: la ficha, el
// pedido, el taller, el seguimiento del cliente y el PDF la leen de acá, y
// SiEntraAhora la misma para un trabajo que todavía no está en la cola.

// EnLaCola es dónde está un trabajo en la cola de su taller.
type EnLaCola struct {
	// Antes son los trabajos que se cortan primero: los que están en la
	// máquina y los de la cola que van antes (urgentes primero, después por
	// antigüedad, como Listar).
	Antes int `json:"antes"`
	// SaleAprox es el día estimado (AAAA-MM-DD, hora argentina): el trabajo
	// de adelante y el suyo contra lo que corta el taller.
	SaleAprox *string `json:"saleAprox"`
	// Porque dice de dónde sale el día, para el personal.
	Porque string `json:"porque,omitempty"`
}

// enCola es un trabajo de la cola con lo que pesa.
type enCola struct {
	id, estado, sucursal, slug string
	Trabajo
}

// tallerDelCorte es el taller de co: el suyo o, sin sucursal, el de la
// primera activa (la misma regla que Listar).
const tallerDelCorte = `coalesce(co.branch_id, (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1))`

// cargaDelCorte son las placas, las pasadas y las piezas de co.
const cargaDelCorte = `co.placas, co.pasadas,
	(SELECT coalesce(sum(ci.cantidad), 0)::int FROM cutting_items ci WHERE ci.cutting_order_id = co.id)`

// LugarEnLaCola dice dónde está cada corte de `ids` que esté en la cola o
// en la máquina. Los demás no van en el mapa.
func (s *Servicio) LugarEnLaCola(ctx context.Context, ids []string, ahora time.Time) (map[string]EnLaCola, error) {
	out := map[string]EnLaCola{}
	if len(ids) == 0 {
		return out, nil
	}
	cola, err := s.colaActiva(ctx)
	if err != nil {
		return nil, err
	}
	pedidos := map[string]bool{}
	for _, id := range ids {
		pedidos[id] = true
	}
	talleres := map[string]*Taller{}
	for i, t := range cola {
		if !pedidos[t.id] {
			continue
		}
		tal, ok := talleres[t.sucursal]
		if !ok {
			if tal, err = s.TallerDe(ctx, t.sucursal, t.slug, ahora); err != nil {
				return nil, err
			}
			talleres[t.sucursal] = tal
		}
		var c cuenta
		for j, o := range cola {
			if j == i || o.sucursal != t.sucursal || t.estado != "en-cola" {
				continue
			}
			// La cola ya viene en orden: la máquina primero, y el que está
			// en la máquina va por la mitad (ya empezó).
			if o.estado == "en-proceso" {
				c.sumar(o.Trabajo, 0.5)
			} else if j < i {
				c.sumar(o.Trabajo, 1)
			}
		}
		l := EnLaCola{Antes: c.trabajos}
		if t.estado == "en-proceso" {
			c.sumar(t.Trabajo, 0.5)
		} else {
			c.sumar(t.Trabajo, 1)
		}
		tal.decir(&l, c, ahora)
		out[t.id] = l
	}
	return out, nil
}

// SiEntraAhora es el día en que saldría un trabajo que entra ahora a la
// cola de la sucursal (su id o su slug; vacía o desconocida, la primera
// activa, como un corte sin sucursal), detrás de todos los que
// esperan: lo que dicen el mostrador antes de cobrar y la calculadora del
// sitio. Antes son los que ya están en la cola o en la máquina.
func (s *Servicio) SiEntraAhora(ctx context.Context, sucursal string, t Trabajo, ahora time.Time) (EnLaCola, error) {
	var id, slug string
	if err := s.pool.QueryRow(ctx, `
		SELECT coalesce(b.id::text, ''), coalesce(b.slug, '') FROM (SELECT 1) x
		LEFT JOIN branches b ON b.id = coalesce((SELECT id FROM branches WHERE (id::text = $1 OR slug = $1) AND active LIMIT 1),
		                                        (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1))`,
		sucursal).Scan(&id, &slug); err != nil {
		return EnLaCola{}, err
	}
	cola, err := s.colaActiva(ctx)
	if err != nil {
		return EnLaCola{}, err
	}
	tal, err := s.TallerDe(ctx, id, slug, ahora)
	if err != nil {
		return EnLaCola{}, err
	}
	var c cuenta
	for _, o := range cola {
		if o.sucursal != id {
			continue
		}
		if o.estado == "en-proceso" {
			c.sumar(o.Trabajo, 0.5)
		} else {
			c.sumar(o.Trabajo, 1)
		}
	}
	l := EnLaCola{Antes: c.trabajos}
	c.sumar(t, 1)
	tal.decir(&l, c, ahora)
	return l, nil
}

// cuenta es lo que hay hasta un trabajo, él incluido.
type cuenta struct {
	trabajos, placas, pasadas int
	minutos                   float64
}

func (c *cuenta) sumar(t Trabajo, parte float64) {
	c.trabajos++
	c.minutos += parte * t.Minutos()
	c.placas += max(t.Placas, 1)
	c.pasadas += t.pasadasDichas()
}

// pasadasDichas son las pasadas que dice Porque: las del plano o, sin
// ellas, las que supone Minutos.
func (t Trabajo) pasadasDichas() int {
	if t.Pasadas > 0 {
		return t.Pasadas
	}
	return t.Piezas + max(t.Placas, 1)
}

// colaActiva son los cortes en la cola o en la máquina, en el orden en que
// se cortan: la máquina, los urgentes, y después por antigüedad y número
// (como Listar y la pizarra).
func (s *Servicio) colaActiva(ctx context.Context) ([]enCola, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT co.id::text, co.estado::text,
		       coalesce(`+tallerDelCorte+`::text, ''), coalesce((SELECT b.slug FROM branches b WHERE b.id = `+tallerDelCorte+`), ''),
		       `+cargaDelCorte+`
		FROM cutting_orders co WHERE co.estado IN ('en-cola', 'en-proceso')
		ORDER BY (co.estado = 'en-proceso') DESC, co.urgente DESC, co.created_at, `+numeroDelCorte("co")+`, co.id`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []enCola
	for filas.Next() {
		var t enCola
		var placas, pasadas int32
		if err := filas.Scan(&t.id, &t.estado, &t.sucursal, &t.slug, &placas, &pasadas, &t.Piezas); err != nil {
			return nil, err
		}
		t.Placas, t.Pasadas = int(placas), int(pasadas)
		out = append(out, t)
	}
	return out, filas.Err()
}

// Taller es el calendario y el ritmo de una sucursal.
type Taller struct {
	Cal Calendario
	// Ritmo son los minutos de máquina de un día completo.
	Ritmo float64
}

// decir pone el día y el porqué de la cuenta c en l.
func (t *Taller) decir(l *EnLaCola, c cuenta, ahora time.Time) {
	d := DiaEstimado(c.minutos, ahora, t.Cal, t.Ritmo).Format("2006-01-02")
	l.SaleAprox = &d
	l.Porque = porque(c.placas, c.pasadas, c.minutos, t.Ritmo)
}

// TallerDe arma el calendario de la sucursal (su horario publicado y sus
// cierres) y su ritmo: la regla de las horas de corte mezclada con lo
// cortado en las últimas cuatro semanas.
func (s *Servicio) TallerDe(ctx context.Context, sucursal, slug string, ahora time.Time) (*Taller, error) {
	var horario string
	if slug != "" {
		if err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT valor FROM textos_del_sitio WHERE clave = $1), '')`,
			"sucursal."+slug+".horario").Scan(&horario); err != nil {
			return nil, err
		}
	}
	cierres, err := s.cierresDelTaller(ctx, slug, ahora)
	if err != nil {
		return nil, err
	}
	cal := NuevoCalendario(horario, cierres)
	hoy := medianoche(ahora)
	desde := hoy.AddDate(0, 0, -diasDelHistorial)
	filas, err := s.pool.Query(ctx, `
		SELECT co.created_at, co.terminado_at, `+cargaDelCorte+`
		FROM cutting_orders co
		WHERE co.estado <> 'cancelado' AND co.created_at < $2
		  AND ((co.terminado_at IS NULL AND co.estado IN ('en-cola', 'en-proceso')) OR co.terminado_at >= $1)
		  AND `+tallerDelCorte+`::text IS NOT DISTINCT FROM nullif($3, '')`, desde, hoy, sucursal)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var hechos []TrabajoHecho
	for filas.Next() {
		var h TrabajoHecho
		var placas, pasadas int32
		if err := filas.Scan(&h.Entro, &h.Terminado, &placas, &pasadas, &h.Piezas); err != nil {
			return nil, err
		}
		h.Placas, h.Pasadas = int(placas), int(pasadas)
		hechos = append(hechos, h)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	horas := float64(HorasDeCortePorOmision)
	if v, err := reglas.Valor(ctx, s.pool, reglas.HorasDeCorte); err == nil {
		if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 {
			horas = n
		}
	}
	return &Taller{Cal: cal, Ritmo: Ritmo(horas*60, DiasMedidos(hechos, desde, hoy, cal), cal)}, nil
}

// cierresDelTaller son los días que la dueña cargó en Cierres y feriados
// (cierres_del_local, 00752) de la sucursal `slug` o de las dos, con el
// horario reducido (00970), desde el principio de la ventana del ritmo: la
// cola y el seguimiento del cliente decían que salía un día en que nadie
// corta (semana del 2/1/2027), y un día cerrado no mide el ritmo.
func (s *Servicio) cierresDelTaller(ctx context.Context, slug string, ahora time.Time) ([]CierreDelTaller, error) {
	filas, err := s.pool.Query(ctx, `SELECT desde, hasta,
		coalesce(extract(hour from cierra_a)::int * 60 + extract(minute from cierra_a)::int, 0)
		FROM cierres_del_local
		WHERE hasta >= ($1::timestamptz AT TIME ZONE 'America/Argentina/Buenos_Aires')::date - $3::int
		  AND (sucursal IS NULL OR sucursal = '' OR sucursal = $2)`, ahora, slug, diasDelHistorial)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []CierreDelTaller
	for filas.Next() {
		var c CierreDelTaller
		var desde, hasta time.Time
		if err := filas.Scan(&desde, &hasta, &c.CierraA); err != nil {
			return nil, err
		}
		c.Desde = time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, zonaArgentina)
		c.Hasta = time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 0, 0, 0, 0, zonaArgentina)
		out = append(out, c)
	}
	return out, filas.Err()
}

// feriadoFijo son los feriados nacionales de fecha fija: decía «sale el
// viernes 25/12». Los trasladables no se saben de antemano: los carga la
// dueña en Cierres y feriados.
func feriadoFijo(d time.Time) bool {
	switch [2]int{int(d.Month()), d.Day()} {
	case [2]int{1, 1}, [2]int{3, 24}, [2]int{4, 2}, [2]int{5, 1}, [2]int{5, 25}, [2]int{6, 20}, [2]int{7, 9},
		[2]int{12, 8}, [2]int{12, 25}:
		return true
	}
	return false
}

// numeroDelCorte es el número de CRT-12 como entero, para desempatar los
// cortes que nacen en la misma venta (mismo created_at): sin eso la cola
// los mostraba CRT-9, 10, 11, 12 y el día estimado salía por el orden de
// los uuid (CRT-11 después que CRT-12).
func numeroDelCorte(alias string) string {
	return "coalesce(substring(" + alias + ".numero from '[0-9]+$')::int, 0)"
}
