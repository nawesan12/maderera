package fotoslote

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// Lo que hace el panel con una foto antes de subirla (lib/imagenes/preparar.ts):
// 2560 px del lado más largo como mucho. El navegador la pasa a WebP; Go no
// trae un codificador WebP sin cgo, así que acá sale en JPEG de buena
// calidad. Volver a codificar también saca los metadatos (EXIF con el GPS
// del teléfono, el modelo, la fecha), que el navegador del panel tampoco
// deja pasar.
const (
	LadoMaximo    = 2560
	LadoMiniatura = 320
	LadoMinimo    = 400 // más chica que esto, en el sitio se ve borrosa
	calidad       = 86
)

// Foto es una imagen lista para guardar.
type Foto struct {
	Datos       []byte
	Ancho, Alto int
	// Original es el formato que vino (jpg, png, webp).
	Original string
}

// Preparar mira el contenido (no la extensión ni lo que dice el servidor):
// tiene que ser JPEG, PNG o WebP de verdad. Endereza la foto del teléfono
// según su EXIF, la achica y la vuelve a codificar sin metadatos.
func Preparar(datos []byte) (Foto, error) {
	formato := formatoDe(datos)
	if formato == "" {
		if bytes.Contains(datos[:min(len(datos), 512)], []byte("<html")) || bytes.Contains(datos[:min(len(datos), 512)], []byte("<!DOCTYPE")) {
			return Foto{}, motivo("El link abre una página, no una foto (¿está compartida para cualquiera?).")
		}
		if formatoAvifOHeic(datos) {
			return Foto{}, motivo("La foto está en HEIC o AVIF: pasala a JPG o subila desde el celular con el link para subir fotos.")
		}
		return Foto{}, motivo("No es una foto (JPG, PNG o WebP).")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(datos))
	if formato == "webp" {
		cfg, err = webp.DecodeConfig(bytes.NewReader(datos))
	}
	if err != nil {
		return Foto{}, motivo("La foto está dañada.")
	}
	// Una bomba: 8 KB que dicen 60000 × 60000 y piden 14 GB al abrirla.
	if cfg.Width*cfg.Height > 80_000_000 || cfg.Width <= 0 || cfg.Height <= 0 {
		return Foto{}, motivo("La foto es demasiado grande (%d × %d).", cfg.Width, cfg.Height)
	}
	var img image.Image
	switch formato {
	case "webp":
		img, err = webp.Decode(bytes.NewReader(datos))
	case "png":
		img, err = png.Decode(bytes.NewReader(datos))
	default:
		img, err = jpeg.Decode(bytes.NewReader(datos))
	}
	if err != nil {
		return Foto{}, motivo("La foto está dañada.")
	}
	b := img.Bounds()
	if max(b.Dx(), b.Dy()) < LadoMinimo {
		return Foto{}, motivo("La foto es muy chica (%d × %d): en el sitio se vería borrosa.", b.Dx(), b.Dy())
	}
	// Achicar primero: girar 2560 px cuesta la mitad que girar 4000.
	img = achicar(img, LadoMaximo)
	if formato == "jpg" {
		img = enderezar(img, orientacion(datos))
	}
	out, err := codificar(img)
	if err != nil {
		return Foto{}, err
	}
	nb := img.Bounds()
	return Foto{Datos: out, Ancho: nb.Dx(), Alto: nb.Dy(), Original: formato}, nil
}

// Miniatura es la foto chica que se le muestra a Claude para que controle
// que corresponde al producto.
func Miniatura(datos []byte) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(datos))
	if err != nil {
		// Una del catálogo puede ser PNG o WebP.
		if img, _, err = image.Decode(bytes.NewReader(datos)); err != nil {
			if img, err = webp.Decode(bytes.NewReader(datos)); err != nil {
				return nil, err
			}
		}
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, achicar(img, LadoMiniatura), &jpeg.Options{Quality: 70})
	return b.Bytes(), err
}

func codificar(img image.Image) ([]byte, error) {
	// Lo transparente de un PNG queda blanco, como el fondo del sitio.
	lienzo := image.NewRGBA(img.Bounds())
	draw.Draw(lienzo, lienzo.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(lienzo, lienzo.Bounds(), img, img.Bounds().Min, draw.Over)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, lienzo, &jpeg.Options{Quality: calidad}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func achicar(img image.Image, lado int) image.Image {
	b := img.Bounds()
	grande := max(b.Dx(), b.Dy())
	if grande <= lado {
		return img
	}
	w := max(1, b.Dx()*lado/grande)
	h := max(1, b.Dy()*lado/grande)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func formatoDe(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "jpg"
	case len(b) >= 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

func formatoAvifOHeic(b []byte) bool {
	if len(b) < 12 || string(b[4:8]) != "ftyp" {
		return false
	}
	marca := string(b[8:12])
	return marca == "avif" || marca == "heic" || marca == "heix" || marca == "mif1" || marca == "heif"
}

// orientacion lee la etiqueta 0x0112 del EXIF de un JPEG (1 si no hay).
func orientacion(b []byte) int {
	i := 2
	for i+4 <= len(b) && b[i] == 0xff {
		marca := b[i+1]
		largo := int(binary.BigEndian.Uint16(b[i+2:]))
		if marca == 0xda || largo < 2 || i+2+largo > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+largo]
		if marca == 0xe1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return orientacionTIFF(seg[6:])
		}
		i += 2 + largo
	}
	return 1
}

func orientacionTIFF(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd:]))
	for k := 0; k < n; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// enderezar aplica la orientación del EXIF (el teléfono guarda la foto
// acostada y avisa que hay que girarla; sin el EXIF, hay que girarla acá).
func enderezar(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	if o >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
