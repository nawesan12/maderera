import { randomUUID } from "node:crypto";
import { readFile, rename, stat, unlink, writeFile } from "node:fs/promises";
import path from "node:path";
import sharp from "sharp";
import { SUFIJO_CONVERTIDA } from "@/app/feeds/meta-foto/parametros";
import { esFotoSubida } from "@/app/og/foto-subida";
import { nombreDeSubida, rutaDeSubida } from "@/lib/almacenamiento";

export { esFotoSubida };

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
 *
 * **Se convierte una vez y queda en disco**, al lado de la subida
 * (`<nombre>.meta.jpg`, en el volumen de subidas, que la app escribe): antes
 * era un mapa en memoria de 50, y un catálogo de cientos de fotos —o un bot
 * que las pide todas— volvía a pasar por sharp en cada pedido (revisión,
 * 2/1/2027). Solo lo que no está en disco pregunta a `permitir` (el freno
 * por IP de Go), y dos pedidos de la misma foto a la vez la convierten una
 * sola vez. Si el disco no deja escribir, se sirve igual y se avisa en el
 * registro. La subida lleva un UUID en el nombre y no cambia; si se borra, lo
 * convertido ya no se sirve (y Go lo borra con ella).
 */
export type FotoCuadrada = { tipo: "foto"; jpeg: Buffer } | { tipo: "frenada" } | { tipo: "no-existe" };

const convirtiendo = new Map<string, Promise<Buffer | null | "frenada">>();

export async function fotoCuadrada(ruta: string, permitir: () => Promise<boolean>): Promise<FotoCuadrada> {
  const noExiste = { tipo: "no-existe" } as const;
  if (!esFotoSubida(ruta) || ruta.endsWith(SUFIJO_CONVERTIDA)) return noExiste;
  const nombre = nombreDeSubida(ruta.slice("/subidas/".length));
  if (!nombre) return noExiste;
  const original = rutaDeSubida(nombre);
  try {
    await stat(original);
  } catch {
    return noExiste;
  }
  const guardada = rutaDeSubida(nombre + SUFIJO_CONVERTIDA);
  try {
    return { tipo: "foto", jpeg: await readFile(guardada) };
  } catch {
    // Todavía no se convirtió.
  }
  // Se anota antes de preguntar: el segundo pedido espera al primero, con
  // su misma respuesta (y el freno cuenta una sola vez).
  let enCurso = convirtiendo.get(nombre);
  if (!enCurso) {
    enCurso = (async () => ((await permitir()) ? convertir(original, guardada) : ("frenada" as const)))().finally(() =>
      convirtiendo.delete(nombre),
    );
    convirtiendo.set(nombre, enCurso);
  }
  const jpeg = await enCurso;
  if (jpeg === "frenada") return { tipo: "frenada" };
  return jpeg ? { tipo: "foto", jpeg } : noExiste;
}

async function convertir(original: string, guardada: string): Promise<Buffer | null> {
  let jpeg: Buffer;
  try {
    jpeg = await sharp(await readFile(original), { limitInputPixels: 50e6 })
      .resize(1080, 1080, { fit: "contain", background: "#ffffff" })
      .flatten({ background: "#ffffff" })
      .jpeg({ quality: 82, mozjpeg: true })
      .toBuffer();
  } catch {
    return null;
  }
  // Primero a un temporal y después el cambio de nombre: un pedido que lee a
  // mitad de la escritura no se lleva media foto. Empieza con punto: no es un
  // nombre de subida válido, así que nunca se sirve.
  const temporal = path.join(path.dirname(guardada), `.${path.basename(guardada)}.${randomUUID()}`);
  try {
    await writeFile(temporal, jpeg);
    await rename(temporal, guardada);
  } catch (error) {
    console.error("meta-foto: no se pudo guardar la foto convertida", guardada, error);
    await unlink(temporal).catch(() => {});
  }
  return jpeg;
}

export function respuestaJpeg(jpeg: Buffer, segundos: number): Response {
  return new Response(new Uint8Array(jpeg), {
    headers: { "Content-Type": "image/jpeg", "Cache-Control": `public, max-age=${segundos}` },
  });
}
