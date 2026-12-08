/**
 * Los atributos de las variantes (migración 00490): qué distingue una variante
 * de otra —la medida, el espesor, el color— y cómo se escribe cada uno.
 *
 * Es `backend/internal/atributos` escrito para la pantalla: la ficha del panel
 * arma la etiqueta mientras se carga y el sitio elige por atributo. Los casos
 * de `backend/testdata/atributos/casos.json` corren de los dos lados, así que
 * la etiqueta que se ve al cargar es la que guarda Go.
 */

import { medidaEnMetros, medidasEnMetros, metros, parsearImporte } from "@/lib/formato";

export const ATRIBUTOS = [
  "medida",
  "largo",
  "ancho",
  "espesor",
  "material",
  "color",
  "terminacion",
  "calidad",
  "libre",
] as const;

export type Atributo = (typeof ATRIBUTOS)[number];

const NOMBRES: Record<Atributo, string> = {
  medida: "Medida",
  largo: "Largo",
  ancho: "Ancho",
  espesor: "Espesor",
  material: "Material",
  color: "Color",
  terminacion: "Terminación",
  calidad: "Tipo o calidad",
  libre: "Otro",
};

/** Cómo se titula el atributo; el libre, con el nombre que le dio el producto. */
export function nombreDeAtributo(a: Atributo, libre?: string | null): string {
  if (a === "libre" && libre?.trim()) return libre.trim();
  return NOMBRES[a];
}

export function esAtributo(a: string): a is Atributo {
  return (ATRIBUTOS as readonly string[]).includes(a);
}

/** Las conocidas, sin repetir y en orden. Con la medida, largo y ancho sobran. */
export function normalizarAtributos(lista: readonly string[]): Atributo[] {
  const medida = lista.includes("medida");
  return ATRIBUTOS.filter((a) => lista.includes(a) && !(medida && (a === "largo" || a === "ancho")));
}

export interface ValoresDeVariante {
  largoMm?: number | null;
  anchoMm?: number | null;
  espesorMm?: number | null;
  material?: string | null;
  color?: string | null;
  terminacion?: string | null;
  calidad?: string | null;
  libre?: string | null;
}

const positivo = (n: number | null | undefined): n is number => typeof n === "number" && n > 0;
const texto = (s: string | null | undefined) => (s ?? "").trim();

/** Lo que se mide en plano usa la medida, largo por ancho. */
const PLANO = new Set(["placa", "metro_cuadrado", "rollo"]);

/** Los atributos de un producto que no los eligió: los que tiene cargados. */
export function deducirAtributos(unidad: string, vs: ValoresDeVariante[]): Atributo[] {
  const hayLargo = vs.some((v) => positivo(v.largoMm));
  const hayAncho = vs.some((v) => positivo(v.anchoMm));
  const hay = new Set<Atributo>();
  if (hayLargo && hayAncho && PLANO.has(unidad)) hay.add("medida");
  else {
    if (hayLargo) hay.add("largo");
    if (hayAncho) hay.add("ancho");
  }
  if (vs.some((v) => positivo(v.espesorMm))) hay.add("espesor");
  for (const a of ["material", "color", "terminacion", "calidad", "libre"] as const) {
    if (vs.some((v) => texto(v[a]) !== "")) hay.add(a);
  }
  return ATRIBUTOS.filter((a) => hay.has(a));
}

/** Redondeo a tres decimales como el de Go (math.Round, mitad para afuera). */
function redondo3(n: number): number {
  return Math.sign(n) * Math.round(Math.abs(n) * 1000) / 1000;
}

/** Un número como se escribe en la etiqueta: «12,5», «2600». */
export function numeroDeEtiqueta(n: number): string {
  return String(redondo3(n)).replace(".", ",");
}

/** Metros como se dicen en el corralón: «3,05», «2,40», «18». */
export function metrosDeEtiqueta(n: number): string {
  const r = redondo3(n);
  if (Number.isInteger(r)) return String(r);
  if (Math.round(r * 100) / 100 === r) return r.toFixed(2).replace(".", ",");
  return numeroDeEtiqueta(r);
}

/** Cómo se escribe un atributo de la variante, o "" si no lo tiene. */
export function valorDeAtributo(a: Atributo, v: ValoresDeVariante): string {
  switch (a) {
    case "medida": {
      const l = v.largoMm;
      const an = v.anchoMm;
      if (positivo(l) && positivo(an)) {
        if (l >= 5000) return `${metrosDeEtiqueta(l / 1000)} x ${metrosDeEtiqueta(an / 1000)} m`;
        return `${l} x ${an} mm`;
      }
      if (positivo(l)) return `${l} mm`;
      if (positivo(an)) return `${an} mm`;
      return "";
    }
    case "largo": {
      const l = v.largoMm;
      if (!positivo(l)) return "";
      if (l >= 1000) return `${metrosDeEtiqueta(l / 1000)} m`;
      if (l % 10 === 0) return `${l / 10} cm`;
      return `${l} mm`;
    }
    case "ancho":
      return positivo(v.anchoMm) ? `${v.anchoMm} mm` : "";
    case "espesor":
      return positivo(v.espesorMm) ? `${numeroDeEtiqueta(v.espesorMm)} mm` : "";
    default:
      return texto(v[a]);
  }
}

/** La etiqueta de la variante si nadie le escribió otra: sus valores con « · ». */
export function etiquetaDeAtributos(lista: readonly string[], v: ValoresDeVariante): string {
  return normalizarAtributos(lista)
    .map((a) => valorDeAtributo(a, v))
    .filter(Boolean)
    .join(" · ");
}

/**
 * Un número escrito en un campo de la ficha: «2,15», «18,5», «1.830» (mil
 * ochocientos treinta) o «1.250,5». Vacío es null; lo que no se entiende, NaN.
 * Es la misma lectura que los campos de plata y que `NumeroDelCampo` de Go.
 */
export function numeroDelCampo(texto: string | null | undefined): number | null {
  if (!texto || !texto.trim()) return null;
  return parsearImporte(texto);
}

/** Un número para precargar un campo: con coma decimal y sin puntos de miles. */
export function numeroParaElCampo(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return "";
  return numeroDeEtiqueta(n);
}

/**
 * Las combinaciones de los valores elegidos en cada atributo: 2 medidas × 2
 * espesores × 2 colores son 8 variantes. Un atributo sin valores no
 * multiplica.
 */
export function combinaciones<T>(ejes: T[][]): T[][] {
  return ejes
    .filter((e) => e.length > 0)
    .reduce<T[][]>((acc, eje) => acc.flatMap((c) => eje.map((x) => [...c, x])), [[]]);
}

/**
 * Cómo ve el cliente un atributo (8/12/2026): el largo y el ancho en metros
 * («2,60 × 1,83 m», «3,05 m», «0,044 m»), el espesor en milímetros.
 */
export function valorPublico(a: Atributo, v: ValoresDeVariante): string {
  switch (a) {
    case "medida":
      return medidaEnMetros(v.largoMm, v.anchoMm);
    case "largo":
      return positivo(v.largoMm) ? `${metros(v.largoMm)} m` : "";
    case "ancho":
      return positivo(v.anchoMm) ? `${metros(v.anchoMm)} m` : "";
    default:
      return valorDeAtributo(a, v);
  }
}

/**
 * La etiqueta de la variante para el cliente. Si es la que arman los
 * atributos, se vuelve a armar en metros; si alguien la escribió a mano
 * («Tira de 3,05 m», «Estándar 1200 x 2400mm — 12.5mm»), se pasan a metros
 * las medidas que tenga escritas en mm.
 */
export function etiquetaPublica(label: string, lista: readonly string[], v: ValoresDeVariante): string {
  const atributos = normalizarAtributos(lista);
  if (atributos.length > 0 && label === etiquetaDeAtributos(atributos, v)) {
    return atributos
      .map((a) => valorPublico(a, v))
      .filter(Boolean)
      .join(" · ");
  }
  return medidasEnMetros(label);
}
