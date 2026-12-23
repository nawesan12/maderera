/**
 * La venta que se está cargando, guardada en esta máquina.
 *
 * Una recarga de la página tiraba todo lo cargado. Con «Rehacer» era peor: la
 * venta vieja ya estaba anulada y sus renglones existían solo en la pantalla
 * (mes simulado). Se guarda en el navegador, que es de esta caja y de esta
 * venta: no es un dato del negocio y no tiene por qué llegar al servidor.
 *
 * **Una por pestaña** (casos sin señal y a la vez, 17). Era una sola por
 * sucursal: con el mostrador abierto en dos pestañas, la segunda arrancaba con
 * la venta a medio cargar de la primera —con su misma clave—, y cada una pisaba
 * lo guardado de la otra; la que recargaba se encontraba con la venta de la
 * otra. Ahora cada pestaña guarda la suya, con un número de pestaña que vive en
 * sessionStorage (sobrevive a la recarga, no se comparte). La pestaña viva
 * renueva su latido; la venta de una pestaña que se cerró (o del navegador que
 * se cerró sin querer) queda huérfana y la adopta la próxima que abre, como
 * antes.
 *
 * Todo va adentro de try/catch: en una ventana privada o con el almacenamiento
 * bloqueado, el mostrador vende igual, solo que sin esta red.
 */

/** Una venta a medio cargar de ayer no vuelve: los precios ya pueden ser otros. */
const VIDA_MS = 12 * 60 * 60 * 1000;

/**
 * Cada cuánto la pestaña dice que sigue abierta, y cuándo se la da por
 * cerrada. Holgado a propósito: el navegador frena los relojes de una pestaña
 * en segundo plano hasta uno por minuto. La pestaña que se cierra avisa al
 * irse (soltarVentaEnCurso) y su venta se adopta en el acto.
 */
export const LATIDO_MS = 20_000;
const HUERFANA_MS = 3 * 60_000;

const prefijo = (branchId: string) => `mjbj:mostrador:venta:${branchId}`;
const PESTANA = "mjbj:mostrador:pestana";

interface Guardada<T> {
  at: number;
  /** El último latido de la pestaña que la carga. */
  latido?: number;
  venta: T;
}

/**
 * **La pestaña duplicada** (revisión del 23/12). «Duplicar pestaña» copia el
 * sessionStorage, y con él el número: las dos pestañas compartían la venta.
 * La copia arranca como una navegación del historial (`back_forward`), igual
 * que volver con «Atrás» a la página en la misma pestaña; una recarga es
 * `reload` y un mostrador abierto de cero, `navigate`. Ante un `back_forward`
 * la pestaña saca número nuevo, una vez por documento:
 *
 * - Si es la copia, la original sigue latiendo: su venta no es huérfana y la
 *   copia arranca vacía, con lo suyo aparte.
 * - Si es la misma pestaña que volvió con «Atrás», al irse soltó su venta
 *   (pagehide): queda huérfana y la adopta con el número nuevo.
 *
 * Lo que no cubre: un navegador que no marque la copia como `back_forward`
 * (Chrome y Edge lo hacen; Safari y Firefox no está probado). Ahí las dos
 * pestañas siguen compartiendo la venta, y lo frena la huella del cobro en Go
 * (mostrador.ventaYaHecha): la misma clave con otros renglones no cobra otra
 * venta, dice «Esa venta ya se cobró como …».
 */
const revisadas = new WeakSet<object>();

function esCopiaOVuelta(): boolean {
  try {
    const n = typeof performance !== "undefined" ? performance.getEntriesByType?.("navigation")[0] : undefined;
    return (n as PerformanceNavigationTiming | undefined)?.type === "back_forward";
  } catch {
    return false;
  }
}

/** El número de esta pestaña: el mismo después de recargar, otro en otra pestaña. */
function pestana(): string {
  const sesion = window.sessionStorage;
  let id = sesion.getItem(PESTANA);
  if (!revisadas.has(sesion)) {
    revisadas.add(sesion);
    if (id && esCopiaOVuelta()) id = null;
  }
  if (!id) {
    id = typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : String(Math.random()).slice(2);
    window.sessionStorage.setItem(PESTANA, id);
  }
  return id;
}

function leer<T>(clave: string): Guardada<T> | null {
  const crudo = window.localStorage.getItem(clave);
  if (!crudo) return null;
  const v = JSON.parse(crudo) as Guardada<T>;
  return v && typeof v.at === "number" ? v : null;
}

export function leerVentaEnCurso<T>(branchId: string): T | null {
  try {
    const mia = `${prefijo(branchId)}:${pestana()}`;
    const ahora = Date.now();
    let elegida: { clave: string; v: Guardada<unknown> } | null = null;
    for (let i = window.localStorage.length - 1; i >= 0; i--) {
      const k = window.localStorage.key(i);
      // La de antes de este cambio (una por sucursal) cuenta como huérfana.
      if (!k || (k !== prefijo(branchId) && !k.startsWith(`${prefijo(branchId)}:`))) continue;
      const v = leer(k);
      if (!v || ahora - v.at > VIDA_MS) {
        window.localStorage.removeItem(k);
        continue;
      }
      if (k === mia) return v.venta as T;
      // De otra pestaña que sigue abierta: no es de esta.
      if (ahora - (v.latido ?? v.at) < HUERFANA_MS) continue;
      if (!elegida || v.at > elegida.v.at) elegida = { clave: k, v };
    }
    if (!elegida) return null;
    // La huérfana pasa a ser de esta pestaña.
    window.localStorage.removeItem(elegida.clave);
    window.localStorage.setItem(mia, JSON.stringify({ ...elegida.v, latido: ahora }));
    return elegida.v.venta as T;
  } catch {
    return null;
  }
}

export function guardarVentaEnCurso<T>(branchId: string, venta: T | null) {
  try {
    const mia = `${prefijo(branchId)}:${pestana()}`;
    if (venta === null) window.localStorage.removeItem(mia);
    else window.localStorage.setItem(mia, JSON.stringify({ at: Date.now(), latido: Date.now(), venta }));
  } catch {
    // Sin almacenamiento se sigue vendiendo: la red de la recarga no está.
  }
}

/** La pestaña sigue abierta: su venta no es huérfana. Se llama cada LATIDO_MS. */
export function latirVentaEnCurso(branchId: string, latido = Date.now()) {
  try {
    const mia = `${prefijo(branchId)}:${pestana()}`;
    const v = leer(mia);
    if (v) window.localStorage.setItem(mia, JSON.stringify({ ...v, latido }));
  } catch {
    // Sin almacenamiento no hay nada que renovar.
  }
}

/**
 * La pestaña se va (se cierra o recarga): su venta queda para la próxima que
 * abra. Si es una recarga, la misma pestaña la vuelve a encontrar como suya.
 */
export function soltarVentaEnCurso(branchId: string) {
  latirVentaEnCurso(branchId, 0);
}
