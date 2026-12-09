import { medidasEnMetros } from "@/lib/formato";

/**
 * La medida que la tarjeta muestra en el lugar del precio (hallazgo 26 del
 * comité, 18/11/2026).
 *
 * Con la tienda apagada ningún producto trae precio, y «A consultar» en
 * negrita era lo más grande de cada tarjeta, 29 veces. Lo que sirve para
 * decidir sin abrir la ficha es la medida: «1220 × 2440 mm — 18 mm».
 *
 * Si hay varias va la primera —el orden es el que cargó la clienta— y el
 * resto como contador («+2»), que lleva a la ficha. Algunas etiquetas no son
 * medidas («Rojo teja», «A medida — consultar»): se muestran igual, porque es
 * lo que se cargó y lo que se dicta en el mostrador.
 */
export interface MedidaPrincipal {
  /** La etiqueta entera, para el `aria-label` y el texto de WhatsApp. */
  texto: string;
  /**
   * La etiqueta partida donde se puede cortar el renglón: «1220 × 2440 mm» y
   * «18 mm». Cada parte va sin cortes por dentro; entre una y otra sí, para
   * que en la grilla de dos columnas del celular no se salga de la tarjeta.
   */
  partes: string[];
  /** Cuántas medidas más hay. Cero si es la única. */
  resto: number;
}

/** «Tira de 3,05 m»: la medida de Moldava, que solo cambia de largo. */
const TIRA = /^Tira de (\d+(?:,\d+)?) m$/i;

export function medidaPrincipal(labels: readonly (string | null | undefined)[]): MedidaPrincipal | null {
  // En metros para el cliente (8/12/2026): «2600 x 1830 mm» es «2,60 × 1,83 m».
  const limpias = labels.map((l) => medidasEnMetros((l ?? "").replace(/\s+/g, " ").trim())).filter(Boolean);
  if (limpias.length === 0) return null;
  // Las tiras de un perfil difieren solo en el largo: se dicen juntas,
  // «Tira de 3,05 o 2,15 m», en vez de «Tira de 3,05 m» y un «+1» que
  // obliga a abrir la ficha para saber cuál es la otra (la clienta,
  // 8/12/2026).
  const largos = limpias.map((l) => TIRA.exec(l)?.[1]);
  if (limpias.length > 1 && largos.every(Boolean)) {
    const lista = [...new Set(largos as string[])];
    const texto = `Tira de ${lista.slice(0, -1).join(", ")}${lista.length > 1 ? " o " : ""}${lista.at(-1)} m`;
    return { texto, partes: [texto], resto: 0 };
  }
  const texto = limpias[0];
  return {
    texto,
    partes: texto
      .split(/\s+[—–·]\s+/)
      .map((p) => p.trim())
      .filter(Boolean),
    resto: limpias.length - 1,
  };
}
