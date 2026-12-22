/**
 * Una foto lista para subir (8/12/2026).
 *
 * La de un teléfono pesa 4 a 12 MB y, en un iPhone, viene en HEIC: Go acepta
 * JPG, PNG, WebP o AVIF de hasta 8 MB, así que la rechazaba. Acá se achica a
 * 2560 px del lado más largo y se pasa a WebP en el navegador, que sabe
 * abrir lo que su sistema muestra (Safari abre HEIC). Lo que ya es chico y de
 * un tipo aceptado sale tal cual, sin perder calidad.
 */

const ACEPTADOS = new Set(["image/jpeg", "image/png", "image/webp", "image/avif"]);
const LADO_MAXIMO = 2560;
const TOPE = 7 * 1024 * 1024;

async function abrir(archivo: File): Promise<{ ancho: number; alto: number; dibujar: (c: CanvasRenderingContext2D, w: number, h: number) => void; cerrar: () => void }> {
  if (typeof createImageBitmap === "function") {
    try {
      const b = await createImageBitmap(archivo);
      return { ancho: b.width, alto: b.height, dibujar: (c, w, h) => c.drawImage(b, 0, 0, w, h), cerrar: () => b.close() };
    } catch {
      // Algunos navegadores no abren HEIC con createImageBitmap y sí con <img>.
    }
  }
  const url = URL.createObjectURL(archivo);
  const img = new Image();
  img.decoding = "async";
  img.src = url;
  await img.decode();
  return { ancho: img.naturalWidth, alto: img.naturalHeight, dibujar: (c, w, h) => c.drawImage(img, 0, 0, w, h), cerrar: () => URL.revokeObjectURL(url) };
}

function aBlob(lienzo: HTMLCanvasElement, tipo: string, calidad: number): Promise<Blob | null> {
  return new Promise((r) => lienzo.toBlob(r, tipo, calidad));
}

/** Lo que acepta el servidor: un tipo aceptado y hasta 8 MB (subidas.go). */
const TOPE_DEL_SERVIDOR = 8 * 1024 * 1024;

/**
 * Qué decirle a quien eligió una foto que no se va a poder subir, o nada si
 * se puede. Pasa con una HEIC del iPhone en una computadora con Windows (el
 * navegador no la sabe abrir, así que no se achica ni se convierte) o con un
 * archivo que no es una foto: Go la rechazaba recién al guardar, con «Subí
 * una imagen en JPG, PNG, WebP o AVIF», que a la dueña no le dice qué hacer.
 */
export function problemaDeLaFoto(f: Pick<File, "type" | "size" | "name">): string | null {
  const heic = /^image\/hei[cf]/.test(f.type) || /\.(heic|heif)$/i.test(f.name);
  if (heic && !ACEPTADOS.has(f.type)) {
    return "Esta computadora no abre fotos del iPhone (HEIC). Mandátela por WhatsApp a la compu y subí esa, o subila desde el celular.";
  }
  if (!ACEPTADOS.has(f.type)) return "Eso no es una foto. Elegí una en JPG o PNG.";
  if (f.size > TOPE_DEL_SERVIDOR) return "La foto es muy pesada y no se pudo achicar. Probá con otra.";
  return null;
}

/** La foto como la quiere el servidor. Si no se puede abrir, la original. */
export async function prepararImagen(archivo: File): Promise<File> {
  if (typeof document === "undefined") return archivo;
  let fuente;
  try {
    fuente = await abrir(archivo);
  } catch {
    return archivo;
  }
  try {
    const grande = Math.max(fuente.ancho, fuente.alto);
    if (ACEPTADOS.has(archivo.type) && archivo.size <= TOPE && grande <= LADO_MAXIMO) return archivo;
    const escala = Math.min(1, LADO_MAXIMO / grande);
    const w = Math.max(1, Math.round(fuente.ancho * escala));
    const h = Math.max(1, Math.round(fuente.alto * escala));
    const lienzo = document.createElement("canvas");
    lienzo.width = w;
    lienzo.height = h;
    const c = lienzo.getContext("2d");
    if (!c) return archivo;
    fuente.dibujar(c, w, h);
    // WebP, y JPEG donde el navegador no lo sabe escribir (Safari viejo).
    let blob = await aBlob(lienzo, "image/webp", 0.86);
    let tipo = "image/webp";
    if (!blob || blob.type !== "image/webp") {
      blob = await aBlob(lienzo, "image/jpeg", 0.88);
      tipo = "image/jpeg";
    }
    if (!blob) return archivo;
    const nombre = archivo.name.replace(/\.[^.]+$/, "") + (tipo === "image/webp" ? ".webp" : ".jpg");
    return new File([blob], nombre, { type: tipo, lastModified: Date.now() });
  } finally {
    fuente.cerrar();
  }
}
