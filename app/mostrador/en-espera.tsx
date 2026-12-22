"use client";

import { Hourglass } from "lucide-react";
import { formatearMonto } from "@/lib/formato";
import type { VentaEnEspera } from "@/lib/mostrador/ventas-en-espera";

function hace(at: number): string {
  const min = Math.max(0, Math.round((Date.now() - at) / 60000));
  if (min < 1) return "recién";
  if (min < 60) return `hace ${min} min`;
  const h = Math.floor(min / 60);
  return `hace ${h} h`;
}

/**
 * Las ventas apartadas (Alt + E), arriba de la venta: un botón por cada una,
 * con a nombre de quién y cuánto, que es lo que se le pregunta al que vuelve
 * del auto. Tocarla la retoma; si hay otra cargada, esa pasa a esperar.
 */
export function EnEspera<T>({ ventas, onRetomar }: { ventas: VentaEnEspera<T>[]; onRetomar: (id: string) => void }) {
  return (
    <div role="group" aria-label="Ventas en espera" className="flex flex-wrap items-center gap-2">
      <span className="inline-flex items-center gap-1.5 text-sm font-semibold uppercase tracking-wide text-muted-foreground">
        <Hourglass className="h-4 w-4" aria-hidden="true" />
        En espera
      </span>
      {ventas.map((v) => (
        <button
          key={v.id}
          type="button"
          onClick={() => onRetomar(v.id)}
          title="Retomar esta venta"
          className="estado-espera inline-flex min-h-11 items-center gap-2 rounded-xl bg-[var(--estado-fondo)] px-3.5 text-base font-medium text-[var(--estado-tinta)] transition-colors hover:brightness-95"
        >
          <span className="max-w-[16rem] truncate">{v.nombre}</span>
          <span className="tabular font-semibold">{formatearMonto(v.total)}</span>
          <span className="text-sm opacity-80">{hace(v.at)}</span>
        </button>
      ))}
    </div>
  );
}
