package checkout

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
	"mjbj/internal/reservas"
	"mjbj/internal/ventas"
)

// El retiro en una sucursal sin stock (coherencia del 17/12/2026): la
// tienda dejaba comprar para retirar donde no había, la reserva dejaba el
// disponible en negativo y nadie se enteraba hasta que el cliente llegaba al
// mostrador.
//
// Ahora, al confirmar un retiro, cada producto que **controla stock** (su
// medida tiene fila de inventario en alguna sucursal) y **no es «a
// pedido»** tiene que tener disponible (físico − reservado) en la sucursal
// elegida. Se mira dentro de la transacción que reserva y con el candado
// del stock de cada medida en esa sucursal (bloquearEnOrden, el mismo de la
// venta del mostrador y de ReservarPedido): dos compras a la vez no pasan
// las dos con la última placa.
//
// Un producto sin ninguna fila de inventario no controla stock (lo que
// nunca se cargó: no se frena una venta por un dato que falta). El envío no
// se frena: sale de donde lo prepare el depósito.

// RetiroEnSucursal dice si una sucursal tiene todo lo del carrito para
// retirar, y qué le falta. Sin cantidades: con el stock oculto al público
// tampoco se dicen.
type RetiroEnSucursal struct {
	SucursalID string   `json:"sucursalId"`
	Alcanza    bool     `json:"alcanza"`
	Faltan     []string `json:"faltan"`
}

// pedidoDeStock es cuánto stock pide el carrito de una medida.
type pedidoDeStock struct {
	variante string
	cantidad float64
}

// faltante es un producto que no alcanza en una sucursal.
type faltante struct {
	nombre     string
	pedido     float64
	disponible float64
}

// sucursalConStock es una sucursal activa con lo que le falta del pedido.
type sucursalConStock struct {
	id, nombre string
	faltan     []faltante
}

// lineaDeStock es lo mínimo de un renglón para saber cuánto stock mueve.
type lineaDeStock struct {
	variante     *string
	presentacion *string
	cantidad     float64
}

// pedidoDelCarrito suma, por medida, el stock que mueven los renglones (la
// media cuenta 0,5; la placa del corte, su fracción).
func pedidoDelCarrito(ctx context.Context, tx pgx.Tx, lineas []lineaDeStock) ([]pedidoDeStock, error) {
	conPres := make([]reservas.LineaConPresentacion, len(lineas))
	for i, l := range lineas {
		conPres[i] = reservas.LineaConPresentacion{VariantID: l.variante, Presentacion: l.presentacion}
	}
	factores, err := reservas.FactoresDeStock(ctx, tx, conPres)
	if err != nil {
		return nil, err
	}
	suma := map[string]float64{}
	var orden []string
	for i, l := range lineas {
		if l.variante == nil {
			continue
		}
		if _, ok := suma[*l.variante]; !ok {
			orden = append(orden, *l.variante)
		}
		suma[*l.variante] = ventas.CantidadDeStock(suma[*l.variante] + ventas.UnidadesDeStock(l.cantidad, factores[i].StockPorUnidad))
	}
	out := make([]pedidoDeStock, 0, len(orden))
	for _, v := range orden {
		if suma[v] > 0 {
			out = append(out, pedidoDeStock{v, suma[v]})
		}
	}
	return out, nil
}

// stockPorSucursal es, para cada sucursal activa (en su orden), lo que le
// falta del pedido. Lee el disponible del momento: quien lo llama con los
// candados tomados lee lo que va a reservar.
func stockPorSucursal(ctx context.Context, tx pgx.Tx, pedido []pedidoDeStock) ([]sucursalConStock, error) {
	ids := make([]string, len(pedido))
	cant := make([]float64, len(pedido))
	for i, p := range pedido {
		ids[i], cant[i] = p.variante, p.cantidad
	}
	filas, err := tx.Query(ctx, `
		SELECT b.id::text, b.name, x.variante::text, p.name,
		       coalesce(i.qty, 0)::float8 - coalesce(i.reservado, 0)::float8, x.pedido::float8,
		       NOT p.a_pedido AND EXISTS (SELECT 1 FROM inventory t WHERE t.variant_id = x.variante)
		FROM branches b
		CROSS JOIN unnest($1::uuid[], $2::float8[]) AS x(variante, pedido)
		JOIN product_variants pv ON pv.id = x.variante
		JOIN products p ON p.id = pv.product_id
		LEFT JOIN inventory i ON i.variant_id = x.variante AND i.branch_id = b.id
		WHERE b.active
		ORDER BY b.sort_order, b.name, b.id`, ids, cant)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []sucursalConStock
	for filas.Next() {
		var suc, nombreSuc, variante, producto string
		var disponible, pedida float64
		var controla bool
		if err := filas.Scan(&suc, &nombreSuc, &variante, &producto, &disponible, &pedida, &controla); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].id != suc {
			out = append(out, sucursalConStock{id: suc, nombre: nombreSuc})
		}
		if controla && pedida-math.Max(disponible, 0) > 1e-6 {
			s := &out[len(out)-1]
			s.faltan = append(s.faltan, faltante{nombre: producto, pedido: pedida, disponible: math.Max(disponible, 0)})
		}
	}
	return out, filas.Err()
}

// enLaSucursal es cómo se nombra una sucursal después de «en»: «en Casa
// Central», «en el Aserradero».
func enLaSucursal(nombre string) string {
	primera := strings.ToLower(strings.Fields(nombre + " ")[0])
	switch primera {
	case "aserradero", "depósito", "deposito", "galpón", "galpon", "local", "taller", "corralón", "corralon", "showroom", "centro":
		return "en el " + nombre
	}
	return "en " + nombre
}

// MensajeSinStock es el rechazo del retiro: qué no hay y qué hacer. Con el
// stock oculto al público no se dicen cantidades.
func mensajeSinStock(elegida sucursalConStock, otras []sucursalConStock, stockVisible bool) string {
	f := elegida.faltan[0]
	var b strings.Builder
	b.WriteString(strings.ToUpper(enLaSucursal(elegida.nombre)[:1]) + enLaSucursal(elegida.nombre)[1:])
	// La cantidad, solo con un producto: «no hay 1 de A ni de B» se leía
	// como si faltara uno de cada uno.
	if stockVisible && len(elegida.faltan) == 1 {
		b.WriteString(" no hay " + formato.Cantidad(f.pedido) + " de " + f.nombre)
	} else {
		b.WriteString(" no hay suficiente de " + f.nombre)
	}
	if n := len(elegida.faltan) - 1; n == 1 {
		b.WriteString(" ni de " + elegida.faltan[1].nombre)
	} else if n > 1 {
		b.WriteString(" ni de otros " + formato.Cuantos(n, "producto", "productos"))
	}
	b.WriteString(".")
	for _, o := range otras {
		if o.id != elegida.id && len(o.faltan) == 0 {
			b.WriteString(" Elegí retirar " + enLaSucursal(o.nombre) + " o envío a domicilio.")
			return b.String()
		}
	}
	b.WriteString(" Elegí envío a domicilio o sacalo del carrito.")
	return b.String()
}

// faltaParaRetirar es el rechazo del retiro en `sucursal`, o "" si alcanza.
// Corre en la transacción de la compra, con los candados ya tomados.
func faltaParaRetirar(ctx context.Context, tx pgx.Tx, sucursal string, lineas []lineaDeStock, stockVisible bool) (string, error) {
	pedido, err := pedidoDelCarrito(ctx, tx, lineas)
	if err != nil || len(pedido) == 0 {
		return "", err
	}
	sucursales, err := stockPorSucursal(ctx, tx, pedido)
	if err != nil {
		return "", err
	}
	for _, s := range sucursales {
		if s.id == sucursal && len(s.faltan) > 0 {
			return mensajeSinStock(s, sucursales, stockVisible), nil
		}
	}
	return "", nil
}

// sinStockParaRetirar es el 422 con el mensaje junto al campo de la
// sucursal (la pantalla lo muestra ahí).
func sinStockParaRetirar(m string) error {
	p := plataforma.Invalido(map[string]string{"sucursalId": m})
	p.Detalle = m
	return p
}

// lineasDeStock son los renglones del pedido como los mira el stock.
func lineasDeStock(lineas []lineaDePedido) []lineaDeStock {
	out := make([]lineaDeStock, len(lineas))
	for i, l := range lineas {
		out[i] = lineaDeStock{variante: l.variante, presentacion: l.presentacion, cantidad: l.cantidad}
	}
	return out
}

// Retiro es, para el carrito de quien pide, qué sucursal tiene todo para
// retirar: el selector de «Cómo lo recibís» lo dice antes de confirmar.
// Lee sin candados: es una pista, la que manda es la de Confirmar.
func (s *Servicio) Retiro(ctx context.Context, q Quien) ([]RetiroEnSucursal, error) {
	out := []RetiroEnSucursal{}
	carrito, err := s.Obtener(ctx, q)
	if err != nil {
		return nil, err
	}
	if carrito.ID == nil || (len(carrito.Items) == 0 && len(carrito.Cortes) == 0) {
		return out, nil
	}
	var lineas []lineaDeStock
	for _, it := range carrito.Items {
		lineas = append(lineas, lineaDeStock{variante: it.VariantID, presentacion: it.Presentacion, cantidad: it.Cantidad})
	}
	if len(carrito.Cortes) > 0 {
		lista, err := s.cat.Vigente(ctx, q.Ses)
		if err != nil {
			return nil, err
		}
		resueltos, _, err := s.cortes.ResolverCarrito(ctx, lista, *carrito.ID)
		if err != nil {
			return nil, err
		}
		for _, c := range resueltos {
			for _, l := range c.Lineas {
				lineas = append(lineas, lineaDeStock{variante: l.VariantID, presentacion: l.Presentacion, cantidad: l.Cantidad})
			}
		}
	}
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		pedido, err := pedidoDelCarrito(ctx, tx, lineas)
		if err != nil || len(pedido) == 0 {
			return err
		}
		sucursales, err := stockPorSucursal(ctx, tx, pedido)
		if err != nil {
			return err
		}
		for _, suc := range sucursales {
			r := RetiroEnSucursal{SucursalID: suc.id, Alcanza: len(suc.faltan) == 0, Faltan: []string{}}
			vistos := map[string]bool{}
			for _, f := range suc.faltan {
				if !vistos[f.nombre] {
					vistos[f.nombre] = true
					r.Faltan = append(r.Faltan, f.nombre)
				}
			}
			sort.Strings(r.Faltan)
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// stockVisible es la regla del sitio (catalogo.Tienda): con el stock oculto
// el rechazo no dice cantidades.
func (s *Servicio) stockVisible(ctx context.Context) bool {
	t, err := s.cat.Tienda(ctx)
	return err == nil && t.StockVisible
}
