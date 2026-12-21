package campanas

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"mjbj/internal/jsmath"
)

// Lo que pasó después de mandar una campaña (casos de la dueña, 48): quién
// la abrió, qué se vendió en los días siguientes a quienes la recibieron y
// quién se dio de baja.
//
// La apertura es un píxel servido por el propio sitio: ni terceros ni
// cookies, y no se guarda la IP ni el navegador, solo la hora de la primera
// vez. A quien se dio de baja no se le anota (ni se le manda: ProcesarTanda
// lo omite).

// DiasDeAtribucion son los días después de recibir la campaña en los que un
// pedido del cliente cuenta como venta que vino de ella.
const DiasDeAtribucion = 14

// RutaDelPixel es la dirección del píxel de un envío.
func RutaDelPixel(sitio, envio string) string {
	return strings.TrimSuffix(sitio, "/") + "/api/v1/campanas/" + envio + "/abierto"
}

// ConPixel agrega al HTML del correo la imagen de un píxel, al final del
// cuerpo. Va solo en lo que sale a los clientes: la vista previa y la prueba
// no lo llevan.
func ConPixel(html, url string) string {
	img := `<img src="` + url + `" width="1" height="1" alt="" style="display:block;width:1px;height:1px;border:0;" />`
	if i := strings.LastIndex(html, "</body>"); i >= 0 {
		return html[:i] + img + html[i:]
	}
	return html + img
}

// gifTransparente es un GIF de 1×1 transparente.
var gifTransparente, _ = base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")

// MarcarAbierto anota la primera apertura de un envío que salió, si la
// dirección no se dio de baja.
func (s *Servicio) MarcarAbierto(ctx context.Context, envio string) error {
	_, err := s.pool.Exec(ctx, `update campana_envios e set abierto_at = now()
		where e.id = $1 and e.abierto_at is null and e.estado = 'enviado'
		  and not exists (select 1 from bajas_de_correo b where b.email = lower(e.email))`, envio)
	return err
}

// Pixel escribe el GIF, sin caché (cada apertura se pide de nuevo).
type Pixel struct{}

func (Pixel) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(gifTransparente)
	return err
}

// VentaDeCampana es un pedido de alguien que recibió la campaña, hecho en
// los DiasDeAtribucion días siguientes.
type VentaDeCampana struct {
	PedidoID string    `json:"pedidoId"`
	Numero   string    `json:"numero"`
	Cliente  string    `json:"cliente"`
	Fecha    time.Time `json:"fecha"`
	Total    float64   `json:"total"`
	Abrio    bool      `json:"abrio"`
}

// Apertura es quién la abrió y cuándo.
type Apertura struct {
	Nombre    *string   `json:"nombre"`
	Email     string    `json:"email"`
	AbiertoAt time.Time `json:"abiertoAt"`
}

// ResultadosDeCampana es lo que se ve de una campaña ya mandada.
type ResultadosDeCampana struct {
	Enviados  int              `json:"enviados"`
	Abrieron  int              `json:"abrieron"`
	Compraron int              `json:"compraron"`
	Vendido   float64          `json:"vendido"`
	Bajas     int              `json:"bajas"`
	Dias      int              `json:"dias"`
	Ventas    []VentaDeCampana `json:"ventas"`
	Aperturas []Apertura       `json:"aperturas"`
}

// ventasAtribuidas son los pedidos (no cancelados) de los clientes que
// recibieron la campaña, hechos desde que les llegó y hasta
// DiasDeAtribucion días después. Un pedido cuenta una vez aunque el cliente
// tenga dos direcciones en la campaña.
const ventasAtribuidas = `select distinct on (o.id) o.id, o.numero, coalesce(nullif(c.razon_social, ''), c.nombre, o.contacto_nombre),
	  o.created_at, o.total, bool_or(e.abierto_at is not null) over (partition by o.id)
	from campana_envios e
	join orders o on o.customer_id = e.customer_id and o.estado <> 'cancelado'
	  and o.created_at >= e.enviado_at and o.created_at < e.enviado_at + make_interval(days => $2)
	left join customers c on c.id = o.customer_id
	where e.campana_id = $1 and e.estado = 'enviado' and e.customer_id is not null`

// Resultados arma los números de una campaña.
func (s *Servicio) Resultados(ctx context.Context, id string) (ResultadosDeCampana, error) {
	r := ResultadosDeCampana{Dias: DiasDeAtribucion, Ventas: []VentaDeCampana{}, Aperturas: []Apertura{}}
	if err := s.pool.QueryRow(ctx, `select count(*) filter (where e.estado = 'enviado')::int,
		  count(*) filter (where e.estado = 'enviado' and e.abierto_at is not null)::int,
		  count(*) filter (where e.estado = 'enviado' and exists (select 1 from bajas_de_correo b
		    where b.email = lower(e.email) and b.created_at >= e.enviado_at))::int
		from campana_envios e where e.campana_id = $1`, id).Scan(&r.Enviados, &r.Abrieron, &r.Bajas); err != nil {
		return r, err
	}
	filas, err := s.pool.Query(ctx, `select v.* from (`+ventasAtribuidas+`) v order by 4 desc`, id, DiasDeAtribucion)
	if err != nil {
		return r, err
	}
	for filas.Next() {
		var v VentaDeCampana
		var total jsmath.Num
		if err := filas.Scan(&v.PedidoID, &v.Numero, &v.Cliente, &v.Fecha, &total, &v.Abrio); err != nil {
			filas.Close()
			return r, err
		}
		v.Total = total.F()
		r.Vendido = float64(r.Vendido + v.Total)
		r.Ventas = append(r.Ventas, v)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return r, err
	}
	r.Vendido = jsmath.Redondear2(r.Vendido)
	if err := s.pool.QueryRow(ctx, `select count(distinct o.customer_id)::int from (`+ventasAtribuidas+`) v
		join orders o on o.id = v.id`, id, DiasDeAtribucion).Scan(&r.Compraron); err != nil {
		return r, err
	}
	if len(r.Ventas) > 50 {
		r.Ventas = r.Ventas[:50]
	}
	filas, err = s.pool.Query(ctx, `select nombre, email, abierto_at from campana_envios
		where campana_id = $1 and abierto_at is not null order by abierto_at desc limit 100`, id)
	if err != nil {
		return r, err
	}
	defer filas.Close()
	for filas.Next() {
		var a Apertura
		if err := filas.Scan(&a.Nombre, &a.Email, &a.AbiertoAt); err != nil {
			return r, err
		}
		r.Aperturas = append(r.Aperturas, a)
	}
	return r, filas.Err()
}
