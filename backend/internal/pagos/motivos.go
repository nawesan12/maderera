package pagos

// motivosDeMercadoPago son los status_detail de Mercado Pago dichos para
// quien compra (recorrido de la compra web, 31/12/2026): el seguimiento
// decía «El pago anterior no se aprobó (cc_rejected_insufficient_amount)».
// Van en minúscula: entran en la oración «no se aprobó (…)».
var motivosDeMercadoPago = map[string]string{
	"cc_rejected_bad_filled_card_number":   "revisá el número de la tarjeta",
	"cc_rejected_bad_filled_date":          "revisá la fecha de vencimiento de la tarjeta",
	"cc_rejected_bad_filled_other":         "revisá los datos de la tarjeta",
	"cc_rejected_bad_filled_security_code": "revisá el código de seguridad de la tarjeta",
	"cc_rejected_blacklist":                "la tarjeta no se puede usar para este pago",
	"cc_rejected_call_for_authorize":       "el banco de la tarjeta pide que autorices el pago: llamalo y probá de nuevo",
	"cc_rejected_card_disabled":            "la tarjeta no está activada: llamá al banco",
	"cc_rejected_card_error":               "la tarjeta no pudo hacer el pago",
	"cc_rejected_duplicated_payment":       "ya hiciste un pago igual hace un momento",
	"cc_rejected_high_risk":                "Mercado Pago lo rechazó por seguridad",
	"cc_rejected_insufficient_amount":      "la tarjeta no tiene saldo suficiente",
	"cc_rejected_invalid_installments":     "la tarjeta no acepta esa cantidad de cuotas",
	"cc_rejected_max_attempts":             "llegaste al límite de intentos con esa tarjeta",
	"cc_rejected_other_reason":             "el banco de la tarjeta no lo aprobó",
	"cc_rejected_card_type_not_allowed":    "ese tipo de tarjeta no se acepta",
	"cc_amount_rate_limit_exceeded":        "la tarjeta llegó a su límite",
	"rejected_by_bank":                     "el banco no lo aprobó",
	"rejected_by_regulations":              "Mercado Pago no lo pudo aprobar",
	"rejected_insufficient_data":           "faltaron datos para hacer el pago",
	"rejected_high_risk":                   "Mercado Pago lo rechazó por seguridad",
	"bank_error":                           "hubo un problema con el banco",
	"insufficient_amount":                  "no alcanzó el saldo",
	"expired":                              "venció el plazo para pagar",
	"by_collector":                         "se canceló",
	"by_payer":                             "lo cancelaste",
	"pending_contingency":                  "Mercado Pago lo está procesando",
	"pending_review_manual":                "Mercado Pago lo está revisando",
	"pending_waiting_payment":              "falta que pagues en el punto de pago",
	"pending_waiting_transfer":             "falta que hagas la transferencia",
}

// MotivoParaElCliente es el motivo de un cobro dicho para quien compra: el
// de Mercado Pago traducido; el nuestro (en revisión, ya en castellano) tal
// cual. Un código que no está en la lista no se muestra: «no se aprobó» solo
// es mejor que una palabra en inglés.
func MotivoParaElCliente(m *string) *string {
	if m == nil {
		return nil
	}
	if t, ok := motivosDeMercadoPago[*m]; ok {
		return &t
	}
	if esCodigo(*m) {
		return nil
	}
	return m
}

// esCodigo: una palabra con guiones bajos y sin espacios, como los de
// Mercado Pago.
func esCodigo(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
