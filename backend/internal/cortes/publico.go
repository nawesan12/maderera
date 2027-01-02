package cortes

// Lo del sitio: las placas que se pueden mandar a cortar
// (lib/dal/cortes-publico.ts), las sugerencias de la calculadora
// (lib/dal/sugerencias.ts), el corte que se agrega al carrito
// (app/(public)/corte/actions.ts) y el que se cobra al confirmar la compra
// (lib/cortes/desde-carrito.ts).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/catalogo"
	"mjbj/internal/fraccion"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
)

// PlacaCortable es una placa con medida, precio y tarifa ya resueltos.
type PlacaCortable struct {
	VariantID   string  `json:"variantId"`
	Descripcion string  `json:"descripcion"`
	LargoMm     float64 `json:"largoMm"`
	AnchoMm     float64 `json:"anchoMm"`
	Color       *string `json:"color"`
	Precio      float64 `json:"precio"`
	AdmiteMedia bool    `json:"admiteMedia"`
	// Las fracciones que se venden además de la entera («1/2», «1/3»…).
	Fracciones          []string `json:"fracciones"`
	PrecioMediaPct      float64  `json:"precioMediaPct"`
	PrecioPorPasada     float64  `json:"precioPorPasada"`
	PrecioPorMetroCanto float64  `json:"precioPorMetroCanto"`
	// AlicuotaIva es la del producto: con ella el profesional que ve los
	// precios sin IVA (catalogo.Vista) ve el mismo neto que en la ficha.
	AlicuotaIva float64 `json:"alicuotaIva"`
	// HayStock: alguna disponible en alguna sucursal. Las que no, al final:
	// el armador arrancaba con el Fenólico de 18, la única sin stock (mes
	// simulado, M2S1-106).
	HayStock bool `json:"hayStock"`
}

// Placas son las placas cortables con los precios de una lista. Solo las que
// tienen precio y tarifa de pasada: ofrecer un corte que no se puede cobrar
// es prometer un precio que el mostrador no sostiene.
func (s *Servicio) Placas(ctx context.Context, l catalogo.Lista) ([]PlacaCortable, error) {
	tarifas, err := s.TarifasActivas(ctx)
	if err != nil {
		return nil, err
	}
	filas, err := s.pool.Query(ctx, `
		SELECT pv.id::text, p.name, pv.label, pv.largo_mm, pv.ancho_mm, pv.color, c.name, p.forma_de_venta::text,
		       p.precio_media_pct, coalesce(pp.price, round((pg.price * $3::numeric)::numeric, 2)), p.fracciones,
		       EXISTS (SELECT 1 FROM inventory i WHERE i.variant_id = pv.id AND i.qty - coalesce(i.reservado, 0) > 0),
		       coalesce(p.alicuota_iva, 21)::float8
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id
		JOIN categories c ON c.id = p.category_id
		LEFT JOIN price_list_items pp ON $1::uuid IS NOT NULL AND pp.variant_id = pv.id AND pp.price_list_id = $1
		LEFT JOIN price_list_items pg ON $2::uuid IS NOT NULL AND pg.variant_id = pv.id AND pg.price_list_id = $2
		WHERE p.active AND pv.active AND pv.largo_mm IS NOT NULL AND pv.ancho_mm IS NOT NULL
		ORDER BY p.name ASC, pv.sort_order ASC`, l.ID, l.GeneralID, jsmath.Num(l.FactorDerivado))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []PlacaCortable{}
	for filas.Next() {
		var p PlacaCortable
		var producto, medida, categoria, forma string
		var largo, ancho int32
		// Numérico: la media puede ser 62,5 (00479); leída como entero se rompía.
		var pct jsmath.Num
		var precio *jsmath.Num
		if err := filas.Scan(&p.VariantID, &producto, &medida, &largo, &ancho, &p.Color, &categoria, &forma, &pct, &precio, &p.Fracciones, &p.HayStock, &p.AlicuotaIva); err != nil {
			return nil, err
		}
		if precio == nil || precio.F() <= 0 {
			continue
		}
		t := BuscarTarifa(tarifas, []string{categoria, producto}, l.ID)
		if t == nil || t.PrecioPorPasada <= 0 {
			continue
		}
		p.Descripcion = producto + " — " + MedidaEnOrden(medida, largo, ancho)
		p.LargoMm, p.AnchoMm, p.Precio, p.PrecioMediaPct = float64(largo), float64(ancho), precio.F(), pct.F()
		p.AdmiteMedia = forma == "entera_o_media"
		// Las fracciones valen solo si la placa se vende partida: la
		// calculadora del sitio las tomaba igual y cotizaba un cuarto que el
		// carrito (cotizar) cobraba entero (la tienda encendida, 26/12/2026).
		if p.Fracciones == nil || !p.AdmiteMedia {
			p.Fracciones = []string{}
		}
		p.PrecioPorPasada, p.PrecioPorMetroCanto = t.PrecioPorPasada, t.PrecioPorMetroCanto
		out = append(out, p)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].HayStock && !out[j].HayStock })
	return out, nil
}

func (s *Servicio) placa(ctx context.Context, l catalogo.Lista, variantID string) (*PlacaCortable, error) {
	placas, err := s.Placas(ctx, l)
	if err != nil {
		return nil, err
	}
	for i := range placas {
		if placas[i].VariantID == variantID {
			return &placas[i], nil
		}
	}
	return nil, nil
}

// --- el corte del sitio ---

// MaximoDePiezas es el tope de piezas totales de un corte armado en el sitio.
const MaximoDePiezas = 1_000

// CorteCotizado es lo que se guarda en el carrito.
type CorteCotizado struct {
	VariantID           string         `json:"variantId"`
	MaterialDescripcion string         `json:"materialDescripcion"`
	PlacaLargoMm        float64        `json:"placaLargoMm"`
	PlacaAnchoMm        float64        `json:"placaAnchoMm"`
	Mitad               *string        `json:"mitad"`
	CantoDescripcion    *string        `json:"cantoDescripcion"`
	Piezas              []PiezaAcortar `json:"piezas"`
	Placas              int            `json:"placas"`
	Pasadas             int            `json:"pasadas"`
	Total               string         `json:"total"`
}

// validarPedido es el esquema de agregarCorteAlCarrito: devuelve las piezas
// ya convertidas o el primer mensaje.
func validarPedido(m map[string]any) (variantID string, mitad, canto *string, piezas []PiezaAcortar, msg string) {
	var msgs []string
	add := func(s string) {
		if s != "" {
			msgs = append(msgs, s)
		}
	}
	switch v := m["variantId"].(type) {
	case string:
		if !plataforma.UUIDValido(v) {
			add("Invalid UUID")
		}
		variantID = v
	default:
		add("Invalid input: expected string, received " + tipoJS(v, hay(m, "variantId")))
	}
	switch v := m["mitad"].(type) {
	case nil:
	case string:
		if v != "largo" && v != "ancho" {
			add(`Invalid option: expected one of "largo"|"ancho"`)
		} else {
			mitad = &v
		}
	default:
		add(`Invalid option: expected one of "largo"|"ancho"`)
	}
	switch v := m["cantoDescripcion"].(type) {
	case nil:
	case string:
		t, e := validarTexto(v, 0, "", 120)
		add(e)
		canto = &t
	default:
		add("Invalid input: expected string, received " + tipoJS(v, true))
	}
	lista, esLista := m["piezas"].([]any)
	if !esLista {
		add("Invalid input: expected array, received " + tipoJS(m["piezas"], hay(m, "piezas")))
	} else if len(lista) < 1 {
		add("Too small: expected array to have >=1 items")
	} else if len(lista) > 100 {
		add("Too big: expected array to have <=100 items")
	}
	if esLista {
		for _, x := range lista {
			p, e := validarPiezaDelSitio(x)
			add(e)
			piezas = append(piezas, p)
		}
	}
	if len(msgs) > 0 {
		return "", nil, nil, nil, msgs[0]
	}
	total := 0.0
	for _, p := range piezas {
		total += p.Cantidad
	}
	if total > MaximoDePiezas {
		return "", nil, nil, nil, fmt.Sprintf("Son demasiadas piezas para calcular acá (el máximo es %d). Pedinos el despiece por WhatsApp y lo armamos nosotros.", MaximoDePiezas)
	}
	return variantID, mitad, canto, piezas, ""
}

func hay(m map[string]any, k string) bool { _, ok := m[k]; return ok }

func tipoJS(v any, presente bool) string {
	if !presente {
		return "undefined"
	}
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	}
	return "object"
}

// validarPiezaDelSitio es piezaSchema del armador público.
func validarPiezaDelSitio(x any) (PiezaAcortar, string) {
	m, ok := x.(map[string]any)
	if !ok {
		return PiezaAcortar{}, "Invalid input: expected object, received " + tipoJS(x, true)
	}
	reglas := []struct {
		clave string
		r     reglaNumero
	}{
		{"largoMm", reglaNumero{entero: true, positivo: true, max: pf(10_000)}},
		{"anchoMm", reglaNumero{entero: true, positivo: true, max: pf(10_000)}},
		{"cantidad", reglaNumero{entero: true, positivo: true, max: pf(200)}},
		{"respetaVeta", reglaNumero{entero: true, min: pf(0), max: pf(1)}},
		{"cantoLargo", reglaNumero{entero: true, min: pf(0), max: pf(2)}},
		{"cantoAncho", reglaNumero{entero: true, min: pf(0), max: pf(2)}},
	}
	var n [6]float64
	for i, r := range reglas {
		v, presente := m[r.clave]
		n[i] = numeroJS(v, presente)
		if msg := validarNumero(n[i], r.r); msg != "" {
			return PiezaAcortar{}, msg
		}
	}
	p := PiezaAcortar{LargoMm: n[0], AnchoMm: n[1], Cantidad: n[2], RespetaVeta: n[3], CantoLargo: n[4], CantoAncho: n[5]}
	switch v := m["etiqueta"].(type) {
	case nil:
	case string:
		t, e := validarTexto(v, 0, "", 120)
		if e != "" {
			return p, e
		}
		p.Etiqueta = &t
	default:
		return p, "Invalid input: expected string, received " + tipoJS(v, true)
	}
	return p, ""
}

// cotizar es la cuenta del corte del sitio con la regla de la calculadora
// (ArmarCompra): por cada placa del plano, la fracción más chica que alcanza
// (o la entera), todas las pasadas y todo el tapacanto. El carrito cobraba
// con la regla vieja de la media placa —más de la mitad, la entera y el
// corte gratis; menos, solo las pasadas y el material de regalo— y la
// calculadora mostraba otro total para el mismo corte (auditoría del
// 17/12/2026: $ 32.556,25 en /corte, $ 2.400 en el carrito).
//
// La mitad que traiga un renglón viejo del carrito ya no cambia la cuenta:
// de qué fracción sale cada placa lo decide ArmarCompra.
func (s *Servicio) cotizar(ctx context.Context, placa *PlacaCortable, piezas []PiezaAcortar) (MedidaDePlaca, Plano, Compra, float64, error) {
	params, err := s.Parametros(ctx)
	if err != nil {
		return MedidaDePlaca{}, Plano{}, Compra{}, 0, err
	}
	sierra := params.AnchoSierraMm
	medida := ResolverMedida(nil, nil, &placa.LargoMm, &placa.AnchoMm, nil, sierra)
	fracciones := placa.Fracciones
	if !placa.AdmiteMedia {
		fracciones = nil
	}
	plano, compra := ArmarCompra(DatosDeCompra{
		Piezas: piezas, PlacaLargo: medida.Largo, PlacaAncho: medida.Ancho, AnchoSierra: sierra,
		Fracciones: fracciones, PctMedia: placa.PrecioMediaPct, PrecioPorPlaca: placa.Precio,
		PrecioPorPasada: placa.PrecioPorPasada, PrecioPorMetroCanto: placa.PrecioPorMetroCanto,
	})
	return medida, plano, compra, sierra, nil
}

// DescripcionDeLasPasadas es cómo se llama el renglón de las pasadas, igual
// en el carrito, el mostrador (lib/cortes/renglon-del-corte.ts) y el corte
// pasado a pedido: nombra lo que pidió el cliente —las piezas— y no lo que
// hace la sierra, que va en la cantidad («4 cortes», formato.ts). El carrito
// decía «Corte a medida — 14 pasadas» y el mostrador «Corte a medida · 6
// piezas» (coherencia del 17/12/2026). Con número, el del trabajo: «Corte a
// medida CRT-5 · 6 piezas».
func DescripcionDeLasPasadas(numero string, piezas int) string {
	nombre := "piezas"
	if piezas == 1 {
		nombre = "pieza"
	}
	if numero != "" {
		return fmt.Sprintf("Corte a medida %s · %d %s", numero, piezas, nombre)
	}
	return fmt.Sprintf("Corte a medida · %d %s", piezas, nombre)
}

// LineasDeLaCompra son los renglones con que se cobra un corte del sitio: el
// material, una línea por fracción (con su presentación, que mueve su parte
// del stock), las pasadas y el tapacanto. Suman Compra.Total.
func LineasDeLaCompra(placa *PlacaCortable, compra Compra, canto *string, piezas []PiezaAcortar) []LineaDelCorte {
	lineas := []LineaDelCorte{}
	indice := map[string]int{}
	for _, p := range compra.Placas {
		clave := p.Fraccion.Clave
		if i, ok := indice[clave]; ok {
			lineas[i].Cantidad++
			continue
		}
		desc := placa.Descripcion
		pres := fraccion.DeClave(clave)
		if pres != nil {
			desc += " — " + strings.ToLower(fraccion.Nombre(pres))
		}
		v := placa.VariantID
		indice[clave] = len(lineas)
		lineas = append(lineas, LineaDelCorte{EsMaterial: true, VariantID: &v, Descripcion: desc, Unidad: "unidad",
			Cantidad: 1, PrecioUnitario: p.Precio, Presentacion: pres})
	}
	if compra.SubtotalCorte > 0 {
		cuantas := 0.0
		for _, p := range piezas {
			cuantas += p.Cantidad
		}
		lineas = append(lineas, LineaDelCorte{Descripcion: DescripcionDeLasPasadas("", int(cuantas)),
			Unidad: "pasada", Cantidad: float64(compra.Pasadas), PrecioUnitario: compra.PrecioPorPasada})
	}
	if compra.SubtotalCanto > 0 {
		desc := "Tapacanto pegado"
		if canto != nil && *canto != "" {
			desc += " — " + *canto
		}
		lineas = append(lineas, LineaDelCorte{Descripcion: desc, Unidad: "m", Cantidad: compra.MetrosCanto, PrecioUnitario: compra.PrecioPorMetroCanto})
	}
	return lineas
}

// cuentaDeLaCompra es la compra dicha como el presupuesto de siempre, para
// quien todavía lee CorteResuelto.Cuenta.
func cuentaDeLaCompra(placa *PlacaCortable, compra Compra) PresupuestoDeCorte {
	enteras := 0
	for _, p := range compra.Placas {
		if p.Fraccion.Clave == "entera" {
			enteras++
		}
	}
	return PresupuestoDeCorte{
		PlacasEnteras: enteras, Fraccion: 1, PrecioPorPlaca: placa.Precio, SubtotalPlacas: compra.SubtotalMaterial,
		PasadasCobrables: compra.Pasadas, PrecioPorPasada: compra.PrecioPorPasada, SubtotalCorte: compra.SubtotalCorte,
		MetrosCanto: compra.MetrosCanto, SubtotalCanto: compra.SubtotalCanto, Total: compra.Total, Faltan: compra.Faltan,
	}
}

// CotizarParaElCarrito es agregarCorteAlCarrito sin la escritura en el
// carrito (que es de la tanda 6): todo se vuelve a calcular acá con la lista
// de quien compra; el precio nunca viaja en el formulario.
func (s *Servicio) CotizarParaElCarrito(ctx context.Context, l catalogo.Lista, m map[string]any) (*CorteCotizado, error) {
	variantID, mitad, canto, piezas, msg := validarPedido(m)
	if msg != "" {
		return nil, error422(msg)
	}
	placa, err := s.placa(ctx, l, variantID)
	if err != nil {
		return nil, err
	}
	if placa == nil {
		return nil, error422("Esa placa ya no está disponible para cortar. Elegí otra.")
	}
	if mitad != nil && !placa.AdmiteMedia {
		return nil, error422("Esa placa se vende solo entera: armá el corte sobre la placa completa.")
	}
	medida, plano, compra, _, err := s.cotizar(ctx, placa, piezas)
	if err != nil {
		return nil, err
	}
	if n := len(plano.NoEntran); n == 1 {
		return nil, error422("Hay una pieza que no entra en la placa. Revisá esa medida.")
	} else if n > 1 {
		return nil, error422(fmt.Sprintf("Hay %d piezas que no entran en la placa. Revisá esas medidas.", n))
	}
	if canto != nil && *canto == "" {
		canto = nil
	}
	return &CorteCotizado{
		VariantID: variantID, MaterialDescripcion: placa.Descripcion, PlacaLargoMm: medida.Largo, PlacaAnchoMm: medida.Ancho,
		Mitad: nil, CantoDescripcion: canto, Piezas: piezas, Placas: len(plano.Placas), Pasadas: compra.Pasadas,
		Total: jsmath.Fijo2(compra.Total),
	}, nil
}

// LineaDelCorte es una línea que se cobra al confirmar la compra.
type LineaDelCorte struct {
	// EsMaterial: es la placa, entera o en una fracción.
	EsMaterial bool `json:"esMaterial"`
	// Presentacion: la fracción de la placa («media_largo», «1/4-cruz»…), o
	// nil si es la entera.
	Presentacion   *string `json:"presentacion"`
	VariantID      *string `json:"variantId"`
	Descripcion    string  `json:"descripcion"`
	Unidad         string  `json:"unidad"`
	Cantidad       float64 `json:"cantidad"`
	PrecioUnitario float64 `json:"precioUnitario"`
}

// CorteResuelto es un corte del carrito listo para el pedido.
type CorteResuelto struct {
	ID               string             `json:"id"`
	Placa            PlacaCortable      `json:"placa"`
	Piezas           []PiezaAcortar     `json:"piezas"`
	Mitad            *string            `json:"mitad"`
	CantoDescripcion *string            `json:"cantoDescripcion"`
	PlacaLargoMm     float64            `json:"placaLargoMm"`
	PlacaAnchoMm     float64            `json:"placaAnchoMm"`
	Placas           int                `json:"placas"`
	Pasadas          int                `json:"pasadas"`
	AnchoSierraMm    float64            `json:"anchoSierraMm"`
	Cuenta           PresupuestoDeCorte `json:"cuenta"`
	Lineas           []LineaDelCorte    `json:"lineas"`
	// Fracciones: qué se vende de cada placa del plano (ClavesDeLaCompra),
	// para el taller.
	Fracciones []string `json:"fracciones"`
}

// leerPiezasDelCarrito es leerPiezas: tolera basura devolviendo vacío.
func leerPiezasDelCarrito(crudo string) []PiezaAcortar {
	var leidas []any
	if json.Unmarshal([]byte(crudo), &leidas) != nil {
		return []PiezaAcortar{}
	}
	out := []PiezaAcortar{}
	for _, x := range leidas {
		m, _ := x.(map[string]any)
		num := func(k string) float64 {
			v, ok := m[k]
			n := numeroJS(v, ok)
			if math.IsNaN(n) || n == 0 {
				return 0
			}
			return jsmath.Round(n)
		}
		acotar := func(k string) float64 { return math.Min(2, math.Max(0, num(k))) }
		veta := 0.0
		if v, ok := m["respetaVeta"]; ok && numeroJS(v, true) == 1 {
			veta = 1
		}
		p := PiezaAcortar{LargoMm: num("largoMm"), AnchoMm: num("anchoMm"), Cantidad: num("cantidad"), RespetaVeta: veta,
			CantoLargo: acotar("cantoLargo"), CantoAncho: acotar("cantoAncho")}
		if e, ok := m["etiqueta"].(string); ok {
			p.Etiqueta = &e
		}
		if p.LargoMm > 0 && p.AnchoMm > 0 && p.Cantidad > 0 {
			out = append(out, p)
		}
	}
	return out
}

// ResolverCarrito es resolverCortesDelCarrito: se recalcula todo con la lista
// de quien compra. El error es para mostrar.
func (s *Servicio) ResolverCarrito(ctx context.Context, l catalogo.Lista, cartID string) ([]CorteResuelto, string, error) {
	resueltos := []CorteResuelto{}
	if !plataforma.UUIDValido(cartID) {
		return resueltos, "", nil
	}
	filas, err := s.pool.Query(ctx, `
		SELECT id::text, variant_id::text, material_descripcion, mitad, canto_descripcion, piezas
		FROM cart_cortes WHERE cart_id = $1 ORDER BY created_at ASC`, cartID)
	if err != nil {
		return nil, "", err
	}
	type fila struct {
		id           string
		variant      *string
		material     string
		mitad, canto *string
		piezas       string
	}
	cortes, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (fila, error) {
		var f fila
		err := r.Scan(&f.id, &f.variant, &f.material, &f.mitad, &f.canto, &f.piezas)
		return f, err
	})
	if err != nil || len(cortes) == 0 {
		return resueltos, "", err
	}
	params, err := s.Parametros(ctx)
	if err != nil {
		return nil, "", err
	}
	for _, c := range cortes {
		if c.variant == nil {
			return []CorteResuelto{}, "El corte de " + c.material + " quedó sin placa. Sacalo del carrito y armalo de nuevo.", nil
		}
		// Lo guardado se vuelve a acomodar acá, antes de cobrar: una fila que
		// no pasó por validarPedido (vieja, o escrita a mano) con miles de
		// piezas colgaba la compra. El mismo tope que al cotizar.
		total := 0.0
		for _, p := range leerPiezasDelCarrito(c.piezas) {
			total += p.Cantidad
		}
		if total > MaximoDePiezas {
			return []CorteResuelto{}, fmt.Sprintf("El corte de %s tiene demasiadas piezas para el sitio (el máximo es %d). Sacalo del carrito y pedinos el despiece por WhatsApp.", c.material, MaximoDePiezas), nil
		}
		placa, err := s.placa(ctx, l, *c.variant)
		if err != nil {
			return nil, "", err
		}
		if placa == nil {
			return []CorteResuelto{}, "La placa del corte de " + c.material + " ya no está disponible. Sacalo del carrito y elegí otra.", nil
		}
		piezas := leerPiezasDelCarrito(c.piezas)
		if len(piezas) == 0 {
			return []CorteResuelto{}, "El corte de " + c.material + " no tiene medidas. Sacalo del carrito y armalo de nuevo.", nil
		}
		mitad := c.mitad
		if mitad != nil && *mitad == "" {
			mitad = nil
		}
		if mitad != nil && !placa.AdmiteMedia {
			return []CorteResuelto{}, c.material + " se vende solo entera. Sacá el corte del carrito y armalo sobre la placa completa.", nil
		}
		medida, plano, compra, _, err := s.cotizar(ctx, placa, piezas)
		if err != nil {
			return nil, "", err
		}
		if len(plano.NoEntran) > 0 {
			return []CorteResuelto{}, "En el corte de " + c.material + " hay medidas que no entran en la placa. Revisalo antes de comprar.", nil
		}
		lineas := LineasDeLaCompra(placa, compra, c.canto, piezas)
		cuenta := cuentaDeLaCompra(placa, compra)
		resueltos = append(resueltos, CorteResuelto{
			ID: c.id, Placa: *placa, Piezas: piezas, Mitad: nil, CantoDescripcion: c.canto, PlacaLargoMm: medida.Largo,
			PlacaAnchoMm: medida.Ancho, Placas: len(plano.Placas), Pasadas: compra.Pasadas,
			AnchoSierraMm: params.AnchoSierraMm, Cuenta: cuenta, Lineas: lineas, Fracciones: ClavesDeLaCompra(compra),
		})
	}
	return resueltos, "", nil
}
