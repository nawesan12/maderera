package avisos

import (
	"math"
	"strings"

	"mjbj/internal/email"
)

// Las plantillas de los avisos de cobros y de facturación
// (scripts/golden/originales/email/plantillas.ts: reciboEmitido, chequeRechazado y
// facturaEmitida), comparadas con el TS en el golden de avisos.

func base(sitio string) string { return strings.TrimSuffix(sitio, "/") }

func armar(sitio, asunto string, o email.Opciones) Correo {
	html, texto := email.Envolver(sitio, o)
	return Correo{Asunto: asunto, HTML: html, Texto: texto}
}

// ReciboEmitido es el correo del recibo; saldo nil si el recibo no movió
// la cuenta.
func ReciboEmitido(sitio, nombre, numero string, total float64, medios string, saldo *float64) Correo {
	return ReciboConLoDeMas(sitio, nombre, numero, total, medios, saldo, "", 0)
}

// ReciboConLoDeMas es ReciboEmitido del recibo que dejó algo a favor en la
// cuenta (receipts.a_favor): dice cuánto se aplicó al pedido y cuánto quedó
// a favor (revisión del 29/12).
func ReciboConLoDeMas(sitio, nombre, numero string, total float64, medios string, saldo *float64, pedido string, aFavor float64) Correo {
	datos := []email.Bloque{{Etiqueta: "Recibo", Valor: numero}, {Etiqueta: "Importe", Valor: email.Monto(total)},
		{Etiqueta: "Forma de pago", Valor: medios}}
	if aFavor > 0.005 {
		if aplicado := total - aFavor; aplicado > 0.005 {
			etiqueta := "Aplicado a tu cuenta"
			if pedido != "" {
				etiqueta = "Aplicado a " + pedido
			}
			datos = append(datos, email.Bloque{Etiqueta: etiqueta, Valor: email.Monto(aplicado)})
		}
		datos = append(datos, email.Bloque{Etiqueta: "Quedó a tu favor", Valor: email.Monto(aFavor)})
	}
	if saldo != nil {
		etiqueta := "Saldo de tu cuenta"
		if *saldo < -0.005 {
			etiqueta = "A tu favor"
		}
		datos = append(datos, email.Bloque{Etiqueta: etiqueta, Valor: email.Monto(math.Abs(*saldo))})
	}
	return armar(sitio, "Recibo "+numero+" · "+email.Monto(total), email.Opciones{
		Titulo:   "Recibimos tu pago",
		Adelanto: "Recibo " + numero + " por " + email.Monto(total) + ".",
		Saludo:   nombre,
		Parrafos: []string{"Te adjuntamos el recibo. Ya está imputado en tu cuenta, y lo vas a encontrar también en Mi cuenta → Movimientos."},
		Datos:    datos,
		CTA:      &email.Enlace{Texto: "Ver mis movimientos", URL: base(sitio) + "/mi-cuenta/movimientos"},
	})
}

// ChequeRechazado es el correo de un cheque que no se pudo tomar o que el
// banco rechazó.
func ChequeRechazado(sitio, nombre, cheque string, importe float64, motivo string, porElBanco bool) Correo {
	titulo, parrafo, asunto := "No pudimos tomar un cheque",
		"Revisamos el cheque que nos informaste y no lo pudimos tomar. Tu cuenta no cambió: el importe sigue pendiente.",
		"No pudimos tomar tu cheque · "+cheque
	if porElBanco {
		titulo, parrafo, asunto = "El banco rechazó un cheque",
			"El banco rechazó este cheque, así que su importe volvió a tu cuenta corriente. Escribinos para ver cómo lo reponés.",
			"Cheque rechazado · "+cheque
	}
	datos := []email.Bloque{{Etiqueta: "Cheque", Valor: cheque}, {Etiqueta: "Importe", Valor: email.Monto(importe)}}
	if motivo != "" {
		datos = append(datos, email.Bloque{Etiqueta: "Motivo", Valor: motivo})
	}
	return armar(sitio, asunto, email.Opciones{
		Titulo:   titulo,
		Adelanto: cheque + " por " + email.Monto(importe) + ".",
		Saludo:   nombre,
		Parrafos: []string{parrafo},
		Datos:    datos,
		CTA:      &email.Enlace{Texto: "Ver mi cuenta", URL: base(sitio) + "/mi-cuenta/movimientos"},
	})
}

// ChequeDevuelto es el correo del cheque de la cartera que se le devolvió al
// cliente sin depositarlo (mes 23): salía el de «no pudimos tomar», que dice
// «Tu cuenta no cambió», con la deuda ya subida por la nota de débito. El
// motivo es de la casa y no va (DetalleParaElCliente).
func ChequeDevuelto(sitio, nombre, cheque string, importe float64, volvioALaCuenta bool) Correo {
	parrafo := "Te devolvimos este cheque sin depositarlo. Tu cuenta no cambió."
	if volvioALaCuenta {
		parrafo = "Te devolvimos este cheque sin depositarlo, así que su importe volvió a tu cuenta corriente. Escribinos para ver cómo lo reponés."
	}
	return armar(sitio, "Te devolvimos un cheque · "+cheque, email.Opciones{
		Titulo:   "Te devolvimos un cheque",
		Adelanto: cheque + " por " + email.Monto(importe) + ".",
		Saludo:   nombre,
		Parrafos: []string{parrafo},
		Datos:    []email.Bloque{{Etiqueta: "Cheque", Valor: cheque}, {Etiqueta: "Importe", Valor: email.Monto(importe)}},
		CTA:      &email.Enlace{Texto: "Ver mi cuenta", URL: base(sitio) + "/mi-cuenta/movimientos"},
	})
}

// TransferenciaRechazada es el correo de una transferencia informada que no
// se pudo acreditar (M2S1-053): el rechazo de un cheque mandaba aviso y el
// de una transferencia, no.
func TransferenciaRechazada(sitio, nombre string, importe float64, motivo string) Correo {
	datos := []email.Bloque{{Etiqueta: "Importe", Valor: email.Monto(importe)}}
	if motivo != "" {
		datos = append(datos, email.Bloque{Etiqueta: "Motivo", Valor: motivo})
	}
	return armar(sitio, "No pudimos acreditar tu transferencia", email.Opciones{
		Titulo:   "No pudimos acreditar una transferencia",
		Adelanto: "La transferencia de " + email.Monto(importe) + " no se acreditó.",
		Saludo:   nombre,
		Parrafos: []string{"Revisamos la transferencia que nos informaste y no la pudimos acreditar. Tu cuenta no cambió."},
		Datos:    datos,
		CTA:      &email.Enlace{Texto: "Ver mi cuenta", URL: base(sitio) + "/mi-cuenta/movimientos"},
	})
}

// ComprobanteSinCae es la frase que lleva el correo del comprobante sin CAE
// (en el HTML y en el texto). Por ella se sabe, en el registro de envíos, si
// el cliente ya recibió el definitivo (notificaciones.Factura).
const ComprobanteSinCae = "este comprobante todavía no tiene autorización de ARCA"

// FacturaEmitida es el correo con el comprobante adjunto.
func FacturaEmitida(sitio, nombre, comprobante string, total float64, conCae bool) Correo {
	parrafos := []string{"Te lo adjuntamos en PDF. También queda disponible en tu cuenta, junto con todos los anteriores."}
	var atencion []email.HTML
	if !conCae {
		atencion = []email.HTML{"<strong>Atención:</strong> " + email.HTML(ComprobanteSinCae) + " y no tiene validez fiscal. Te enviamos el definitivo apenas se autorice."}
	}
	return armar(sitio, "Comprobante "+comprobante, email.Opciones{
		Titulo:       "Tu comprobante " + comprobante,
		Adelanto:     "Adjuntamos el comprobante " + comprobante + ".",
		Saludo:       nombre,
		Parrafos:     parrafos,
		ParrafosHTML: atencion,
		Datos:        []email.Bloque{{Etiqueta: "Comprobante", Valor: comprobante}, {Etiqueta: "Total", Valor: email.Monto(total)}},
		CTA:          &email.Enlace{Texto: "Ver mis comprobantes", URL: base(sitio) + "/mi-cuenta/comprobantes"},
	})
}

// ComprobanteRenumerado es el correo del comprobante sin CAE que cambió de
// número por la baja de otro de su serie: el cliente tenía el PDF con el
// número viejo y recibe el nuevo (mes simulado, M2S1-010).
func ComprobanteRenumerado(sitio, nombre, anterior, nuevo string, total float64) Correo {
	return armar(sitio, "Tu comprobante "+anterior+" ahora es "+nuevo, email.Opciones{
		Titulo:   "Tu comprobante cambió de número",
		Adelanto: "El " + anterior + " ahora es el " + nuevo + ".",
		Saludo:   nombre,
		Parrafos: []string{"Te adjuntamos el comprobante con su número nuevo: reemplaza al que te mandamos antes. El importe no cambió."},
		Datos: []email.Bloque{{Etiqueta: "Antes", Valor: anterior}, {Etiqueta: "Ahora", Valor: nuevo},
			{Etiqueta: "Total", Valor: email.Monto(total)}},
		CTA: &email.Enlace{Texto: "Ver mis comprobantes", URL: base(sitio) + "/mi-cuenta/comprobantes"},
	})
}

// ComprobanteDadoDeBaja es el correo del comprobante sin CAE que se dio de
// baja: el cliente lo tenía por correo y no vale más (M3S4-009).
func ComprobanteDadoDeBaja(sitio, nombre, comprobante string, total float64) Correo {
	return armar(sitio, "El comprobante "+comprobante+" quedó sin efecto", email.Opciones{
		Titulo:   "Un comprobante quedó sin efecto",
		Adelanto: "El " + comprobante + " quedó sin efecto.",
		Saludo:   nombre,
		Parrafos: []string{"Lo dimos de baja antes de autorizarlo en ARCA: no tiene validez y podés descartar el que te mandamos."},
		Datos:    []email.Bloque{{Etiqueta: "Comprobante", Valor: comprobante}, {Etiqueta: "Total", Valor: email.Monto(total)}},
		CTA:      &email.Enlace{Texto: "Ver mis comprobantes", URL: base(sitio) + "/mi-cuenta/comprobantes"},
	})
}
