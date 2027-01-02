package cortes

import (
	"context"
	"math"
	"time"
)

// «¿Cuándo sale el corte de Pérez?» (casos de la dueña, 18): la ficha del
// corte y la del pedido decían «En cola» y nada más. LugarEnLaCola dice
// cuántos trabajos tiene adelante en su taller y, con el ritmo de las dos
// últimas semanas, qué día sale más o menos.

// EnLaCola es dónde está un trabajo en la cola de su taller.
type EnLaCola struct {
	// Antes son los trabajos que se cortan primero: los que están en la
	// máquina y los de la cola que van antes (urgentes primero, después por
	// antigüedad, como Listar).
	Antes int `json:"antes"`
	// SaleAprox es el día estimado (AAAA-MM-DD, hora argentina), o nil si en
	// las dos últimas semanas no se terminó nada y no hay de dónde estimar.
	SaleAprox *string `json:"saleAprox"`
}

// diasDelRitmo es la ventana con que se mide cuántos trabajos por día sale
// el taller: dos semanas, doce días de trabajo (de lunes a sábado).
const diasDelRitmo = 14

// LugarEnLaCola dice dónde está cada corte de `ids` que esté en la cola o
// en la máquina. Los demás no van en el mapa.
func (s *Servicio) LugarEnLaCola(ctx context.Context, ids []string, ahora time.Time) (map[string]EnLaCola, error) {
	out := map[string]EnLaCola{}
	if len(ids) == 0 {
		return out, nil
	}
	// El taller de cada corte: el suyo o, sin sucursal, el de la primera
	// activa (la misma regla que Listar).
	filas, err := s.pool.Query(ctx, `
		WITH taller AS (
			SELECT co.id, co.estado, co.urgente, co.created_at, `+numeroDelCorte("co")+` AS nro,
			       coalesce(co.branch_id, (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1)) AS sucursal
			FROM cutting_orders co WHERE co.estado IN ('en-cola', 'en-proceso')
		)
		SELECT t.id::text, t.estado::text, coalesce((SELECT b.slug FROM branches b WHERE b.id = t.sucursal), ''),
		       (SELECT count(*)::int FROM taller o WHERE o.sucursal IS NOT DISTINCT FROM t.sucursal AND o.id <> t.id
		          AND (o.estado = 'en-proceso' OR (t.estado = 'en-cola' AND (o.urgente > t.urgente
		               OR (o.urgente = t.urgente AND (o.created_at, o.nro, o.id) < (t.created_at, t.nro, t.id)))))),
		       (SELECT count(*)::int FROM cutting_orders h
		          WHERE h.terminado_at >= $2 AND coalesce(h.branch_id, (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1)) IS NOT DISTINCT FROM t.sucursal)
		FROM taller t WHERE t.id::text = ANY($1)`, ids, ahora.Add(-diasDelRitmo*24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	cierres, err := s.cierresQueVienen(ctx, ahora)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var id, estado, slug string
		var antes, terminados int
		if err := filas.Scan(&id, &estado, &slug, &antes, &terminados); err != nil {
			return nil, err
		}
		l := EnLaCola{Antes: antes}
		if estado == "en-proceso" {
			l.Antes = 0
		}
		if dia, ok := DiaEstimado(l.Antes, terminados, ahora, cierres.de(slug)); ok {
			d := dia.Format("2006-01-02")
			l.SaleAprox = &d
		}
		out[id] = l
	}
	return out, filas.Err()
}

// cierres son los días que la dueña cargó en Cierres y feriados
// (cierres_del_local, 00752) de hoy en adelante: el día estimado del corte
// no los saltaba y, con el local cerrado por vacaciones, la cola y el
// seguimiento del cliente decían que salía un día en que nadie corta (semana
// del 2/1/2027). La sucursal es el slug; vacía, las dos.
type cierres []struct {
	desde, hasta time.Time
	sucursal     string
}

func (s *Servicio) cierresQueVienen(ctx context.Context, ahora time.Time) (cierres, error) {
	filas, err := s.pool.Query(ctx, `SELECT desde, hasta, coalesce(sucursal, '') FROM cierres_del_local
		WHERE hasta >= ($1::timestamptz AT TIME ZONE 'America/Argentina/Buenos_Aires')::date`, ahora)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out cierres
	for filas.Next() {
		var c struct {
			desde, hasta time.Time
			sucursal     string
		}
		if err := filas.Scan(&c.desde, &c.hasta, &c.sucursal); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, filas.Err()
}

// de dice si el taller de la sucursal `slug` está cerrado el día d.
func (cs cierres) de(slug string) func(time.Time) bool {
	return func(d time.Time) bool {
		dia := d.Format("2006-01-02")
		for _, c := range cs {
			if (c.sucursal == "" || c.sucursal == slug) && dia >= c.desde.Format("2006-01-02") && dia <= c.hasta.Format("2006-01-02") {
				return true
			}
		}
		return false
	}
}

// DiaEstimado es el día en que sale un trabajo con `antes` trabajos
// adelante, si el taller terminó `terminados` en las dos últimas semanas.
// Cuenta de lunes a sábado: el domingo no se corta, ni los feriados de
// fecha fija ni lo que diga `cerrado` (puede ser nil). Sin ningún terminado
// no estima.
func DiaEstimado(antes, terminados int, ahora time.Time, cerrado func(time.Time) bool) (time.Time, bool) {
	sinTrabajo := func(d time.Time) bool {
		return d.Weekday() == time.Sunday || feriadoFijo(d) || (cerrado != nil && cerrado(d))
	}
	if terminados <= 0 {
		return time.Time{}, false
	}
	porDia := float64(terminados) / (diasDelRitmo * 6.0 / 7.0)
	dias := int(math.Floor(float64(antes) / porDia))
	d := ahora.In(zonaArgentina)
	d = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zonaArgentina)
	// Un cierre de meses (o mal cargado) no deja la cuenta dando vueltas.
	for i := 0; sinTrabajo(d) && i < 400; i++ {
		d = d.AddDate(0, 0, 1)
	}
	for i := 0; dias > 0 && i < 800; i++ {
		d = d.AddDate(0, 0, 1)
		if !sinTrabajo(d) {
			dias--
		}
	}
	return d, true
}

// feriadoFijo son los feriados nacionales de fecha fija: decía «sale el
// viernes 25/12». Los trasladables no se saben de antemano; es «más o
// menos».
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
