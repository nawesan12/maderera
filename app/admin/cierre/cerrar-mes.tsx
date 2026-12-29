"use client";

import { useActionState, useEffect, useRef, useState } from "react";
import { Loader2, Lock, LockOpen } from "lucide-react";
import { boton } from "@/components/ui/boton";
import { cerrarElMes, type EstadoDelCierre } from "./actions";

/**
 * Cerrar el mes, la acción para la que existe la pantalla (H408): va en la
 * cabecera, al lado de lo que se le manda al estudio. Cerrado, queda el
 * estado y la forma de reabrirlo, en segundo plano.
 *
 * Las dos acciones piden un segundo paso (mes simulado, M2S1-056): cerrar
 * traba las fechas del mes y dice cuántos avisos quedan; reabrir cambia lo
 * que el estudio ya tiene y pide por qué, que queda en la bitácora.
 *
 * Cerrar congela los asientos y arma el paquete del estudio (01290): con un
 * año de datos tarda, y el botón decía lo mismo mientras trabajaba (la
 * jornada del contador, 29/12/2026). Ahora dice «Cerrando octubre…», y al
 * lado va «Volver» y no «Cancelar»: no hacer nada no es cancelar algo.
 */
export function CerrarMes({
  periodo,
  nombre,
  cerrado,
  cuando,
  terminado,
  pendientes,
  puedeReabrir = true,
  alCambiarPaso,
}: {
  periodo: string;
  /** «noviembre». */
  nombre: string;
  cerrado: boolean;
  /** «26/11 · Ana», si está cerrado. */
  cuando: string | null;
  /** Un mes que no terminó no se cierra. */
  terminado: boolean;
  /** Los avisos de «Antes de cerrar» que quedan. */
  pendientes: number;
  /** El contador cierra; reabrir es de la administración. */
  puedeReabrir?: boolean;
  /**
   * Avisa cuando se abre o se cierra el segundo paso: mientras se escribe el
   * motivo de reabrir, el naranja es «Reabrir …» y «Todo el mes» pasa a
   * secundario (`AccionesDelMes`). Eran dos botones naranjas a la vez.
   */
  alCambiarPaso?: (confirmando: boolean) => void;
}) {
  const [estado, accion, pendiente] = useActionState<EstadoDelCierre, FormData>(cerrarElMes, {});
  const [confirmando, setConfirmando] = useState(false);
  const motivo = useRef<HTMLInputElement>(null);
  const confirmar = useRef<HTMLButtonElement>(null);

  // Al terminar bien, vuelve al botón de siempre (el estado se ajusta en el
  // render, no en un efecto).
  const [visto, setVisto] = useState(estado);
  if (estado !== visto) {
    setVisto(estado);
    if (!estado.error) setConfirmando(false);
  }
  // El segundo paso recibe el foco: el motivo al reabrir, el botón que
  // confirma al cerrar (con el teclado, Enter y Enter).
  useEffect(() => {
    alCambiarPaso?.(confirmando);
  }, [confirmando, alCambiarPaso]);
  useEffect(() => {
    if (!confirmando) return;
    if (cerrado) motivo.current?.focus();
    else confirmar.current?.focus();
  }, [confirmando, cerrado]);

  if (!cerrado && !terminado) return null;

  return (
    // Reabriendo, el formulario toma su propio renglón y los dos botones van
    // juntos: en la cabecera, «Volver» quedaba solo en un tercer renglón,
    // lejos de «Reabrir …» (recorrido del 29/12/2026).
    <form
      action={accion}
      className={`flex flex-wrap items-center gap-2 ${confirmando && cerrado ? "w-full" : ""}`}
      aria-busy={pendiente}
    >
      <input type="hidden" name="periodo" value={periodo} />
      <input type="hidden" name="cerrado" value={cerrado ? "no" : "si"} />
      {cerrado && (
        <span className="estado-ok inline-flex h-11 items-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-3.5 text-base font-medium text-[var(--estado-tinta)]">
          <Lock className="h-4 w-4" aria-hidden />
          Cerrado{cuando ? ` · ${cuando}` : ""}
        </span>
      )}
      {cerrado && !puedeReabrir ? null : !confirmando ? (
        <button
          type="button"
          onClick={() => setConfirmando(true)}
          className={boton({ tono: cerrado ? "secundario" : "principal", tamano: "grande" })}
        >
          {cerrado ? <LockOpen className="h-4 w-4" aria-hidden /> : <Lock className="h-4 w-4" aria-hidden />}
          {cerrado ? "Reabrir" : `Cerrar ${nombre}`}
        </button>
      ) : (
        <>
          {cerrado && (
            <label className="min-w-0 flex-1 basis-56">
              <span className="sr-only">Por qué se reabre {nombre}</span>
              <input
                ref={motivo}
                name="motivo"
                required
                maxLength={300}
                placeholder="Por qué se reabre"
                // Es el único dato: Enter reabre, no pasa al botón.
                data-enter="enviar"
                className="h-11 w-full rounded-lg bg-hundida px-3 text-base"
              />
            </label>
          )}
          <span className="flex flex-wrap items-center gap-2">
            <button
              ref={confirmar}
              type="submit"
              disabled={pendiente}
              className={boton({ tamano: "grande" })}
            >
              {pendiente ? (
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden />
              ) : cerrado ? (
                <LockOpen className="h-4 w-4" aria-hidden />
              ) : (
                <Lock className="h-4 w-4" aria-hidden />
              )}
              {pendiente
                ? cerrado
                  ? `Reabriendo ${nombre}…`
                  : `Cerrando ${nombre}…`
                : cerrado
                  ? `Reabrir ${nombre}`
                  : pendientes > 0
                    ? `Cerrar con ${pendientes === 1 ? "1 aviso" : `${pendientes} avisos`}`
                    : `Cerrar ${nombre}`}
            </button>
            <button
              type="button"
              onClick={() => setConfirmando(false)}
              disabled={pendiente}
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              Volver
            </button>
          </span>
        </>
      )}
      {estado.error && (
        <p role="alert" className="estado-problema w-full text-base text-[var(--estado-tinta)]">
          {estado.error}
        </p>
      )}
    </form>
  );
}
