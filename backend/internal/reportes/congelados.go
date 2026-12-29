package reportes

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Los asientos de un mes cerrado se guardan al cerrarlo y desde ahí se leen
// (00471, entrega A de la repasada contable): lo que se le mandó al estudio
// no cambia aunque después cambie una regla. El mes abierto se sigue
// calculando al vuelo. Desde la 01290 también el paquete entero, y lo
// acumulado de los meses cerrados sale de estos asientos (lo_cerrado.go).

// asientoGuardado es Asiento con lo que el JSON de la API no lleva: si la
// fecha es un instante (el CSV la pasa a hora argentina).
type asientoGuardado struct {
	Asiento
	Instante bool `json:"instante,omitempty"`
	// Ajuste: es el de lo cerrado que esta versión calcula distinto
	// (ajusteDeLoCerrado).
	Ajuste bool `json:"ajuste,omitempty"`
}

// congelarAsientos guarda los asientos de un mes cerrado que no los tenía
// (cerrado antes de la 00471). El que se cierra ahora los guarda en la misma
// transacción que el cierre (CerrarElMes).
func (s *Servicio) congelarAsientos(ctx context.Context, mes string) error {
	p := PeriodoDelCierre(mes, s.ahora())
	v, err := s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
	if err != nil {
		return err
	}
	b, err := asientosParaGuardar(v)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO asientos_congelados (mes, asientos) VALUES ($1, $2)
		ON CONFLICT (mes) DO NOTHING`, mes, b)
	return err
}

// asientosParaGuardar son los asientos en el JSON de asientos_congelados.
func asientosParaGuardar(v []Asiento) ([]byte, error) {
	guardados := make([]asientoGuardado, len(v))
	for i, a := range v {
		guardados[i] = asientoGuardado{Asiento: a, Instante: a.Instante, Ajuste: a.ajuste}
	}
	return json.Marshal(guardados)
}

// AsientosDelMes son los del mes: los guardados si está cerrado, calculados
// si no. Congelados dice cuál de las dos.
func (s *Servicio) AsientosDelMes(ctx context.Context, p PeriodoMensual) (v []Asiento, congelados bool, err error) {
	var b []byte
	err = s.pool.QueryRow(ctx, `SELECT asientos FROM asientos_congelados WHERE mes = $1`, p.Clave).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		// Un mes cerrado antes de que se congelaran (00471): se congela al
		// leerlo, así desde ahora tampoco cambia.
		if m, e := s.EstadoDelMes(ctx, p.Clave); e == nil && m.Cerrado {
			if err := s.congelarAsientos(ctx, p.Clave); err != nil {
				return nil, false, err
			}
			return s.AsientosDelMes(ctx, p)
		}
		v, err = s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
		return v, false, err
	}
	if err != nil {
		return nil, false, err
	}
	var guardados []asientoGuardado
	if err := json.Unmarshal(b, &guardados); err != nil {
		return nil, false, err
	}
	v = make([]Asiento, len(guardados))
	for i, g := range guardados {
		v[i] = g.Asiento
		v[i].Instante, v[i].ajuste = g.Instante, g.Ajuste
	}
	return v, true, nil
}
