"use client";

import { useActionState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { FileSpreadsheet, FileText, Loader2 } from "lucide-react";
import { pedirExportacion, type EstadoExportacion } from "./actions";

const inicial: EstadoExportacion = {};

/** Elegir Excel o CSV y pedirla. */
export function PedirExportacion({ armando }: { armando: boolean }) {
  const [estado, accion, pidiendo] = useActionState(pedirExportacion, inicial);
  const router = useRouter();
  // Mientras se arma, la lista se actualiza sola cada 5 segundos.
  useEffect(() => {
    if (!armando) return;
    const t = setInterval(() => router.refresh(), 5000);
    return () => clearInterval(t);
  }, [armando, router]);

  return (
    <form action={accion} className="tarjeta space-y-4 p-5">
      <fieldset className="grid gap-3 sm:grid-cols-2">
        <legend className="mb-2 text-lg font-bold">En qué formato</legend>
        {(
          [
            { valor: "xlsx", texto: "Excel", detalle: "Para abrir y mirar", icono: FileSpreadsheet },
            { valor: "csv", texto: "CSV", detalle: "Para llevar a otro sistema", icono: FileText },
          ] as const
        ).map((o) => (
          <label
            key={o.valor}
            className="flex min-h-16 cursor-pointer items-center gap-3 rounded-[12px] bg-hundida px-4 py-3 has-[:checked]:bg-card has-[:checked]:shadow-[inset_0_0_0_2px_var(--color-accion)]"
          >
            <input type="radio" name="formato" value={o.valor} defaultChecked={o.valor === "xlsx"} className="sr-only" />
            <o.icono className="h-6 w-6 shrink-0 text-texto-2" aria-hidden="true" />
            <span>
              <span className="block text-base font-semibold">{o.texto}</span>
              <span className="block text-sm text-muted-foreground">{o.detalle}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={pidiendo || armando}
          className="boton-accion inline-flex h-12 items-center gap-2 rounded-[10px] px-6 text-base font-semibold disabled:opacity-60"
        >
          {(pidiendo || armando) && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
          {armando ? "Armándose…" : "Pedir la exportación completa"}
        </button>
        {estado.error && (
          <p role="alert" className="text-base font-medium text-destructive">
            {estado.error}
          </p>
        )}
      </div>
    </form>
  );
}
