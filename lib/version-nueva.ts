/**
 * La pestaña quedó abierta desde antes de un despliegue (8/12/2026: «al
 * cargar una foto tira que la pantalla no cargó»).
 *
 * Cada despliegue cambia los identificadores de las acciones del servidor y
 * los nombres de los archivos de JavaScript. Una pestaña vieja que sube una
 * foto llama a una acción que ya no existe, y Next lo tira como error:
 * «Failed to find Server Action … older or newer deployment». No es un error
 * de la pantalla, es la versión: se arregla recargando. `deploymentId`
 * (next.config.ts) cubre la navegación; esto cubre lo que ya estaba en curso.
 */

const MARCA = "mjbj:recargado-por-version";

/** Si el error es por una versión vieja de la página. */
export function esVersionVieja(error: unknown): boolean {
  const texto = error instanceof Error ? `${error.name} ${error.message}` : String(error ?? "");
  return /Failed to find Server Action|older or newer deployment|was not found on the server|ChunkLoadError|Loading chunk [\w-]+ failed|Failed to fetch dynamically imported module|Importing a module script failed/i.test(
    texto,
  );
}

/**
 * Recarga la página, salvo que ya se haya recargado por esto hace menos de
 * un minuto: si el error sigue después de recargar, no es la versión, y un
 * bucle de recargas sería peor que la pantalla de error.
 */
export function recargarUnaVez(): boolean {
  try {
    const antes = Number(sessionStorage.getItem(MARCA) ?? 0);
    if (Date.now() - antes < 60_000) return false;
    sessionStorage.setItem(MARCA, String(Date.now()));
  } catch {
    // Sin almacenamiento, se recarga igual: es una sola vez por toque.
  }
  window.location.reload();
  return true;
}

/** «Probar de nuevo»: con una versión vieja, recargar; si no, reintentar. */
export function reintentar(error: unknown, reset: () => void) {
  if (esVersionVieja(error)) window.location.reload();
  else reset();
}
