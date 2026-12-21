"use client";

import {
  borrarVarios,
  guardarMeta,
  guardarVarios,
  hayAlmacenLocal,
  leerMeta,
  leerTodo,
  reemplazarTodo,
} from "./db";
import { clavePrecio, type OfertasLocales, type PreciosLocales } from "./precio-local";
import type { ClienteLocal, VarianteLocal } from "./busqueda-local";

/**
 * Mantener la copia local al día.
 *
 * **Delta, no volcado.** Se guarda cuándo fue la última vez y se piden solo las
 * filas que cambiaron desde entonces: bajar ocho mil variantes cada diez
 * minutos es tráfico y batería que no hacen falta.
 *
 * La pantalla **se dibuja siempre de la copia local primero**, y la
 * sincronización pasa por detrás. Esperar a la red para mostrar el catálogo
 * convierte cada apertura en una pantalla en blanco, que es justo lo que este
 * trabajo viene a sacar.
 */

interface EstadoCatalogo {
  ultimaSincronizacion: string | null;
  listaGeneralId: string | null;
  /** Con qué forma se guardó la copia. Ver `FORMA_DE_LA_COPIA`. */
  forma?: number;
}

/**
 * La forma de los datos que guarda la copia local.
 *
 * **Hay que subirla cada vez que se le agrega un campo a lo que se copia.**
 * El delta solo trae lo que cambió, así que una variante que ya estaba en el
 * mostrador nunca vuelve a bajar y se queda sin el campo nuevo para siempre —o
 * hasta que venza la copia entera, que es un día—. Pasó al agregar la medida de
 * la placa: el botón de cortar no aparecía y no había nada roto que mirar.
 *
 * Subir este número obliga a bajar todo de nuevo una sola vez.
 */
// 5: el código de barras de cada variante (casos de la cuarta tanda, 76).
const FORMA_DE_LA_COPIA = 5;

/** Cada cuánto se pregunta si cambió algo, con conexión. */
export const CADA_CUANTO_MS = 10 * 60 * 1000;

/** Lo más que se espera para sincronizar después de un aviso en vivo. */
export const RETARDO_MAXIMO_MS = 1_500;

/**
 * Cuánto esperar antes de sincronizar cuando llega el aviso de que cambiaron
 * los precios: menos de un segundo y medio, al azar.
 *
 * Mientras se espera, la caja cobra con el precio de la copia, que ya se
 * sabe viejo: el buscador saca el precio de ahí también con conexión, y Go
 * guarda el que manda la caja. Por eso la espera es corta. Hubo una de hasta
 * treinta segundos para que las cajas no salieran todas juntas, pero son
 * tres o cuatro, y el pedido de «lo que cambió» va por los índices de
 * updated_at (migración 00168): no hay estampida que repartir, y sí ventas
 * que salían con el precio de antes. El segundo y medio alcanza para juntar
 * los avisos de un cambio masivo, que llegan en ráfaga, en un solo pedido.
 */
export function retardoDeAviso(azar: () => number = Math.random): number {
  const r = azar();
  const acotado = Number.isFinite(r) ? Math.min(Math.max(r, 0), 0.999_999) : 0;
  return Math.floor(acotado * RETARDO_MAXIMO_MS);
}

/** Cada tanto se pide todo de nuevo, por si un `updatedAt` se perdió. */
const RESINCRONIZAR_CADA_MS = 24 * 60 * 60 * 1000;

export interface ResultadoSincronizacion {
  variantes: number;
  precios: number;
  clientes: number;
  desdeCero: boolean;
}

export async function sincronizarCatalogo(
  opciones: { forzarTodo?: boolean } = {},
): Promise<ResultadoSincronizacion | null> {
  if (!hayAlmacenLocal()) return null;

  const estado = await leerMeta<EstadoCatalogo>("catalogo");

  const vencido =
    !estado?.ultimaSincronizacion ||
    Date.now() - new Date(estado.ultimaSincronizacion).getTime() >
      RESINCRONIZAR_CADA_MS;

  // Una copia guardada con otra forma no se puede completar con un delta: hay
  // que bajar todo de nuevo, una vez.
  const otraForma = (estado?.forma ?? 1) !== FORMA_DE_LA_COPIA;

  const desdeCero = Boolean(opciones.forzarTodo) || vencido || otraForma;
  const desde = desdeCero ? null : estado?.ultimaSincronizacion ?? null;

  const consulta = desde ? `?desde=${encodeURIComponent(desde)}` : "";

  const [catalogo, padron] = await Promise.all([
    fetch(`/api/mostrador/catalogo${consulta}`).then(leerJson),
    fetch(`/api/mostrador/clientes${consulta}`).then(leerJson),
  ]);

  if (!catalogo || !padron) return null;

  if (desdeCero) {
    /*
     * La copia completa **reemplaza**, no se suma.
     *
     * Es lo que limpia lo que desapareció del servidor sin dejar rastro: una
     * fila borrada de verdad no tiene `updatedAt` que la delate, así que el
     * delta no puede informarla. Antes esas filas se quedaban en el mostrador
     * para siempre, saliendo en el buscador con precio "a definir".
     */
    await reemplazarTodo("variantes", catalogo.variantes);
    await reemplazarTodo("precios", catalogo.precios);
    await reemplazarTodo("stock", catalogo.stock);
    await reemplazarTodo("clientes", padron.clientes);
  } else {
    await guardarVarios("variantes", catalogo.variantes);
    await guardarVarios("precios", catalogo.precios);
    await guardarVarios("stock", catalogo.stock);
    await guardarVarios("clientes", padron.clientes);

    /*
     * Las bajas del delta: mercadería dada de baja desde la última
     * sincronización. Se saca también su precio, que si no queda huérfano.
     */
    const bajas: string[] = catalogo.bajas ?? [];

    if (bajas.length > 0) {
      await borrarVarios("variantes", bajas);

      const precios = await leerTodo<{ priceListId: string; variantId: string }>(
        "precios",
      );
      const salen = new Set(bajas);

      await borrarVarios(
        "precios",
        precios
          .filter((p) => salen.has(p.variantId))
          .map((p) => [p.priceListId, p.variantId] as IDBValidKey),
      );
    }
  }

  await guardarMeta<EstadoCatalogo>("catalogo", {
    ultimaSincronizacion: catalogo.generadoAt,
    listaGeneralId:
      catalogo.listas.find((l: { esGeneral: boolean }) => l.esGeneral)?.id ??
      estado?.listaGeneralId ??
      null,
    forma: FORMA_DE_LA_COPIA,
  });

  return {
    variantes: catalogo.variantes.length,
    precios: catalogo.precios.length,
    clientes: padron.clientes.length,
    desdeCero,
  };
}

/** Una respuesta que no es 200 no se interpreta: se devuelve null y se reintenta. */
async function leerJson(respuesta: Response) {
  if (!respuesta.ok) return null;
  return respuesta.json().catch(() => null);
}

/** Todo lo que la pantalla necesita para buscar sin conexión. */
export async function cargarIndices(): Promise<{
  variantes: VarianteLocal[];
  clientes: ClienteLocal[];
  precios: PreciosLocales;
  ofertas: OfertasLocales;
  stock: Map<string, number>;
  listaGeneralId: string | null;
}> {
  const [variantes, clientes, precios, stock, estado] = await Promise.all([
    leerTodo<VarianteLocal>("variantes"),
    leerTodo<ClienteLocal>("clientes"),
    leerTodo<{
      priceListId: string;
      variantId: string;
      precio: number;
      precioAnterior?: number | null;
      ofertaHasta?: string | null;
    }>("precios"),
    leerTodo<{ branchId: string; variantId: string; qty: number }>("stock"),
    leerMeta<EstadoCatalogo>("catalogo"),
  ]);

  return {
    variantes,
    clientes,
    precios: new Map(
      precios.map((p) => [clavePrecio(p.priceListId, p.variantId), p.precio]),
    ),
    ofertas: new Map(
      precios
        .filter((p) => p.precioAnterior != null && p.ofertaHasta)
        .map((p) => [
          clavePrecio(p.priceListId, p.variantId),
          { anterior: p.precioAnterior!, hasta: new Date(p.ofertaHasta!).getTime() },
        ]),
    ),
    stock: new Map(stock.map((s) => [`${s.branchId}:${s.variantId}`, s.qty])),
    listaGeneralId: estado?.listaGeneralId ?? null,
  };
}
