"use client";

import type { ReactNode } from "react";
import { Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { NO_SE_PUEDE_DESHACER, VOLVER, conIrreversible } from "@/lib/confirmacion";

/**
 * "¿Seguro?", una sola vez y para todo el panel.
 *
 * El problema no era que faltaran confirmaciones: era que estaban repartidas.
 * Anular una factura pedía motivo en un diálogo propio, anular un cheque no
 * preguntaba nada, y dar de baja un documento era un tacho de 32 píxeles sin
 * etiqueta. Quien opera aprende de la pantalla qué cosas son graves, y si la
 * misma app le contesta distinto cada vez, deja de leer.
 *
 * Las reglas (están en `lib/confirmacion.ts` y las cuida
 * `tests/confirmaciones-iguales.test.ts`):
 *
 * 1. **El título pregunta nombrando la cosa**: «¿Anular PED-000123?», no
 *    «¿Confirmar?». Quien está por apretar tiene que poder darse cuenta de
 *    que se equivocó de fila.
 * 2. **El detalle dice qué no tiene vuelta.** Con `irreversible`, termina en
 *    «No se puede deshacer.» y el botón va en rojo; si se puede deshacer, el
 *    detalle dice cómo, porque eso es lo que destraba.
 * 3. **Los botones, siempre igual**: abajo a la derecha, «Volver» a la
 *    izquierda y la acción (un verbo, no «Aceptar») a la derecha.
 *
 * Los que además **piden un dato** —el motivo de una anulación— lo ponen como
 * `children`: el diálogo, los botones y la redacción son los mismos.
 */
export function Confirmar({
  abierto,
  alCerrar,
  titulo,
  detalle,
  confirmar,
  cancelar = VOLVER,
  peligro,
  irreversible,
  pendiente,
  deshabilitado,
  error,
  children,
  alConfirmar,
}: {
  abierto: boolean;
  alCerrar: () => void;
  titulo: ReactNode;
  detalle: ReactNode;
  /** Qué dice el botón que ejecuta. Un verbo, no "Aceptar". */
  confirmar: ReactNode;
  cancelar?: string;
  /** Pinta de rojo lo que no tiene vuelta atrás. */
  peligro?: boolean;
  /** Suma «No se puede deshacer.» al detalle y pinta de rojo. */
  irreversible?: boolean;
  pendiente?: boolean;
  /** Falta un dato (el motivo): el botón no se puede tocar. */
  deshabilitado?: boolean;
  error?: string | null;
  children?: ReactNode;
  alConfirmar: () => void;
}) {
  const rojo = peligro || irreversible;
  return (
    <Dialog open={abierto} onOpenChange={(v) => !v && !pendiente && alCerrar()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{titulo}</DialogTitle>
          <DialogDescription className="text-base">
            {irreversible && typeof detalle === "string" ? conIrreversible(detalle) : detalle}
            {irreversible && typeof detalle !== "string" && <> {NO_SE_PUEDE_DESHACER}</>}
          </DialogDescription>
        </DialogHeader>

        {children}
        {error && (
          <p className="text-base text-saldo-debe" role="alert">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2">
          <button
            type="button"
            onClick={alCerrar}
            disabled={pendiente}
            className="h-11 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
          >
            {cancelar}
          </button>
          <button
            type="button"
            disabled={pendiente || deshabilitado}
            onClick={alConfirmar}
            className={`inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium transition-opacity disabled:opacity-50 ${
              rojo ? "bg-destructive text-white" : "boton-accion"
            }`}
          >
            {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
            {confirmar}
          </button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
