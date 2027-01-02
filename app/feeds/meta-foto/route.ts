import { fotoCuadrada, respuestaJpeg } from "@/app/og/recorte";

/**
 * La foto de un producto como la acepta Meta para el catálogo: JPEG, un
 * cuadrado de 1080 (pide JPEG o PNG de 500 × 500 o más, y las del sitio son
 * WebP). `?src=/subidas/…`: solo fotos subidas en el propio sitio.
 */
export async function GET(pedido: Request) {
  const src = new URL(pedido.url).searchParams.get("src");
  const jpeg = src ? await fotoCuadrada(src) : null;
  if (!jpeg) return new Response("No existe", { status: 404 });
  // La dirección cambia con la foto (las subidas llevan un UUID).
  return respuestaJpeg(jpeg, 7 * 86400);
}
