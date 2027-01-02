package cortes

import (
	"context"
	"errors"
	"strings"
	"time"

	"mjbj/internal/catalogo"
	"mjbj/internal/documentos"
	"mjbj/internal/pdf"
	"mjbj/internal/sucursales"
)

// PresupuestoDeConsulta arma el PDF del corte que alguien armó en el sitio
// (8/12/2026): se baja en vez de mandarse por WhatsApp. Todo se recalcula acá
// con la lista de quien lo baja —nunca con los precios que mandó el
// navegador—: qué comprar de cada placa, cada pasada y cada metro de canto.
// conPrecios en falso deja los importes en cero (la tienda apagada y la regla
// de la calculadora apagada). vista es la de quien lo baja (catalogo.Vista):
// con "neto" los importes van sin IVA, como los ve en /corte y en la ficha.
func (s *Servicio) PresupuestoDeConsulta(ctx context.Context, l catalogo.Lista, vista, token, enlace string, conPrecios bool, ahora time.Time) ([]byte, error) {
	c, err := s.Consulta(ctx, token)
	if errors.Is(err, ErrConsultaNoExiste) || (err == nil && c == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := pdf.DatosPresupuestoDeCorte{Codigo: codigoDeConsulta(token), Enlace: enlace, ConIva: conPrecios, SinIva: conPrecios && vista == "neto"}
	if c.Sucursal != nil {
		for _, su := range sucursales.Vigentes() {
			if su.Slug == *c.Sucursal {
				// Con el teléfono: quien lo bajó llama antes de ir.
				d.Sucursal = su.Nombre + " (" + su.Direccion + " · " + su.Telefono + ")"
			}
		}
	}
	if d.Emisor, err = documentos.EmisorDe(ctx, s.pool); err != nil {
		return nil, err
	}

	grupos := c.Grupos
	if len(grupos) == 0 {
		// Las de antes de los grupos: una sola placa.
		grupos = []GrupoDeConsulta{{VariantID: c.VariantID, Material: c.Material, PlacaLargoMm: c.PlacaLargoMm,
			PlacaAnchoMm: c.PlacaAnchoMm, CantoDescripcion: c.CantoDescripcion, Piezas: c.Piezas}}
	}
	var todo Trabajo
	for _, g := range grupos {
		datos := DatosDeCompra{Piezas: g.Piezas, PlacaLargo: g.PlacaLargoMm, PlacaAncho: g.PlacaAnchoMm, AnchoSierra: c.AnchoSierraMm}
		material := g.Material
		alicuota := 21.0
		if g.VariantID != nil {
			placa, err := s.placa(ctx, l, *g.VariantID)
			if err != nil {
				return nil, err
			}
			if placa != nil {
				// La medida de la placa entera: la consulta guarda la de la
				// mitad si alguien la eligió con el armador de antes.
				datos.PlacaLargo, datos.PlacaAncho = placa.LargoMm, placa.AnchoMm
				datos.Fracciones, datos.PctMedia = placa.Fracciones, placa.PrecioMediaPct
				material = placa.Descripcion
				if placa.AlicuotaIva > 0 {
					alicuota = placa.AlicuotaIva
				}
				if conPrecios {
					datos.PrecioPorPlaca, datos.PrecioPorPasada, datos.PrecioPorMetroCanto = placa.Precio, placa.PrecioPorPasada, placa.PrecioPorMetroCanto
				}
			}
		}
		_, compra := ArmarCompra(datos)
		grupo := grupoParaElPdf(material, g, compra)
		d.TotalConIva = redondear(d.TotalConIva + compra.Total)
		if d.SinIva {
			grupo = GrupoSinIva(grupo, alicuota)
		}
		d.Grupos = append(d.Grupos, grupo)
		d.Total = redondear(d.Total + grupo.Total)
		todo.Placas += len(compra.Placas)
		todo.Pasadas += compra.Pasadas
		for _, p := range g.Piezas {
			todo.Piezas += int(p.Cantidad)
		}
	}
	// El día que dice /corte al lado del total, con el taller que eligió.
	if todo.Placas > 0 {
		sucursal := ""
		if c.Sucursal != nil {
			sucursal = *c.Sucursal
		}
		l, err := s.SiEntraAhora(ctx, sucursal, todo, ahora)
		if err != nil {
			return nil, err
		}
		if l.SaleAprox != nil {
			d.SaleAprox = DiaDicho(*l.SaleAprox, ahora)
		}
	}
	return pdf.PresupuestoDeCorte(d, ahora)
}

// GrupoSinIva pasa los importes de un grupo a sin IVA, con la cuenta de la
// ficha (pdf.Desagregar): el material a la alícuota de la placa y el corte y
// el tapacanto al 21, como se facturan. Solo para mostrar: lo que se cobra
// sigue siendo el final.
func GrupoSinIva(g pdf.GrupoDelPresupuesto, alicuota float64) pdf.GrupoDelPresupuesto {
	neto := func(x, a float64) float64 { return pdf.Desagregar(x, a).Neto }
	g.SubtotalMaterial = neto(g.SubtotalMaterial, alicuota)
	g.PrecioPorPasada, g.SubtotalCorte = neto(g.PrecioPorPasada, 21), neto(g.SubtotalCorte, 21)
	g.PrecioPorMetro, g.SubtotalCanto = neto(g.PrecioPorMetro, 21), neto(g.SubtotalCanto, 21)
	g.Total = redondear(g.SubtotalMaterial + g.SubtotalCorte + g.SubtotalCanto)
	placas := make([]pdf.PlacaDelPresupuesto, len(g.Placas))
	for i, p := range g.Placas {
		p.Precio = neto(p.Precio, alicuota)
		placas[i] = p
	}
	g.Placas = placas
	return g
}

// codigoDeConsulta es lo que se dicta: las primeras ocho letras del token, en
// mayúsculas. El enlace lleva el token entero.
func codigoDeConsulta(token string) string {
	if len(token) > 8 {
		token = token[:8]
	}
	return strings.ToUpper(token)
}

func grupoParaElPdf(material string, g GrupoDeConsulta, c Compra) pdf.GrupoDelPresupuesto {
	out := pdf.GrupoDelPresupuesto{
		Material: material, SubtotalMaterial: c.SubtotalMaterial, Pasadas: c.Pasadas, PrecioPorPasada: c.PrecioPorPasada,
		SubtotalCorte: c.SubtotalCorte, MetrosCanto: c.MetrosCanto, PrecioPorMetro: c.PrecioPorMetroCanto,
		SubtotalCanto: c.SubtotalCanto, Total: c.Total, Faltan: c.Faltan,
	}
	if g.CantoDescripcion != nil {
		out.Tapacanto = *g.CantoDescripcion
	}
	for _, p := range g.Piezas {
		nombre := ""
		if p.Etiqueta != nil {
			nombre = *p.Etiqueta
		}
		out.Piezas = append(out.Piezas, pdf.PiezaDelPresupuesto{Nombre: nombre, LargoMm: p.LargoMm, AnchoMm: p.AnchoMm,
			Cantidad: p.Cantidad, CantoLargo: p.CantoLargo, CantoAncho: p.CantoAncho, Veta: p.RespetaVeta == 1})
	}
	for _, p := range c.Placas {
		placa := pdf.PlacaDelPresupuesto{Que: p.Fraccion.Nombre, Largo: p.Fraccion.Largo, Ancho: p.Fraccion.Ancho, Precio: p.Precio, Pasadas: p.Pasadas}
		if len(p.Plano.Placas) > 0 {
			for _, x := range p.Plano.Placas[0].Piezas {
				placa.Piezas = append(placa.Piezas, pdf.PiezaDibujada{X: x.X, Y: x.Y, Ancho: x.Ancho, Alto: x.Alto, Indice: x.Indice,
					Girada: x.Girada, Rotulo: pdf.MetrosTexto(x.LargoOriginal) + "×" + pdf.MetrosTexto(x.AnchoOriginal)})
			}
		}
		out.Placas = append(out.Placas, placa)
	}
	return out
}
