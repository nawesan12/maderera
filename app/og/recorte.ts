import { readFile } from "node:fs/promises";
import sharp from "sharp";
import { nombreDeSubida, rutaDeSubida } from "@/lib/almacenamiento";

/**
 * Una foto subida en el panel, recortada al tamaño que muestran WhatsApp,
 * Facebook y Google al compartir (1200 × 630) y en JPEG liviano: WhatsApp no
 * muestra la vista previa de imágenes de más de unos 300 KB, y no todos
 * entienden WebP (casos de la cuarta tanda, 61).
 *
 * Solo fotos del propio sitio subidas en el panel (`/subidas/…`): la ruta no
 * puede servir para traer cualquier cosa de afuera. Lo recortado queda en
 * memoria por ruta: las subidas llevan un UUID en el nombre y no cambian.
 */
const RECORDADAS = 50;
const recordadas = new Map<string, Buffer>();

export function esFotoSubida(ruta: string | null | undefined): ruta is string {
  return typeof ruta === "string" && /^\/subidas\/[A-Za-z0-9._-]+$/.test(ruta);
}

export async function fotoRecortada(ruta: string): Promise<Buffer | null> {
  if (!esFotoSubida(ruta)) return null;
  const ya = recordadas.get(ruta);
  if (ya) return ya;
  try {
    // Del disco, como `app/api/subidas`: sin dar la vuelta por la red.
    const nombre = nombreDeSubida(ruta.slice("/subidas/".length));
    if (!nombre) return null;
    const datos = await readFile(rutaDeSubida(nombre));
    const jpeg = await sharp(datos, { limitInputPixels: 50e6 })
      .resize(1200, 630, { fit: "cover", position: "attention" })
      .jpeg({ quality: 80, mozjpeg: true })
      .toBuffer();
    recordadas.set(ruta, jpeg);
    if (recordadas.size > RECORDADAS) recordadas.delete(recordadas.keys().next().value!);
    return jpeg;
  } catch {
    return null;
  }
}

/**
 * La foto entera en un cuadrado de 1080 con fondo blanco, para el catálogo de
 * Meta: una placa recortada al centro perdería el borde, y el cuadrado es lo
 * que muestran WhatsApp y Facebook en la grilla del catálogo.
 */
const cuadradas = new Map<string, Buffer>();

export async function fotoCuadrada(ruta: string): Promise<Buffer | null> {
  if (!esFotoSubida(ruta)) return null;
  const ya = cuadradas.get(ruta);
  if (ya) return ya;
  try {
    const nombre = nombreDeSubida(ruta.slice("/subidas/".length));
    if (!nombre) return null;
    const datos = await readFile(rutaDeSubida(nombre));
    const jpeg = await sharp(datos, { limitInputPixels: 50e6 })
      .resize(1080, 1080, { fit: "contain", background: "#ffffff" })
      .flatten({ background: "#ffffff" })
      .jpeg({ quality: 82, mozjpeg: true })
      .toBuffer();
    cuadradas.set(ruta, jpeg);
    if (cuadradas.size > RECORDADAS) cuadradas.delete(cuadradas.keys().next().value!);
    return jpeg;
  } catch {
    return null;
  }
}

export function respuestaJpeg(jpeg: Buffer, segundos: number): Response {
  return new Response(new Uint8Array(jpeg), {
    headers: { "Content-Type": "image/jpeg", "Cache-Control": `public, max-age=${segundos}` },
  });
}
