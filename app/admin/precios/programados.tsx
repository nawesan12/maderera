"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { CalendarClock, Check, TriangleAlert, X } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { cancelarAjusteProgramado } from "./actions";

export interface AjusteProgramadoFila {
  id: string;
  texto: string;
  /** «vie 1/1, 00:00», ya formateado en el servidor. */
  cuando: string;
  estado: "programado" | "aplicado" | "cancelado" | "fallido";
  resultado: string | null;
}

/**
 * Los ajustes de precios con fecha (casos, 56): los que esperan su día, con
 * «Cancelar», y lo que pasó con los últimos.
 */
export function AjustesProgramados({ filas }: { filas: AjusteProgramadoFila[] }) {
  const router = useRouter();
  const [cancelando, setCancelando] = useState<AjusteProgramadoFila | null>(null);
  const [pendiente, empezar] = useTransition();
  if (filas.length === 0) return null;

  return (
    <section aria-labelledby="programados" className="mb-5">
      <h2 id="programados" className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
        Ajustes con fecha
      </h2>
      <ul className="space-y-2">
        {filas.map((f) => (
          <li key={f.id} className="tarjeta flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl px-4 py-3">
            {f.estado === "programado" ? (
              <CalendarClock className="h-5 w-5 shrink-0 text-acento-texto" aria-hidden />
            ) : f.estado === "aplicado" ? (
              <Check className="h-5 w-5 shrink-0 text-brand-green" aria-hidden />
            ) : f.estado === "fallido" ? (
              <TriangleAlert className="h-5 w-5 shrink-0 text-destructive" aria-hidden />
            ) : (
              <X className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
            )}
            <div className="min-w-0 flex-[1_1_14rem]">
              <p className="text-base font-medium">{f.texto}</p>
              <p className="text-sm text-muted-foreground">
                {f.estado === "programado"
                  ? `Programado · entra el ${f.cuando}`
                  : f.estado === "aplicado"
                    ? `Entró el ${f.cuando}${f.resultado ? ` · ${f.resultado}` : ""}`
                    : f.estado === "fallido"
                      ? `No entró el ${f.cuando}: ${f.resultado ?? ""}`
                      : `Cancelado · era para el ${f.cuando}`}
              </p>
            </div>
            {f.estado === "programado" && (
              <button
                type="button"
                onClick={() => setCancelando(f)}
                className="inline-flex h-11 items-center justify-center rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
              >
                Cancelar
              </button>
            )}
          </li>
        ))}
      </ul>
      <Confirmar
        abierto={cancelando !== null}
        alCerrar={() => setCancelando(null)}
        titulo={cancelando ? `Cancelar «${cancelando.texto}»` : ""}
        detalle={cancelando ? `Era para el ${cancelando.cuando}. Los precios quedan como están.` : ""}
        confirmar="Cancelar el ajuste"
        cancelar="Volver"
        pendiente={pendiente}
        alConfirmar={() =>
          empezar(async () => {
            if (!cancelando) return;
            const r = await cancelarAjusteProgramado(cancelando.id);
            if (r.error) toast.error(r.error);
            else toast.success(r.ok ?? "Listo.");
            setCancelando(null);
            router.refresh();
          })
        }
      />
    </section>
  );
}
