package cobros

import (
	"mjbj/internal/csvexcel"
)

// estadoEnLaCartera es como lo dice la pantalla de Cheques (app/admin/cheques).
var estadoEnLaCartera = map[string]string{
	"informado":  "Por recibir",
	"cartera":    "En cartera",
	"depositado": "Depositado",
	"entregado":  "Entregado",
	"acreditado": "Acreditado",
	"rechazado":  "Rechazado",
	"anulado":    "Anulado",
}

// PlanillaDeCheques es la cartera en la planilla del contador (objeciones
// de los empleados, E-21): «Necesito el Excel como siempre». Cheques era la
// única pantalla del contador sin descarga, y la cartera la llevaba a mano
// en su Excel copiando de la pantalla. Una fila por cheque, en el orden de
// la lista (los vivos por fecha de pago), con el total de los importes.
func PlanillaDeCheques(cs []ChequeListado) string {
	filas := make([][]string, 0, len(cs))
	total := 0.0
	for _, c := range cs {
		sentido := "Recibido"
		de := c.Cliente
		if c.ClienteRazonSocial != nil && *c.ClienteRazonSocial != "" {
			de = c.ClienteRazonSocial
		}
		if c.Sentido == "entregado" {
			sentido = "Entregado"
			de = c.Proveedor
		}
		estado := estadoEnLaCartera[c.Estado]
		if estado == "" {
			estado = c.Estado
		}
		tipo := "Papel"
		if c.Tipo == "echeq" {
			tipo = "e-Cheq"
		}
		fecha := c.FechaPago
		filas = append(filas, []string{
			csvexcel.Texto(sentido),
			csvexcel.Texto(tipo),
			csvexcel.Texto(c.Numero),
			csvexcel.TextoCsv(c.Banco),
			csvexcel.TextoCsv(c.Librador),
			csvexcel.TextoCsv(de),
			csvexcel.FechaCsv(&fecha),
			csvexcel.NumeroCsv(c.Importe, 2),
			csvexcel.Texto(estado),
			csvexcel.TextoCsv(c.Recibo),
			csvexcel.TextoCsv(c.Notas),
		})
		total += c.Importe
	}
	return csvexcel.ArmarCsv(
		[]string{"Sentido", "Tipo", "Número", "Banco", "Librador", "Cliente o proveedor", "Fecha de pago", "Importe", "Estado", "Recibo", "Notas"},
		filas,
		[]string{csvexcel.Texto("Total"), "", "", "", "", "", "", csvexcel.NumeroCsv(total, 2), "", "", ""},
	)
}
