"use client";

import { startTransition, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Ban } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { comoPregunta } from "@/lib/confirmacion";

/**
 * Anular un pago o una factura de compra: un botón que abre la confirmación
 * con el motivo.
 *
 * Es el diálogo de components/admin/confirmar.tsx —el título pregunta
 * nombrando la cosa con su monto, el detalle dice qué no tiene vuelta—, con
 * el motivo adentro: queda en la bitácora y en la ficha.
 *
 * Antes la anulación del pago vivía en un desplegable metido en la celda de
 * la fecha del listado, con tres renglones de explicación: se abría sin
 * querer al leer la tabla y no decía de cuánto era el pago.
 */
export function AnularConMotivo({
  titulo,
  detalle,
  boton = "Anular",
  compacto = false,
  confirmar,
  anular,
  alTerminar,
}: {
  /** Solo el ícono, para un renglón de un listado: el título es su rótulo. */
  compacto?: boolean;
  /** «Anular el pago de $ 120.000 a Maderas del Sur». */
  titulo: string;
  detalle: string;
  boton?: string;
  confirmar: string;
  anular: (motivo: string) => Promise<{ error?: string; ok?: string }>;
  alTerminar?: (ok: string) => void;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [motivo, setMotivo] = useState("");
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();

  return (
    <>
      {compacto ? (
        <button
          type="button"
          onClick={() => setAbierto(true)}
          aria-label={titulo}
          title={boton}
          className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-xl text-muted-foreground hover:bg-hundida hover:text-saldo-debe"
        >
          <Ban className="h-4 w-4" aria-hidden="true" />
        </button>
      ) : (
        <button
          type="button"
          onClick={() => setAbierto(true)}
          className="tarjeta-hundida inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-medium text-saldo-debe"
        >
          <Ban className="h-4 w-4" aria-hidden="true" />
          {boton}
        </button>
      )}

      <Confirmar
        abierto={abierto}
        alCerrar={() => setAbierto(false)}
        titulo={comoPregunta(titulo)}
        detalle={detalle}
        confirmar={confirmar}
        irreversible
        pendiente={enCurso}
        deshabilitado={motivo.trim() === ""}
        error={error}
        alConfirmar={() =>
          empezar(async () => {
            const r = await anular(motivo);
            if (r.error) {
              setError(r.error);
              return;
            }
            // En la misma transición que la página revalidada: el diálogo se
            // cerraba antes y en el teléfono la ficha seguía «En cola» un par
            // de segundos (mes 23).
            startTransition(() => {
              setAbierto(false);
              setMotivo("");
              router.refresh();
              alTerminar?.(r.ok ?? "");
            });
          })
        }
      >
        <label className="block">
          <span className="text-base font-medium">Motivo</span>
          <input
            value={motivo}
            onChange={(e) => setMotivo(e.target.value)}
            autoFocus
            className="mt-1 h-11 w-full rounded-lg border border-linea bg-card px-3 text-base"
          />
        </label>
      </Confirmar>
    </>
  );
}
