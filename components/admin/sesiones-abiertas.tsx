"use client";

import { useState, useTransition } from "react";
import { Loader2, LogOut, Monitor, Smartphone, Tablet } from "lucide-react";
import { toast } from "sonner";
import { fechaHora } from "@/lib/formato";
import type { EstadoSesiones, SesionAbierta } from "@/app/admin/sesiones-actions";

function Icono({ dispositivo }: { dispositivo: string }) {
  const clase = "mt-0.5 h-6 w-6 shrink-0 text-texto-2";
  if (/iPad|tablet/.test(dispositivo)) return <Tablet className={clase} />;
  if (/iPhone|Android/.test(dispositivo)) return <Smartphone className={clase} />;
  return <Monitor className={clase} />;
}

/**
 * Dónde está abierta una cuenta (casos, 51: «perdí el celular»): el aparato,
 * la IP y cuándo se usó, con «Cerrar» en cada una y «Cerrar todas las demás».
 * La misma lista para la cuenta propia y para alguien del personal.
 */
export function SesionesAbiertas({
  sesiones,
  cerrar,
  cerrarTodas,
  todas = "Cerrar todas las demás",
  alCambiar,
}: {
  sesiones: SesionAbierta[];
  cerrar: (id: string) => Promise<EstadoSesiones>;
  cerrarTodas: () => Promise<EstadoSesiones>;
  todas?: string;
  /** Después de cerrar (la lista de Personal se vuelve a pedir). */
  alCambiar?: () => void;
}) {
  const [cerrando, empezar] = useTransition();
  const [cual, setCual] = useState<string | null>(null);
  const otras = sesiones.filter((s) => !s.actual).length;

  function hacer(id: string | null, fn: () => Promise<EstadoSesiones>) {
    setCual(id ?? "todas");
    empezar(async () => {
      const r = await fn();
      if (r.error) toast.error(r.error);
      else toast.success(r.ok ?? "Listo.");
      alCambiar?.();
      setCual(null);
    });
  }

  if (sesiones.length === 0) {
    return <p className="text-base text-texto-2">No tiene el panel abierto en ningún lado.</p>;
  }

  return (
    <div className="space-y-3">
      <ul className="tarjeta divide-y divide-linea-suave overflow-hidden">
        {sesiones.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-3.5">
            <Icono dispositivo={s.dispositivo} />
            <div className="min-w-0 flex-1 basis-48">
              <p className="flex flex-wrap items-center gap-2 text-base font-semibold">
                {s.dispositivo}
                {s.actual && (
                  <span className="estado-ok rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]">
                    Esta
                  </span>
                )}
              </p>
              {/* La IP («::1», «181.4.…») no le dice nada a la dueña: queda al
                  pasar el mouse, para quien la necesite (objeciones, 21/12). */}
              <p className="tabular text-sm text-texto-2" title={s.ip ? `IP ${s.ip}` : undefined}>
                Usada el {fechaHora.format(new Date(s.usada))}
              </p>
            </div>
            {!s.actual && (
              <button
                type="button"
                disabled={cerrando}
                onClick={() => hacer(s.id, () => cerrar(s.id))}
                className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-60"
              >
                {cerrando && cual === s.id ? <Loader2 className="h-5 w-5 animate-spin" /> : <LogOut className="h-5 w-5" />}
                Cerrar
              </button>
            )}
          </li>
        ))}
      </ul>
      {otras > 0 && (
        <button
          type="button"
          disabled={cerrando}
          onClick={() => hacer(null, cerrarTodas)}
          className="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg border px-4 text-base font-medium text-destructive transition-colors hover:bg-muted disabled:opacity-60 sm:w-auto"
        >
          {cerrando && cual === "todas" ? <Loader2 className="h-5 w-5 animate-spin" /> : <LogOut className="h-5 w-5" />}
          {todas}
        </button>
      )}
    </div>
  );
}
