/**
 * Elegir la variante por atributo en la ficha pública (la clienta, 8/12/2026).
 *
 * Con una lista de etiquetas, una melamina en dos medidas, dos espesores y
 * diez colores eran cuarenta botones. Por atributo son tres filas cortas:
 * «Medida», «Espesor», «Color». Esto es la lógica, sin pantalla: qué grupos
 * se muestran, qué opción no viene con lo elegido y a qué variante se salta.
 */

import {
  nombreDeAtributo,
  normalizarAtributos,
  valorDeAtributo,
  valorPublico,
  type Atributo,
  type ValoresDeVariante,
} from "@/lib/catalogo/atributos";

export interface VarianteElegible {
  id: string;
  valores: ValoresDeVariante;
  /** Sin stock en ninguna sucursal (con el stock a la vista). */
  agotada: boolean;
}

export interface OpcionDeAtributo {
  /** La clave: cómo lo escribe el panel («2600 x 1830 mm»). */
  valor: string;
  /** Cómo lo ve el cliente («2,60 × 1,83 m»). */
  texto: string;
  /** Viene con lo demás elegido. Si no, elegirla cambia lo demás. */
  combina: boolean;
  /** La variante que viene así (con lo demás elegido) no tiene stock. */
  agotada: boolean;
}

export interface GrupoDeAtributo {
  atributo: Atributo;
  nombre: string;
  opciones: OpcionDeAtributo[];
}

/** Lo numérico se ordena de menor a mayor; el texto, como está cargado. */
function orden(a: Atributo, v: ValoresDeVariante): number | null {
  switch (a) {
    case "medida":
      return (v.largoMm ?? 0) * 100000 + (v.anchoMm ?? 0);
    case "largo":
      return v.largoMm ?? 0;
    case "ancho":
      return v.anchoMm ?? 0;
    case "espesor":
      return v.espesorMm ?? 0;
    default:
      return null;
  }
}

const clave = (a: Atributo, v: VarianteElegible) => valorDeAtributo(a, v.valores);

/**
 * Los grupos para elegir, o null si no se puede elegir por atributo y va la
 * lista de etiquetas de siempre: una sola variante, un producto sin
 * atributos, una variante sin el valor de un atributo que cambia, o dos que
 * quedan iguales (no se sabría cuál es cuál).
 */
export function gruposDeEleccion(
  lista: readonly string[],
  libre: string | null | undefined,
  variantes: VarianteElegible[],
  elegida: VarianteElegible,
): GrupoDeAtributo[] | null {
  if (variantes.length < 2) return null;
  const cambian = normalizarAtributos(lista).filter((a) => new Set(variantes.map((v) => clave(a, v))).size > 1);
  if (cambian.length === 0) return null;
  if (variantes.some((v) => cambian.some((a) => clave(a, v) === ""))) return null;
  const firmas = new Set(variantes.map((v) => cambian.map((a) => clave(a, v)).join("\u0000")));
  if (firmas.size !== variantes.length) return null;

  return cambian.map((a) => {
    const vistas = new Map<string, VarianteElegible>();
    for (const v of variantes) if (!vistas.has(clave(a, v))) vistas.set(clave(a, v), v);
    const valores = [...vistas.entries()];
    if (orden(a, valores[0][1].valores) !== null) {
      valores.sort((x, y) => (orden(a, x[1].valores) ?? 0) - (orden(a, y[1].valores) ?? 0));
    }
    return {
      atributo: a,
      nombre: nombreDeAtributo(a, libre),
      opciones: valores.map(([valor, ejemplo]) => {
        const exacta = variantes.find(
          (v) => clave(a, v) === valor && cambian.every((b) => b === a || clave(b, v) === clave(b, elegida)),
        );
        return {
          valor,
          texto: valorPublico(a, ejemplo.valores),
          combina: Boolean(exacta),
          agotada: exacta ? exacta.agotada : false,
        };
      }),
    };
  });
}

/**
 * La variante que queda al elegir `valor` en `atributo`: la que conserva lo
 * demás elegido; si no viene así, la que conserva más cosas, con stock
 * antes que sin stock.
 */
export function elegirPorAtributo<T extends VarianteElegible>(
  lista: readonly string[],
  variantes: T[],
  elegida: T,
  atributo: Atributo,
  valor: string,
): T {
  const otros = normalizarAtributos(lista).filter((a) => a !== atributo);
  const candidatas = variantes.filter((v) => clave(atributo, v) === valor);
  if (candidatas.length === 0) return elegida;
  const puntaje = (v: T) => otros.filter((b) => clave(b, v) === clave(b, elegida)).length * 2 + (v.agotada ? 0 : 1);
  return candidatas.reduce((mejor, v) => (puntaje(v) > puntaje(mejor) ? v : mejor));
}
