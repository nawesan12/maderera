// Package contenido es lo que la maderera edita del sitio sin un despliegue:
// los ajustes (textos, teléfonos), las promociones bancarias, los banners y
// las reseñas de productos. Es lib/dal/contenido.ts, banners.ts, resenas.ts y
// las acciones de app/admin/contenido, con las mismas formas de respuesta.
package contenido

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/bloques"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	reglasdel "mjbj/internal/reglas"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
	"mjbj/internal/whatsapp"
)

// Servicio lee y edita el contenido.
type Servicio struct {
	pool  *pgxpool.Pool
	q     *sqlc.Queries
	disco *subidas.Disco
	log   *slog.Logger
	// panel avisa al teléfono del personal (una consulta de Contacto).
	panel Avisador
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, disco *subidas.Disco, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), disco: disco, log: log}
}

var argentina = func() *time.Location {
	l, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		return time.FixedZone("ART", -3*3600)
	}
	return l
}()

// --- lo público ---

// Ajustes es ajustesDelSitio: clave → valor.
func (s *Servicio) Ajustes(ctx context.Context) (map[string]string, error) {
	filas, err := s.q.Ajustes(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(filas))
	for _, f := range filas {
		out[f.Clave] = f.Valor
	}
	return out, nil
}

// PromoVigente es la de la portada y el mostrador.
type PromoVigente struct {
	ID            string  `json:"id"`
	Medio         string  `json:"medio"`
	Titulo        string  `json:"titulo"`
	Detalle       string  `json:"detalle"`
	Dias          string  `json:"dias"`
	VigenciaHasta string  `json:"vigenciaHasta"`
	QuienPaga     string  `json:"quienPaga"`
	ImagenURL     *string `json:"imagenUrl"`
	// Porcentaje es lo que descuenta la que pone la maderera (00751): el
	// mostrador lo aplica de un toque. Nil en la que paga el banco.
	Porcentaje *float64 `json:"porcentaje"`
}

// Promos es promosVigentes: activas y sin vencer. La fecha va escrita
// «dd/mm/aa» en hora de Buenos Aires (el TS la escribía en la hora del
// servidor, que en el contenedor es UTC: una promo que vence a las 23 de acá
// figuraba con el día siguiente).
func (s *Servicio) Promos(ctx context.Context) ([]PromoVigente, error) {
	filas, err := s.q.PromosVigentes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PromoVigente, len(filas))
	for i, f := range filas {
		p := PromoVigente{ID: f.ID, Medio: f.Medio, Titulo: f.Titulo, Detalle: f.Detalle, Dias: f.Dias,
			QuienPaga: string(f.QuienPaga), ImagenURL: f.ImagenUrl}
		if f.Porcentaje != nil && f.QuienPaga == sqlc.QuienPagaPromoNosotros {
			v := float64(*f.Porcentaje)
			p.Porcentaje = &v
		}
		if f.VigenciaHasta != nil {
			p.VigenciaHasta = f.VigenciaHasta.In(argentina).Format("02/01/06")
		}
		out[i] = p
	}
	return out, nil
}

// Banner es el que se publica.
type Banner struct {
	ID          string  `json:"id"`
	Etiqueta    string  `json:"etiqueta"`
	Titulo      string  `json:"titulo"`
	Bajada      string  `json:"bajada"`
	Enlace      *string `json:"enlace"`
	TextoEnlace string  `json:"textoEnlace"`
	ImagenURL   *string `json:"imagenUrl"`
	// La misma pieza para el celular; sin ella el teléfono usa ImagenURL.
	ImagenMovilURL *string `json:"imagenMovilUrl"`
	// Dónde va el texto en el carrusel: «izquierda-medio», «derecha-abajo»…
	PosicionTexto string    `json:"posicionTexto"`
	Actualizado   time.Time `json:"actualizado"`
}

// Banners es bannersDe: los de una ubicación, dentro de sus fechas.
func (s *Servicio) Banners(ctx context.Context, ubicacion string) ([]Banner, error) {
	filas, err := s.q.BannersPublicados(ctx, sqlc.UbicacionBanner(ubicacion))
	if err != nil {
		return nil, err
	}
	out := make([]Banner, len(filas))
	for i, f := range filas {
		out[i] = Banner{ID: f.ID, Etiqueta: f.Etiqueta, Titulo: f.Titulo, Bajada: f.Bajada, Enlace: f.Enlace,
			TextoEnlace: f.TextoEnlace, ImagenURL: f.ImagenUrl, ImagenMovilURL: f.ImagenMovilUrl, PosicionTexto: f.PosicionTexto,
			Actualizado: f.UpdatedAt}
	}
	return out, nil
}

// Resena es una reseña publicada.
type Resena struct {
	ID        string    `json:"id"`
	Nombre    string    `json:"nombre"`
	Estrellas int32     `json:"estrellas"`
	Texto     string    `json:"texto"`
	Fecha     time.Time `json:"fecha"`
}

// Resenas es resenasDelProducto: las publicadas, las 50 más nuevas.
func (s *Servicio) Resenas(ctx context.Context, productID string) ([]Resena, error) {
	filas, err := s.q.ResenasPublicadas(ctx, productID)
	if err != nil {
		return nil, err
	}
	out := make([]Resena, len(filas))
	for i, f := range filas {
		out[i] = Resena(f)
	}
	return out, nil
}

// Resumen es el promedio y el reparto por estrellas.
type Resumen struct {
	Promedio float64          `json:"promedio"`
	Cantidad int              `json:"cantidad"`
	Reparto  map[string]int32 `json:"reparto"`
}

// ResumenDeResenas es resumenDeResenas: nil si no hay ninguna publicada. El
// promedio con un decimal, redondeado como Math.round.
func (s *Servicio) ResumenDeResenas(ctx context.Context, productID string) (*Resumen, error) {
	filas, err := s.q.RepartoDeResenas(ctx, productID)
	if err != nil || len(filas) == 0 {
		return nil, err
	}
	r := &Resumen{Reparto: map[string]int32{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0}}
	suma := 0.0
	for _, f := range filas {
		r.Reparto[string(rune('0'+f.Estrellas))] = f.Cuantas
		r.Cantidad += int(f.Cuantas)
		suma = float64(suma + float64(f.Estrellas)*float64(f.Cuantas))
	}
	r.Promedio = jsmath.Round(float64(suma/float64(r.Cantidad)*10)) / 10
	if math.IsNaN(r.Promedio) {
		r.Promedio = 0
	}
	return r, nil
}

// --- las reseñas del cliente ---

// cliente es la ficha de quien pide (clienteDeLaSesion del TS).
func (s *Servicio) cliente(ctx context.Context, ses *auth.Sesion) (*sqlc.ClienteDelUsuarioRow, error) {
	c, err := s.q.ClienteDelUsuario(ctx, &ses.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// Resenables es productosQuePuedoResenar: lo comprado en pedidos entregados,
// con si ya se reseñó.
func (s *Servicio) Resenables(ctx context.Context, ses *auth.Sesion) ([]sqlc.ProductosResenablesRow, error) {
	c, err := s.cliente(ctx, ses)
	if err != nil || c == nil {
		return []sqlc.ProductosResenablesRow{}, err
	}
	filas, err := s.q.ProductosResenables(ctx, &c.ID)
	if filas == nil {
		filas = []sqlc.ProductosResenablesRow{}
	}
	return filas, err
}

// NuevaResena es lo que manda el cliente.
type NuevaResena struct {
	ProductID, OrderID string
	Estrellas          int
	Texto              string
}

// DejarResena es dejarResena: solo de un producto de un pedido entregado,
// una por compra, y queda pendiente hasta que alguien la publica. Devuelve el
// slug del producto, para que Next revalide su ficha.
func (s *Servicio) DejarResena(ctx context.Context, ses *auth.Sesion, r NuevaResena) (string, error) {
	c, err := s.cliente(ctx, ses)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "", plataforma.NuevoProblema(403, "Entrá con tu cuenta para dejar una reseña.")
	}
	if r.Estrellas < 1 || r.Estrellas > 5 {
		return "", plataforma.Invalido(map[string]string{"estrellas": "Elegí de una a cinco estrellas."})
	}
	texto := strings.TrimSpace(r.Texto)
	if utf8.RuneCountInString(texto) > 1000 {
		return "", plataforma.Invalido(map[string]string{"texto": "Quedó muy largo."})
	}
	ok, err := s.q.PuedeResenar(ctx, sqlc.PuedeResenarParams{CustomerID: &c.ID, ID: r.OrderID, ProductID: r.ProductID})
	if err != nil {
		return "", err
	}
	if !ok {
		return "", plataforma.NuevoProblema(422, "Solo se pueden reseñar los productos de un pedido que ya recibiste.")
	}
	if _, err := s.q.CrearResena(ctx, sqlc.CrearResenaParams{
		ProductID: r.ProductID, CustomerID: &c.ID, OrderID: r.OrderID, Estrellas: int32(r.Estrellas), Texto: texto, Nombre: c.Nombre,
	}); errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(409, "Ya dejaste una reseña de este producto en esa compra.")
	} else if err != nil {
		return "", err
	}
	slug, err := s.q.SlugDeProducto(ctx, r.ProductID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return slug, nil
}

// --- el panel ---

// enOtraPantalla son los ajustes que se cambian donde se usan, con su control
// propio: en «Textos del sitio» salían como un campo para escribir «no» o un
// número (mes simulado, M2S1-043 y M2S2-093). El bot y el número humano están
// en la configuración de WhatsApp, y el umbral de candidatos a baja, en
// Candidatos a dar de baja. Los dos de la tienda siguen viniendo: la tarjeta
// «Qué muestra el sitio» de Contenido los lee de acá, y sin ellos los daba
// por encendidos y solo ofrecía «Apagar» (mes 23).
var enOtraPantalla = map[string]bool{
	"whatsapp_bot":           true,
	"whatsapp_numero_humano": true,
	// La bandeja en el menú (01420): su interruptor está en Agente de Meta.
	"whatsapp_bandeja":               true,
	"catalogo.meses_sin_vender_baja": true,
	// El aviso «No te vayas» (00520) tiene su tarjeta en Contenido, con la
	// vista previa: suelto, el porcentaje era un campo de texto más.
	ClaveCuponActivo:     true,
	ClaveCuponTitulo:     true,
	ClaveCuponTexto:      true,
	ClaveCuponCodigo:     true,
	ClaveCuponPorcentaje: true,
	ClaveCuponHoras:      true,
	ClaveCuponMensaje:    true,
	ClaveCuponBoton:      true,
	ClaveCuponDestino:    true,
	ClaveCuponEnlace:     true,
	ClaveCuponCerrar:     true,
}

// interruptores son los ajustes de la tienda (migración 00093): valen «si» o
// «no», y la descripción es la de la bitácora.
var interruptores = map[string]string{
	"tienda_activa": "la tienda online",
	"stock_visible": "la disponibilidad en el sitio",
	"whatsapp_bot":  "las respuestas automáticas de WhatsApp",
	// 01420: con el número en la app WhatsApp Business, la bandeja no recibe.
	"whatsapp_bandeja": "la bandeja de WhatsApp en el panel",
}

// reglas son las reglas del negocio (migración 00104), con sus valores
// posibles: una regla con un valor cualquiera haría que el cálculo caiga en
// el de siempre sin que nadie se entere.
var reglas = map[string][]string{
	"ganancia_gastos": {"con_iva", "sin_iva"},
	// Retirada el 31/12/2026 (lo vendido es siempre lo cobrado: ver
	// reportes.renglonesVendidos). Queda en la lista para que la fila de la
	// 00104 no aparezca como un ajuste suelto; nadie la lee.
	"ganancia_descuento":      {"si", "no"},
	"anular_compra_con_pagos": {"a_cuenta", "bloquear"},
	// Lo que el mostrador deja de cobrar sin el PIN de un admin (T3,
	// migración 00141): mostrador.PorcentajeLibre lee estos tres.
	"descuento_sin_autorizacion_pct": {"0", "5", "10"},
}

// EsRegla dice si la clave es una regla del negocio (00104, 00141 o 00290):
// cambiarla queda en la bitácora con el antes y el después.
func EsRegla(clave string) bool {
	if _, ok := reglas[clave]; ok {
		return true
	}
	_, ok := reglasdel.Opciones[clave]
	return ok
}

// numericos son los ajustes que son una cantidad y tienen su pantalla: el
// tope de mensajes de WhatsApp (migración 00106) se cambia en la
// configuración de WhatsApp. Un texto ahí haría que Go use el de siempre.
var numericos = map[string]bool{
	"whatsapp_tope_mensajes": true,
}

// GuardarAjuste cambia un texto del sitio.
func (s *Servicio) GuardarAjuste(ctx context.Context, clave, valor string) error {
	_, err := s.GuardarAjusteNormalizado(ctx, clave, valor)
	return err
}

// numerosDeWhatsApp son los ajustes que son un número de WhatsApp: el de los
// botones del sitio y el de la persona que atiende cuando el bot deriva. Se
// aceptaba «abc» y los botones quedaban rotos (mes 23). El humano puede ir
// vacío (sin derivación).
var numerosDeWhatsApp = map[string]bool{"whatsapp_principal": false, "whatsapp_numero_humano": true}

// NumeroDeWhatsApp lleva lo escrito a la forma de wa.me, **con el 9**:
// «223 590-3118», «0223 15-590-3118» o «+54 9 223 590-3118» quedan
// 5492235903118. Antes «223 590-3118» quedaba 542235903118, sin el 9 de
// celular, y los botones del sitio abrían WhatsApp con un número que no existe
// (panel sin objeciones, 17/12/2026). La regla es la de la bandeja
// (whatsapp.AWaId); un número de otro país con su código entero queda como
// vino. Vacío, "" y true; lo que no es un número, false.
func NumeroDeWhatsApp(v string) (string, bool) {
	d := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '(', ')', '.', '+', '\u00a0':
			return -1
		}
		return r
	}, v)
	if d == "" {
		return "", true
	}
	for _, r := range d {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	if n := whatsapp.AWaId(v); n != "" {
		return n, true
	}
	if !strings.HasPrefix(d, "54") && len(d) >= 12 && len(d) <= 15 {
		return d, true
	}
	return "", false
}

// GuardarAjusteNormalizado guarda el ajuste y devuelve cómo quedó escrito.
func (s *Servicio) GuardarAjusteNormalizado(ctx context.Context, clave, valor string) (string, error) {
	if vacioVale, ok := numerosDeWhatsApp[clave]; ok {
		n, bien := NumeroDeWhatsApp(valor)
		if !bien || (n == "" && !vacioVale) {
			return "", plataforma.Invalido(map[string]string{"valor": "Poné el número con la característica, por ejemplo 223 590-3118."})
		}
		valor = n
	}
	if clave == ClaveMailsDelReporte {
		mails, ok := MailsDeLaLista(valor)
		if !ok {
			return "", plataforma.Invalido(map[string]string{"valor": "Revisá los mails: uno o varios, separados por coma."})
		}
		valor = strings.Join(mails, ", ")
	}
	if v, delCupon, err := campoDelCupon(clave, valor); delCupon {
		if err != nil {
			return "", err
		}
		valor = v
	}
	return valor, s.guardarAjuste(ctx, clave, valor)
}

// ClaveMailsDelReporte es a quién le llega el reporte semanal del catálogo
// de Moldava (00499): uno o varios mails, separados por coma. Vacío, a la
// casilla de la maderera (EMAIL_CONTACTO). Nahuel, 8/12/2026: «configurable».
const ClaveMailsDelReporte = "mails_reporte_catalogo"

// MailsDeLaLista separa una lista de mails por coma, punto y coma o renglón,
// sin repetir. Vacía vale (queda la casilla de la maderera); uno mal escrito,
// no.
func MailsDeLaLista(v string) ([]string, bool) {
	out := []string{}
	for _, m := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == ' ' }) {
		m = strings.ToLower(strings.TrimSpace(m))
		if m == "" {
			continue
		}
		a, err := mail.ParseAddress(m)
		if err != nil || a.Address != m || !strings.Contains(m[strings.LastIndex(m, "@"):], ".") {
			return nil, false
		}
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out, true
}

func (s *Servicio) guardarAjuste(ctx context.Context, clave, valor string) error {
	if clave == "" || utf8.RuneCountInString(clave) > 60 || utf8.RuneCountInString(valor) > 500 {
		return plataforma.Invalido(map[string]string{"valor": "No se pudo guardar: el texto no puede pasar de 500 letras."})
	}
	if _, ok := interruptores[clave]; ok && valor != "si" && valor != "no" {
		return plataforma.Invalido(map[string]string{"valor": "Este ajuste solo puede estar encendido o apagado."})
	}
	if numericos[clave] {
		if n, err := strconv.Atoi(valor); err != nil || n < 0 {
			return plataforma.Invalido(map[string]string{"valor": "Tiene que ser un número entero."})
		}
	}
	if posibles, ok := reglas[clave]; ok && !slices.Contains(posibles, valor) {
		return plataforma.Invalido(map[string]string{"valor": "Ese valor no es una de las opciones."})
	}
	if _, ok := reglasdel.Opciones[clave]; ok && !reglasdel.Valida(clave, valor) {
		return plataforma.Invalido(map[string]string{"valor": "Ese valor no es una de las opciones."})
	}
	n, err := s.q.GuardarAjuste(ctx, sqlc.GuardarAjusteParams{Clave: clave, Valor: valor})
	if err != nil {
		return err
	}
	if n == 0 {
		return plataforma.NuevoProblema(404, "Ese ajuste no existe.")
	}
	return nil
}

// Moderar publica, rechaza o devuelve a pendiente una reseña. Devuelve el
// slug del producto.
func (s *Servicio) Moderar(ctx context.Context, ses *auth.Sesion, id, estado, motivo string) (string, error) {
	var motivoRechazo *string
	if estado == "rechazada" {
		if m := strings.TrimSpace(motivo); m != "" {
			if utf8.RuneCountInString(m) > 300 {
				return "", plataforma.Invalido(map[string]string{"motivo": "El motivo es muy largo."})
			}
			motivoRechazo = &m
		}
	}
	productID, err := s.q.ModerarResena(ctx, sqlc.ModerarResenaParams{
		ID: id, Estado: sqlc.EstadoResena(estado), MotivoRechazo: motivoRechazo, ResueltoPor: &ses.UserID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa reseña no existe.")
	}
	if err != nil {
		return "", err
	}
	slug, _ := s.q.SlugDeProducto(ctx, productID)
	// La moderación de una reseña de producto queda en la bitácora, como la
	// del negocio (mes simulado, M2S3-017).
	var producto string
	_ = s.pool.QueryRow(ctx, `SELECT name FROM products WHERE id = $1`, productID).Scan(&producto)
	que := map[string]string{"publicada": "Publicó", "rechazada": "Rechazó", "pendiente": "Volvió a pendiente"}[estado]
	if que == "" {
		que = "Cambió"
	}
	desc := que + " una reseña de " + producto
	if motivoRechazo != nil {
		desc += ": " + *motivoRechazo
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "resena_producto", id, desc, nil)
	return slug, nil
}

// fechaDelFormulario convierte «2026-10-24» en esa hora del día en Buenos
// Aires (el TS usaba la hora del servidor, UTC en el contenedor).
func fechaDelFormulario(v string, hora, minuto, segundo int) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	d, err := time.ParseInLocation("2006-01-02", v, argentina)
	if err != nil {
		return nil, err
	}
	t := time.Date(d.Year(), d.Month(), d.Day(), hora, minuto, segundo, 0, argentina)
	return &t, nil
}

// Imagen es una imagen subida con el formulario.
type Imagen struct {
	Datos []byte
	Tipo  string
}

// guardarImagen sube la imagen (si vino) y devuelve la URL nueva.
func (s *Servicio) guardarImagen(img *Imagen, prefijo string) (*string, error) {
	return s.guardarImagenDe(img, prefijo, "imagen")
}

// guardarImagenDe es guardarImagen con el error en otro campo del formulario.
func (s *Servicio) guardarImagenDe(img *Imagen, prefijo, campo string) (*string, error) {
	if img == nil || len(img.Datos) == 0 {
		return nil, nil
	}
	url, err := s.disco.GuardarImagen(img.Datos, img.Tipo, prefijo)
	if err != nil {
		return nil, subidaInvalida(campo, err)
	}
	return &url, nil
}

// subidaInvalida: un archivo que el disco rechaza (vacío, pesado, de otro
// tipo) es un error del formulario, con su mensaje en el campo.
func subidaInvalida(campo string, err error) error {
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return plataforma.Invalido(map[string]string{campo: e.Mensaje})
	}
	return err
}

func (s *Servicio) borrarImagenVieja(previa *string, nueva *string) {
	if previa != nil && (nueva == nil || *previa != *nueva) {
		if err := s.disco.Borrar(*previa); err != nil {
			s.log.Warn("no se pudo borrar la imagen vieja", "url", *previa, "error", err)
		}
	}
}

// --- banners ---

// FormBanner es el formulario del banner.
type FormBanner struct {
	ID                                          string
	Ubicacion, Etiqueta, Titulo, Bajada, Enlace string
	TextoEnlace, Desde, Hasta                   string
	Orden                                       int
	Activo                                      bool
	Imagen                                      *Imagen
	// La versión para el celular, y si se saca la que tenía.
	ImagenMovil       *Imagen
	QuitarImagenMovil bool
	// «texto» o «imagen» (la pieza sola). Vacío, como antes del 8/12/2026:
	// el título es opcional si hay imagen.
	Modo string
	// Dónde va el texto. Vacío es a la izquierda y al medio.
	PosicionTexto string
}

// posicionesDelTexto son las nueve de la grilla del panel; las mismas del
// CHECK de la 00481.
var posicionesDelTexto = []string{
	"izquierda-arriba", "centro-arriba", "derecha-arriba",
	"izquierda-medio", "centro-medio", "derecha-medio",
	"izquierda-abajo", "centro-abajo", "derecha-abajo",
}

// normalizarEnlace deja el enlace de un banner listo para guardar, o dice que
// no sirve: una dirección del sitio («/…») o una de afuera completa. La regla
// vive en internal/bloques, que la comparte con los botones de las crónicas.
func normalizarEnlace(v string) (string, bool) { return bloques.NormalizarEnlace(v) }

// GuardarBanner crea o edita un banner, con su imagen.
//
// **El título es opcional si hay imagen.** En el carrusel de la portada un
// banner puede ser la pieza gráfica sola, diseñada afuera con el texto adentro
// (pedido de la clienta, 8/12/2026). Sin imagen, el título es lo único que
// tiene para mostrar.
//
// Devuelve el id: el de un banner nuevo es el que el editor del carrusel deja
// elegido para seguir editándolo.
func (s *Servicio) GuardarBanner(ctx context.Context, ses *auth.Sesion, f FormBanner) (string, error) {
	recorte := func(v string) string { return strings.TrimSpace(v) }
	f.Etiqueta, f.Titulo, f.Bajada, f.Enlace, f.TextoEnlace = recorte(f.Etiqueta), recorte(f.Titulo), recorte(f.Bajada), recorte(f.Enlace), recorte(f.TextoEnlace)
	largo := utf8.RuneCountInString
	// Solo imagen: la pieza ya trae el texto adentro. Lo que se haya tipeado
	// antes de cambiar de modo no se guarda —en el sitio no se vería—, salvo
	// la bajada, que es lo que la imagen dice para quien no la ve (el lector
	// de pantalla la lee como nombre del enlace).
	if f.Modo == "imagen" {
		f.Titulo, f.Etiqueta, f.TextoEnlace = "", "", ""
	}
	if f.PosicionTexto == "" {
		f.PosicionTexto = "izquierda-medio"
	}
	enlaceLimpio, enlaceOk := normalizarEnlace(f.Enlace)
	switch {
	case f.Ubicacion != "franja" && f.Ubicacion != "portada" && f.Ubicacion != "catalogo":
		return "", plataforma.Invalido(map[string]string{"ubicacion": "Elegí dónde va el aviso."})
	case f.Modo != "" && f.Modo != "texto" && f.Modo != "imagen":
		return "", plataforma.Invalido(map[string]string{"modo": "Elegí si lleva texto o es la imagen sola."})
	case !slices.Contains(posicionesDelTexto, f.PosicionTexto):
		return "", plataforma.Invalido(map[string]string{"posicionTexto": "Elegí dónde va el texto."})
	case f.Modo == "texto" && largo(f.Titulo) < 2:
		return "", plataforma.Invalido(map[string]string{"titulo": "Poné el título."})
	case !enlaceOk:
		return "", plataforma.Invalido(map[string]string{"enlace": "Poné una dirección del sitio (/catalogo…) o una completa (https://…)."})
	case largo(f.Titulo) > 120:
		return "", plataforma.Invalido(map[string]string{"titulo": "El título quedó muy largo."})
	case largo(f.Titulo) == 1:
		return "", plataforma.Invalido(map[string]string{"titulo": "Poné el texto del aviso."})
	case largo(f.Etiqueta) > 30 || largo(f.Bajada) > 200 || largo(f.Enlace) > 300 || largo(f.TextoEnlace) > 40:
		return "", plataforma.Invalido(map[string]string{"titulo": "Revisá los datos: algún texto quedó muy largo."})
	case f.Orden < 0 || f.Orden > 99:
		return "", plataforma.Invalido(map[string]string{"orden": "El orden va de 0 a 99."})
	}
	if err := s.controlarPagina(ctx, enlaceLimpio, "enlace"); err != nil {
		return "", err
	}
	var err error
	desde, err1 := fechaDelFormulario(f.Desde, 0, 0, 0)
	hasta, err2 := fechaDelFormulario(f.Hasta, 23, 59, 59)
	if err1 != nil || err2 != nil {
		return "", plataforma.Invalido(map[string]string{"desde": "Revisá la fecha."})
	}
	if desde != nil && hasta != nil && hasta.Before(*desde) {
		return "", plataforma.Invalido(map[string]string{"hasta": "La fecha de fin es anterior a la de inicio."})
	}
	var enlace *string
	if enlaceLimpio != "" {
		enlace = &enlaceLimpio
	}
	var previo sqlc.Banner
	if f.ID != "" {
		previo, err = s.q.BannerPorID(ctx, f.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", plataforma.NuevoProblema(404, "Ya no está: alguien lo borró recién.")
		}
		if err != nil {
			return "", err
		}
	}
	if f.Modo == "imagen" && f.Imagen == nil && previo.ImagenUrl == nil {
		return "", plataforma.Invalido(map[string]string{"imagen": "Subí la imagen."})
	}
	if f.Titulo == "" && f.Imagen == nil && previo.ImagenUrl == nil {
		return "", plataforma.Invalido(map[string]string{"titulo": "Poné un título o subí una imagen."})
	}
	nueva, err := s.guardarImagen(f.Imagen, "banner")
	if err != nil {
		return "", err
	}
	nuevaMovil, err := s.guardarImagenDe(f.ImagenMovil, "banner-movil", "imagenMovil")
	if err != nil {
		s.borrarImagenVieja(nueva, nil)
		return "", err
	}
	detalle := map[string]any{"ubicacion": f.Ubicacion, "etiqueta": f.Etiqueta, "titulo": f.Titulo, "bajada": f.Bajada,
		"enlace": enlace, "textoEnlace": f.TextoEnlace, "posicionTexto": f.PosicionTexto, "desde": desde, "hasta": hasta, "orden": f.Orden, "activo": f.Activo}
	if f.ID == "" {
		id, err := s.q.CrearBanner(ctx, sqlc.CrearBannerParams{
			Ubicacion: sqlc.UbicacionBanner(f.Ubicacion), Etiqueta: f.Etiqueta, Titulo: f.Titulo, Bajada: f.Bajada,
			Enlace: enlace, TextoEnlace: f.TextoEnlace, Desde: desde, Hasta: hasta, Orden: int32(f.Orden), Activo: f.Activo, ImagenUrl: nueva,
			ImagenMovilUrl: nuevaMovil, PosicionTexto: f.PosicionTexto,
		})
		if err != nil {
			return "", err
		}
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "banner", id, `Banner en `+f.Ubicacion+`: `+nombreDeBanner(f.Titulo), detalle)
		return id, nil
	}
	imagen := previo.ImagenUrl
	if nueva != nil {
		imagen = nueva
	}
	movil := previo.ImagenMovilUrl
	switch {
	case nuevaMovil != nil:
		movil = nuevaMovil
	case f.QuitarImagenMovil:
		movil = nil
	}
	if err := s.q.EditarBanner(ctx, sqlc.EditarBannerParams{
		ID: f.ID, Ubicacion: sqlc.UbicacionBanner(f.Ubicacion), Etiqueta: f.Etiqueta, Titulo: f.Titulo, Bajada: f.Bajada,
		Enlace: enlace, TextoEnlace: f.TextoEnlace, Desde: desde, Hasta: hasta, Orden: int32(f.Orden), Activo: f.Activo, ImagenUrl: imagen,
		ImagenMovilUrl: movil, PosicionTexto: f.PosicionTexto,
	}); err != nil {
		return "", err
	}
	if nueva != nil {
		s.soltarImagenDeBanner(ctx, previo.ImagenUrl, nueva)
	}
	if movil != previo.ImagenMovilUrl {
		s.soltarImagenDeBanner(ctx, previo.ImagenMovilUrl, movil)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "banner", f.ID, `Banner en `+f.Ubicacion+`: `+nombreDeBanner(f.Titulo), detalle)
	return f.ID, nil
}

// nombreDeBanner es cómo se nombra en la bitácora: el título, o que es una
// imagen sola.
func nombreDeBanner(titulo string) string {
	if titulo == "" {
		return "imagen sin título"
	}
	return `"` + titulo + `"`
}

// BorrarBanner borra el banner y su imagen.
func (s *Servicio) BorrarBanner(ctx context.Context, ses *auth.Sesion, id string) error {
	previo, err := s.q.BannerPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Ya no está: alguien lo borró recién.")
	}
	if err != nil {
		return err
	}
	if err := s.q.BorrarBanner(ctx, id); err != nil {
		return err
	}
	s.soltarImagenDeBanner(ctx, previo.ImagenUrl, nil)
	s.soltarImagenDeBanner(ctx, previo.ImagenMovilUrl, nil)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "banner", id, `Banner borrado: `+nombreDeBanner(previo.Titulo), nil)
	return nil
}

// soltarImagenDeBanner borra del disco la imagen que el banner dejó de usar,
// salvo que la siga usando otro: una copia hecha con «Duplicar» comparte las
// imágenes del original, y borrar uno no puede dejar al otro sin foto.
func (s *Servicio) soltarImagenDeBanner(ctx context.Context, previa *string, nueva *string) {
	if previa == nil || (nueva != nil && *previa == *nueva) {
		return
	}
	enUso, err := s.q.ImagenDeBannerEnUso(ctx, previa)
	if err != nil {
		s.log.Warn("no se pudo ver si la imagen sigue en uso", "url", *previa, "error", err)
		return
	}
	if !enUso {
		s.borrarImagenVieja(previa, nueva)
	}
}

// MaximoDeBanners es cuántos se ordenan de una vez: el orden va de 0 a 99.
const MaximoDeBanners = 100

// OrdenarBanners deja los banners de la ubicación en el orden de `ids` (el
// editor del carrusel: se arrastran las diapositivas). La lista tiene que
// traerlos a todos: si alguien sumó o borró uno mientras se arrastraba, se
// pide recargar en vez de dejar dos en el mismo lugar.
func (s *Servicio) OrdenarBanners(ctx context.Context, ses *auth.Sesion, ubicacion string, ids []string) error {
	if ubicacion != "franja" && ubicacion != "portada" && ubicacion != "catalogo" {
		return plataforma.Invalido(map[string]string{"ubicacion": "Elegí dónde va el aviso."})
	}
	if len(ids) > MaximoDeBanners {
		return plataforma.Invalido(map[string]string{"ids": "Son demasiados para ordenar de una vez."})
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Uno a la vez por ubicación: dos pestañas soltando a la vez dejaban
		// la mezcla de los dos órdenes.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('banners:' || $1))`, ubicacion); err != nil {
			return err
		}
		actuales, err := q.IDsDeBannersDe(ctx, sqlc.UbicacionBanner(ubicacion))
		if err != nil {
			return err
		}
		if !mismosIDs(actuales, ids) {
			return plataforma.NuevoProblema(http.StatusConflict, "Las diapositivas cambiaron mientras las ordenabas. Recargá la pantalla y probá de nuevo.")
		}
		for pos, id := range ids {
			if err := q.OrdenarBanner(ctx, sqlc.OrdenarBannerParams{ID: id, Orden: int32(pos)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "banner", ids[0], `Reordenó los banners de `+ubicacion, map[string]any{"ids": ids})
	return nil
}

// mismosIDs dice si las dos listas tienen los mismos ids, sin repetir.
func mismosIDs(a, b []string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	vistos := make(map[string]bool, len(a))
	for _, x := range a {
		vistos[x] = true
	}
	for _, x := range b {
		if !vistos[x] {
			return false
		}
		delete(vistos, x)
	}
	return true
}

// PrenderBanner lo prende o lo apaga sin tocar lo demás: el interruptor de la
// tira del carrusel no manda el formulario entero.
func (s *Servicio) PrenderBanner(ctx context.Context, ses *auth.Sesion, id string, activo bool) error {
	previo, err := s.q.BannerPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Ya no está: alguien lo borró recién.")
	}
	if err != nil {
		return err
	}
	if _, err := s.q.PrenderBanner(ctx, sqlc.PrenderBannerParams{ID: id, Activo: activo}); err != nil {
		return err
	}
	que := "Apagó"
	if activo {
		que = "Prendió"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "banner", id, que+` el banner `+nombreDeBanner(previo.Titulo), map[string]any{"activo": activo})
	return nil
}

// DuplicarBanner hace una copia justo después del original, **apagada**:
// la copia es para cambiarle algo, y no tiene que salir en la portada repetida
// mientras tanto. Comparte las imágenes (ver soltarImagenDeBanner).
func (s *Servicio) DuplicarBanner(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var nuevo string
	var original sqlc.Banner
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		original, err = q.BannerPorID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "Ya no está: alguien lo borró recién.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('banners:' || $1))`, string(original.Ubicacion)); err != nil {
			return err
		}
		ids, err := q.IDsDeBannersDe(ctx, original.Ubicacion)
		if err != nil {
			return err
		}
		if len(ids) >= MaximoDeBanners {
			return plataforma.Invalido(map[string]string{"id": "Ya hay demasiados en este lugar: borrá alguno antes."})
		}
		nuevo, err = q.CrearBanner(ctx, sqlc.CrearBannerParams{
			Ubicacion: original.Ubicacion, Etiqueta: original.Etiqueta, Titulo: original.Titulo, Bajada: original.Bajada,
			Enlace: original.Enlace, TextoEnlace: original.TextoEnlace, Desde: original.Desde, Hasta: original.Hasta,
			Orden: original.Orden, Activo: false, ImagenUrl: original.ImagenUrl, ImagenMovilUrl: original.ImagenMovilUrl,
			PosicionTexto: original.PosicionTexto,
		})
		if err != nil {
			return err
		}
		// Se numeran todos de nuevo, con la copia pegada al original.
		orden := make([]string, 0, len(ids)+1)
		for _, x := range ids {
			orden = append(orden, x)
			if x == id {
				orden = append(orden, nuevo)
			}
		}
		for pos, x := range orden {
			if err := q.OrdenarBanner(ctx, sqlc.OrdenarBannerParams{ID: x, Orden: int32(pos)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "banner", nuevo, `Duplicó el banner `+nombreDeBanner(original.Titulo), map[string]any{"original": id})
	return nuevo, nil
}

// --- promociones bancarias ---

// FormPromo es el formulario de la promoción.
type FormPromo struct {
	ID                                      string
	Medio, Titulo, Detalle, Dias, QuienPaga string
	VigenciaDesde, VigenciaHasta            string
	// Porcentaje: el descuento de la que pone la maderera («20»); vacío en
	// la del banco.
	Porcentaje           string
	Orden                int
	Activo, QuitarImagen bool
	Imagen               *Imagen
}

// GuardarPromo crea o edita una promoción bancaria.
func (s *Servicio) GuardarPromo(ctx context.Context, ses *auth.Sesion, f FormPromo) error {
	f.Medio, f.Titulo, f.Detalle, f.Dias = strings.TrimSpace(f.Medio), strings.TrimSpace(f.Titulo), strings.TrimSpace(f.Detalle), strings.TrimSpace(f.Dias)
	largo := utf8.RuneCountInString
	switch {
	case largo(f.Medio) < 2 || largo(f.Medio) > 60:
		return plataforma.Invalido(map[string]string{"medio": "Poné con qué se paga."})
	case largo(f.Titulo) < 2 || largo(f.Titulo) > 120:
		return plataforma.Invalido(map[string]string{"titulo": "Poné el beneficio en una línea."})
	case largo(f.Detalle) > 600 || largo(f.Dias) > 60:
		return plataforma.Invalido(map[string]string{"detalle": "Revisá los datos: algún texto quedó muy largo."})
	case f.QuienPaga != "banco" && f.QuienPaga != "nosotros":
		return plataforma.Invalido(map[string]string{"quienPaga": "Decí quién pone el descuento: el banco o la maderera."})
	case f.Orden < 0 || f.Orden > 99:
		return plataforma.Invalido(map[string]string{"orden": "El orden va de 0 a 99."})
	}
	// La promo vale todo el último día, y desde la primera hora del primero.
	hasta, err := fechaDelFormulario(f.VigenciaHasta, 23, 59, 59)
	if err != nil {
		return plataforma.Invalido(map[string]string{"vigenciaHasta": "Revisá la fecha."})
	}
	desde, err := fechaDelFormulario(f.VigenciaDesde, 0, 0, 0)
	if err != nil {
		return plataforma.Invalido(map[string]string{"vigenciaDesde": "Revisá la fecha."})
	}
	if desde != nil && hasta != nil && hasta.Before(*desde) {
		return plataforma.Invalido(map[string]string{"vigenciaHasta": "Termina antes de empezar: revisá las fechas."})
	}
	var porcentaje *jsmath.Num
	if t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(f.Porcentaje), "%")); t != "" && f.QuienPaga == "nosotros" {
		v, err := strconv.ParseFloat(strings.Replace(t, ",", ".", 1), 64)
		if err != nil || !(v > 0) || v > 100 {
			return plataforma.Invalido(map[string]string{"porcentaje": "El descuento va de 1 a 100 %."})
		}
		n := jsmath.Num(jsmath.Round(v*100) / 100)
		porcentaje = &n
	}
	nueva, err := s.guardarImagen(f.Imagen, "promo")
	if err != nil {
		return err
	}
	detalle := map[string]any{"medio": f.Medio, "titulo": f.Titulo, "detalle": f.Detalle, "dias": f.Dias,
		"quienPaga": f.QuienPaga, "vigenciaDesde": desde, "vigenciaHasta": hasta, "porcentaje": porcentaje, "orden": f.Orden, "activo": f.Activo}
	if f.ID == "" {
		imagen := nueva
		if f.QuitarImagen {
			imagen = nil
		}
		id, err := s.q.CrearPromo(ctx, sqlc.CrearPromoParams{
			Medio: f.Medio, Titulo: f.Titulo, Detalle: f.Detalle, Dias: f.Dias, QuienPaga: sqlc.QuienPagaPromo(f.QuienPaga),
			VigenciaHasta: hasta, Orden: int32(f.Orden), Activo: f.Activo, ImagenUrl: imagen,
			VigenciaDesde: desde, Porcentaje: porcentaje,
		})
		if err != nil {
			return err
		}
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "promo_bancaria", id, "Promoción de "+f.Medio+`: "`+f.Titulo+`"`, detalle)
		return nil
	}
	previa, err := s.q.PromoPorID(ctx, f.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Esa promoción ya no está.")
	}
	if err != nil {
		return err
	}
	imagen := previa.ImagenUrl
	cambio := false
	if nueva != nil {
		imagen, cambio = nueva, true
	}
	if f.QuitarImagen {
		imagen, cambio = nil, true
	}
	if err := s.q.EditarPromo(ctx, sqlc.EditarPromoParams{
		ID: f.ID, Medio: f.Medio, Titulo: f.Titulo, Detalle: f.Detalle, Dias: f.Dias, QuienPaga: sqlc.QuienPagaPromo(f.QuienPaga),
		VigenciaHasta: hasta, Orden: int32(f.Orden), Activo: f.Activo, ImagenUrl: imagen,
		VigenciaDesde: desde, Porcentaje: porcentaje,
	}); err != nil {
		return err
	}
	if cambio {
		s.borrarImagenVieja(previa.ImagenUrl, imagen)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "promo_bancaria", f.ID, "Promoción de "+f.Medio+`: "`+f.Titulo+`"`, detalle)
	return nil
}

// BorrarPromo borra la promoción y su imagen.
func (s *Servicio) BorrarPromo(ctx context.Context, ses *auth.Sesion, id string) error {
	previa, err := s.q.PromoPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Esa promoción ya no está.")
	}
	if err != nil {
		return err
	}
	if err := s.q.BorrarPromo(ctx, id); err != nil {
		return err
	}
	s.borrarImagenVieja(previa.ImagenUrl, nil)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "promo_bancaria", id, "Promoción borrada: "+previa.Medio+` — "`+previa.Titulo+`"`, nil)
	return nil
}
