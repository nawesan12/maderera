package contenido

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El aviso «No te vayas» (00520, pedido de la clienta del 8/12/2026): sale
// cuando la persona está por irse del sitio y le deja un código de descuento
// para usar por WhatsApp durante unas horas. El descuento lo aplica quien
// atiende; acá solo se guarda lo que dice el aviso. Lo dibuja
// components/sitio/cupon-de-salida.tsx y se edita en su tarjeta de Tienda y
// contenido, todo junto: por eso las siete claves van en enOtraPantalla.
const (
	ClaveCuponActivo     = "cupon_salida_activo"
	ClaveCuponTitulo     = "cupon_salida_titulo"
	ClaveCuponTexto      = "cupon_salida_texto"
	ClaveCuponCodigo     = "cupon_salida_codigo"
	ClaveCuponPorcentaje = "cupon_salida_porcentaje"
	ClaveCuponHoras      = "cupon_salida_horas"
	ClaveCuponMensaje    = "cupon_salida_mensaje"
)

// CuponDeSalida es lo que se edita en la tarjeta del panel.
type CuponDeSalida struct {
	Activo     bool
	Titulo     string
	Texto      string
	Codigo     string
	Porcentaje int
	Horas      int
	Mensaje    string
}

// Los topes: el aviso se tiene que leer en dos segundos en un teléfono de
// 375 px, y un título de tres renglones ya no se lee. El porcentaje llega a
// 90 (un 100 % es regalar, y un número mal tipeado como 200 se vería en
// grande en el sitio); las horas, a una semana.
const (
	topeTituloCupon  = 40
	topeTextoCupon   = 180
	topeMensajeCupon = 300
	topeCodigoCupon  = 20
)

// campoDelCupon valida y normaliza un campo suelto del aviso. Lo usa la
// tarjeta del panel (todo junto) y también el PUT de un ajuste suelto, para
// que nadie deje un porcentaje «veinte» por la otra puerta. El segundo valor
// dice si la clave es del aviso.
func campoDelCupon(clave, valor string) (string, bool, error) {
	invalido := func(campo, msj string) (string, bool, error) {
		return "", true, plataforma.Invalido(map[string]string{campo: msj})
	}
	v := strings.TrimSpace(valor)
	switch clave {
	case ClaveCuponActivo:
		if v != "si" && v != "no" {
			return invalido("activo", "Este ajuste solo puede estar encendido o apagado.")
		}
	case ClaveCuponTitulo:
		if v == "" || utf8.RuneCountInString(v) > topeTituloCupon {
			return invalido("titulo", "Poné un título corto, de hasta 40 letras.")
		}
	case ClaveCuponTexto:
		if v == "" || utf8.RuneCountInString(v) > topeTextoCupon {
			return invalido("texto", "Poné el texto, de hasta 180 letras.")
		}
	case ClaveCuponCodigo:
		// En mayúsculas: se lee igual en el aviso, en WhatsApp y dictado por
		// teléfono, y quien atiende no tiene que preguntarse si «Maderera2026»
		// y «MADERERA2026» son el mismo.
		v = strings.ToUpper(v)
		if utf8.RuneCountInString(v) < 3 || utf8.RuneCountInString(v) > topeCodigoCupon || strings.IndexFunc(v, func(r rune) bool {
			return (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-'
		}) >= 0 {
			return invalido("codigo", "El código va de 3 a 20 letras o números, sin espacios ni acentos.")
		}
	case ClaveCuponPorcentaje:
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 90 {
			return invalido("porcentaje", "El descuento va de 1 a 90 %.")
		}
		v = strconv.Itoa(n)
	case ClaveCuponHoras:
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 168 {
			return invalido("horas", "Va de 1 a 168 horas (una semana).")
		}
		v = strconv.Itoa(n)
	case ClaveCuponMensaje:
		if v == "" || utf8.RuneCountInString(v) > topeMensajeCupon {
			return invalido("mensaje", "Poné el mensaje, de hasta 300 letras.")
		}
	default:
		return valor, false, nil
	}
	return v, true, nil
}

// valores es el cupón como lo guarda site_settings, en el orden de la tarjeta.
func (c CuponDeSalida) valores() [][2]string {
	activo := "no"
	if c.Activo {
		activo = "si"
	}
	return [][2]string{
		{ClaveCuponActivo, activo},
		{ClaveCuponTitulo, c.Titulo},
		{ClaveCuponTexto, c.Texto},
		{ClaveCuponCodigo, c.Codigo},
		{ClaveCuponPorcentaje, strconv.Itoa(c.Porcentaje)},
		{ClaveCuponHoras, strconv.Itoa(c.Horas)},
		{ClaveCuponMensaje, c.Mensaje},
	}
}

// GuardarCupon guarda el aviso entero en una transacción: con siete PUT
// sueltos, un porcentaje mal escrito dejaba guardado el código nuevo con el
// mensaje viejo. Queda un solo renglón en la bitácora, y ninguno si no cambió
// nada.
func (s *Servicio) GuardarCupon(ctx context.Context, ses *auth.Sesion, c CuponDeSalida) error {
	errores := map[string]string{}
	norm := make([][2]string, 0, 7)
	for _, kv := range c.valores() {
		v, _, err := campoDelCupon(kv[0], kv[1])
		if err != nil {
			if p, ok := err.(*plataforma.Problema); ok {
				for k, m := range p.Errores {
					errores[k] = m
				}
				continue
			}
			return err
		}
		norm = append(norm, [2]string{kv[0], v})
	}
	if len(errores) > 0 {
		return plataforma.Invalido(errores)
	}
	// Sin el código, el mensaje llega a WhatsApp y quien atiende no sabe que
	// la persona viene por el descuento: es lo único que el aviso tiene que
	// garantizar.
	codigo, mensaje := norm[3][1], norm[6][1]
	if !strings.Contains(mensaje, "{codigo}") && !strings.Contains(strings.ToUpper(mensaje), codigo) {
		return plataforma.Invalido(map[string]string{"mensaje": "El mensaje tiene que llevar el código: escribí {codigo} donde va."})
	}

	antes := map[string]string{}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		filas, err := tx.Query(ctx, `SELECT clave, valor FROM site_settings WHERE clave LIKE 'cupon\_salida\_%' FOR UPDATE`)
		if err != nil {
			return err
		}
		for filas.Next() {
			var k, v string
			if err := filas.Scan(&k, &v); err != nil {
				return err
			}
			antes[k] = v
		}
		if err := filas.Err(); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		for _, kv := range norm {
			// Una base sin la 00520 (o con una clave borrada a mano) la
			// recupera en vez de contestar «Ese ajuste no existe».
			if _, ok := antes[kv[0]]; !ok {
				if _, err := tx.Exec(ctx, `INSERT INTO site_settings (clave, valor) VALUES ($1, $2) ON CONFLICT (clave) DO UPDATE SET valor = excluded.valor, updated_at = now()`, kv[0], kv[1]); err != nil {
					return err
				}
				continue
			}
			if antes[kv[0]] == kv[1] {
				continue
			}
			if _, err := q.GuardarAjuste(ctx, sqlc.GuardarAjusteParams{Clave: kv[0], Valor: kv[1]}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	despues := map[string]string{}
	cambioTexto := false
	for _, kv := range norm {
		despues[kv[0]] = kv[1]
		if kv[0] != ClaveCuponActivo && antes[kv[0]] != kv[1] {
			cambioTexto = true
		}
	}
	cambioActivo := antes[ClaveCuponActivo] != despues[ClaveCuponActivo]
	if !cambioTexto && !cambioActivo {
		return nil
	}
	desc := DescripcionDelCupon(c.Activo, cambioActivo, cambioTexto, codigo, norm[4][1], norm[5][1])
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "sitio", "cupon_salida", desc,
		map[string]map[string]string{"antes": antes, "despues": despues})
	return nil
}

// DescripcionDelCupon es el renglón de la bitácora: qué pasó con el aviso,
// con el código y el descuento que quedaron a la vista.
func DescripcionDelCupon(activo, cambioActivo, cambioTexto bool, codigo, porcentaje, horas string) string {
	que := codigo + ", " + porcentaje + " % por " + horas + " h"
	switch {
	case cambioActivo && activo && cambioTexto:
		return "Encendió y cambió el aviso «No te vayas»: " + que
	case cambioActivo && activo:
		return "Encendió el aviso «No te vayas»: " + que
	case cambioActivo && cambioTexto:
		return "Apagó y cambió el aviso «No te vayas»: " + que
	case cambioActivo:
		return "Apagó el aviso «No te vayas»"
	default:
		return "Cambió el aviso «No te vayas»: " + que
	}
}
