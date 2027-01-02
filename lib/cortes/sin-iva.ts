import { redondear } from "@/lib/fiscal/impuestos";
import { montoEnVista, type VistaDePrecio } from "@/lib/precios/vista";

/**
 * La cuenta de un corte en la vista de quien mira (2/1/2027).
 *
 * El profesional ve la ficha sin IVA; /corte le mostraba el selector de
 * placas y la cuenta con IVA, sin decirlo. Acá se pasa la cuenta al neto con
 * la misma regla que el PDF del corte (`cortes.GrupoSinIva` en Go): el
 * material a la alícuota de la placa, la pasada y el tapacanto al 21, y el
 * total es la suma de los netos.
 *
 * **Solo para mostrar.** Lo que se cobra lo vuelve a calcular Go con la lista
 * real y siempre con el precio final.
 */
export const ALICUOTA_DEL_CORTE = 21;

export interface CuentaConImportes {
  subtotalMaterial: number;
  precioPorPasada: number;
  subtotalCorte: number;
  precioPorMetroCanto: number;
  subtotalCanto: number;
  total: number;
}

export function cuentaEnVista<T extends CuentaConImportes>(c: T, alicuotaPlaca: number, vista: VistaDePrecio): T {
  if (vista !== "neto") return c;
  const subtotalMaterial = montoEnVista(c.subtotalMaterial, alicuotaPlaca, vista);
  const subtotalCorte = montoEnVista(c.subtotalCorte, ALICUOTA_DEL_CORTE, vista);
  const subtotalCanto = montoEnVista(c.subtotalCanto, ALICUOTA_DEL_CORTE, vista);
  return {
    ...c,
    subtotalMaterial,
    precioPorPasada: montoEnVista(c.precioPorPasada, ALICUOTA_DEL_CORTE, vista),
    subtotalCorte,
    precioPorMetroCanto: montoEnVista(c.precioPorMetroCanto, ALICUOTA_DEL_CORTE, vista),
    subtotalCanto,
    total: redondear(subtotalMaterial + subtotalCorte + subtotalCanto),
  };
}
