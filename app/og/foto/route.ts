import { fotoRecortada, respuestaJpeg } from "../recorte";

/**
 * La foto para compartir que se eligió para una página en el panel (Textos y
 * fotos del sitio › Foto al compartir), recortada a 1200 × 630 (casos, 61).
 * `?src=/subidas/…`: solo fotos subidas en el propio sitio.
 */
export async function GET(pedido: Request) {
  const src = new URL(pedido.url).searchParams.get("src");
  const jpeg = src ? await fotoRecortada(src) : null;
  if (!jpeg) return new Response("No existe", { status: 404 });
  // La dirección cambia con la foto: se puede guardar mucho.
  return respuestaJpeg(jpeg, 7 * 86400);
}
