"use client";

import { useState, type ComponentProps } from "react";
import { BotonDeDescarga } from "@/components/admin/descarga";
import { boton } from "@/components/ui/boton";
import { CerrarMes } from "./cerrar-mes";
import { tonoDelPaquete } from "./principal";

/**
 * «Todo el mes para el contador» y «Cerrar / Reabrir» juntos, porque el
 * naranja depende de lo que se está haciendo: mientras se escribe el motivo
 * de reabrir, el principal es «Reabrir …» y el paquete pasa a secundario
 * (`tonoDelPaquete`).
 */
export function AccionesDelMes({
  periodo,
  otraAccionPrincipal,
  cerrar,
}: {
  periodo: string;
  /** Cerrar el mes anterior que sigue abierto, o cerrar este. */
  otraAccionPrincipal: boolean;
  cerrar: Omit<ComponentProps<typeof CerrarMes>, "alCambiarPaso" | "periodo">;
}) {
  const [confirmando, setConfirmando] = useState(false);
  return (
    <>
      {/* Con un año de datos tarda: dice «Armando el archivo…» y no se
          toca dos veces (la jornada del contador, 29/12/2026). */}
      <BotonDeDescarga
        href={`/admin/cierre/paquete?periodo=${periodo}`}
        className={boton({ tono: tonoDelPaquete({ otraAccionPrincipal, confirmando }), tamano: "grande" })}
        texto="Todo el mes para el contador"
        data-paquete-del-mes
      />
      <CerrarMes periodo={periodo} {...cerrar} alCambiarPaso={setConfirmando} />
    </>
  );
}
