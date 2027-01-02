package cuentas

import (
	"testing"
	"time"

	"mjbj/internal/cobros"
)

// El PDF del resumen pone en «Comprobante» la nota de crédito de la
// devolución, no la factura de la referencia; lo demás sigue con su
// referencia (recorrido del contador, 2/1/2027).
func TestElPdfDelResumenMuestraLaNota(t *testing.T) {
	factura, nota, pedido := "Factura B 0003-00000007", "Nota de crédito B 0003-00000002", "PED-1070"
	r := &cobros.ResumenDeCuenta{Movimientos: []cobros.MovimientoDelResumen{
		{ID: "1", Fecha: time.Now(), Tipo: "cargo", Referencia: &pedido, Monto: 10000, Saldo: 10000},
		{ID: "2", Fecha: time.Now(), Tipo: "nota_credito", Referencia: &factura, Comprobante: &nota, Monto: -5000, Saldo: 5000},
	}}
	out := resumenParaPdf(r)
	if got := out.Movimientos[0].Referencia; got == nil || *got != pedido {
		t.Errorf("el cargo: %v", got)
	}
	if got := out.Movimientos[1].Referencia; got == nil || *got != nota {
		t.Errorf("la devolución: %v, quería %s", got, nota)
	}
}
