import type { TonoDeBoton } from "@/components/ui/boton";

/**
 * El tono de «Todo el mes para el contador»: el naranja es uno por lugar
 * (docs/consistencia-visual.md). Lo pierde cuando la acción del mes es otra:
 * cerrar el mes anterior, cerrar este, o el segundo paso de cerrar o reabrir
 * en curso (con el motivo a medio escribir se veían dos naranjas, «Todo el
 * mes» y «Reabrir …»; recorrido del 29/12/2026).
 */
export function tonoDelPaquete({
  otraAccionPrincipal,
  confirmando,
}: {
  /** Cerrar el mes anterior que sigue abierto, o cerrar este. */
  otraAccionPrincipal: boolean;
  /** El segundo paso de «Cerrar» o «Reabrir» está abierto. */
  confirmando: boolean;
}): TonoDeBoton {
  return otraAccionPrincipal || confirmando ? "secundario" : "principal";
}
