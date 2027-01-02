import { catalogoMetaDeHoy } from "@/lib/dal/agente-meta";

/**
 * El catálogo para Meta Commerce Manager (ver `lib/meta/catalogo.ts`): de acá
 * el agente de IA de WhatsApp saca productos, fracciones y precios.
 *
 * Se arma una vez y queda en caché con la etiqueta del catálogo, como el de
 * Google: Meta lo pide como feed programado, pero cualquiera puede pedirlo y
 * armarlo recorre todas las fichas.
 */
export async function GET() {
  const { xml } = await catalogoMetaDeHoy();
  return new Response(xml, {
    headers: {
      "Content-Type": "application/xml; charset=utf-8",
      "Cache-Control": "public, max-age=3600",
    },
  });
}
