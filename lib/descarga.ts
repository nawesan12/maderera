/**
 * Bajar un archivo que el panel arma en el momento, sin salir de la página y
 * diciendo que está trabajando.
 *
 * Es el patrón del plano de corte del mostrador (`app/mostrador/corte-a-medida.tsx`):
 * se pide con `fetch`, se arma un enlace al blob, se toca y se revoca después.
 * Con un `<a href>` suelto el botón no cambiaba mientras Go armaba un año de
 * planillas, y se tocaba otra vez (la jornada del contador, 29/12/2026).
 */

export type ResultadoDeDescarga =
  | { ok: true }
  /** `irA`: la ruta devolvió a otra pantalla (el cierre con el aviso, la entrada). */
  | { ok: false; irA: string }
  | { ok: false; error: string };

export const ERROR_DE_DESCARGA = "No se pudo armar el archivo. Probá de nuevo en un rato.";

/** El nombre de `Content-Disposition` (`filename*=UTF-8''…` o `filename="…"`). */
export function nombreDeLaDescarga(disposicion: string | null, porDefecto: string): string {
  if (!disposicion) return porDefecto;
  const codificado = /filename\*\s*=\s*(?:UTF-8|utf-8)''([^;]+)/.exec(disposicion);
  if (codificado) {
    try {
      return decodeURIComponent(codificado[1].trim().replace(/^"|"$/g, ""));
    } catch {
      // Sigue con el otro.
    }
  }
  const simple = /filename\s*=\s*("([^"]*)"|[^;]+)/.exec(disposicion);
  const nombre = (simple?.[2] ?? simple?.[1] ?? "").trim();
  return nombre || porDefecto;
}

/** El último pedazo de la ruta, por si la respuesta no trae nombre. */
function nombreDeLaRuta(href: string): string {
  const ruta = href.split("?")[0];
  return ruta.split("/").filter(Boolean).at(-1) ?? "archivo";
}

/**
 * En el documento y revocado después: Firefox y Safari cortan la descarga si
 * el enlace no está en la página o la URL ya no existe.
 */
export function guardarArchivo(blob: Blob, nombre: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = nombre;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

/**
 * Pide el archivo y lo guarda. Una ruta que falló y redirige (la vuelta al
 * cierre con `?archivo=fallo`, o la entrada con la sesión vencida) devuelve
 * adónde ir; un error sin redirección, el texto de la ruta si es corto.
 */
export async function bajarArchivo(
  href: string,
  {
    pedir = (u: string) => fetch(u, { credentials: "same-origin" }),
    guardar = guardarArchivo,
    origen = typeof window === "undefined" ? undefined : window.location.origin,
    pantalla = typeof window === "undefined" ? undefined : window.location.pathname,
  }: {
    pedir?: (url: string) => Promise<Response>;
    guardar?: (blob: Blob, nombre: string) => void;
    origen?: string;
    /** La pantalla desde donde se pidió: si la vuelta es a ella, no se navega. */
    pantalla?: string;
  } = {},
): Promise<ResultadoDeDescarga> {
  let r: Response;
  try {
    r = await pedir(href);
  } catch {
    return { ok: false, error: ERROR_DE_DESCARGA };
  }
  const disposicion = r.headers.get("content-disposition");
  if (r.ok && !r.redirected && disposicion && /attachment/i.test(disposicion)) {
    guardar(await r.blob(), nombreDeLaDescarga(disposicion, nombreDeLaRuta(href)));
    return { ok: true };
  }
  if (r.redirected && r.url) {
    const destino = new URL(r.url, origen ?? "http://localhost");
    if (!origen || destino.origin === origen) {
      // La vuelta a la misma pantalla (el cierre con `?archivo=fallo`) se
      // dice ahí mismo: navegar la armaba de nuevo, y con la API caída daba
      // «Esta pantalla no cargó»; con la API andando, el aviso quedaba en la
      // dirección y seguía diciendo «no se pudo» después de bajarlo bien
      // (recorrido del 29/12/2026). La vuelta queda para el enlace abierto
      // aparte (Ctrl o la rueda), que no pasa por acá.
      if (pantalla && destino.pathname === pantalla) return { ok: false, error: ERROR_DE_DESCARGA };
      return { ok: false, irA: `${destino.pathname}${destino.search}` };
    }
  }
  const texto = (r.headers.get("content-type") ?? "").startsWith("text/plain") ? (await r.text().catch(() => "")).trim() : "";
  return { ok: false, error: texto && texto.length <= 200 ? texto : ERROR_DE_DESCARGA };
}
