/**
 * Una foto subida en el panel (`/subidas/<nombre>`), y nada más: las rutas que
 * convierten fotos no pueden servir para traer cualquier cosa de afuera ni
 * salir de la carpeta. Aparte de `recorte.ts` para poder probarla sin sharp.
 */
export function esFotoSubida(ruta: string | null | undefined): ruta is string {
  return typeof ruta === "string" && /^\/subidas\/[A-Za-z0-9._-]+$/.test(ruta);
}
