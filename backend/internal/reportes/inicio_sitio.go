package reportes

import (
	"context"
	"time"
)

// delSitio son los pendientes del contenido del sitio (casos del contenido,
// 22/12/2026).
//
// **Por qué.** Cuatro de los seis banners de la portada vencieron el 6/10 (la
// fecha de fin la había puesto la carga inicial) y el carrusel quedó con uno
// solo hasta el 22/12: el panel los marcaba «fuera de fecha» en su lista,
// pero nadie abre esa lista si no va a cambiar algo. Ahora lo dice el inicio.
//
//   - Avisos vencidos: prendidos y con la fecha de fin pasada. Ya no salen en
//     el sitio. Se resuelve cambiándoles la fecha, apagándolos o borrándolos:
//     apagarlo es la forma de decir «ya sé», sin ventana de días (con una de
//     30, el caso real —77 días— no se habría visto).
//   - Avisos que vencen en tres días: para renovarlos antes de que se apaguen.
//   - Enlace a un producto que ya no está: un aviso al aire que lleva a
//     /catalogo/<slug> de un producto borrado o apagado da «Página no
//     encontrada». Al guardarlo se controla (contenido.enlaceDelSitio), pero
//     el producto se puede apagar después.
//   - Promociones bancarias vencidas y por vencer, con el mismo criterio: los
//     bancos las renuevan cada mes.
//
// `porPortada` dice si todos los avisos vencidos son del carrusel: entonces
// el renglón lleva al editor del carrusel y no a la lista de avisos.
type delSitio struct {
	vencidos, porVencer, enlaceRoto   int
	promosVencidas, promosPorVencer   int
	vencidosDelCarrusel, rotoCarrusel int
	porVencerCarrusel                 int
}

// condicionEnlaceRoto: el banner `b` lleva a la ficha de un producto que no
// existe o no está activo. El enlace puede traer «?medida=…» o «#…».
const condicionEnlaceRoto = `b.enlace ~ '^/catalogo/[^/?#]+' AND NOT EXISTS (
	  SELECT 1 FROM products p WHERE p.active
	    AND '/catalogo/' || p.slug = split_part(split_part(b.enlace, '?', 1), '#', 1))`

func (s *Servicio) pendientesDelSitio(ctx context.Context, ahora time.Time) (delSitio, error) {
	var d delSitio
	err := s.pool.QueryRow(ctx, `
		SELECT
		  count(*) FILTER (WHERE b.hasta < $1)::int,
		  count(*) FILTER (WHERE b.hasta < $1 AND b.ubicacion = 'portada')::int,
		  count(*) FILTER (WHERE b.hasta >= $1 AND b.hasta < $1::timestamptz + interval '3 days'
		                     AND (b.desde IS NULL OR b.desde <= $1::timestamptz + interval '3 days'))::int,
		  count(*) FILTER (WHERE b.hasta >= $1 AND b.hasta < $1::timestamptz + interval '3 days'
		                     AND (b.desde IS NULL OR b.desde <= $1::timestamptz + interval '3 days') AND b.ubicacion = 'portada')::int,
		  count(*) FILTER (WHERE (b.hasta IS NULL OR b.hasta >= $1) AND (b.desde IS NULL OR b.desde <= $1)
		                     AND `+condicionEnlaceRoto+`)::int,
		  count(*) FILTER (WHERE (b.hasta IS NULL OR b.hasta >= $1) AND (b.desde IS NULL OR b.desde <= $1)
		                     AND b.ubicacion = 'portada' AND `+condicionEnlaceRoto+`)::int,
		  (SELECT count(*)::int FROM bank_promotions WHERE activo AND vigencia_hasta < $1),
		  (SELECT count(*)::int FROM bank_promotions WHERE activo AND vigencia_hasta >= $1
		                     AND vigencia_hasta < $1::timestamptz + interval '3 days')
		FROM banners b WHERE b.activo`, ahora).
		Scan(&d.vencidos, &d.vencidosDelCarrusel, &d.porVencer, &d.porVencerCarrusel, &d.enlaceRoto, &d.rotoCarrusel, &d.promosVencidas, &d.promosPorVencer)
	return d, err
}

// agregarDelSitio suma los renglones del contenido del sitio.
func agregarDelSitio(d delSitio, agregar func(int, Pendiente)) {
	adonde := func(todos, delCarrusel int) string {
		if todos == delCarrusel {
			return "/admin/contenido/carrusel"
		}
		return "/admin/contenido/banners"
	}
	// Lo que ya no sale y el cliente debería ver: es de hoy, pero no va en
	// rojo (no se pierde plata ni se vence una deuda).
	agregar(d.vencidos, Pendiente{Clave: "sitio-vencidos", Texto: uno(d.vencidos, "aviso del sitio vencido", "avisos del sitio vencidos"),
		Detalle: detalle("Ya no salen en la portada"), Href: adonde(d.vencidos, d.vencidosDelCarrusel), Urgente: true})
	agregar(d.enlaceRoto, Pendiente{Clave: "sitio-enlace-roto", Texto: uno(d.enlaceRoto,
		"aviso lleva a un producto que ya no está", "avisos llevan a un producto que ya no está"),
		Href: adonde(d.enlaceRoto, d.rotoCarrusel), Urgente: true})
	agregar(d.porVencer, Pendiente{Clave: "sitio-por-vencer", Texto: uno(d.porVencer, "aviso del sitio vence en 3 días", "avisos del sitio vencen en 3 días"),
		Href: adonde(d.porVencer, d.porVencerCarrusel)})
	agregar(d.promosVencidas, Pendiente{Clave: "promos-vencidas", Texto: uno(d.promosVencidas,
		"promoción bancaria vencida", "promociones bancarias vencidas"), Href: "/admin/contenido/promociones"})
	agregar(d.promosPorVencer, Pendiente{Clave: "promos-por-vencer", Texto: uno(d.promosPorVencer,
		"promoción bancaria vence en 3 días", "promociones bancarias vencen en 3 días"), Href: "/admin/contenido/promociones"})
}
