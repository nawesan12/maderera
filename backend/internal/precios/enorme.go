package precios

import (
	"strings"

	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
)

// Un precio con un cero de más o de menos (casos, 39): $ 85.400 tipeado
// $ 854.000 deja una placa a diez veces su precio en el sitio, y al revés,
// regalada en el mostrador. Antes se guardaba sin preguntar. Un cambio que
// multiplica el precio por más de tres (más del 200 %) o lo deja en menos de
// un tercio se pide confirmar.

// FactorEnorme es desde cuántas veces más (o menos) se pide confirmar.
const FactorEnorme = 3

// CampoConfirmar es el campo del problema que dice «preguntá antes»: la
// pantalla muestra el aviso y vuelve a mandar con confirmar.
const CampoConfirmar = "confirmar"

// CambioEnorme dice si pasar de antes a nuevo hay que confirmarlo.
func CambioEnorme(antes, nuevo float64) bool {
	return antes > 0 && nuevo > 0 && (nuevo > float64(antes*FactorEnorme) || float64(nuevo*FactorEnorme) < antes)
}

// AvisoDeCambioEnorme es lo que se le muestra a quien lo cargó; la pregunta
// la hace la pantalla («¿El precio es…?», «Sí, el precio es así»).
func AvisoDeCambioEnorme(antes, nuevo float64) string {
	veces := nuevo / antes
	cuanto := "veces más"
	if veces < 1 {
		veces, cuanto = antes/nuevo, "veces menos"
	}
	n := strings.Replace(jsmath.Texto(jsmath.Round(float64(veces*10))/10), ".", ",", 1)
	return "Pasa de " + formato.Importe(antes) + " a " + formato.Importe(nuevo) + ": " + n + " " + cuanto + "."
}
