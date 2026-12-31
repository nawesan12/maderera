/**
 * Cómo se vende una placa y cuánto stock descuenta cada línea.
 *
 * De la clienta (30/9/2026): «hay placas que se venden sí o sí enteras o por
 * la mitad. O sea de qué forma se vende la placa, o si es por metro cuadrado».
 *
 * Todas las cuentas viven acá para que la tienda, el carrito, el mostrador, el
 * presupuesto y el corte digan lo mismo. Cada uno armaba antes su propia
 * versión de «media placa», y la del corte cobraba la mitad pero descontaba una
 * placa entera.
 *
 * Es lógica pura: corre en el servidor y en el navegador.
 */

import { cantidadDeStock } from "@/lib/unidades";

export type FormaDeVenta = "entera" | "entera_o_media" | "metro_cuadrado";

/**
 * Una fracción de placa: la media partida al largo o al ancho
 * («media_largo», «media_ancho», los nombres de siempre) y, desde el
 * 8/12/2026, el tercio, los dos tercios, el cuarto (en tiras o en cruz) y los
 * tres cuartos, con la clave de la fracción de cortes («1/3-largo»,
 * «1/4-cruz»). `null` es la unidad tal cual.
 *
 * Es el espejo de `backend/internal/fraccion`: la regla vive en Go y se
 * prueba igual de los dos lados (tests/forma-de-venta.test.ts).
 */
export const PRESENTACIONES = [
  "media_largo",
  "media_ancho",
  "1/3-largo",
  "1/3-ancho",
  "2/3-largo",
  "2/3-ancho",
  "1/4-largo",
  "1/4-ancho",
  "1/4-cruz",
  "3/4-largo",
  "3/4-ancho",
] as const;

export type Presentacion = (typeof PRESENTACIONES)[number] | null;

/** Las fracciones que vende un producto (products.fracciones). */
export type FraccionQueSeVende = "1/2" | "1/3" | "2/3" | "1/4" | "3/4";

const FRACCIONES: Record<Exclude<Presentacion, null>, { base: FraccionQueSeVende; parte: number; nombre: string; corto: string }> = {
  media_largo: { base: "1/2", parte: 0.5, nombre: "Media placa, al largo", corto: "½ a lo largo" },
  media_ancho: { base: "1/2", parte: 0.5, nombre: "Media placa, al ancho", corto: "½ al ancho" },
  "1/3-largo": { base: "1/3", parte: 1 / 3, nombre: "Un tercio de placa, a lo largo", corto: "⅓ a lo largo" },
  "1/3-ancho": { base: "1/3", parte: 1 / 3, nombre: "Un tercio de placa, al ancho", corto: "⅓ al ancho" },
  "2/3-largo": { base: "2/3", parte: 2 / 3, nombre: "Dos tercios de placa, a lo largo", corto: "⅔ a lo largo" },
  "2/3-ancho": { base: "2/3", parte: 2 / 3, nombre: "Dos tercios de placa, al ancho", corto: "⅔ al ancho" },
  "1/4-largo": { base: "1/4", parte: 0.25, nombre: "Un cuarto de placa, a lo largo", corto: "¼ a lo largo" },
  "1/4-ancho": { base: "1/4", parte: 0.25, nombre: "Un cuarto de placa, al ancho", corto: "¼ al ancho" },
  "1/4-cruz": { base: "1/4", parte: 0.25, nombre: "Un cuarto de placa, en cruz", corto: "¼ en cruz" },
  "3/4-largo": { base: "3/4", parte: 0.75, nombre: "Tres cuartos de placa, a lo largo", corto: "¾ a lo largo" },
  "3/4-ancho": { base: "3/4", parte: 0.75, nombre: "Tres cuartos de placa, al ancho", corto: "¾ al ancho" },
};

export function esPresentacion(valor: unknown): valor is Exclude<Presentacion, null> {
  return typeof valor === "string" && Object.prototype.hasOwnProperty.call(FRACCIONES, valor);
}

/** La parte de la placa (1 si no es una fracción). */
export function parteDe(presentacion: Presentacion | string | null | undefined): number {
  return esPresentacion(presentacion) ? FRACCIONES[presentacion].parte : 1;
}

/** «⅓ a lo largo», para una línea angosta. */
export function cortoDe(presentacion: Presentacion): string | null {
  return presentacion ? FRACCIONES[presentacion].corto : null;
}

/**
 * Las presentaciones que vende un producto, en el orden de la ficha: la
 * media siempre que admita media; las demás, si el producto tiene esa
 * fracción.
 */
export function presentacionesDe(fracciones: readonly string[] | null | undefined): Exclude<Presentacion, null>[] {
  return PRESENTACIONES.filter((p) => FRACCIONES[p].base === "1/2" || (fracciones ?? []).includes(FRACCIONES[p].base));
}

/** Cómo se escribe cada fracción en el selector del renglón. */
export const SIMBOLO_DE_FRACCION: Record<FraccionQueSeVende, string> = {
  "1/2": "½",
  "1/3": "⅓",
  "2/3": "⅔",
  "1/4": "¼",
  "3/4": "¾",
};

const ORDEN_DE_FRACCIONES: FraccionQueSeVende[] = ["1/2", "1/3", "2/3", "1/4", "3/4"];

/**
 * Las fracciones que vende una placa partida, en el orden del selector: la
 * media siempre, las demás si el producto las tiene (fraccion.QueVende).
 */
export function fraccionesQueVende(fracciones: readonly string[] | null | undefined): FraccionQueSeVende[] {
  return ORDEN_DE_FRACCIONES.filter((f) => f === "1/2" || (fracciones ?? []).includes(f));
}

/** Para qué lado se parte la placa. El cuarto también se corta en cruz. */
export type Orientacion = "largo" | "ancho" | "cruz";

/** La fracción de una presentación («1/3» de «1/3-ancho»), o null si es la entera. */
export function baseDe(presentacion: Presentacion | string | null | undefined): FraccionQueSeVende | null {
  return esPresentacion(presentacion) ? FRACCIONES[presentacion].base : null;
}

/** Para qué lado se parte (la entera, null). */
export function orientacionDe(presentacion: Presentacion | string | null | undefined): Orientacion | null {
  if (!esPresentacion(presentacion)) return null;
  if (presentacion === "media_largo") return "largo";
  if (presentacion === "media_ancho") return "ancho";
  return presentacion.split("-")[1] as Orientacion;
}

/**
 * La presentación de una fracción partida para un lado: «1/2» al largo es
 * «media_largo» (el nombre de siempre). En cruz solo se corta el cuarto: las
 * demás van al largo.
 */
export function presentacionDe(base: FraccionQueSeVende | null, orientacion: Orientacion | null = "largo"): Presentacion {
  if (!base) return null;
  const lado = orientacion === "cruz" && base !== "1/4" ? "largo" : (orientacion ?? "largo");
  if (base === "1/2") return lado === "ancho" ? "media_ancho" : "media_largo";
  const p = `${base}-${lado}`;
  return esPresentacion(p) ? p : null;
}

/** La presentación de una fracción de cortes («1/2-largo» es «media_largo»). */
export function presentacionDeClave(clave: string): Presentacion {
  const p = clave === "1/2-largo" ? "media_largo" : clave === "1/2-ancho" ? "media_ancho" : clave;
  return esPresentacion(p) ? p : null;
}

/** La media del producto por omisión: un 25 % sobre su parte (8/12/2026). */
export const PCT_MEDIA_POR_OMISION = 62.5;

/**
 * Lo que sale una parte de la placa: su parte con el recargo de la media del
 * producto, nunca más que la entera, al peso (fraccion.Precio en Go).
 */
export function precioDeFraccion(precioEntera: number, parte: number, pct: number): number {
  if (parte >= 1) return precioEntera;
  const p = pct > 0 ? pct : PCT_MEDIA_POR_OMISION;
  if (parte === 0.5) return Math.min(precioEntera, Math.round((precioEntera * p) / 100));
  return Math.min(precioEntera, Math.round(precioEntera * Math.min(1, (parte * p) / 50)));
}

/** Lo que hace falta saber del producto para vender una línea. */
export interface ProductoQueSeVende {
  unit: string;
  formaDeVenta: FormaDeVenta;
  precioMediaPct: number;
  /** Medidas de la variante, en milímetros. */
  largoMm?: number | null;
  anchoMm?: number | null;
}

/** Si la forma de venta aplica: solo a las placas. */
function esPlaca(p: Pick<ProductoQueSeVende, "unit">): boolean {
  return p.unit === "placa";
}

export function admiteMedia(p: Pick<ProductoQueSeVende, "unit" | "formaDeVenta">): boolean {
  return esPlaca(p) && p.formaDeVenta === "entera_o_media";
}

export function seVendePorM2(p: Pick<ProductoQueSeVende, "unit" | "formaDeVenta">): boolean {
  return esPlaca(p) && p.formaDeVenta === "metro_cuadrado";
}

/** Superficie de la placa en m², o null si la variante no tiene medidas. */
export function areaDePlacaM2(largoMm?: number | null, anchoMm?: number | null): number | null {
  if (!largoMm || !anchoMm || largoMm <= 0 || anchoMm <= 0) return null;
  return (largoMm * anchoMm) / 1_000_000;
}

/**
 * Precio de una media placa a partir del de la entera.
 *
 * Se redondea al peso: es un precio de lista que se imprime, no un cálculo
 * intermedio. Sobre la lista que corresponda —la del profesional también—.
 */
export function precioDeMedia(precioEntera: number, pct: number): number {
  return precioDeFraccion(precioEntera, 0.5, pct);
}

/**
 * Precio unitario de una línea según su presentación.
 *
 * Para la placa por m² el precio de lista ya es por m² y no cambia: la
 * cantidad es la que viene en m².
 */
export function precioDeLinea(
  precioDeLista: number,
  producto: Pick<ProductoQueSeVende, "unit" | "formaDeVenta" | "precioMediaPct">,
  presentacion: Presentacion,
): number {
  if (presentacion && admiteMedia(producto)) {
    return precioDeFraccion(precioDeLista, parteDe(presentacion), producto.precioMediaPct);
  }
  return precioDeLista;
}

/**
 * Cuánto stock descuenta cada unidad vendida.
 *
 * - Media placa: 0,5 placas, sea al largo o al ancho.
 * - Placa por m²: 1 / área. Sin medidas cargadas no se puede convertir, y
 *   devolver 1 descontaría una placa por cada m²: se lanza el error para que
 *   el producto no se pueda vender así hasta que tenga medidas.
 * - Todo lo demás: 1, porque el stock se lleva en la unidad de venta.
 */
export function factorDeStock(
  producto: ProductoQueSeVende,
  presentacion: Presentacion,
): number {
  if (presentacion && admiteMedia(producto)) return parteDe(presentacion);
  if (seVendePorM2(producto)) {
    const area = areaDePlacaM2(producto.largoMm, producto.anchoMm);
    if (!area) {
      throw new Error(
        "La placa se vende por m² pero la variante no tiene largo y ancho cargados.",
      );
    }
    return 1 / area;
  }
  return 1;
}

/** Unidades de stock que mueve una línea: cantidad × factor, a tres decimales. */
export function unidadesDeStock(cantidad: number, stockPorUnidad: number): number {
  return cantidadDeStock(cantidad * stockPorUnidad);
}

/** Unidad con la que se guarda la línea: la placa por m² se vende en m². */
export function unidadDeLinea(
  producto: Pick<ProductoQueSeVende, "unit" | "formaDeVenta">,
): string {
  return seVendePorM2(producto) ? "metro_cuadrado" : producto.unit;
}

/** La presentación que corresponde a un corte hecho sobre media placa. */
export function presentacionDeMitad(mitad: "largo" | "ancho" | null): Presentacion {
  if (mitad === "largo") return "media_largo";
  if (mitad === "ancho") return "media_ancho";
  return null;
}

/** «Media placa al largo», para el renglón del ticket, la factura y el remito. */
export function nombreDePresentacion(presentacion: Presentacion | string | null | undefined): string | null {
  return esPresentacion(presentacion) ? FRACCIONES[presentacion].nombre : null;
}

/**
 * La descripción sin la fracción del final: «MDF 18 — Media placa, al
 * largo» es «MDF 18». Para cambiar la fracción de un renglón ya cargado.
 */
export function descripcionSinPresentacion(descripcion: string): string {
  for (const p of PRESENTACIONES) {
    const cola = ` — ${FRACCIONES[p].nombre}`;
    if (descripcion.endsWith(cola)) return descripcion.slice(0, -cola.length);
  }
  return descripcion;
}

/** Descripción de la línea con la presentación al final, si la hay. */
export function descripcionConPresentacion(
  descripcion: string,
  presentacion: Presentacion,
): string {
  const nombre = nombreDePresentacion(presentacion);
  return nombre ? `${descripcion} — ${nombre}` : descripcion;
}
