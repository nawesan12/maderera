package plataforma

import (
	"crypto/sha256"
	"encoding/hex"
)

// Huella resume lo que se mandó con una clave de idempotencia: la misma
// clave con la misma huella es el reintento y devuelve lo que ya se hizo; con
// otra huella son otros datos y se rechaza (como orders.huella_mostrador).
// Cada parte va separada por un cero, para que «ab»+«c» no sea «a»+«bc».
func Huella(partes ...string) string {
	h := sha256.New()
	for _, p := range partes {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
