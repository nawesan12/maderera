package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mjbj/internal/pagos"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/asistente"
	"mjbj/internal/catalogo"
	"mjbj/internal/checkout"
	"mjbj/internal/cortes"
	"mjbj/internal/plataforma"
	"mjbj/internal/ventas"
	"mjbj/internal/whatsapp"
)

// buscadorDelBot le da al bot de WhatsApp el catálogo público: lista general,
// sin precios (el bot no los da), hasta seis productos.
func buscadorDelBot(pool *pgxpool.Pool) whatsapp.Buscador {
	cat := catalogo.Nuevo(pool)
	return func(ctx context.Context, consulta, rubro string) ([]whatsapp.ProductoBot, error) {
		general, err := cat.General(ctx)
		if err != nil {
			return nil, err
		}
		// Sin fotos: el bot contesta con nombre, medidas y dónde hay. Trae
		// hasta veinte y el bot se queda con los que más se parecen
		// (whatsapp.rankearProductos): el catálogo ordena por categoría y
		// nombre, y con seis el Fenólico le ganaba a la Melamina Blanca.
		f := catalogo.Filtros{Busqueda: consulta, Limite: 20}
		if consulta == "" {
			f.Categoria = rubro
		}
		ps, err := cat.Claves(ctx, f, general)
		if err != nil {
			return nil, err
		}
		// «contramarcos», «tirantes»: el nombre está en singular, y la
		// búsqueda pide la palabra entera adentro del nombre.
		if len(ps) == 0 && consulta != "" {
			if singular := enSingular(consulta); singular != consulta {
				if ps, err = cat.Claves(ctx, catalogo.Filtros{Busqueda: singular, Limite: 20}, general); err != nil {
					return nil, err
				}
				if len(ps) > 0 {
					consulta = singular
				}
			}
		}
		// «melamina blanca placas cortadas» no tiene todas las palabras en
		// ningún producto: se prueba sacando las del final antes de caer al
		// rubro entero.
		// Aproximado: lo que vino no tiene todo lo que se buscó (sin las
		// últimas palabras o el rubro entero). Si no nombra nada de lo
		// buscado, el bot dice que no está (whatsapp.noLoTenemos).
		aproximado := false
		for palabras := strings.Fields(enSingular(consulta)); len(ps) == 0 && len(palabras) > 1; {
			palabras = palabras[:len(palabras)-1]
			aproximado = true
			if ps, err = cat.Claves(ctx, catalogo.Filtros{Busqueda: strings.Join(palabras, " "), Limite: 20}, general); err != nil {
				return nil, err
			}
		}
		// «un tercio de fenólico»: sin «fenólico», «tercio» trajo el Terciado.
		// Una palabra de producto que no está en lo que vino se busca sola, y
		// lo que aparezca se suma: si no, el bot diría que el Fenólico no está.
		if aproximado && len(ps) > 0 {
			for _, w := range strings.Fields(asistente.Normalizar(consulta)) {
				if !asistente.EsPalabraDeProducto(w) || nombraPalabra(ps, w) {
					continue
				}
				mas, err := cat.Claves(ctx, catalogo.Filtros{Busqueda: enSingular(w), Limite: 20}, general)
				if err != nil {
					return nil, err
				}
				ps = append(ps, mas...)
			}
		}
		if len(ps) == 0 && consulta != "" && rubro != "" {
			if ps, err = cat.Claves(ctx, catalogo.Filtros{Categoria: rubro, Limite: 20}, general); err != nil {
				return nil, err
			}
			aproximado = true
		}
		out := make([]whatsapp.ProductoBot, 0, len(ps))
		for _, p := range ps {
			b := whatsapp.ProductoBot{Nombre: p.Name, Slug: p.Slug, Medidas: p.Labels, Sucursales: len(p.Stock), StockPorMedida: p.StockPorMedida, Aproximado: aproximado}
			for _, x := range p.Stock {
				if x.Nivel != catalogo.SinStock {
					b.ConStock = append(b.ConStock, x.Nombre)
				}
			}
			out = append(out, b)
		}
		return out, nil
	}
}

// nombraPalabra: algún producto tiene la palabra (o su singular) en el nombre.
func nombraPalabra(ps []catalogo.ProductoListado, w string) bool {
	for _, p := range ps {
		n := asistente.Normalizar(p.Name)
		if strings.Contains(n, w) || strings.Contains(n, enSingular(w)) {
			return true
		}
	}
	return false
}

// enSingular pasa cada palabra al singular de la forma más simple: «tirantes»
// es «tirante», «tablones» es «tablon». Lo que ya está en singular queda.
func enSingular(consulta string) string {
	ps := strings.Fields(consulta)
	for i, p := range ps {
		switch {
		case len(p) > 5 && strings.HasSuffix(p, "ones"):
			ps[i] = strings.TrimSuffix(p, "es")
		case len(p) > 3 && strings.HasSuffix(p, "s") && !strings.HasSuffix(p, "ss"):
			ps[i] = strings.TrimSuffix(p, "s")
		}
	}
	return strings.Join(ps, " ")
}

// fichaDelBot trae las medidas con el precio de la lista general: van al
// presupuesto en revisión, no al cliente.
func fichaDelBot(pool *pgxpool.Pool) whatsapp.Ficheador {
	cat := catalogo.Nuevo(pool)
	return func(ctx context.Context, slug string) (*whatsapp.FichaBot, error) {
		general, err := cat.General(ctx)
		if err != nil {
			return nil, err
		}
		// Solo un producto activo, con la lista general (catalogo.Producto):
		// lo que viaja en la memoria del simulador no llega a otra cosa, y un
		// slug que no existe (o inventado) no trae nada.
		p, err := cat.Producto(ctx, slug, general)
		if errors.Is(err, catalogo.ErrNoExiste) {
			return nil, nil
		}
		if err != nil || p == nil {
			return nil, err
		}
		// La forma de venta viaja: una placa por m² tiene el precio por m², y
		// sin esto el bot multiplicaba ese precio por la cantidad de placas.
		f := &whatsapp.FichaBot{Nombre: p.Name, Unidad: p.Unit,
			PorM2:        ventas.SeVendePorM2(ventas.ProductoQueSeVende{Unit: p.Unit, FormaDeVenta: p.FormaDeVenta}),
			FormaDeVenta: p.FormaDeVenta, PrecioMediaPct: p.PrecioMediaPct, Fracciones: p.Fracciones}
		for _, v := range p.Variantes {
			vb := whatsapp.VarianteBot{ID: v.ID, Label: v.Label}
			if v.EspesorMm != nil {
				vb.EspesorMm = int(*v.EspesorMm)
			}
			if v.LargoMm != nil {
				vb.LargoMm = int(*v.LargoMm)
			}
			if v.AnchoMm != nil {
				vb.AnchoMm = int(*v.AnchoMm)
			}
			if v.Precio != nil {
				vb.Precio = *v.Precio
			}
			f.Variantes = append(f.Variantes, vb)
		}
		return f, nil
	}
}

// corteadorDelBot guarda el despiece del chat como consulta de corte, sobre la
// placa que nombraron: la misma elección que hace el cortador del sitio con
// el enlace del asistente (lib/cortes/enlace.ts), la placa que tenga todas
// las palabras del material o, si no hay, la que tenga la primera.
func corteadorDelBot(pool *pgxpool.Pool, log *slog.Logger) whatsapp.Corteador {
	cat := catalogo.Nuevo(pool)
	cor := cortes.Nuevo(pool, log)
	return func(ctx context.Context, d asistente.Despiece) (string, string, string, error) {
		general, err := cat.General(ctx)
		if err != nil {
			return "", "", "", err
		}
		placas, err := cor.Placas(ctx, general)
		if err != nil {
			return "", "", "", err
		}
		p := elegirPlaca(placas, d.Material, d.EspesorMm)
		if p == nil {
			return "", "", "", nil
		}
		piezas := make([]any, 0, len(d.Piezas))
		for _, x := range d.Piezas {
			piezas = append(piezas, map[string]any{
				"largoMm": float64(x.LargoMm), "anchoMm": float64(x.AnchoMm), "cantidad": float64(x.Cantidad),
				"cantoLargo": float64(x.CantoLargo), "cantoAncho": float64(x.CantoAncho), "respetaVeta": float64(0),
			})
		}
		token, err := cor.GuardarConsulta(ctx, map[string]any{"variantId": p.VariantID, "piezas": piezas}, "whatsapp")
		var problema *plataforma.Problema
		if errors.As(err, &problema) && problema.Estado < 500 {
			motivo := problema.Detalle
			for _, m := range problema.Errores {
				motivo = m
			}
			return "", p.Descripcion, motivo, nil
		}
		return token, p.Descripcion, "", err
	}
}

func elegirPlaca(todas []cortes.PlacaCortable, material string, espesorMm int) *cortes.PlacaCortable {
	// Con el espesor dicho, solo las placas de ese espesor: en el sitio la
	// persona ve el cortador antes de mandar; acá la consulta se guarda sola.
	placas := todas
	if espesorMm > 0 {
		re := regexp.MustCompile(fmt.Sprintf(`(^|\D)%d\s*mm`, espesorMm))
		placas = nil
		for _, p := range todas {
			if re.MatchString(p.Descripcion) {
				placas = append(placas, p)
			}
		}
	}
	var palabras []string
	for _, w := range strings.Fields(asistente.Normalizar(material)) {
		if len(w) > 2 {
			palabras = append(palabras, w)
		}
	}
	if len(palabras) == 0 {
		return nil
	}
	tiene := func(p cortes.PlacaCortable, w string) bool {
		return strings.Contains(asistente.Normalizar(p.Descripcion), w)
	}
	for i := range placas {
		todas := true
		for _, w := range palabras {
			if !tiene(placas[i], w) {
				todas = false
				break
			}
		}
		if todas {
			return &placas[i]
		}
	}
	for i := range placas {
		if tiene(placas[i], palabras[0]) {
			return &placas[i]
		}
	}
	return nil
}

// pedidorDelBot crea el pedido del carrito del bot de WhatsApp con la misma
// regla que la compra del sitio (checkout.PedidoPorWhatsapp).
func pedidorDelBot(pool *pgxpool.Pool, log *slog.Logger) whatsapp.Pedidor {
	co := checkout.Nuevo(pool, log)
	return func(ctx context.Context, p whatsapp.PedidoDelBot) (whatsapp.PedidoArmado, string, error) {
		d := checkout.PedidoPorWhatsapp{Nombre: p.Nombre, Telefono: p.Telefono, ClienteID: p.ClienteID, Entrega: p.Entrega,
			SucursalSlug: p.Sucursal, Zona: p.Zona, Direccion: p.Direccion, ConversacionID: p.ConversacionID, EntranteID: p.EntranteID}
		for _, i := range p.Items {
			d.Lineas = append(d.Lineas, checkout.LineaPorWhatsapp{VarianteID: i.VarianteID, Presentacion: i.Presentacion,
				Cantidad: i.Cantidad, Unidad: i.Unidad})
		}
		a, motivo, err := co.PedidoPorWhatsapp(ctx, d)
		return whatsapp.PedidoArmado{ID: a.ID, Numero: a.Numero, Token: a.Token, Total: a.Total, Envio: a.Envio, SinStock: a.SinStock,
			YaAbierto: a.YaAbierto, Repetido: a.Repetido}, motivo, err
	}
}

// comprobantesDeLaBandeja carga la foto o el PDF que mandó el cliente por
// WhatsApp como comprobante de la transferencia de su pedido: el mismo
// camino que el que sube desde la página del pedido (pagos).
func comprobantesDeLaBandeja(p *pagos.Servicio, x pagos.Extras) whatsapp.CargadorDeComprobante {
	return func(ctx context.Context, c whatsapp.ComprobanteParaCargar) error {
		_, err := p.CargarComprobanteRecibido(ctx, x, pagos.ComprobanteRecibido{
			Pedido: c.Pedido, Importe: c.Importe, Archivo: &pagos.Archivo{Datos: c.Datos, Tipo: c.Tipo},
			MensajeID: c.MensajeID, Sesion: c.Sesion,
		})
		return err
	}
}
