/**
 * La búsqueda del mostrador, hecha en el navegador.
 *
 * `lib/busqueda.ts` arma SQL de Drizzle y no sirve acá. Esto es la misma regla
 * escrita en TypeScript: sin acentos, cada término tiene que aparecer en algún
 * campo (Y entre términos, O entre campos), y agregar palabras **afina** en vez
 * de ampliar, que es lo que la gente espera.
 *
 * **`normalizar` se usa de los dos lados.** El endpoint que arma la copia local
 * la importa para construir el campo `busqueda` de cada variante, y el
 * navegador la usa para normalizar lo que se tipea. Así no hay dos
 * normalizadores que puedan discrepar —que es exactamente el problema que
 * tendría reimplementar `f_unaccent` a ojo— y de paso ocho mil filas no se
 * normalizan de nuevo en cada tecla.
 */

/** Minúsculas y sin acentos. El equivalente de `f_unaccent` en el navegador. */
export function normalizar(texto: string): string {
  return texto
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

/** Más de seis términos no afinan nada y cuestan. Es el mismo tope que el SQL. */
const TOPE_TERMINOS = 6;

export function terminosDe(texto: string): string[] {
  return normalizar(texto)
    .split(" ")
    .filter((t) => t.length > 0)
    .slice(0, TOPE_TERMINOS);
}

/**
 * La palabra sin la terminación de género y número: «blanca», «blancos» y
 * «blanco» buscan «blanc», así «melamina 18 blanca» encuentra la variante de
 * color Blanco (8/12/2026). Solo de cinco letras para arriba: «pino» y
 * «laca» quedan como están. Es `busqueda.Raiz` de Go.
 */
export function raiz(t: string): string {
  if (t.length < 5 || !/^\p{L}+$/u.test(t)) return t;
  if (t.length > 5 && /[ao]s$/i.test(t)) return t.slice(0, -2);
  if (/[ao]$/i.test(t)) return t.slice(0, -1);
  return t;
}

/**
 * La medida escrita de corrido («2x4») o pegada a su unidad («18mm»), como
 * la encuentra `busqueda.Medida` de Go: «2x4» es el tirante de 2" x 4" y no
 * el machimbre de 1/2" x 4"; «18mm» es «18 mm». Sin esto el mostrador, que
 * busca en la copia local también estando en línea, decía «No hay nada en el
 * catálogo con "tirante 2x4"» y ofrecía cargarlo a mano (semana del 2/1).
 * Los números sueltos («18») siguen como texto: el orden ya los prefiere
 * enteros.
 */
export function medidaDe(termino: string): RegExp | null {
  const porPor = /^(\d{1,4})x(\d{1,4})$/.exec(termino);
  if (porPor) return new RegExp(`(^|[^0-9/.,])${porPor[1]}\\W{0,3}x\\W{0,3}${porPor[2]}([^0-9/.,]|$)`, "i");
  const conUnidad = /^(\d{1,4}(?:[.,]\d{1,2})?)(mm|cm|m)$/.exec(termino);
  if (conUnidad) {
    const numero = conUnidad[1].replace(/[.,]/g, "[.,]");
    return new RegExp(`(^|[^0-9.,])${numero}\\s*${conUnidad[2]}([^a-z]|$)`, "i");
  }
  return null;
}

/** ¿El heno ya normalizado contiene todos los términos? */
export function coincideLocal(terminos: string[], heno: string): boolean {
  return terminos.every((termino) => medidaDe(termino)?.test(heno) ?? heno.includes(termino));
}

/**
 * ¿Cada término empieza una palabra del heno? «laca» no es la mitad de
 * «placa» (mes simulado, M2S1-187). Es `coincidePalabra` de buscar.go.
 */
export function coincidePorPalabra(terminos: string[], heno: string): boolean {
  return terminos.every((termino) => {
    const medida = medidaDe(termino);
    if (medida) return medida.test(heno);
    let i = heno.indexOf(termino);
    while (i >= 0) {
      if (i === 0 || !/[\p{L}\p{N}]/u.test(heno[i - 1])) return true;
      i = heno.indexOf(termino, i + 1);
    }
    return false;
  });
}

export interface VarianteLocal {
  variantId: string;
  sku: string;
  producto: string;
  medida: string;
  unidad: string;
  /** Todo lo buscable, ya normalizado por el servidor. */
  busqueda: string;
  sortOrder: number;
  /**
   * La medida de la placa, cuando la variante la tiene.
   *
   * Va en la copia porque el buscador del mostrador lee de acá **también
   * estando en línea**, y sin las dos medidas no se puede ofrecer cortar.
   */
  largoMm?: number | null;
  anchoMm?: number | null;
  /** La familia del producto. Por acá se busca la tarifa de corte. */
  categoria?: string | null;
  /**
   * Cómo se vende la placa y cuánto vale la media. Opcionales porque una
   * copia local bajada antes del 1/10/2026 no los trae: sin ellos la placa se
   * vende entera, que es lo que pasaba hasta entonces.
   */
  formaDeVenta?: "entera" | "entera_o_media" | "metro_cuadrado";
  precioMediaPct?: number;
  /** Las fracciones que vende además de la entera (31/12/2026). */
  fracciones?: string[];
  /** El código de barras de la caja: el lector lo escribe entero (76). */
  codigoBarras?: string | null;
}

/**
 * Las variantes que coinciden, en el mismo orden que devuelve el servidor.
 *
 * Primero la coincidencia exacta de código, después la que empieza con lo
 * tipeado, y recién ahí la difusa. Quien pasa un código de barras o lo tipea
 * entero espera ver eso primero y no un producto que lo contiene en el medio.
 */
export function buscarVariantes(
  indice: VarianteLocal[],
  texto: string,
  tope = 12,
  /**
   * Si la variante no se puede vender (sin precio para esta lista). Va
   * después de las que sí, a igual relevancia: «pino» mostraba doce
   * listones sin precio ni stock y el tirante con precio quedaba afuera
   * (objeciones del sábado, S-01).
   */
  sinPrecio?: (v: VarianteLocal) => boolean,
  /**
   * Lo escrito con los nombres del galpón ya cambiados por los del catálogo
   * (E-02): se busca así solo si lo escrito no trajo nada.
   */
  otroNombre?: (texto: string) => string | null,
): VarianteLocal[] {
  const hallados = buscarTal(indice, texto, tope, sinPrecio);
  if (hallados.length > 0 || !otroNombre) return hallados;
  const otro = otroNombre(texto);
  return otro ? buscarTal(indice, otro, tope, sinPrecio) : hallados;
}

function buscarTal(
  indice: VarianteLocal[],
  texto: string,
  tope: number,
  sinPrecio?: (v: VarianteLocal) => boolean,
): VarianteLocal[] {
  const terminos = terminosDe(texto);
  if (terminos.length === 0) return [];

  // El lector de código de barras: el número entero de la caja es esa
  // medida y ninguna otra (casos de la cuarta tanda, 76).
  const codigo = texto.trim();
  if (codigo.length >= 4) {
    const exactas = indice.filter((v) => v.codigoBarras === codigo);
    if (exactas.length > 0) return exactas.slice(0, tope);
  }

  const consulta = terminos.join(" ");

  // Los números tipeados («mdf 18») valen más cuando están enteros en el
  // nombre o la medida («18 mm») que metidos en otro número («1830 x
  // 2600mm»): con el orden por nombre quedaba marcado el MDF de 3 mm (mes
  // simulado, H017). Es `numerosSueltos` de buscar.go.
  const numeros = terminos.filter((t) => /^\d+$/.test(t)).map((t) => new RegExp(`(^|[^0-9])${t}([^0-9]|$)`));
  const primera = raiz(terminos[0]);
  /*
   * El mismo orden que el ORDER BY de buscar.go: el código, los números
   * sueltos, el nombre (empieza con lo tipeado, tiene una palabra que empieza
   * así, o el resto: lo que coincide solo por la categoría o la descripción),
   * lo vendible antes, y el nombre. Acá faltaba el escalón del medio, y
   * «pino» ponía los listones (pino en la descripción) antes que «Tirante
   * Pino Tratado».
   */
  const orden = (v: VarianteLocal): number[] => {
    const sku = normalizar(v.sku);
    const codigoTramo = sku === consulta ? 0 : sku.startsWith(consulta) ? 1 : 2;
    const nombre = normalizar(`${v.producto} ${v.medida}`);
    const sueltos = numeros.filter((n) => !n.test(nombre)).length;
    const porNombre = nombre.startsWith(primera) ? 0 : ` ${nombre}`.includes(` ${primera}`) ? 1 : 2;
    return [codigoTramo, sueltos, porNombre, sinPrecio?.(v) ? 1 : 0];
  };

  // Primero lo que tiene una palabra que empieza con cada término; si no hay
  // nada, lo que lo contiene en cualquier lado (como buscar.go).
  const raices = terminos.map(raiz);
  const contienen = indice.filter((v) => coincideLocal(raices, v.busqueda));
  const porPalabra = contienen.filter((v) => coincidePorPalabra(raices, v.busqueda));
  return (porPalabra.length > 0 ? porPalabra : contienen)
    .map((v) => ({ v, o: orden(v) }))
    .sort((a, b) => {
      for (let i = 0; i < a.o.length; i++) if (a.o[i] !== b.o[i]) return a.o[i] - b.o[i];
      return a.v.sortOrder - b.v.sortOrder;
    })
    .slice(0, tope)
    .map((x) => x.v);
}

export interface ClienteLocal {
  id: string;
  nombre: string;
  razonSocial: string | null;
  cuit: string | null;
  condicionIva: string;
  priceListId: string | null;
  /** Viene en la copia desde siempre; opcional para las copias viejas. */
  estado?: string;
  limiteCredito?: number;
  /** Desde la revisión del carril F; las copias viejas no lo traen. */
  cuentaBloqueada?: boolean;
  busqueda: string;
}

export function buscarClientesLocal(
  indice: ClienteLocal[],
  texto: string,
  tope = 40,
): ClienteLocal[] {
  const terminos = terminosDe(texto);
  if (terminos.length === 0) return [];

  // Se devuelven todos los que coinciden, hasta un tope holgado: el orden lo
  // decide quien llama con `ordenarClientes`, y recortar antes de ordenar
  // dejaba afuera al cliente exacto si había muchos parecidos.
  return indice.filter((c) => coincideLocal(terminos, c.busqueda)).slice(0, tope);
}
