import { cortoDe, presentacionDeClave } from "@/lib/ventas/forma-de-venta";

/**
 * De quién es lo que sobra de una placa, dicho igual en la ficha, el plano,
 * la hoja de corte y sus PDF.
 *
 * `seVendeEntera` llega de Go ya resuelto para el pedido que vende todas las
 * placas de sus cortes (mes simulado, H184). Lo que falta acá es la
 * reposición sin cargo, que no vende nada y cuyo retal queda en la maderera
 * («Se cobra el corte» de algo que no se cobra), y la media placa, que se
 * vende como media y no «entera» (mes simulado, ítem 10).
 *
 * **La fracción vendida manda** (coherencia del 17/12/2026): el corte de la
 * tienda y del mostrador vende cada placa entera o en la fracción que
 * alcanza (cortes.ArmarCompra) y lo guarda (`fracciones`, 00600). Con eso
 * la placa dice «Se vende ¼ en cruz» y no «Se cobra el corte»: el material
 * se vendió, y lo que sobra de esa fracción es del cliente.
 */
export interface QuienSeQueda {
  /** La reposición sin cargo, atada al pedido que la originó. */
  sinCargo?: boolean;
  /** El trabajo sale de media placa. */
  media?: boolean;
  /**
   * La placa la trae el cliente (escrita a mano, sin catálogo): lo que sobra
   * es suyo, no va al stock (mes simulado, M3S2-009).
   */
  placaDelCliente?: boolean;
  /**
   * Qué se vendió de cada placa del plano, en su orden («entera»,
   * «1/2-largo», «1/4-cruz»…). Solo si son tantas como las placas del
   * plano (`fraccionesDelPlano`): si no, no se sabe cuál es cuál.
   */
  fracciones?: readonly string[] | null;
}

/**
 * Las fracciones guardadas, si se corresponden con las placas del plano.
 * Un plano rehecho (otro acomodo, otro despiece) puede tener otra cantidad:
 * ahí se deja de decir qué se vendió de cada una antes que decirlo mal.
 */
export function fraccionesDelPlano(fracciones: readonly string[] | null | undefined, placas: number): string[] | null {
  return fracciones && fracciones.length > 0 && fracciones.length === placas ? [...fracciones] : null;
}

/** «Entera», «½ a lo largo», «¼ en cruz». */
export function nombreDeFraccion(clave: string): string {
  if (clave === "entera") return "Entera";
  return cortoDe(presentacionDeClave(clave)) ?? clave;
}

/** La fracción vendida de la placa `indice` (0 la primera), si se sabe. */
function fraccionDe(q: QuienSeQueda, indice?: number): string | null {
  if (indice === undefined || !q.fracciones) return null;
  return q.fracciones[indice] ?? null;
}

export function sobraDelCliente(seVendeEntera: boolean, q: QuienSeQueda, indice?: number): boolean {
  if (q.placaDelCliente) return true;
  if (q.sinCargo) return false;
  if (fraccionDe(q, indice)) return true;
  return seVendeEntera;
}

/** El rótulo corto de la placa: «Se vende entera», «Se vende ¼ en cruz», «Sin cargo»… */
export function queSeHaceConLaPlaca(seVendeEntera: boolean, q: QuienSeQueda, indice?: number): string {
  if (q.sinCargo) return "Sin cargo";
  if (q.placaDelCliente) return "Placa del cliente";
  const f = fraccionDe(q, indice);
  if (f) return f === "entera" ? "Se vende entera" : `Se vende ${nombreDeFraccion(f)}`;
  if (!seVendeEntera) return "Se cobra el corte";
  return q.media ? "Se vende la media" : "Se vende entera";
}

/**
 * Qué pasa con lo que sobra de la placa `indice`, para el sello del plano.
 * De una fracción vendida, lo que sobra de la fracción es del cliente y el
 * resto de la placa vuelve al stock.
 */
export function deQuienEsElRecorte(seVendeEntera: boolean, q: QuienSeQueda, indice?: number): string {
  const f = fraccionDe(q, indice);
  if (f && f !== "entera" && !q.sinCargo && !q.placaDelCliente) {
    return "lo que sobra de la fracción es del cliente; el resto de la placa vuelve al stock";
  }
  return sobraDelCliente(seVendeEntera, q, indice) ? "el recorte se lo lleva el cliente" : "el recorte queda en la maderera";
}

/**
 * Lo que se vendió, para la tarjeta del taller: «1 entera · 2 × ¼ en cruz».
 * Es lo que se baja del depósito. Nulo si no se sabe.
 */
export function resumenDeFracciones(fracciones: readonly string[] | null | undefined): string | null {
  if (!fracciones || fracciones.length === 0) return null;
  const cuenta = new Map<string, number>();
  for (const f of fracciones) cuenta.set(f, (cuenta.get(f) ?? 0) + 1);
  return [...cuenta.entries()]
    .map(([f, n]) => (f === "entera" ? `${n} ${n === 1 ? "entera" : "enteras"}` : `${n} × ${nombreDeFraccion(f)}`))
    .join(" · ");
}

/**
 * La medida de la fracción vendida, como `cortes.FraccionesDe` de Go: «a lo
 * largo» parte el ancho, «al ancho» parte el largo y el cuarto en cruz es
 * mitad y mitad. La fracción va en la esquina de la placa (Go la acomoda ahí,
 * `en_la_fraccion.go`). Nulo para la entera o una clave que no se conoce.
 */
export function medidaDeLaFraccion(
  clave: string,
  largo: number,
  ancho: number,
  sierra: number,
): { largo: number; ancho: number } | null {
  const m = /^(\d)\/(\d)-(largo|ancho|cruz)$/.exec(clave);
  if (!m) return null;
  const k = Number(m[1]);
  const n = Number(m[2]);
  const tramo = (medida: number, partes: number, juntas: number) => {
    const parte = Math.floor((medida - (partes - 1) * sierra) / partes);
    return juntas === 1 ? parte : medida - (partes - juntas) * (parte + sierra);
  };
  if (m[3] === "cruz") return { largo: tramo(largo, 2, 1), ancho: tramo(ancho, 2, 1) };
  return m[3] === "largo" ? { largo, ancho: tramo(ancho, n, k) } : { largo: tramo(largo, n, k), ancho };
}

/**
 * En la hoja de una placa vendida en fracción, lo que queda del primer corte
 * es el resto de la placa: vuelve al stock. En el cuarto en cruz también lo
 * que queda de las tiras (el otro cuarto). Lo demás cae dentro de la
 * fracción y es del cliente.
 */
export function sobraVuelveAlStock(op: { delPaso: number | null; nivel: number }, clave: string | null | undefined): boolean {
  if (op.delPaso === null) return true;
  return Boolean(clave?.endsWith("-cruz")) && op.nivel === 2;
}

/**
 * De quién es un recorte de una placa vendida en fracción: lo que cae dentro
 * de la fracción es del cliente; lo de afuera es el resto de la placa y
 * vuelve al stock. Decía «del cliente si sale de su fracción» y el taller
 * tenía que adivinar cuál era cuál (recorrido del 1/1/2027). Nulo si la
 * placa no se vendió en fracción.
 */
export function recorteDeLaFraccion(
  r: { x: number; y: number; ancho: number; alto: number },
  clave: string | null | undefined,
  plano: { placaLargo: number; placaAncho: number; anchoSierra: number },
): "cliente" | "stock" | null {
  if (!clave) return null;
  const f = medidaDeLaFraccion(clave, plano.placaLargo, plano.placaAncho, plano.anchoSierra);
  if (!f) return null;
  return r.x + r.ancho <= f.largo + 0.5 && r.y + r.alto <= f.ancho + 0.5 ? "cliente" : "stock";
}
