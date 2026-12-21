import { normalizar, raiz } from "./offline/busqueda-local";

/**
 * Los nombres que les dicen los carpinteros (objeciones de los empleados,
 * E-02): «fibrofácil 18», «multilaminado», «durlock». En el catálogo están
 * como MDF, Fenólico y Placa de Yeso, y el mostrador no encontraba nada: el
 * vendedor nuevo no sabe el código y el de siempre tampoco, sabe el nombre.
 *
 * Se usa **solo cuando lo escrito no trae nada**: si un día se carga un
 * producto que se llama «Terciado», se encuentra por su nombre. Cada clave es
 * la raíz de la palabra (sin tildes ni terminación, `raiz`) y el valor, la
 * palabra del catálogo. Es la misma tabla que `NombresDelGalpon` en
 * backend/internal/mostrador/galpon.go: si se agrega una, va en los dos.
 */
export const NOMBRES_DEL_GALPON: Record<string, string> = {
  fibrofacil: "mdf",
  fibroplus: "mdf",
  fibr: "mdf",
  multilaminad: "fenolico",
  multilamin: "fenolico",
  terciad: "fenolico",
  compensad: "fenolico",
  plywood: "fenolico",
  durlock: "yeso",
  drywall: "yeso",
  machiembr: "machimbre",
  eucalipt: "saligna",
  sinusoidal: "acanalada",
  tapacant: "canto",
};

/**
 * Lo escrito con los nombres del catálogo, o `null` si ninguna palabra es
 * del galpón.
 */
export function conNombresDelCatalogo(texto: string): string | null {
  let cambio = false;
  const palabras = normalizar(texto)
    .split(" ")
    .filter(Boolean)
    .map((p) => {
      const otra = NOMBRES_DEL_GALPON[raiz(p)];
      if (!otra) return p;
      cambio = true;
      return otra;
    });
  return cambio ? palabras.join(" ") : null;
}
