import Link from "next/link";
import { Check, ChevronRight, PlugZap } from "lucide-react";
import type { PuestaEnMarcha } from "@/lib/dal/admin/migracion";

/**
 * La guía para dejar el sistema listo (casos de la primera semana, 25): lo
 * que falta, en orden y numerado, arriba de todo; lo hecho, plegado. Cuando
 * está todo, no aparece. Lo que depende de otros (ARCA, Mercado Pago,
 * WhatsApp) no es un paso: lleva a Conexiones.
 */
export function ParaArrancar({ puesta }: { puesta: PuestaEnMarcha }) {
  if (puesta.faltan === 0) return null;
  const total = puesta.pasos.length;
  const listos = puesta.pasos.filter((p) => p.hecho);
  const faltan = puesta.pasos.filter((p) => !p.hecho);

  return (
    <section aria-labelledby="g-para-arrancar">
      <div className="mb-3.5 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="g-para-arrancar" className="flex items-center gap-2.5 text-[19px] font-bold tracking-tight">
          <span className="wood-divider w-8 shrink-0" aria-hidden="true" />
          Para arrancar
        </h2>
        <p className="tabular text-base text-texto-2">
          {listos.length} de {total} listos
        </p>
      </div>

      <div
        className="mb-4 h-2.5 overflow-hidden rounded-full bg-hundida"
        role="progressbar"
        aria-label="Pasos listos"
        aria-valuemin={0}
        aria-valuemax={total}
        aria-valuenow={listos.length}
      >
        <div className="h-full rounded-full bg-accion" style={{ width: `${(listos.length / total) * 100}%` }} />
      </div>

      <ol className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {faltan.map((p) => (
          <li key={p.clave}>
            <Link
              href={p.href}
              className="tarjeta group flex min-h-[88px] items-center gap-4 p-5 transition-colors hover:bg-hundida/60"
            >
              <span
                className="tabular flex h-9 w-9 shrink-0 items-center justify-center rounded-full border-2 border-acento-texto text-base font-bold text-acento-texto"
                aria-hidden="true"
              >
                {puesta.pasos.indexOf(p) + 1}
              </span>
              <span className="flex min-w-0 flex-col gap-1">
                <span className="text-lg font-semibold leading-tight group-hover:underline">{p.titulo}</span>
                <span className="text-base text-texto-2">{p.detalle}</span>
              </span>
              <ChevronRight
                className="ml-auto h-6 w-6 shrink-0 text-texto-3 transition-transform group-hover:translate-x-0.5 group-hover:text-acento-texto"
                aria-hidden="true"
              />
            </Link>
          </li>
        ))}
      </ol>

      <div className="mt-3 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        {listos.length > 0 && (
          <details className="group/listos">
            <summary className="inline-flex min-h-11 cursor-pointer items-center gap-2 text-base font-medium text-texto-2 hover:text-foreground">
              <Check className="h-5 w-5 text-acento-texto" aria-hidden="true" />
              Ya están listos: {listos.length}
            </summary>
            <ul className="mt-1 space-y-1.5 pl-7">
              {listos.map((p) => (
                <li key={p.clave}>
                  <Link href={p.href} className="text-base text-texto-2 underline-offset-4 hover:text-foreground hover:underline">
                    {p.titulo}
                  </Link>
                </li>
              ))}
            </ul>
          </details>
        )}
        <Link
          href="/admin/conexiones"
          className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-acento-texto underline-offset-4 hover:underline"
        >
          <PlugZap className="h-5 w-5" aria-hidden="true" />
          ARCA, Mercado Pago y WhatsApp: en Conexiones
        </Link>
      </div>
    </section>
  );
}
