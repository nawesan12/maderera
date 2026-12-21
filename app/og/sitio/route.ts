import { connection } from "next/server";
import { urlAbsoluta } from "@/lib/seo";
import { textos } from "@/lib/sitio/textos";
import { esFotoSubida, fotoRecortada, respuestaJpeg } from "../recorte";

/**
 * La foto para compartir de todo el sitio (casos, 61): la que se eligió en
 * Textos y fotos del sitio › Datos del negocio › «Foto al compartir», o la
 * tarjeta de marca de siempre (`app/opengraph-image.tsx`). Es la que llevan
 * las páginas que no tienen una propia.
 *
 * Se arma al pedirla —no en el build— para que el cambio del panel se vea
 * sin desplegar, y los que comparten la guardan una hora.
 */
export async function GET() {
  await connection();
  const tx = await textos();
  const elegida = tx.t("negocio.compartir.imagen");
  if (esFotoSubida(elegida)) {
    const jpeg = await fotoRecortada(elegida);
    if (jpeg) return respuestaJpeg(jpeg, 3600);
  }
  try {
    const tarjeta = await fetch(urlAbsoluta("/opengraph-image"), { signal: AbortSignal.timeout(8000) });
    if (tarjeta.ok) return respuestaJpeg(Buffer.from(await tarjeta.arrayBuffer()), 3600);
  } catch {
    // Sin la tarjeta, que vaya directo a buscarla.
  }
  return Response.redirect(urlAbsoluta("/opengraph-image"), 307);
}
