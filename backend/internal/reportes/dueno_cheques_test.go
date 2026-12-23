package reportes

import (
	"context"
	"testing"
	"time"
)

// Los cheques de la semana del Inicio y los «pasados de fecha» cuentan lo
// mismo que la pantalla de Cheques: sin los quietos (depositados o entregados
// con la fecha de hace más de 90 días). Con un año de datos el Inicio decía
// 252 cheques donde Cheques mostraba 80 (recorrido con volumen, 23/12/2026).
func TestLosChequesDelInicioSinLosQuietos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ahora := time.Now()
	hoy := ahora.In(Argentina).Format("2006-01-02")
	viejo := ahora.AddDate(0, 0, -120).In(Argentina).Format("2006-01-02")
	e.exec(t, `insert into cheques (sentido, numero, banco, fecha_pago, importe, estado) values
		('recibido', '1', 'Nación', $1, 100, 'cartera'),
		('recibido', '2', 'Nación', $2, 200, 'cartera'),
		('recibido', '3', 'Nación', $2, 400, 'depositado'),
		('recibido', '4', 'Nación', $1, 800, 'depositado')`, hoy, viejo)
	c, err := e.s.ChequesDeLaSemana(ctx, ahora)
	if err != nil {
		t.Fatal(err)
	}
	// El de cartera viejo cuenta (está en la mano); el depositado viejo es quieto.
	if c.ACobrar.Cantidad != 3 || c.ACobrar.Total != 1100 {
		t.Errorf("a cobrar: %+v", c.ACobrar)
	}
}
