//go:build !(linux || darwin)

package vigia

import "errors"

// MedirDisco no está en este sistema.
func MedirDisco(string) (Uso, error) {
	return Uso{}, errors.New("no se puede medir el disco en este sistema")
}
