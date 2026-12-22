/**
 * Las ventas en espera de esta caja (casos del mostrador, 1).
 *
 * Sábado, cola de seis: el que está adelante se acuerda de que le falta
 * medir, o fue a buscar la plata al auto. Antes había dos salidas, las dos
 * malas: hacer esperar a los cinco de atrás, o borrar la venta y tipearla de
 * nuevo cuando volviera. Ahora Alt + E la aparta con su cliente, sus
 * renglones, el corte y el pago, y se atiende al siguiente; la apartada se
 * retoma con un toque.
 *
 * Como la venta en curso (`venta-en-curso.ts`), vive en el navegador de esta
 * caja: es trabajo a medio hacer de quien está acá, no un dato del negocio.
 * No reserva stock ni congela precios: al cobrarla, Go pone el precio del
 * momento, como en cualquier venta.
 */

/** Lo de ayer no vuelve: los precios ya pueden ser otros (igual que la venta en curso). */
export const VIDA_MS = 12 * 60 * 60 * 1000;
/** Más que esto es una fila de ventas olvidadas, no una cola. */
export const MAXIMO = 6;

export interface VentaEnEspera<T> {
  id: string;
  /** Cuándo se apartó (ms). */
  at: number;
  /** A nombre de quién: el cliente, o «Consumidor final». */
  nombre: string;
  total: number;
  renglones: number;
  venta: T;
}

const clave = (branchId: string) => `mjbj:mostrador:espera:${branchId}`;

/** Las vigentes, la más vieja primero (es la que más espera). */
export function vigentes<T>(lista: VentaEnEspera<T>[], ahora: number): VentaEnEspera<T>[] {
  return lista.filter((v) => v && typeof v.at === "number" && ahora - v.at <= VIDA_MS).sort((a, b) => a.at - b.at);
}

/**
 * Suma una a la lista. Pasado el máximo no se aparta: se dice, para que no
 * se pierda la más vieja sin que nadie se entere.
 */
export function sumar<T>(
  lista: VentaEnEspera<T>[],
  nueva: Omit<VentaEnEspera<T>, "id" | "at">,
  ahora: number,
  id: string,
): { lista: VentaEnEspera<T>[]; error?: string } {
  const actuales = vigentes(lista, ahora);
  if (actuales.length >= MAXIMO) {
    return { lista: actuales, error: `Ya hay ${MAXIMO} ventas en espera. Cobrá o borrá alguna antes de apartar otra.` };
  }
  return { lista: [...actuales, { ...nueva, id, at: ahora }] };
}

/** Saca una de la lista y la devuelve. */
export function sacar<T>(lista: VentaEnEspera<T>[], id: string): { lista: VentaEnEspera<T>[]; venta: VentaEnEspera<T> | null } {
  const venta = lista.find((v) => v.id === id) ?? null;
  return { lista: lista.filter((v) => v.id !== id), venta };
}

export function leerEnEspera<T>(branchId: string): VentaEnEspera<T>[] {
  try {
    const crudo = window.localStorage.getItem(clave(branchId));
    if (!crudo) return [];
    const lista = JSON.parse(crudo) as VentaEnEspera<T>[];
    return Array.isArray(lista) ? vigentes(lista, Date.now()) : [];
  } catch {
    return [];
  }
}

export function guardarEnEspera<T>(branchId: string, lista: VentaEnEspera<T>[]) {
  try {
    if (lista.length === 0) window.localStorage.removeItem(clave(branchId));
    else window.localStorage.setItem(clave(branchId), JSON.stringify(lista));
  } catch {
    // Sin almacenamiento, la espera dura lo que la pantalla abierta.
  }
}
