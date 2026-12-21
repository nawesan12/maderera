package fiscal

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"time"
)

// VenceElCertificado es hasta cuándo vale el certificado de ARCA cargado
// (casos de la cuarta tanda, 73): el NotAfter del PEM, leído en cada uso como
// el resto de las credenciales. nil si no hay certificado; error si está pero
// no se puede leer.
func (e Entorno) VenceElCertificado() (*time.Time, error) {
	pemCert := leerPem(e.credencial("ARCA_CERTIFICADO"))
	if pemCert == "" {
		return nil, nil
	}
	return VenceElPem(pemCert)
}

// VenceElPem es el NotAfter del primer certificado del PEM.
func VenceElPem(pemCert string) (*time.Time, error) {
	b, _ := pem.Decode([]byte(pemCert))
	if b == nil {
		return nil, errors.New("El certificado de ARCA no es un PEM válido.")
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return nil, errors.New("El certificado de ARCA no se pudo leer: " + err.Error())
	}
	v := c.NotAfter.UTC()
	return &v, nil
}

// UmbralesDeAviso son los días antes del vencimiento en que se avisa.
var UmbralesDeAviso = []int{30, 7, 1}

// DiasParaVencer son los días enteros que faltan, en días de Argentina: el
// que vence mañana a cualquier hora da 1; el vencido, negativo.
func DiasParaVencer(vence, ahora time.Time) int {
	ar := time.FixedZone("ART", -3*3600)
	a := time.Date(ahora.In(ar).Year(), ahora.In(ar).Month(), ahora.In(ar).Day(), 0, 0, 0, 0, ar)
	v := time.Date(vence.In(ar).Year(), vence.In(ar).Month(), vence.In(ar).Day(), 0, 0, 0, 0, ar)
	return int(v.Sub(a).Hours() / 24)
}

// UmbralDeAviso es el aviso que toca con d días por delante: el menor umbral
// que ya se alcanzó (30, 7 o 1), 0 si ya venció, o -1 si todavía falta.
func UmbralDeAviso(d int) int {
	if d <= 0 {
		return 0
	}
	u := -1
	for _, x := range UmbralesDeAviso {
		if d <= x {
			u = x
		}
	}
	return u
}
