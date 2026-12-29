package fotoslote

import (
	"archive/zip"
	"bytes"
	"io"
	"path"
	"strings"
)

// Los topes de un ZIP: cuántas fotos y cuánto pesa cada una ya abierta (un
// ZIP de 1 MB puede decir que trae 10 GB).
const (
	TopeArchivosZip = 300
	TopeAbiertoZip  = 600 << 20
)

// Archivo es una foto que vino adentro de algo (un ZIP, el formulario del
// celular), con su nombre: el nombre lleva el código del producto.
type Archivo struct {
	Nombre string
	Datos  []byte
}

// LeerZip saca las fotos de un ZIP. Nunca escribe en el disco con el nombre
// de adentro (ahí vive el «../../etc» de los ZIP maliciosos): solo usa el
// nombre base para repartir. Saltea carpetas, lo oculto y lo de macOS.
func LeerZip(datos []byte) ([]Archivo, []string, error) {
	z, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		return nil, nil, motivo("El archivo no es un ZIP válido.")
	}
	var out []Archivo
	var salteados []string
	var total int64
	for _, f := range z.File {
		nombre := strings.ReplaceAll(f.Name, `\`, "/")
		base := path.Base(nombre)
		if f.FileInfo().IsDir() || strings.HasPrefix(nombre, "__MACOSX/") || strings.HasPrefix(base, ".") || base == "" {
			continue
		}
		if strings.Contains(nombre, "../") || strings.HasPrefix(nombre, "/") || !reEsImg.MatchString(base) {
			salteados = append(salteados, base)
			continue
		}
		if len(out) >= TopeArchivosZip {
			return nil, nil, motivo("El ZIP trae más de %d fotos: partilo en varios.", TopeArchivosZip)
		}
		if f.UncompressedSize64 > TopeFoto {
			salteados = append(salteados, base+" (pesa más de 20 MB)")
			continue
		}
		r, err := f.Open()
		if err != nil {
			salteados = append(salteados, base+" (dañado)")
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, TopeFoto+1))
		r.Close()
		if err != nil || len(b) > TopeFoto {
			salteados = append(salteados, base+" (dañado o muy pesado)")
			continue
		}
		total += int64(len(b))
		if total > TopeAbiertoZip {
			return nil, nil, motivo("El ZIP abierto pesa más de %d MB.", TopeAbiertoZip>>20)
		}
		out = append(out, Archivo{Nombre: base, Datos: b})
	}
	return out, salteados, nil
}
