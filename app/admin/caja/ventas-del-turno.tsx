"use client";

import { useState } from "react";
import Link from "next/link";
import { ChevronDown } from "lucide-react";
import { formatearImporte, hora } from "@/lib/formato";

export interface VentaDelTurno {
  id: string;
  numero: string;
  fecha: string | Date;
  medios: string[];
  total: number;
  anulada: boolean;
}

/**
 * Las ventas de un turno cerrado, para ir desde la diferencia a lo que se
 * cobró (casos de la dueña, 14).
 *
 * Los renglones se dibujan recién al abrir: la página trae 30 turnos de 40 a
 * 140 ventas cada uno, y armadas de entrada, dentro de un `<details>`
 * cerrado, eran 1.500 enlaces y 2,5 MB de página que nadie abría
 * (docs/recorrido-con-volumen.md). Lo que viaja son los datos, no el HTML.
 */
export function VentasDelTurnoPlegadas({
  ventas,
  medios,
}: {
  ventas: VentaDelTurno[];
  /** Cómo se lee cada medio («Cuenta corriente»). */
  medios: Record<string, string>;
}) {
  const [abierta, setAbierta] = useState(false);
  return (
    <details className="mt-2 border-t border-linea pt-2" onToggle={(e) => setAbierta(e.currentTarget.open)}>
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 text-base font-medium [&::-webkit-details-marker]:hidden">
        Ventas del turno · {ventas.length}
        <ChevronDown className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
      </summary>
      {abierta && (
        <ul className="space-y-0.5 text-sm">
          {ventas.map((v) => (
            <li key={v.id}>
              <Link
                href={`/admin/pedidos/${v.id}`}
                className={`flex min-h-11 items-center justify-between gap-3 rounded-md px-1 hover:bg-hundida/60 ${
                  v.anulada ? "text-muted-foreground line-through" : ""
                }`}
              >
                <span className="min-w-0 truncate">
                  {v.numero} · {hora.format(new Date(v.fecha))} · {v.medios.map((m) => medios[m] ?? m).join(" + ")}
                </span>
                <span className="tabular shrink-0">{formatearImporte(v.total)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </details>
  );
}
