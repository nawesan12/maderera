package pedidos

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/entregas"
	"mjbj/internal/faltantes"
	"mjbj/internal/fiscal"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/reglas"
	"mjbj/internal/ventas"
	"mjbj/internal/ventas/fragmentos"
	"mjbj/internal/zodjs"
)

// Las lecturas de lib/dal/admin/ventas.ts, con los mismos nombres de campo.
// Los numeric de las fichas van como texto («1500.00»), como los leía
// drizzle; los totales de los listados, como número.

type argumentos []any

func (a *argumentos) poner(v any) string {
	*a = append(*a, v)
	return fmt.Sprintf("$%d", len(*a))
}

// coincide es coincideBusqueda (lib/busqueda.ts): cada palabra (hasta seis)
// en alguna de las columnas, sin tildes.
func (a *argumentos) coincide(texto string, columnas ...string) string {
	terminos := strings.FieldsFunc(zodjs.TrimJS(texto), zodjs.EspacioJS)
	if len(terminos) > 6 {
		terminos = terminos[:6]
	}
	if len(terminos) == 0 {
		return ""
	}
	var porTermino []string
	for _, t := range terminos {
		p := a.poner("%" + t + "%")
		var col []string
		for _, c := range columnas {
			col = append(col, "f_unaccent("+c+") ILIKE f_unaccent("+p+")")
		}
		porTermino = append(porTermino, "("+strings.Join(col, " OR ")+")")
	}
	return "(" + strings.Join(porTermino, " AND ") + ")"
}

// telefonoEscrito es una búsqueda que es solo un teléfono con sus espacios,
// guiones, paréntesis o el «+» (diez dígitos o más: un número de
// presupuesto como «2026-0069» no pasa).
var (
	telefonoEscrito = regexp.MustCompile(`^\s*\+?[\d\s().-]+$`)
	noDigitos       = regexp.MustCompile(`\D`)
)

func donde(condiciones []string) string {
	if len(condiciones) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(condiciones, " AND ")
}

// Filtros son los de los dos listados.
type Filtros struct {
	Busqueda, Estado, Sucursal string
}

/* ------------------------------ presupuestos ------------------------------ */

// PresupuestoListado es una tarjeta del listado de presupuestos.
type PresupuestoListado struct {
	ID            string     `json:"id"`
	Numero        string     `json:"numero"`
	Cliente       string     `json:"cliente"`
	Empresa       *string    `json:"empresa"`
	CustomerID    *string    `json:"customerId"`
	Sucursal      *string    `json:"sucursal"`
	Estado        string     `json:"estado"`
	Origen        string     `json:"origen"`
	Total         float64    `json:"total"`
	Items         int        `json:"items"`
	Asesor        *string    `json:"asesor"`
	CreatedAt     time.Time  `json:"createdAt"`
	ValidoHasta   *time.Time `json:"validoHasta"`
	Vencido       bool       `json:"vencido"`
	RespondeHasta *time.Time `json:"respondeHasta"`
	NecesitaPara  *time.Time `json:"necesitaPara"`
	Plazo         *Plazo     `json:"plazo"`
	PedidoID      *string    `json:"pedidoId"`
	NumeroPedido  *string    `json:"numeroPedido"`
}

// PresupuestosPorPagina es el tope de una página de presupuestos.
const PresupuestosPorPagina = 30

// MinutosDeRecienHecho: cuánto tiempo un presupuesto nuevo encabeza la lista
// de los que esperan (y la pantalla lo marca «Recién hecho»,
// app/admin/presupuestos/page.tsx).
const MinutosDeRecienHecho = 30

// estadosAbiertos son los tres que todavía esperan algo.
var estadosAbiertos = []string{"pendiente", "revision", "enviado"}

// PaginaDePresupuestos es una página del listado con el total del filtro y
// la plata de todos los que pasan el filtro, no solo de los de la página.
type PaginaDePresupuestos struct {
	Filas []PresupuestoListado `json:"filas"`
	Total int                  `json:"total"`
	Monto float64              `json:"monto"`
}

// ListarPresupuestos es listarPresupuestos: primero lo que tiene compromiso
// de respuesta más cerca, después la obra más cerca, después lo más nuevo.
// «abiertos» son los tres estados que todavía esperan algo, y «cerrados»
// todos los demás; los cerrados van por fecha, del más nuevo al más viejo.
//
// De a páginas (tanda T8): los presupuestos se acumulan sin tope y la
// pantalla los traía todos. Sin límite, cualquier filtro trae una página,
// «abiertos» también: venía entero con el argumento de que son pocos por
// naturaleza, y no lo eran —un enviado que el cliente nunca contestó quedaba
// abierto para siempre (ver VencerPresupuestos)—. El monto del encabezado
// sale de la base, de todos. El id desempata, así dos páginas nunca se pisan.
// nombreEnLaLista es cómo se nombra al cliente en la lista: el panel cargaba
// la razón social como contacto al elegir el cliente y el portal el nombre,
// así que unos salían «RF Construcciones SRL» y otros «Roberto Fernández»
// (mes simulado). Si el contacto es la razón social de la ficha, va el
// nombre de la ficha; la razón social sale aparte, como empresa.
const nombreEnLaLista = `CASE WHEN c.id IS NOT NULL AND q.contacto_nombre = c.razon_social AND c.nombre <> ''
		THEN c.nombre ELSE q.contacto_nombre END`

func (s *Servicio) ListarPresupuestos(ctx context.Context, f Filtros, limite, desplazamiento int) (PaginaDePresupuestos, error) {
	out := PaginaDePresupuestos{Filas: []PresupuestoListado{}}
	var a argumentos
	var cond []string
	cerrados := false
	// «Abiertos» suma los aceptados que todavía no tienen pedido (mes
	// simulado: el que el cliente aceptó desde el portal quedaba escondido
	// entre los cerrados, con el único «Pasar a pedido» pendiente).
	sinPedido := "(q.estado = 'aceptado' AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.quote_id = q.id AND o.estado <> 'cancelado'))"
	switch f.Estado {
	case "abiertos":
		cond = append(cond, "(q.estado::text = ANY("+a.poner(estadosAbiertos)+") OR "+sinPedido+")")
	case "cerrados":
		cond = append(cond, "NOT (q.estado::text = ANY("+a.poner(estadosAbiertos)+") OR "+sinPedido+")")
		cerrados = true
	case "sin-pedido":
		// A donde lleva «presupuestos aceptados sin pedido» del inicio: con
		// «aceptado» salían los 27, encabezados por uno que ya tenía pedido
		// (mes simulado, M3S2-020).
		cond = append(cond, sinPedido)
	case "", "todos":
	default:
		cond = append(cond, "q.estado::text = "+a.poner(f.Estado))
		cerrados = !slices.Contains(estadosAbiertos, f.Estado)
	}
	if f.Sucursal != "" && f.Sucursal != "todos" {
		cond = append(cond, "b.slug = "+a.poner(f.Sucursal))
	}
	if f.Busqueda != "" {
		// También por el correo y el teléfono, que es lo que el vendedor
		// tiene a mano cuando el cliente escribe desde otro lado (M4-074).
		// Un teléfono se escribe como se ve en la ficha («223 555-0102»):
		// junto, para que coincida con los dígitos de la columna (recorrido).
		busqueda := f.Busqueda
		if digitos := noDigitos.ReplaceAllString(busqueda, ""); len(digitos) >= 10 && telefonoEscrito.MatchString(busqueda) {
			busqueda = digitos
		}
		if c := a.coincide(busqueda, "q.numero", "q.contacto_nombre", "c.razon_social", "q.contacto_email", "c.email",
			`regexp_replace(coalesce(q.contacto_telefono, ''), '[^0-9]', '', 'g')`,
			`regexp_replace(coalesce(c.telefono, ''), '[^0-9]', '', 'g')`); c != "" {
			cond = append(cond, c)
		}
	}
	desde := `
		FROM quotes q
		LEFT JOIN customers c ON c.id = q.customer_id
		LEFT JOIN branches b ON b.id = q.branch_id` + donde(cond)
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int, coalesce(sum(q.total), 0)::float8`+desde, a...).Scan(&out.Total, &out.Monto); err != nil {
		return out, err
	}
	switch {
	case limite <= 0:
		limite = PresupuestosPorPagina
	case limite > 200:
		limite = 200
	}
	desplazamiento = max(desplazamiento, 0)
	if out.Total == 0 || desplazamiento >= out.Total {
		return out, nil
	}
	// Lo recién hecho arriba de todo (los últimos MinutosDeRecienHecho): el
	// vendedor que acaba de emitir uno lo buscaba entre los aceptados
	// (jornada del vendedor, 6). Después, los aceptados sin pedido: es
	// trabajo que ya está ganado.
	orden := `q.created_at DESC, q.id DESC`
	if !cerrados {
		reciente := a.poner(s.ahora().Add(-MinutosDeRecienHecho * time.Minute))
		orden = `CASE WHEN q.created_at >= ` + reciente + `::timestamptz THEN q.created_at END DESC NULLS LAST,
		         CASE WHEN q.estado = 'aceptado' THEN 0 ELSE 1 END,
		         CASE WHEN q.responde_hasta IS NULL THEN 1 ELSE 0 END, q.responde_hasta ASC NULLS LAST,
		         q.necesita_para ASC NULLS LAST, q.created_at DESC, q.id DESC`
	}
	// Los renglones y el pedido se cuentan con subconsultas en la lista: se
	// calculan solo para las filas de la página (antes se agrupaba
	// quote_items entero en cada carga).
	filas, err := s.pool.Query(ctx, `
		SELECT q.id, q.numero, `+nombreEnLaLista+`, c.razon_social, q.customer_id, b.name, q.estado::text, q.origen::text,
		       q.total::text, q.asesor, q.created_at, q.valido_hasta, q.responde_hasta, q.necesita_para,
		       (SELECT count(*)::int FROM quote_items qi WHERE qi.quote_id = q.id),
		       (SELECT o.id FROM orders o WHERE o.quote_id = q.id AND o.estado <> 'cancelado' ORDER BY o.created_at LIMIT 1),
		       (SELECT o.numero FROM orders o WHERE o.quote_id = q.id AND o.estado <> 'cancelado' ORDER BY o.created_at LIMIT 1)`+desde+`
		ORDER BY `+orden+`
		LIMIT `+a.poner(limite)+` OFFSET `+a.poner(desplazamiento), a...)
	if err != nil {
		return out, err
	}
	defer filas.Close()
	ahora := s.ahora()
	for filas.Next() {
		var p PresupuestoListado
		var total string
		if err := filas.Scan(&p.ID, &p.Numero, &p.Cliente, &p.Empresa, &p.CustomerID, &p.Sucursal, &p.Estado, &p.Origen, &total,
			&p.Asesor, &p.CreatedAt, &p.ValidoHasta, &p.RespondeHasta, &p.NecesitaPara, &p.Items, &p.PedidoID, &p.NumeroPedido); err != nil {
			return out, err
		}
		p.Total = jsmath.Numero(total)
		p.Vencido = p.ValidoHasta != nil && p.ValidoHasta.UnixMilli() < ahora.UnixMilli() &&
			p.Estado != "aceptado" && p.Estado != "rechazado"
		if p.RespondeHasta != nil && p.Estado == "pendiente" {
			pl := EstadoDelPlazo(*p.RespondeHasta, ahora)
			p.Plazo = &pl
		}
		out.Filas = append(out.Filas, p)
	}
	return out, filas.Err()
}

// ItemDePresupuesto es una línea de la ficha. AlicuotaIva sale del producto
// (para desagregar el IVA en el PDF); las líneas sueltas no tienen.
type ItemDePresupuesto struct {
	ID             string  `json:"id"`
	VariantID      *string `json:"variantId"`
	Descripcion    string  `json:"descripcion"`
	Unidad         string  `json:"unidad"`
	Cantidad       string  `json:"cantidad"`
	PrecioUnitario string  `json:"precioUnitario"`
	Subtotal       string  `json:"subtotal"`
	Orden          int     `json:"orden"`
	AlicuotaIva    *string `json:"alicuotaIva"`
	// BajoCosto: el precio no cubre el costo (precios.BajoCosto). Se marca
	// antes de mandarlo o pasarlo a pedido (mes simulado: el Fenólico a $100
	// con costo de $75.000 salió sin aviso).
	BajoCosto bool `json:"bajoCosto"`
	// Piso es el de precios.PisoDeCosto, para que corregir o duplicar el
	// presupuesto marque el renglón y pida «Guardar igual» como el alta
	// (mes simulado: por ahí se salteaba el aviso). Nil sin costo cargado.
	Piso *float64 `json:"piso"`
	// ConPresentacion: el renglón es una presentación (media placa): su
	// precio no se compara con el costo de la unidad de stock.
	ConPresentacion bool `json:"-"`
	// Presentacion es la fracción (media_largo…): la usa el formulario al
	// duplicar o corregir, para que la media placa no vuelva como entera.
	Presentacion *string `json:"presentacion"`
	// Disponible es lo que hay para vender (físico menos reservado) en cada
	// sucursal activa, para avisar al pasarlo a pedido (M2S1-089: reservaba
	// 20 sin stock en Casa Central y la dejaba en −20). Vacío en un renglón
	// sin variante, en una presentación o en otra unidad que la del stock.
	Disponible []DisponibleEnSucursal `json:"disponible"`
	// PrecioDeHoy: el presupuesto sigue vigente y la lista de este renglón
	// cambió desde que se emitió; es el precio de lista de hoy.
	PrecioDeHoy *string `json:"precioDeHoy"`
	// Venta es cómo se vende el producto del renglón y el precio de lista de
	// hoy de la unidad entera, para la lista del cliente: duplicar arma una
	// cotización nueva con los precios de hoy y el selector de fracción
	// ofrece las que tiene el producto (decisión del 31/12/2026). Nil en un
	// renglón sin producto.
	Venta *VentaDelRenglon `json:"venta"`
}

// VentaDelRenglon es lo que el formulario necesita del producto de un
// renglón para repreciarlo y partirlo.
type VentaDelRenglon struct {
	FormaDeVenta   string   `json:"formaDeVenta"`
	PrecioMediaPct float64  `json:"precioMediaPct"`
	Fracciones     []string `json:"fracciones"`
	// PrecioEntera es el de lista de hoy de la unidad entera (la placa, el
	// m²); nil sin precio cargado.
	PrecioEntera *float64 `json:"precioEntera"`
	// PisoEntera es el de precios.PisoDeCosto de la unidad entera.
	PisoEntera *float64 `json:"pisoEntera"`
}

// DisponibleEnSucursal es lo que hay de un renglón en una sucursal.
type DisponibleEnSucursal struct {
	Sucursal   string  `json:"sucursal"`
	Nombre     string  `json:"nombre"`
	Disponible float64 `json:"disponible"`
}

// FichaDePresupuesto es consultarPresupuesto.
type FichaDePresupuesto struct {
	ID                  string              `json:"id"`
	Numero              string              `json:"numero"`
	Cliente             string              `json:"cliente"`
	Email               *string             `json:"email"`
	Telefono            *string             `json:"telefono"`
	Empresa             *string             `json:"empresa"`
	CustomerID          *string             `json:"customerId"`
	ClienteCodigo       *string             `json:"clienteCodigo"`
	ClienteCuit         *string             `json:"clienteCuit"`
	ClienteCondicionIva *string             `json:"clienteCondicionIva"`
	ClienteDireccion    *string             `json:"clienteDireccion"`
	Sucursal            *string             `json:"sucursal"`
	SucursalSlug        *string             `json:"sucursalSlug"`
	Vendedor            *string             `json:"vendedor"`
	Estado              string              `json:"estado"`
	Origen              string              `json:"origen"`
	Subtotal            string              `json:"subtotal"`
	Total               string              `json:"total"`
	Notas               *string             `json:"notas"`
	Asesor              *string             `json:"asesor"`
	ValidoHasta         *time.Time          `json:"validoHasta"`
	CreatedAt           time.Time           `json:"createdAt"`
	Items               []ItemDePresupuesto `json:"items"`
	PedidoID            *string             `json:"pedidoId"`
	NumeroPedido        *string             `json:"numeroPedido"`
	// MotivoRechazo: por qué se perdió (CambiarEstadoPresupuestoConMotivo).
	MotivoRechazo *string `json:"motivoRechazo"`
	// Vencido: pasó su validez y no se convirtió. Para pasarlo a pedido hay
	// que elegir entre los precios de hoy (TotalDeHoy) y los suyos.
	Vencido    bool    `json:"vencido"`
	TotalDeHoy *string `json:"totalDeHoy"`
	// PreciosCambiados: vigente, cuántos renglones tienen hoy otro precio
	// de lista que al emitirse (con TotalDeHoy, lo que saldría al
	// actualizarlos). Cero si no cambió nada o si venció.
	PreciosCambiados int `json:"preciosCambiados"`
	// FichaPorCorreo: como en FichaDePedido.
	FichaPorCorreo *FichaParaUnir `json:"fichaPorCorreo"`
	// EmailFicha es el correo de la ficha del cliente: al que sale el
	// presupuesto cuando el suyo no tiene (M2S1-183: decía «Correo —» y
	// que el correo había salido).
	EmailFicha *string `json:"emailFicha"`
	// PedidosCancelados son los pedidos que salieron de este presupuesto y
	// se cancelaron (M3S3-031): sin ellos no se sabía que ya se convirtió.
	PedidosCancelados []RefPedidoCancelado `json:"pedidosCancelados"`
	// HechoPor y RespondidoPor: la persona de la cuenta del cliente que lo
	// pidió o lo respondió desde el sitio, si no fue el titular (casos del
	// portal y el reparto, 6).
	HechoPor      *string `json:"hechoPor"`
	RespondidoPor *string `json:"respondidoPor"`
}

// ArmadoEnElPanel: el presupuesto lo cargó alguien del local (mostrador o
// teléfono), no llegó del sitio ni del bot.
func ArmadoEnElPanel(origen string) bool { return origen == "mostrador" || origen == "telefono" }

// RefPedidoCancelado es un pedido cancelado que salió del presupuesto.
type RefPedidoCancelado struct {
	ID     string `json:"id"`
	Numero string `json:"numero"`
}

// Presupuesto es la ficha, o nil si no existe.
func (s *Servicio) Presupuesto(ctx context.Context, id string) (*FichaDePresupuesto, error) {
	var p FichaDePresupuesto
	err := s.pool.QueryRow(ctx, `
		-- Sin teléfono propio, el de la ficha del cliente, como el pedido y
		-- el aviso por WhatsApp: decía «Teléfono —» aunque el cliente tenía
		-- (jornada del vendedor, 6).
		SELECT q.id, q.numero, q.contacto_nombre, q.contacto_email, coalesce(nullif(q.contacto_telefono, ''), c.telefono), c.razon_social, q.customer_id,
		       c.codigo_legacy, c.cuit, c.condicion_iva::text, c.direccion, b.name, b.slug, v.nombre,
		       q.estado::text, q.origen::text, q.subtotal::text, q.total::text, q.notas, q.asesor, q.valido_hasta, q.created_at,
		       (SELECT o.id FROM orders o WHERE o.quote_id = q.id AND o.estado <> 'cancelado' ORDER BY o.created_at LIMIT 1),
		       (SELECT o.numero FROM orders o WHERE o.quote_id = q.id AND o.estado <> 'cancelado' ORDER BY o.created_at LIMIT 1),
		       q.motivo_rechazo, c.email
		FROM quotes q
		LEFT JOIN customers c ON c.id = q.customer_id
		LEFT JOIN branches b ON b.id = q.branch_id
		LEFT JOIN sellers v ON v.id = q.seller_id
		WHERE q.id = $1`, id).Scan(&p.ID, &p.Numero, &p.Cliente, &p.Email, &p.Telefono, &p.Empresa, &p.CustomerID,
		&p.ClienteCodigo, &p.ClienteCuit, &p.ClienteCondicionIva, &p.ClienteDireccion, &p.Sucursal, &p.SucursalSlug, &p.Vendedor,
		&p.Estado, &p.Origen, &p.Subtotal, &p.Total, &p.Notas, &p.Asesor, &p.ValidoHasta, &p.CreatedAt, &p.PedidoID, &p.NumeroPedido,
		&p.MotivoRechazo, &p.EmailFicha)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT nullif(trim(u.name), '') FROM "user" u WHERE u.id = q.persona_user_id),
		  (SELECT nullif(trim(u.name), '') FROM "user" u WHERE u.id = q.respondido_por_user_id)
		FROM quotes q WHERE q.id = $1`, p.ID).Scan(&p.HechoPor, &p.RespondidoPor); err != nil {
		return nil, err
	}
	filas, err := s.pool.Query(ctx, `
		SELECT i.id, i.variant_id, i.descripcion, i.unidad, i.cantidad::text, i.precio_unitario::text, i.subtotal::text, i.orden,
		       p.alicuota_iva::text, i.presentacion
		FROM quote_items i
		LEFT JOIN product_variants v ON v.id = i.variant_id
		LEFT JOIN products p ON p.id = v.product_id
		WHERE i.quote_id = $1
		ORDER BY i.orden, i.id`, id)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	p.Items = []ItemDePresupuesto{}
	for filas.Next() {
		var it ItemDePresupuesto
		if err := filas.Scan(&it.ID, &it.VariantID, &it.Descripcion, &it.Unidad, &it.Cantidad, &it.PrecioUnitario, &it.Subtotal,
			&it.Orden, &it.AlicuotaIva, &it.Presentacion); err != nil {
			return nil, err
		}
		it.ConPresentacion = it.Presentacion != nil
		p.Items = append(p.Items, it)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()
	var variantes []string
	for _, it := range p.Items {
		if it.VariantID != nil {
			variantes = append(variantes, *it.VariantID)
		}
	}
	pisos, err := precios.PisosDeCosto(ctx, s.pool, variantes)
	if err != nil {
		return nil, err
	}
	for i := range p.Items {
		p.Items[i].Disponible = []DisponibleEnSucursal{}
	}
	disp, err := s.pool.Query(ctx, `
		SELECT i.id, b.slug, b.name, greatest(coalesce(inv.qty, 0) - coalesce(inv.reservado, 0), 0)::float8
		FROM quote_items i
		JOIN product_variants v ON v.id = i.variant_id
		JOIN products pr ON pr.id = v.product_id
		CROSS JOIN branches b
		LEFT JOIN inventory inv ON inv.variant_id = v.id AND inv.branch_id = b.id
		WHERE i.quote_id = $1 AND b.active AND i.presentacion IS NULL AND i.unidad = pr.unit::text AND NOT pr.a_pedido
		ORDER BY b.sort_order, b.name`, id)
	if err != nil {
		return nil, err
	}
	porItem := map[string][]DisponibleEnSucursal{}
	for disp.Next() {
		var item string
		var d DisponibleEnSucursal
		if err := disp.Scan(&item, &d.Sucursal, &d.Nombre, &d.Disponible); err != nil {
			disp.Close()
			return nil, err
		}
		porItem[item] = append(porItem[item], d)
	}
	disp.Close()
	if err := disp.Err(); err != nil {
		return nil, err
	}
	for i := range p.Items {
		if d, ok := porItem[p.Items[i].ID]; ok {
			p.Items[i].Disponible = d
		}
	}
	for i, it := range p.Items {
		if it.VariantID != nil && !p.Items[i].ConPresentacion {
			p.Items[i].BajoCosto = precios.BajoCosto(jsmath.Numero(it.PrecioUnitario), pisos[*it.VariantID])
			if piso, ok := pisos[*it.VariantID]; ok && piso > 0 {
				p.Items[i].Piso = &piso
			}
		}
	}
	if err := s.ventaDeLosRenglones(ctx, p.CustomerID, p.Items, pisos); err != nil {
		return nil, err
	}
	p.PedidosCancelados = []RefPedidoCancelado{}
	cancelados, err := s.pool.Query(ctx, `SELECT id, numero FROM orders WHERE quote_id = $1 AND estado = 'cancelado' ORDER BY created_at`, id)
	if err != nil {
		return nil, err
	}
	for cancelados.Next() {
		var r RefPedidoCancelado
		if err := cancelados.Scan(&r.ID, &r.Numero); err != nil {
			cancelados.Close()
			return nil, err
		}
		p.PedidosCancelados = append(p.PedidosCancelados, r)
	}
	cancelados.Close()
	if err := cancelados.Err(); err != nil {
		return nil, err
	}
	if p.CustomerID == nil {
		if p.FichaPorCorreo, err = s.fichaConElCorreo(ctx, p.Email, ArmadoEnElPanel(p.Origen)); err != nil {
			return nil, err
		}
		if p.FichaPorCorreo != nil {
			p.FichaPorCorreo.Unible = true
		}
	}
	p.Vencido = p.PedidoID == nil && PresupuestoVencido(p.Estado, p.ValidoHasta, s.ahora())
	p.PreciosCambiados = 0
	if p.PedidoID == nil && p.Estado != "rechazado" {
		hoy, err := s.preciosDeHoy(ctx, id, p.CustomerID, jsmath.Numero(p.Total)-jsmath.Numero(p.Subtotal), !p.Vencido)
		if err != nil {
			return nil, err
		}
		if p.Vencido {
			p.TotalDeHoy = &hoy.total
		} else if len(hoy.cambiados) > 0 {
			// Vigente, pero la lista cambió desde que se armó (casos del
			// equipo, 21): el cliente dice «dale» tres días después y el
			// vendedor elige si respeta lo que le pasó o actualiza.
			p.TotalDeHoy = &hoy.total
			p.PreciosCambiados = len(hoy.cambiados)
			for i := range p.Items {
				if v, ok := hoy.cambiados[p.Items[i].ID]; ok {
					txt := jsmath.Fijo2(v)
					p.Items[i].PrecioDeHoy = &txt
				}
			}
		}
	}
	return &p, nil
}

// TokenDelPresupuesto dice si el token es el del enlace del presupuesto.
// Se compara en tiempo constante, como el del seguimiento del pedido.
func (s *Servicio) TokenDelPresupuesto(ctx context.Context, id, token string) (bool, error) {
	var guardado string
	err := s.pool.QueryRow(ctx, `SELECT public_token::text FROM quotes WHERE id = $1`, id).Scan(&guardado)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(guardado)) == 1, nil
}

// ventaDeLosRenglones completa Venta en cada renglón con producto: la forma
// de venta, las fracciones y el precio de hoy de la unidad entera para la
// lista del cliente.
func (s *Servicio) ventaDeLosRenglones(ctx context.Context, cliente *string, items []ItemDePresupuesto, pisos map[string]float64) error {
	var ids []string
	for _, it := range items {
		if it.VariantID != nil {
			ids = append(ids, *it.VariantID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	filas, err := s.pool.Query(ctx, `SELECT v.id::text, p.forma_de_venta::text, p.precio_media_pct::float8, p.fracciones
		FROM product_variants v JOIN products p ON p.id = v.product_id WHERE v.id::text = ANY($1::text[])`, ids)
	if err != nil {
		return err
	}
	porVariante := map[string]VentaDelRenglon{}
	for filas.Next() {
		var id string
		var v VentaDelRenglon
		if err := filas.Scan(&id, &v.FormaDeVenta, &v.PrecioMediaPct, &v.Fracciones); err != nil {
			filas.Close()
			return err
		}
		if v.Fracciones == nil {
			v.Fracciones = []string{}
		}
		porVariante[id] = v
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return err
	}
	lista, err := precios.ListaDelCliente(ctx, s.pool, cliente)
	if err != nil {
		return err
	}
	enteras := make([]precios.RenglonConVariante, len(items))
	for i, it := range items {
		enteras[i] = precios.RenglonConVariante{VariantID: it.VariantID}
	}
	hoy, err := precios.PreciosDeLista(ctx, s.pool, enteras, lista)
	if err != nil {
		return err
	}
	for i, it := range items {
		if it.VariantID == nil {
			continue
		}
		v, ok := porVariante[*it.VariantID]
		if !ok {
			continue
		}
		v.PrecioEntera = hoy[i]
		if piso, ok := pisos[*it.VariantID]; ok && piso > 0 {
			v.PisoEntera = &piso
		}
		items[i].Venta = &v
	}
	return nil
}

// deHoy es el presupuesto con los precios de lista de hoy: el total y, de
// los renglones que cambiaron, el precio nuevo.
type deHoy struct {
	total     string
	cambiados map[string]float64
}

// preciosDeHoy es la misma cuenta que «actualizar» al pasarlo a pedido.
// Vencido (soloCambiados false), cada renglón con lista vuelve al precio de
// hoy. Vigente (soloCambiados true), solo los renglones cuya lista cambió
// desde que se emitió: un descuento puesto a mano en otro renglón se
// respeta.
func (s *Servicio) preciosDeHoy(ctx context.Context, id string, cliente *string, extra float64, soloCambiados bool) (deHoy, error) {
	filas, err := s.pool.Query(ctx, `SELECT id, variant_id, presentacion, cantidad::float8, subtotal::float8, precio_lista::float8 FROM quote_items WHERE quote_id = $1 ORDER BY orden, id`, id)
	if err != nil {
		return deHoy{}, err
	}
	type renglon struct {
		id       string
		r        precios.RenglonConVariante
		cantidad float64
		subtotal float64
		alEmitir *float64
	}
	var rs []renglon
	for filas.Next() {
		var r renglon
		if err := filas.Scan(&r.id, &r.r.VariantID, &r.r.Presentacion, &r.cantidad, &r.subtotal, &r.alEmitir); err != nil {
			filas.Close()
			return deHoy{}, err
		}
		rs = append(rs, r)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return deHoy{}, err
	}
	lista, err := precios.ListaDelCliente(ctx, s.pool, cliente)
	if err != nil {
		return deHoy{}, err
	}
	conVariante := make([]precios.RenglonConVariante, len(rs))
	for i, r := range rs {
		conVariante[i] = r.r
	}
	listas, err := precios.PreciosDeLista(ctx, s.pool, conVariante, lista)
	if err != nil {
		return deHoy{}, err
	}
	out := deHoy{cambiados: map[string]float64{}}
	total := 0.0
	for i, r := range rs {
		if listas[i] != nil && (!soloCambiados || ListaCambio(r.alEmitir, *listas[i])) {
			total += ventas.ACentavos(float64(r.cantidad * *listas[i]))
			if soloCambiados {
				out.cambiados[r.id] = *listas[i]
			}
		} else {
			total += r.subtotal
		}
	}
	out.total = jsmath.Fijo2(ventas.ACentavos(total + extra))
	return out, nil
}

// ListaCambio dice si el precio de lista de un renglón no es el que tenía
// al emitirse el presupuesto. Sin el de entonces (anterior a la 00142, o de
// la tienda) no se sabe, y no se avisa.
func ListaCambio(alEmitir *float64, hoy float64) bool {
	return alEmitir != nil && math.Abs(*alEmitir-hoy) >= 0.005
}

/* -------------------------------- pedidos -------------------------------- */

// PedidoListado es una tarjeta del tablero de pedidos.
type PedidoListado struct {
	ID               string  `json:"id"`
	Numero           string  `json:"numero"`
	Cliente          string  `json:"cliente"`
	Empresa          *string `json:"empresa"`
	Sucursal         *string `json:"sucursal"`
	SucursalSlug     *string `json:"sucursalSlug"`
	Estado           string  `json:"estado"`
	TipoEntrega      string  `json:"tipoEntrega"`
	DireccionEntrega *string `json:"direccionEntrega"`
	// Telefono es el del contacto del pedido o el de la ficha: la hoja de
	// ruta lo lleva para llamar desde el camión (manual, 28/11/2026).
	Telefono *string `json:"telefono"`
	// ReceptorSugerido: como en FichaDePedido, para «Marcar entregado»
	// desde el tablero.
	ReceptorSugerido string    `json:"receptorSugerido"`
	ZonaEnvio        *string   `json:"zonaEnvio"`
	MedioPago        *string   `json:"medioPago"`
	EstadoPago       string    `json:"estadoPago"`
	Total            float64   `json:"total"`
	Items            int       `json:"items"`
	CustomerID       *string   `json:"customerId"`
	CreatedAt        time.Time `json:"createdAt"`
	// SinCobrar es lo que falta cobrar fuera de la cuenta corriente
	// (fragmentos.SinCobrarDelPedido): la confirmación al entregar y el
	// «Cobrar $X» del reparto lo leen de acá, con la misma regla que «Me
	// deben».
	SinCobrar *float64 `json:"sinCobrar"`
	// ACuenta: lo que un pedido partido cargó a la cuenta (H047).
	ACuenta *float64 `json:"aCuenta"`
	// PagoEnRevision: el cliente informó una transferencia que nadie
	// verificó (fragmentos.PagoEnRevision). No es «sin cobrar»: el reparto
	// no tiene que pedirle la plata otra vez.
	PagoEnRevision bool `json:"pagoEnRevision"`
	// EntregadoAt es el último paso a «entregado» del historial; nil si no
	// se entregó. «Sin cobrar» cuenta los días desde ahí.
	EntregadoAt *time.Time `json:"entregadoAt"`
	// EntregarEl es el día comprometido (AAAA-MM-DD): el reparto ordena por
	// él (mes simulado: el envío del 28 aparecía último).
	EntregarEl *string `json:"entregarEl"`
	// PorEntregar es lo que falta de un pedido que ya salió en parte (un
	// acopio, el envío en dos viajes); vacío si no salió nada todavía. El
	// reparto y el tablero lo muestran en vez del total.
	PorEntregar []PorEntregar `json:"porEntregar"`
	// CortesSinTerminar: los cortes del pedido en cola o en la máquina. Un
	// pedido así no se marca listo.
	CortesSinTerminar []string `json:"cortesSinTerminar"`
	// CorteSinOrden: cobra un corte que no está en el taller (ver
	// entregas.CorteSinOrden); el tablero ofrece mandarlo a cortar.
	CorteSinOrden bool `json:"corteSinOrden"`
	// Comprobante es con qué salió la venta del mostrador: «interno» o
	// «fiscal» (nulo: anterior a la 00230, o de otro origen).
	Comprobante *string `json:"comprobante"`
	// Facturado: tiene una factura viva.
	Facturado bool `json:"facturado"`
	// Acopio: se retira de a partes (sqlAcopio).
	Acopio bool `json:"acopio"`
	// ALlevar es lo que falta llevar de un envío sin entregar: la tarjeta
	// del reparto decía solo el total, y para saber qué cargar había que
	// entrar al pedido (mes simulado 2). Vacío en un retiro.
	ALlevar []PorEntregar `json:"aLlevar,omitempty"`
	// EnElCamion son los remitos de envío sin firmar, con lo que lleva cada
	// uno: la tarjeta «En camino» mostraba lo que quedó en el galpón.
	EnElCamion []RemitoEnElCamion `json:"enElCamion,omitempty"`
	// FleteACotizar: un envío a una zona «a cotizar» sin flete cargado (se
	// despachaba y se entregaba sin que nadie lo cotizara).
	FleteACotizar bool `json:"fleteACotizar,omitempty"`
	// Mayorista: lo pidió un revendedor con su lista mayorista (casos, 66).
	Mayorista bool `json:"mayorista,omitempty"`
	// EsperaMercaderia: lo que el depósito anotó que falta (faltantes). Un
	// pedido así no se marca listo hasta que llegue.
	EsperaMercaderia []PorEntregar `json:"esperaMercaderia,omitempty"`
}

// RemitoEnElCamion es un remito de envío que salió y no se firmó.
type RemitoEnElCamion struct {
	Numero     string        `json:"numero"`
	FirmaToken string        `json:"firmaToken"`
	Lineas     []PorEntregar `json:"lineas"`
}

// sqlAcopio: el pedido `o` es un acopio en curso, de los que se retiran de
// a partes: ya salió algo con un remito, o es la venta del mostrador «en
// acopio» (que reservó en vez de descontar el stock). En cada visita lo que
// se hace es un remito con lo que se lleva, no «Marcar entregado», que se
// lleva todo lo que queda (mes simulado).
const sqlAcopio = `(o.estado NOT IN ('entregado', 'cancelado') AND o.tipo_entrega = 'retiro' AND (
	EXISTS (SELECT 1 FROM deliveries d WHERE d.order_id = o.id AND d.estado <> 'anulada')
	OR (o.origen = 'mostrador' AND NOT EXISTS (SELECT 1 FROM inventory_movements m WHERE m.note = 'Mostrador ' || o.numero AND m.type = 'venta'))))`

// PorEntregar es un renglón que falta entregar.
type PorEntregar struct {
	Descripcion string  `json:"descripcion"`
	Unidad      string  `json:"unidad"`
	Pendiente   float64 `json:"pendiente"`
}

// completarListado suma lo que falta entregar de los pedidos que salieron
// en parte: son pocos, y el saldo es la misma cuenta de la ficha
// (entregas.SaldoDeAcopio).
func (s *Servicio) completarListado(ctx context.Context, out []PedidoListado, enParte map[string]bool) error {
	if err := s.completarEnvios(ctx, out); err != nil {
		return err
	}
	if err := s.completarFaltantes(ctx, out); err != nil {
		return err
	}
	for i := range out {
		out[i].PorEntregar = []PorEntregar{}
		if !enParte[out[i].ID] {
			continue
		}
		saldo, err := entregas.SaldoDeAcopio(ctx, s.pool, out[i].ID)
		if err != nil {
			return err
		}
		for _, r := range entregas.SoloPendientes(saldo) {
			out[i].PorEntregar = append(out[i].PorEntregar, PorEntregar{Descripcion: r.Descripcion, Unidad: r.Unidad, Pendiente: r.Pendiente})
		}
		// Sin mercadería por retirar no hay remito que preparar: la venta del
		// mostrador que es solo el corte (pasadas sin placa) quedaba como
		// acopio con «Preparar remito» y un formulario vacío.
		if len(out[i].PorEntregar) == 0 {
			out[i].Acopio = false
		}
	}
	return nil
}

// completarFaltantes suma lo que espera mercadería a cada pedido en curso.
func (s *Servicio) completarFaltantes(ctx context.Context, out []PedidoListado) error {
	donde := map[string]int{}
	var ids []string
	for i, p := range out {
		if p.Estado != "entregado" && p.Estado != "cancelado" {
			ids = append(ids, p.ID)
			donde[p.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	filas, err := s.pool.Query(ctx, `SELECT order_id::text, descripcion, unidad, (cantidad - repuesto)::float8 FROM pedido_faltantes
		WHERE order_id = ANY($1::uuid[]) AND estado = 'abierto' ORDER BY created_at, id`, ids)
	if err != nil {
		return err
	}
	defer filas.Close()
	for filas.Next() {
		var id string
		var l PorEntregar
		if err := filas.Scan(&id, &l.Descripcion, &l.Unidad, &l.Pendiente); err != nil {
			return err
		}
		i := donde[id]
		out[i].EsperaMercaderia = append(out[i].EsperaMercaderia, l)
	}
	return filas.Err()
}

// EstadoEsperaMercaderia es el filtro de los pedidos que esperan mercadería
// (el renglón de «Para hoy»).
const EstadoEsperaMercaderia = "espera-mercaderia"

// completarEnvios suma a cada envío sin entregar lo que falta llevar, lo
// que va en el camión y si el flete está por cotizar (el reparto).
func (s *Servicio) completarEnvios(ctx context.Context, out []PedidoListado) error {
	var ids []string
	donde := map[string]int{}
	for i, p := range out {
		if p.TipoEntrega == "envio" && p.Estado != "entregado" && p.Estado != "cancelado" {
			ids = append(ids, p.ID)
			donde[p.ID] = i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		saldo, err := entregas.SaldoDeAcopio(ctx, s.pool, id)
		if err != nil {
			return err
		}
		i := donde[id]
		out[i].ALlevar = []PorEntregar{}
		for _, r := range entregas.SoloPendientes(saldo) {
			out[i].ALlevar = append(out[i].ALlevar, PorEntregar{Descripcion: r.Descripcion, Unidad: r.Unidad, Pendiente: r.Pendiente})
		}
	}
	filas, err := s.pool.Query(ctx, `
		SELECT d.order_id::text, d.numero, coalesce(d.firma_token, ''), oi.descripcion, oi.unidad, di.cantidad::float8
		FROM deliveries d JOIN delivery_items di ON di.delivery_id = d.id JOIN order_items oi ON oi.id = di.order_item_id
		WHERE d.order_id = ANY($1::uuid[]) AND d.tipo = 'envio' AND d.estado = 'preparada'
		ORDER BY d.created_at, di.orden`, ids)
	if err != nil {
		return err
	}
	for filas.Next() {
		var pedido, numero, token string
		var l PorEntregar
		if err := filas.Scan(&pedido, &numero, &token, &l.Descripcion, &l.Unidad, &l.Pendiente); err != nil {
			filas.Close()
			return err
		}
		i := donde[pedido]
		n := len(out[i].EnElCamion)
		if n == 0 || out[i].EnElCamion[n-1].Numero != numero {
			out[i].EnElCamion = append(out[i].EnElCamion, RemitoEnElCamion{Numero: numero, FirmaToken: token})
			n++
		}
		out[i].EnElCamion[n-1].Lineas = append(out[i].EnElCamion[n-1].Lineas, l)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return err
	}
	filas, err = s.pool.Query(ctx, `
		SELECT o.id::text FROM orders o
		WHERE o.id = ANY($1::uuid[]) AND o.costo_envio = 0 AND NOT o.flete_sin_cargo AND (o.zona_envio ~* 'a cotizar'
		  OR EXISTS (SELECT 1 FROM shipping_zones z WHERE z.a_cotizar AND lower(z.nombre) = lower(trim(o.zona_envio))))`, ids)
	if err != nil {
		return err
	}
	for filas.Next() {
		var id string
		if err := filas.Scan(&id); err != nil {
			filas.Close()
			return err
		}
		out[donde[id]].FleteACotizar = true
	}
	filas.Close()
	return filas.Err()
}

// EstadoSinCobrar es el filtro del historial que lleva el renglón «N
// pedidos sin cobrar» de «Me deben»: los que tienen mercadería afuera sin
// cobrar (entregados o con remitos parciales, con la misma regla que la
// tarjeta: fragmentos.SinCobrarDeLoQueSalio), el más viejo primero (el
// primero a reclamar). Solo con los entregados, la tarjeta contaba la obra
// con un remito parcial y la lista no la mostraba.
const EstadoSinCobrar = "sin-cobrar"

// VistaDePedidos acota el listado: el tablero no necesita el historial
// entero (lo traía todo, desde el primer pedido), y el historial va por
// páginas y por período.
type VistaDePedidos struct {
	Vista        string // "", "tablero" o "historial"
	Desde, Hasta string // AAAA-MM-DD, del historial
	Pagina       int
}

// PorPaginaDeHistorial es cuántos pedidos trae cada página del historial.
const PorPaginaDeHistorial = 50

// TopeSinVista es cuántos pedidos trae el listado sin vista (la búsqueda del
// tablero): los más nuevos que coinciden. Sin tope, buscar «PED-2» con un
// año de datos devolvía 11.000 pedidos y 7 MB, y sin búsqueda, 19 MB
// (docs/volumen.md). El historial sigue yendo por páginas.
const TopeSinVista = 300

// ListarPedidos es listarPedidos: lo más nuevo primero.
func (s *Servicio) ListarPedidos(ctx context.Context, f Filtros) ([]PedidoListado, error) {
	return s.ListarPedidosEn(ctx, f, VistaDePedidos{})
}

// ListarPedidosEn es ListarPedidos con la vista del tablero o del historial.
func (s *Servicio) ListarPedidosEn(ctx context.Context, f Filtros, v VistaDePedidos) ([]PedidoListado, error) {
	var a argumentos
	var cond []string
	pie := ""
	orden := "o.created_at DESC"
	// Lo que falta cobrar de cada renglón. En el filtro «sin cobrar» es lo
	// que salió y no se cobró, la misma regla con que se filtra y que suma el
	// encabezado: con el saldo del pedido entero, un remito parcial decía
	// «$ 42 sin cobrar» arriba y «$ 4.200» en la única fila.
	columnaSinCobrar := fragmentos.SinCobrarDelPedido
	if v.Vista == "historial" && f.Estado == EstadoSinCobrar {
		columnaSinCobrar = fragmentos.SinCobrarDeLoQueSalio
	}
	switch v.Vista {
	case "tablero":
		// El entregado sin cobrar sigue en curso hasta que se cobre: a la
		// semana desaparecía de Pedidos, del mostrador y de la deuda del
		// cliente, y para cobrarlo había que entrar por Clientes (mes
		// simulado, H367).
		cond = append(cond, "(o.estado NOT IN ('entregado', 'cancelado') OR o.updated_at >= now() - interval '7 days' OR (o.estado = 'entregado' AND "+
			fragmentos.PuedeQuedarSinCobrar+" AND "+fragmentos.SinCobrarDeLoQueSalio+" > 0.009))")
	case "historial":
		if f.Estado == "" || f.Estado == "todos" {
			cond = append(cond, "o.estado IN ('entregado', 'cancelado')")
		}
		if f.Estado == EstadoSinCobrar {
			cond = append(cond, fragmentos.PuedeQuedarSinCobrar, fragmentos.SalioMercaderia, fragmentos.SinCobrarDeLoQueSalio+" > 0.009")
			orden = "o.created_at ASC"
		}
		if v.Desde != "" {
			cond = append(cond, "o.created_at >= ("+a.poner(v.Desde)+"::date AT TIME ZONE 'America/Argentina/Buenos_Aires')")
		}
		if v.Hasta != "" {
			cond = append(cond, "o.created_at < (("+a.poner(v.Hasta)+"::date + 1) AT TIME ZONE 'America/Argentina/Buenos_Aires')")
		}
		pagina := v.Pagina
		if pagina < 1 {
			pagina = 1
		}
		pie = fmt.Sprintf(" LIMIT %d OFFSET %d", PorPaginaDeHistorial+1, (pagina-1)*PorPaginaDeHistorial)
	case "":
		// Uno más del tope, como el historial: la pantalla sabe que hay más
		// y lo dice («Se muestran los 300 más nuevos»), en vez de cortar en
		// silencio (revisión del 23/12).
		pie = fmt.Sprintf(" LIMIT %d", TopeSinVista+1)
	}
	switch {
	case f.Estado == EstadoEsperaMercaderia:
		cond = append(cond, "o.estado NOT IN ('entregado', 'cancelado')", faltantes.CondicionEspera)
	case f.Estado != "" && f.Estado != "todos" && f.Estado != EstadoSinCobrar:
		cond = append(cond, "o.estado::text = "+a.poner(f.Estado))
	}
	if f.Sucursal != "" && f.Sucursal != "todas" {
		cond = append(cond, "b.slug = "+a.poner(f.Sucursal))
	}
	if f.Busqueda != "" {
		if c := a.coincide(f.Busqueda, "o.numero", "o.contacto_nombre", "o.direccion_entrega", "c.razon_social"); c != "" {
			cond = append(cond, c)
		}
	}
	filas, err := s.pool.Query(ctx, `
		SELECT o.id, o.numero, o.contacto_nombre, c.razon_social, b.name, b.slug, o.estado::text, o.tipo_entrega::text,
		       o.direccion_entrega, o.medio_pago::text, o.estado_pago::text, o.total::text, o.created_at,
		       (SELECT count(*)::int FROM order_items oi WHERE oi.order_id = o.id), o.customer_id, o.zona_envio, `+columnaSinCobrar+`::float8,
		       `+fragmentos.PagoEnRevision+`,
		       CASE WHEN o.estado = 'entregado' THEN (SELECT max(h.created_at) FROM order_status_history h
		                                             WHERE h.order_id = o.id AND h.estado = 'entregado') END,
		       to_char(o.entregar_el, 'YYYY-MM-DD'),
		       o.estado NOT IN ('entregado', 'cancelado') AND EXISTS (SELECT 1 FROM deliveries d WHERE d.order_id = o.id AND d.estado <> 'anulada'),
		       CASE WHEN o.estado NOT IN ('entregado', 'cancelado') THEN (SELECT coalesce(array_agg(co.numero ORDER BY co.numero), '{}')
		            FROM cutting_orders co WHERE co.order_id = o.id AND co.estado IN ('en-cola', 'en-proceso')) ELSE '{}' END,
		       o.comprobante,
		       EXISTS (SELECT 1 FROM invoices f WHERE f.order_id = o.id AND f.estado NOT IN ('anulada', 'borrador') AND f.tipo::text LIKE 'factura%'),
		       `+sqlAcopio+`, o.a_cuenta::float8, coalesce(nullif(o.contacto_telefono, ''), c.telefono), c.nombre, o.mayorista,
		       o.estado NOT IN ('entregado', 'cancelado') AND `+entregas.CondicionCorteSinOrden+`
		FROM orders o
		-- El cliente de cada pedido, por su clave: con el join común, el
		-- costo de los saldos del filtro despistaba al planificador, que
		-- recorría los 1.500 clientes por cada pedido del tablero
		-- (docs/volumen.md: 120 ms de los 150 de la consulta). El LIMIT
		-- impide que Postgres lo vuelva a convertir en el join común.
		LEFT JOIN LATERAL (SELECT cl.razon_social, cl.telefono, cl.nombre FROM customers cl WHERE cl.id = o.customer_id LIMIT 1) c ON true
		LEFT JOIN branches b ON b.id = o.branch_id`+
		donde(cond)+`
		ORDER BY `+orden+pie, a...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []PedidoListado{}
	enParte := map[string]bool{}
	for filas.Next() {
		var p PedidoListado
		var total string
		var salioAlgo bool
		var nombreFicha *string
		if err := filas.Scan(&p.ID, &p.Numero, &p.Cliente, &p.Empresa, &p.Sucursal, &p.SucursalSlug, &p.Estado, &p.TipoEntrega,
			&p.DireccionEntrega, &p.MedioPago, &p.EstadoPago, &total, &p.CreatedAt, &p.Items, &p.CustomerID, &p.ZonaEnvio, &p.SinCobrar,
			&p.PagoEnRevision, &p.EntregadoAt, &p.EntregarEl, &salioAlgo, &p.CortesSinTerminar, &p.Comprobante, &p.Facturado, &p.Acopio, &p.ACuenta, &p.Telefono, &nombreFicha, &p.Mayorista, &p.CorteSinOrden); err != nil {
			return nil, err
		}
		p.ReceptorSugerido = ReceptorSugerido(p.Cliente, nombreFicha, p.Empresa)
		p.Total = jsmath.Numero(total)
		if salioAlgo || p.Acopio {
			enParte[p.ID] = true
		}
		out = append(out, p)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()
	return out, s.completarListado(ctx, out, enParte)
}

// ItemDePedido es la fila entera de order_items, como la devolvía drizzle.
type ItemDePedido struct {
	ID             string  `json:"id"`
	OrderID        string  `json:"orderId"`
	VariantID      *string `json:"variantId"`
	Descripcion    string  `json:"descripcion"`
	Unidad         string  `json:"unidad"`
	Cantidad       string  `json:"cantidad"`
	PrecioUnitario string  `json:"precioUnitario"`
	Subtotal       string  `json:"subtotal"`
	Presentacion   *string `json:"presentacion"`
	StockPorUnidad float64 `json:"stockPorUnidad"`
	CostoUnitario  *string `json:"costoUnitario"`
	AlicuotaIva    *string `json:"alicuotaIva"`
	Orden          int     `json:"orden"`
	// Devuelto es lo que volvió de este renglón (mes simulado 2, M2S1-082:
	// la ficha seguía mostrando las 3 placas con una devuelta).
	Devuelto float64 `json:"devuelto"`
}

// DevolucionEnLaFicha es una devolución del pedido, con su nota de crédito
// si la tuvo (M2S1-082, M3S2-049: la ficha no la mostraba y no había cómo
// llegar a la nota).
type DevolucionEnLaFicha struct {
	ID        string    `json:"id"`
	Importe   float64   `json:"importe"`
	Destino   string    `json:"destino"`
	Motivo    string    `json:"motivo"`
	NotaID    *string   `json:"notaId"`
	Nota      *string   `json:"nota"`
	Quien     *string   `json:"quien"`
	CreatedAt time.Time `json:"createdAt"`
}

// ComprobanteDelPedido es una factura o nota del pedido, para quien no entra
// a Facturación (M2S3-027: el vendedor no veía ni el número de la factura).
type ComprobanteDelPedido struct {
	ID       string `json:"id"`
	Etiqueta string `json:"etiqueta"`
	Tipo     string `json:"tipo"`
	Estado   string `json:"estado"`
}

// PasoDelPedido es una fila de order_status_history.
type PasoDelPedido struct {
	ID              string    `json:"id"`
	OrderID         string    `json:"orderId"`
	Estado          string    `json:"estado"`
	Nota            *string   `json:"nota"`
	CreatedByUserID *string   `json:"createdByUserId"`
	Quien           *string   `json:"quien"`
	CreatedAt       time.Time `json:"createdAt"`
}

// PagoDelPedido es cómo se pagó, con lote y cupón.
type PagoDelPedido struct {
	Medio    string  `json:"medio"`
	Importe  string  `json:"importe"`
	NroLote  *string `json:"nroLote"`
	NroCupon *string `json:"nroCupon"`
	Cuotas   int     `json:"cuotas"`
	Tarjeta  *string `json:"tarjeta"`
}

// FichaDePedido es obtenerPedido, más el margen (solo para el admin).
type FichaDePedido struct {
	// CorteSinOrden: cobra un corte que no está en el taller
	// (entregas.CorteSinOrden): la ficha ofrece mandarlo a cortar.
	CorteSinOrden    bool    `json:"corteSinOrden"`
	ID               string  `json:"id"`
	Numero           string  `json:"numero"`
	NumeroProvisorio *string `json:"numeroProvisorio"`
	Cliente          string  `json:"cliente"`
	Email            *string `json:"email"`
	Telefono         *string `json:"telefono"`
	Empresa          *string `json:"empresa"`
	BranchID         *string `json:"branchId"`
	CustomerID       *string `json:"customerId"`
	Sucursal         *string `json:"sucursal"`
	Estado           string  `json:"estado"`
	Origen           string  `json:"origen"`
	// Mayorista: lo pidió un revendedor con su lista mayorista (casos, 66).
	Mayorista        bool            `json:"mayorista,omitempty"`
	TipoEntrega      string          `json:"tipoEntrega"`
	DireccionEntrega *string         `json:"direccionEntrega"`
	ZonaEnvio        *string         `json:"zonaEnvio"`
	CostoEnvio       string          `json:"costoEnvio"`
	Subtotal         string          `json:"subtotal"`
	Descuento        string          `json:"descuento"`
	DescuentoMotivo  *string         `json:"descuentoMotivo"`
	Total            string          `json:"total"`
	MedioPago        *string         `json:"medioPago"`
	EstadoPago       string          `json:"estadoPago"`
	Notas            *string         `json:"notas"`
	CreatedAt        time.Time       `json:"createdAt"`
	Items            []ItemDePedido  `json:"items"`
	Historial        []PasoDelPedido `json:"historial"`
	Pagos            []PagoDelPedido `json:"pagos"`
	Margen           *Margen         `json:"margen"`
	// El presupuesto del que nació, para ir y volver entre las dos fichas.
	QuoteID           *string `json:"quoteId"`
	NumeroPresupuesto *string `json:"numeroPresupuesto"`
	// Lo que debe el cliente en su cuenta corriente, para cobrarle o no
	// entregarle sin preguntar. Nil si el pedido no tiene cliente.
	SaldoCliente *float64 `json:"saldoCliente"`
	// EntregarEl es el día comprometido (AAAA-MM-DD).
	EntregarEl *string `json:"entregarEl"`
	// HechoPor: la persona de la cuenta del cliente que lo pidió desde el
	// sitio, si no fue el titular (casos del portal y el reparto, 6).
	HechoPor *string `json:"hechoPor"`
	// SinCobrar: como en PedidoListado.
	SinCobrar *float64 `json:"sinCobrar"`
	// FichaPorCorreo: sin cliente, la ficha con el correo del contacto, para
	// unirlo a mano (unir.go).
	FichaPorCorreo *FichaParaUnir `json:"fichaPorCorreo"`
	// Cobrado es lo cobrado fuera de la caja del mostrador (los recibos y
	// los pagos en línea: fragmentos.CobradoDelPedido); ACobrar, el total
	// menos lo devuelto contra la deuda. Un cobro parcial no se veía: el
	// pedido seguía «Sin cobrar» por el total (mes simulado).
	Cobrado float64 `json:"cobrado"`
	ACobrar float64 `json:"aCobrar"`
	// ACuenta es lo que un pedido partido cargó a la cuenta corriente
	// (H047); el resto es lo de SinCobrar. Nil en los demás.
	ACuenta *float64 `json:"aCuenta"`
	// Recibos son los recibos del pedido, el más viejo primero: van al
	// bloque del cobro y al historial, que no registraba el cobro.
	Recibos []ReciboDelPedido `json:"recibos"`
	// Comprobante: con qué salió la venta del mostrador (ver PedidoListado).
	Comprobante *string `json:"comprobante"`
	// Acopio: se retira de a partes (ver PedidoListado).
	Acopio bool `json:"acopio"`
	// Facturado: tiene una factura viva (no se corrige ni se devuelve desde
	// el pedido: va por la factura).
	Facturado bool `json:"facturado"`
	// EfectivoRecibido: con cuánto pagó en efectivo en el mostrador (00350):
	// el ticket dice el vuelto (mes simulado, M3S1-061).
	EfectivoRecibido *float64 `json:"efectivoRecibido"`
	// FacturaID: la factura viva de la venta, si tiene: el papel que vale es
	// ese y no el ticket (M2S1-083).
	FacturaID *string `json:"facturaId"`
	// FleteSinCargo: el envío se pasó a pedido con «Sin cargo» a propósito.
	FleteSinCargo bool `json:"fleteSinCargo"`
	// ReceptorSugerido: a quién propone «Quién retira» en el remito, una
	// persona y nunca la empresa ("" si no hay; ver ReceptorSugerido).
	ReceptorSugerido string                 `json:"receptorSugerido"`
	Devoluciones     []DevolucionEnLaFicha  `json:"devoluciones"`
	Comprobantes     []ComprobanteDelPedido `json:"comprobantes"`
	// CobrosEnLinea son los pagos de Mercado Pago o transferencia que no
	// quedaron acreditados al pedido: en revisión (el que llegó tarde a un
	// pedido cancelado, casos 37), devueltos o rechazados. El aprobado ya se
	// ve en «Pagado».
	CobrosEnLinea []CobroEnLinea `json:"cobrosEnLinea"`
	// MesCerrado: el pedido es de un mes que el contador ya cerró (casos,
	// 43). La ficha no ofrece anular ni corregir: dice por qué y ofrece la
	// devolución, con nota de crédito de hoy. Nil si el mes está abierto.
	MesCerrado *string `json:"mesCerrado"`
	// Faltantes: lo que el depósito anotó que falta preparando el pedido y
	// todavía no llegó (faltantes); MensajeFaltante, el WhatsApp para el
	// cliente, armado para que lo mande quien atiende.
	Faltantes       []faltantes.Faltante `json:"faltantes"`
	MensajeFaltante *string              `json:"mensajeFaltante"`
	// FacturaPedida: la que pidió en la tienda (01330). Nil si no pidió
	// nada: sale como siempre, con la ficha.
	FacturaPedida *FacturaPedidaDelPedido `json:"facturaPedida"`
}

// FacturaPedidaDelPedido es la factura que pidió quien compró en el sitio,
// con la letra que va a salir.
type FacturaPedidaDelPedido struct {
	Letra       string `json:"letra"`
	Condicion   string `json:"condicionIva"`
	Cuit        string `json:"cuit"`
	RazonSocial string `json:"razonSocial"`
	Domicilio   string `json:"domicilio"`
	// El domicilio en partes, para corregirlo antes de facturar.
	Calle        string `json:"calle"`
	Localidad    string `json:"localidad"`
	Provincia    string `json:"provincia"`
	CodigoPostal string `json:"codigoPostal"`
	Email        string `json:"email"`
}

// facturaPedidaDe lee la factura que pidió el pedido, o nil.
func (s *Servicio) facturaPedidaDe(ctx context.Context, id string) (*FacturaPedidaDelPedido, error) {
	var cond *string
	var f fiscal.FacturaPedida
	err := s.pool.QueryRow(ctx, `SELECT factura_condicion_iva::text, coalesce(factura_cuit, ''), coalesce(factura_razon_social, ''),
		coalesce(factura_calle, ''), coalesce(factura_localidad, ''), coalesce(factura_provincia, ''), coalesce(factura_codigo_postal, ''),
		coalesce(factura_email, '') FROM orders WHERE id = $1`, id).
		Scan(&cond, &f.Cuit, &f.RazonSocial, &f.Calle, &f.Localidad, &f.Provincia, &f.CodigoPostal, &f.Email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cond == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	letra, err := reglas.LetraPara(ctx, s.pool, *cond)
	if err != nil {
		return nil, err
	}
	return &FacturaPedidaDelPedido{Letra: letra, Condicion: *cond, Cuit: f.Cuit, RazonSocial: f.RazonSocial,
		Domicilio: f.Domicilio(), Calle: f.Calle, Localidad: f.Localidad, Provincia: f.Provincia, CodigoPostal: f.CodigoPostal,
		Email: f.Email}, nil
}

// CobroEnLinea es un pago en línea del pedido, con su estado real.
type CobroEnLinea struct {
	Proveedor string    `json:"proveedor"`
	Estado    string    `json:"estado"`
	Monto     string    `json:"monto"`
	Motivo    *string   `json:"motivo"`
	Fecha     time.Time `json:"fecha"`
}

// ReciboDelPedido es un recibo que cobró el pedido.
type ReciboDelPedido struct {
	ID        string    `json:"id"`
	Numero    string    `json:"numero"`
	Total     float64   `json:"total"`
	Estado    string    `json:"estado"`
	Medios    string    `json:"medios"`
	Quien     *string   `json:"quien"`
	CreatedAt time.Time `json:"createdAt"`
}

// Pedido es la ficha, o nil si no existe. Con `conMargen`, el margen de la
// venta (es de administración: no se le muestra a quien vende).
func (s *Servicio) Pedido(ctx context.Context, id string, conMargen bool) (*FichaDePedido, error) {
	var p FichaDePedido
	var nombreFicha *string
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.numero, o.numero_provisorio, o.contacto_nombre, o.contacto_email, o.contacto_telefono, c.razon_social,
		       o.branch_id, o.customer_id, b.name, o.estado::text, o.origen::text, o.tipo_entrega::text, o.direccion_entrega,
		       o.zona_envio, o.costo_envio::text, o.subtotal::text, o.descuento::text, `+fragmentos.MotivoDelDescuento+`, o.total::text,
		       o.medio_pago::text, o.estado_pago::text, o.notas, o.created_at, o.quote_id, q.numero,
		       CASE WHEN o.customer_id IS NULL THEN NULL
		            ELSE (SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = o.customer_id) END,
		       to_char(o.entregar_el, 'YYYY-MM-DD'), `+fragmentos.SinCobrarDelPedido+`::float8,
		       `+fragmentos.CobradoDelPedido+`::float8, `+fragmentos.ACobrarDelPedido+`::float8, o.comprobante, `+sqlAcopio+`,
		       EXISTS (SELECT 1 FROM invoices f WHERE f.order_id = o.id AND f.estado NOT IN ('anulada', 'borrador') AND f.tipo::text LIKE 'factura%'),
		       o.a_cuenta::float8, o.efectivo_recibido::float8,
		       (SELECT f.id::text FROM invoices f WHERE f.order_id = o.id AND f.estado NOT IN ('anulada', 'borrador') AND f.tipo::text LIKE 'factura%'
		        ORDER BY f.created_at LIMIT 1), o.flete_sin_cargo, c.nombre, o.mayorista
		FROM orders o
		LEFT JOIN customers c ON c.id = o.customer_id
		LEFT JOIN branches b ON b.id = o.branch_id
		LEFT JOIN quotes q ON q.id = o.quote_id
		WHERE o.id = $1`, id).Scan(&p.ID, &p.Numero, &p.NumeroProvisorio, &p.Cliente, &p.Email, &p.Telefono, &p.Empresa,
		&p.BranchID, &p.CustomerID, &p.Sucursal, &p.Estado, &p.Origen, &p.TipoEntrega, &p.DireccionEntrega,
		&p.ZonaEnvio, &p.CostoEnvio, &p.Subtotal, &p.Descuento, &p.DescuentoMotivo, &p.Total,
		&p.MedioPago, &p.EstadoPago, &p.Notas, &p.CreatedAt, &p.QuoteID, &p.NumeroPresupuesto, &p.SaldoCliente, &p.EntregarEl, &p.SinCobrar,
		&p.Cobrado, &p.ACobrar, &p.Comprobante, &p.Acopio, &p.Facturado, &p.ACuenta, &p.EfectivoRecibido, &p.FacturaID, &p.FleteSinCargo, &nombreFicha, &p.Mayorista)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.ReceptorSugerido = ReceptorSugerido(p.Cliente, nombreFicha, p.Empresa)
	if p.FacturaPedida, err = s.facturaPedidaDe(ctx, p.ID); err != nil {
		return nil, err
	}
	if p.Estado != "entregado" && p.Estado != "cancelado" {
		if err := s.pool.QueryRow(ctx, `SELECT `+entregas.CondicionCorteSinOrden+` FROM orders o WHERE o.id = $1`, p.ID).Scan(&p.CorteSinOrden); err != nil {
			return nil, err
		}
	}
	if err := s.pool.QueryRow(ctx, `SELECT nullif(trim(u.name), '') FROM orders o JOIN "user" u ON u.id = o.persona_user_id WHERE o.id = $1`,
		p.ID).Scan(&p.HechoPor); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if p.CustomerID == nil {
		if p.FichaPorCorreo, err = s.fichaConElCorreo(ctx, p.Email); err != nil {
			return nil, err
		}
		if p.FichaPorCorreo != nil {
			hay, err := pedidoConPapeles(ctx, s.pool, id)
			if err != nil {
				return nil, err
			}
			p.FichaPorCorreo.Unible = !hay
		}
	}

	filas, err := s.pool.Query(ctx, `
		SELECT id, order_id, variant_id, descripcion, unidad, cantidad::text, precio_unitario::text, subtotal::text,
		       presentacion, stock_por_unidad::text, costo_unitario::text, alicuota_iva::text, orden
		FROM order_items WHERE order_id = $1 ORDER BY orden, id`, id)
	if err != nil {
		return nil, err
	}
	p.Items = []ItemDePedido{}
	for filas.Next() {
		var it ItemDePedido
		var factor string
		if err := filas.Scan(&it.ID, &it.OrderID, &it.VariantID, &it.Descripcion, &it.Unidad, &it.Cantidad, &it.PrecioUnitario,
			&it.Subtotal, &it.Presentacion, &factor, &it.CostoUnitario, &it.AlicuotaIva, &it.Orden); err != nil {
			filas.Close()
			return nil, err
		}
		it.StockPorUnidad = jsmath.Numero(factor)
		p.Items = append(p.Items, it)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	filas, err = s.pool.Query(ctx, `
		SELECT h.id, h.order_id, h.estado::text, h.nota, h.created_by_user_id, u.name, h.created_at
		FROM order_status_history h
		LEFT JOIN "user" u ON u.id = h.created_by_user_id
		WHERE h.order_id = $1 ORDER BY h.created_at DESC, h.id`, id)
	if err != nil {
		return nil, err
	}
	p.Historial = []PasoDelPedido{}
	for filas.Next() {
		var h PasoDelPedido
		if err := filas.Scan(&h.ID, &h.OrderID, &h.Estado, &h.Nota, &h.CreatedByUserID, &h.Quien, &h.CreatedAt); err != nil {
			filas.Close()
			return nil, err
		}
		p.Historial = append(p.Historial, h)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	p.CobrosEnLinea = []CobroEnLinea{}
	filas, err = s.pool.Query(ctx, `SELECT proveedor::text, estado::text, monto::text, motivo_rechazo, updated_at FROM payments
		WHERE order_id = $1 AND estado IN ('en_revision', 'reintegrado', 'rechazado') ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var x CobroEnLinea
		if err := filas.Scan(&x.Proveedor, &x.Estado, &x.Monto, &x.Motivo, &x.Fecha); err != nil {
			filas.Close()
			return nil, err
		}
		p.CobrosEnLinea = append(p.CobrosEnLinea, x)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	// Vacío en las ventas anteriores a order_payments: ahí medioPago cuenta
	// la historia entera.
	filas, err = s.pool.Query(ctx, `
		SELECT medio::text, importe::text, nro_lote, nro_cupon, cuotas, tarjeta
		FROM order_payments WHERE order_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	p.Pagos = []PagoDelPedido{}
	for filas.Next() {
		var x PagoDelPedido
		if err := filas.Scan(&x.Medio, &x.Importe, &x.NroLote, &x.NroCupon, &x.Cuotas, &x.Tarjeta); err != nil {
			filas.Close()
			return nil, err
		}
		p.Pagos = append(p.Pagos, x)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	filas, err = s.pool.Query(ctx, `
		SELECT r.id::text, r.numero, r.total::float8, r.estado::text,
		       coalesce((SELECT string_agg(DISTINCT rp.medio::text, ',') FROM receipt_parts rp WHERE rp.receipt_id = r.id), ''),
		       u.name, r.created_at
		FROM receipts r LEFT JOIN "user" u ON u.id = r.created_by_user_id
		WHERE r.id IN `+fragmentos.RecibosDelPedido("$1::uuid")+`
		ORDER BY r.created_at, r.numero`, id)
	if err != nil {
		return nil, err
	}
	p.Recibos = []ReciboDelPedido{}
	for filas.Next() {
		var r ReciboDelPedido
		if err := filas.Scan(&r.ID, &r.Numero, &r.Total, &r.Estado, &r.Medios, &r.Quien, &r.CreatedAt); err != nil {
			filas.Close()
			return nil, err
		}
		p.Recibos = append(p.Recibos, r)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	filas, err = s.pool.Query(ctx, `
		SELECT d.id::text, d.importe::float8, d.destino, d.motivo, n.id::text, n.tipo::text, n.punto_venta::int8, n.numero::int8,
		       u.name, d.created_at
		FROM devoluciones d LEFT JOIN invoices n ON n.id = d.nota_id LEFT JOIN "user" u ON u.id = d.created_by_user_id
		WHERE d.order_id = $1 ORDER BY d.created_at, d.id`, id)
	if err != nil {
		return nil, err
	}
	p.Devoluciones = []DevolucionEnLaFicha{}
	for filas.Next() {
		var d DevolucionEnLaFicha
		var tipo *string
		var pv, n *int64
		if err := filas.Scan(&d.ID, &d.Importe, &d.Destino, &d.Motivo, &d.NotaID, &tipo, &pv, &n, &d.Quien, &d.CreatedAt); err != nil {
			filas.Close()
			return nil, err
		}
		if tipo != nil && pv != nil && n != nil {
			x := fiscal.NombreComprobante(*tipo) + " " + fiscal.NumeroFormateado(*pv, *n)
			d.Nota = &x
		}
		p.Devoluciones = append(p.Devoluciones, d)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	filas, err = s.pool.Query(ctx, `
		SELECT id::text, tipo::text, punto_venta, numero, estado::text FROM invoices
		WHERE order_id = $1 AND estado <> 'borrador' ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	if mes, facturada, err := plataforma.MesCerradoDelPedido(ctx, s.pool, id); err != nil {
		return nil, err
	} else if mes != "" {
		m := plataforma.MensajeVentaDeMesCerrado(mes, facturada)
		p.MesCerrado = &m
	}
	p.Comprobantes = []ComprobanteDelPedido{}
	for filas.Next() {
		var c ComprobanteDelPedido
		var pv, n int64
		if err := filas.Scan(&c.ID, &c.Tipo, &pv, &n, &c.Estado); err != nil {
			filas.Close()
			return nil, err
		}
		c.Etiqueta = fiscal.NombreComprobante(c.Tipo) + " " + fiscal.NumeroFormateado(pv, n)
		p.Comprobantes = append(p.Comprobantes, c)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	{
		devueltos := map[string]float64{}
		filas, err = s.pool.Query(ctx, `
			SELECT di.order_item_id::text, sum(di.cantidad)::float8
			FROM devolucion_items di JOIN devoluciones d ON d.id = di.devolucion_id
			WHERE d.order_id = $1 AND di.order_item_id IS NOT NULL GROUP BY di.order_item_id`, id)
		if err != nil {
			return nil, err
		}
		for filas.Next() {
			var item string
			var c float64
			if err := filas.Scan(&item, &c); err != nil {
				filas.Close()
				return nil, err
			}
			devueltos[item] = c
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return nil, err
		}
		for i := range p.Items {
			p.Items[i].Devuelto = devueltos[p.Items[i].ID]
		}
	}

	if conMargen {
		type devuelto struct{ cantidad, importe float64 }
		devueltos := map[string]devuelto{}
		filas, err = s.pool.Query(ctx, `
			SELECT di.order_item_id::text, sum(di.cantidad)::float8, sum(di.importe)::float8
			FROM devolucion_items di JOIN devoluciones d ON d.id = di.devolucion_id
			WHERE d.order_id = $1 AND di.order_item_id IS NOT NULL GROUP BY di.order_item_id`, id)
		if err != nil {
			return nil, err
		}
		for filas.Next() {
			var item string
			var x devuelto
			if err := filas.Scan(&item, &x.cantidad, &x.importe); err != nil {
				filas.Close()
				return nil, err
			}
			devueltos[item] = x
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return nil, err
		}
		// El neto de cada renglón con su parte del descuento del pedido
		// (M4-096: PED-1010, −10 % por transferencia, daba $ 68.000 netos y
		// 35,6 % cuando su factura dice $ 61.200).
		netos, err := netosDeLosRenglones(ctx, s.pool, id)
		if err != nil {
			return nil, err
		}
		lineas := make([]LineaConCosto, len(p.Items))
		for i, it := range p.Items {
			d := devueltos[it.ID]
			sub := it.Subtotal
			if n, ok := netos[it.ID]; ok {
				sub = jsmath.Fijo2(n)
			}
			lineas[i] = LineaConCosto{Subtotal: sub, Cantidad: it.Cantidad, AlicuotaIva: it.AlicuotaIva, CostoUnitario: it.CostoUnitario,
				DevueltoCantidad: d.cantidad, DevueltoImporte: d.importe}
		}
		p.Margen = MargenDelPedido(lineas)
	}
	if p.Faltantes, err = faltantes.Abiertos(ctx, s.pool, id); err != nil {
		return nil, err
	}
	if len(p.Faltantes) > 0 {
		m := faltantes.Mensaje(p.Cliente, p.Numero, p.Faltantes)
		p.MensajeFaltante = &m
	}
	return &p, nil
}

// PedidoParaElTaller es la ficha del aserradero (T3, hallazgo 40): lo que se
// corta y para quién. La ficha completa le mostraba los precios, el saldo de
// la cuenta, el mail y el teléfono del cliente.
type PedidoParaElTaller struct {
	ID          string  `json:"id"`
	Numero      string  `json:"numero"`
	Cliente     string  `json:"cliente"`
	Empresa     *string `json:"empresa"`
	CustomerID  *string `json:"customerId"`
	BranchID    *string `json:"branchId"`
	Sucursal    *string `json:"sucursal"`
	Estado      string  `json:"estado"`
	TipoEntrega string  `json:"tipoEntrega"`
	EntregarEl  *string `json:"entregarEl"`
	Notas       *string `json:"notas"`
	// Telefono es el del contacto del pedido o el de la ficha, para el
	// aviso de «corte listo». Solo para quien ve clientes: el handler lo
	// borra para el aserradero (manual, 28/11/2026: el alta salía vacía).
	Telefono *string         `json:"telefono"`
	Items    []ItemDelTaller `json:"items"`
}

// ItemDelTaller es un renglón sin precio. La medida y el color de la placa
// son para que «Mandar a cortar» arranque con la placa que el pedido vende
// (mes simulado, H188: arrancaba con una medida supuesta).
type ItemDelTaller struct {
	VariantID    *string `json:"variantId"`
	Descripcion  string  `json:"descripcion"`
	Unidad       string  `json:"unidad"`
	Cantidad     string  `json:"cantidad"`
	Presentacion *string `json:"presentacion"`
	LargoMm      *int32  `json:"largoMm"`
	AnchoMm      *int32  `json:"anchoMm"`
	Color        *string `json:"color"`
}

// ParaElTaller lee esa ficha, o nil si el pedido no existe.
func (s *Servicio) ParaElTaller(ctx context.Context, id string) (*PedidoParaElTaller, error) {
	var p PedidoParaElTaller
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.numero, o.contacto_nombre, c.razon_social, o.customer_id, o.branch_id, b.name, o.estado::text,
		       o.tipo_entrega::text, to_char(o.entregar_el, 'YYYY-MM-DD'), o.notas,
		       coalesce(nullif(o.contacto_telefono, ''), c.telefono)
		FROM orders o
		LEFT JOIN customers c ON c.id = o.customer_id
		LEFT JOIN branches b ON b.id = o.branch_id
		WHERE o.id = $1`, id).Scan(&p.ID, &p.Numero, &p.Cliente, &p.Empresa, &p.CustomerID, &p.BranchID, &p.Sucursal,
		&p.Estado, &p.TipoEntrega, &p.EntregarEl, &p.Notas, &p.Telefono)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	filas, err := s.pool.Query(ctx, `
		SELECT oi.variant_id, oi.descripcion, oi.unidad, oi.cantidad::text, oi.presentacion, pv.largo_mm, pv.ancho_mm, pv.color
		FROM order_items oi LEFT JOIN product_variants pv ON pv.id = oi.variant_id
		WHERE oi.order_id = $1 ORDER BY oi.orden, oi.id`, id)
	if err != nil {
		return nil, err
	}
	p.Items, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (ItemDelTaller, error) {
		var it ItemDelTaller
		err := r.Scan(&it.VariantID, &it.Descripcion, &it.Unidad, &it.Cantidad, &it.Presentacion, &it.LargoMm, &it.AnchoMm, &it.Color)
		return it, err
	})
	if p.Items == nil {
		p.Items = []ItemDelTaller{}
	}
	return &p, err
}
