import { Suspense } from "react";
import { TarjetaDeProducto } from "@/components/catalogo/tarjeta-de-producto";
import { EtiquetaDeTarjeta, PrecioDeTarjeta } from "@/components/catalogo/precio-de-tarjeta";
import { precioDeTarjeta } from "@/lib/dal/visitante";
import type { ProductoListado } from "@/lib/dal/catalog";
import type { VistaDePrecio } from "@/lib/precios/vista";
import { textos } from "@/lib/sitio/textos";
import { TARJETA, resolver } from "@/lib/sitio/editables/catalogo";

/**
 * Tarjeta de producto, con el precio de quien mira.
 *
 * **Por qué se arma en el servidor.** Un profesional con lista propia veía
 * primero el precio de público y después el suyo: la página salía armada para
 * todos y el navegador la corregía con `/api/mis-precios`, que además bajaba
 * el mapa de precios del catálogo entero.
 *
 * Ahora la tarjeta sigue saliendo armada, con el precio de público, y el
 * precio y el descuento van detrás de un `<Suspense>` que el servidor completa
 * en la misma respuesta. Para el público el resultado es idéntico al
 * respaldo; para el profesional llega su precio antes de que la página
 * termine de cargar. Y en el HTML queda solo el precio de lo que se ve.
 *
 * `vista` es la que se sabe al armar la página: «final» en las páginas
 * públicas, la de la persona en las que ya leen la sesión, como `/carrito`.
 *
 * Los botones y el mensaje de WhatsApp se editan en el panel (Textos y fotos
 * del sitio › Catálogo › Tarjeta de producto): salen del caché compartido de
 * los textos, una consulta para toda la grilla.
 */
export async function ProductCard({
  product,
  whatsapp,
  vista = "final",
  filtro,
  arriba = false,
}: {
  product: ProductoListado;
  whatsapp: string;
  vista?: VistaDePrecio;
  /** Una de las primeras de la grilla: su foto se pide primero (es la más grande a la vista). */
  arriba?: boolean;
  /** La categoría y el rubro de la grilla: la tarjeta no repite el rubro. */
  filtro?: { cat?: string; rubro?: string };
}) {
  const tx = await textos();
  const textosDeTarjeta = resolver(tx.t, TARJETA);
  return (
    <TarjetaDeProducto
      product={product}
      whatsapp={whatsapp}
      filtro={filtro}
      arriba={arriba}
      textos={textosDeTarjeta}
      etiqueta={
        <Suspense fallback={<EtiquetaDeTarjeta product={product} propio={null} />}>
          <EtiquetaDeQuienMira product={product} />
        </Suspense>
      }
      precio={
        <Suspense fallback={<PrecioDeTarjeta product={product} propio={null} vista={vista} desde={textosDeTarjeta.desde} />}>
          <PrecioDeQuienMira product={product} desde={textosDeTarjeta.desde} />
        </Suspense>
      }
    />
  );
}

async function EtiquetaDeQuienMira({ product }: { product: ProductoListado }) {
  const { propio } = await precioDeTarjeta(product.slug);
  return <EtiquetaDeTarjeta product={product} propio={propio} />;
}

async function PrecioDeQuienMira({ product, desde }: { product: ProductoListado; desde: string }) {
  const { propio, vista } = await precioDeTarjeta(product.slug);
  return <PrecioDeTarjeta product={product} propio={propio} vista={vista} desde={desde} />;
}
