package cortes

import (
	"context"

	"mjbj/internal/fraccion"
)

// El corte suelto del panel con una placa del catálogo se cobra con la misma
// regla que la calculadora del sitio, el carrito y el mostrador (cierre del
// 17/12/2026): por cada placa del plano, la fracción más chica que alcanza
// —o la entera— y todas las pasadas (ArmarCompra, el paquete fraccion).
// Seguía con la regla vieja de la media placa: la placa que no pasaba la
// mitad no se vendía y la que la pasaba se vendía entera sin cobrar su corte.
//
// La placa que trae el cliente no entra acá: no se vende, se cobran sus
// pasadas (ConPlacaDelCliente). El corte de un pedido tampoco: sus placas las
// vende el pedido.

// esSueltoDelCatalogo dice si el trabajo se cobra con ArmarCompra.
func esSueltoDelCatalogo(c *Corte) bool {
	return c != nil && c.OrderID == nil && c.VariantID != nil && !c.SinCargo && c.Estado != "cancelado"
}

// compraDelSuelto es la compra del corte suelto sobre la placa del catálogo,
// con el precio de la lista del cliente (Obtener) y la tarifa de la ficha.
//
// Se arma sobre la placa entera, sin el acomodo a mano: lo que se cobra es la
// compra, como en el mostrador (el acomodo es para el taller). Un corte de
// antes que se cargó sobre media placa sigue sobre su media: cada placa del
// plano se vende como media, al precio de la media del producto.
func (s *Servicio) compraDelSuelto(ctx context.Context, c *Corte, tarifa *TarifaDeCorte) (Compra, error) {
	fracciones, pct, _, err := FraccionesDeLaVariante(ctx, s.pool, *c.VariantID)
	if err != nil {
		return Compra{}, err
	}
	sierra := c.AnchoSierraMm
	entera := ResolverMedida(c.PropiaLargoMm, c.PropiaAnchoMm, c.VarianteLargoMm, c.VarianteAnchoMm, nil, sierra)
	piezas := make([]PiezaAcortar, len(c.Piezas))
	for i, p := range c.Piezas {
		piezas[i] = PiezaAcortar{p.LargoMm, p.AnchoMm, p.Cantidad, p.RespetaVeta, p.Etiqueta, p.CantoLargo, p.CantoAncho}
	}
	d := DatosDeCompra{Piezas: piezas, PlacaLargo: entera.Largo, PlacaAncho: entera.Ancho, AnchoSierra: sierra,
		Fracciones: fracciones, PctMedia: pct}
	if c.PrecioPlaca != nil {
		d.PrecioPorPlaca = *c.PrecioPlaca
	}
	if tarifa != nil {
		d.PrecioPorPasada, d.PrecioPorMetroCanto = tarifa.PrecioPorPasada, tarifa.PrecioPorMetroCanto
	}
	if c.Mitad == nil || *c.Mitad == "" {
		_, compra := ArmarCompra(d)
		return compra, nil
	}
	// Sobre media placa: el plano es el de la media, y cada placa una media.
	d.PlacaLargo, d.PlacaAncho, d.Fracciones = c.Medida.Largo, c.Medida.Ancho, nil
	_, compra := ArmarCompra(d)
	media := mediaComoFraccion(*c.Mitad, c.Medida, pct)
	compra.SubtotalMaterial = 0
	for i := range compra.Placas {
		compra.Placas[i].Fraccion = media
		compra.Placas[i].Precio = PrecioDeFraccion(d.PrecioPorPlaca, media, pct)
		compra.SubtotalMaterial = redondear(compra.SubtotalMaterial + compra.Placas[i].Precio)
	}
	compra.Total = redondear(compra.SubtotalMaterial + compra.SubtotalCorte + compra.SubtotalCanto)
	return compra, nil
}

// mediaComoFraccion es la media placa de un trabajo guardado, dicha como una
// fracción de ArmarCompra: «a lo largo» parte el ancho, como FraccionesDe.
func mediaComoFraccion(mitad string, medida MedidaDePlaca, pct float64) Fraccion {
	clave := "1/2-" + mitad
	pres := fraccion.DeClave(clave)
	return Fraccion{Clave: clave, Parte: 0.5, Factor: FactorDeFraccion(0.5, pct), Nombre: fraccion.Nombre(pres),
		Corto: fraccion.Corto(pres), Largo: medida.Largo, Ancho: medida.Ancho}
}

// conPasadas es la compra con otras pasadas: las que confirmó el taller.
func conPasadas(c Compra, pasadas int) Compra {
	c.Pasadas = pasadas
	c.SubtotalCorte = redondear(float64(pasadas) * c.PrecioPorPasada)
	c.Total = redondear(c.SubtotalMaterial + c.SubtotalCorte + c.SubtotalCanto)
	return c
}

// pasadasDelSuelto son las pasadas que se cobran: las guardadas (las de la
// compra que guardó el alta, o las que confirmó el taller) y, si no hay, las
// de la compra. Un corte de antes —sin fracciones guardadas— guardó las de la
// regla vieja, que no contaban las de la placa vendida entera: ahí valen las
// de la compra, salvo que el taller haya confirmado más.
func pasadasDelSuelto(c *Corte, compra Compra) int {
	guardadas := int(c.Pasadas)
	if guardadas > 0 && (c.Fracciones != nil || guardadas > compra.Pasadas) {
		return guardadas
	}
	return compra.Pasadas
}

// presupuestoDeLaCompra es la compra dicha como el presupuesto de siempre
// (la cuenta de la ficha), con lo que falta para cobrarla.
func presupuestoDeLaCompra(precioPorPlaca float64, compra Compra, tarifa *TarifaDeCorte) PresupuestoDeCorte {
	enteras := 0
	for _, p := range compra.Placas {
		if p.Fraccion.Clave == "entera" {
			enteras++
		}
	}
	faltan := append([]string{}, compra.Faltan...)
	if len(compra.Placas) > 0 && precioPorPlaca <= 0 {
		faltan = append(faltan, "Falta el precio de la placa: sin eso no se puede cobrar el material.")
	}
	if compra.Pasadas > 0 && tarifa == nil {
		faltan = append(faltan, "No hay tarifa de corte cargada para este material. Se configura en Cortes.")
	}
	return PresupuestoDeCorte{
		PlacasEnteras: enteras, Fraccion: 1, PrecioPorPlaca: precioPorPlaca, SubtotalPlacas: compra.SubtotalMaterial,
		PasadasCobrables: compra.Pasadas, PrecioPorPasada: compra.PrecioPorPasada, SubtotalCorte: compra.SubtotalCorte,
		MetrosCanto: compra.MetrosCanto, SubtotalCanto: compra.SubtotalCanto, Total: compra.Total, Faltan: faltan,
	}
}

// fijarCompraDelSuelto guarda, en un corte suelto sobre una placa del
// catálogo, las pasadas de su compra y qué se vende de cada placa
// (cutting_orders.fracciones, como la tienda y el mostrador): el taller ve
// «Se vende ¼ en cruz» desde que el trabajo entra a la cola. Lo llaman el
// alta y lo que rehace el plano (el acomodo, el disco). No hace nada en
// otro corte.
func (s *Servicio) fijarCompraDelSuelto(ctx context.Context, id string) error {
	c, err := s.Obtener(ctx, id)
	if err != nil || !esSueltoDelCatalogo(c) {
		return err
	}
	tarifas, err := s.TarifasActivas(ctx)
	if err != nil {
		return err
	}
	compra, err := s.compraDelSuelto(ctx, c, tarifaDelCorte(c, tarifas))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE cutting_orders SET pasadas = $2, fracciones = $3 WHERE id = $1 AND order_id IS NULL`,
		id, int32(compra.Pasadas), ClavesDeLaCompra(compra))
	return err
}

// tarifaDelCorte es la tarifa de corte de un trabajo, como la busca la
// ficha: por la categoría de la placa o el material y, para la placa que
// trae el cliente, la suya o la de «Placas».
func tarifaDelCorte(c *Corte, tarifas []TarifaDeCorte) *TarifaDeCorte {
	cat := ""
	if c.Categoria != nil {
		cat = *c.Categoria
	}
	tarifa := BuscarTarifa(tarifas, []string{cat, c.Material}, c.PriceListID)
	// La placa que trae el cliente (escrita a mano, sin variante) no tiene
	// categoría: se cobra con la tarifa «Placa del cliente» si el admin la
	// cargó, y si no con la de «Placas». Sin esto quedaba en $ 0, sin
	// «Cobrar», y el taller la cortaba gratis (mes simulado, M3S2-009).
	if tarifa == nil && c.VariantID == nil {
		tarifa = BuscarTarifa(tarifas, []string{TarifaPlacaDelCliente, "Placas"}, c.PriceListID)
	}
	return tarifa
}
