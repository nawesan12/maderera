//go:build linux || darwin

package vigia

import "syscall"

// MedirDisco lee el disco donde está la carpeta. Adentro del contenedor, la
// carpeta es un volumen de Docker: el disco es el del servidor.
func MedirDisco(carpeta string) (Uso, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(carpeta, &st); err != nil {
		return Uso{}, err
	}
	b := uint64(st.Bsize)
	return Uso{Total: st.Blocks * b, Libre: st.Bavail * b}, nil
}
