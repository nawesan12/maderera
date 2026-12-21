"use client";

import { useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Check, Loader2, Plus } from "lucide-react";
import { guardarRetazo } from "@/app/admin/retazos/actions";
import { medidaDeRetazo } from "@/lib/retazos";

/**
 * Los retales que quedan en la maderera, para guardarlos con un toque
 * (casos del equipo, 25): «Lo que sobra» decía «al stock» y no iban a
 * ningún lado. Cada uno dice si ya está guardado y con qué código, que se
 * escribe en el pedazo.
 */
export function RetazosDelCorte({
  corte,
  sobrantes,
  guardados,
}: {
  corte: string;
  /** Los recortes del plano que no son del cliente, en mm. */
  sobrantes: { largo: number; ancho: number }[];
  /** Los ya guardados de este corte. */
  guardados: { id: string; codigo: string; largo: number; ancho: number }[];
}) {
  // Cada guardado tacha un sobrante de la misma medida (dos iguales se
  // guardan de a uno).
  const libres = [...guardados];
  const filas = sobrantes.map((s) => {
    const l = Math.max(s.largo, s.ancho);
    const a = Math.min(s.largo, s.ancho);
    const i = libres.findIndex((g) => g.largo === l && g.ancho === a);
    const guardado = i >= 0 ? libres.splice(i, 1)[0] : null;
    return { largo: l, ancho: a, guardado };
  });
  if (filas.length === 0) return null;
  return (
    <div className="mt-3 space-y-2">
      <ul className="space-y-2">
        {filas.map((f, i) => (
          <Fila key={`${f.largo}-${f.ancho}-${i}`} corte={corte} {...f} />
        ))}
      </ul>
      <Link href="/admin/retazos" className="inline-flex min-h-11 items-center text-base font-medium text-acento-texto hover:underline">
        Ver todos los retazos
      </Link>
    </div>
  );
}

function Fila({
  corte,
  largo,
  ancho,
  guardado,
}: {
  corte: string;
  largo: number;
  ancho: number;
  guardado: { id: string; codigo: string } | null;
}) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-hundida px-3 py-2">
      <span className="tabular text-base font-medium">{medidaDeRetazo(largo, ancho)}</span>
      {guardado ? (
        <span className="estado-ok inline-flex h-11 items-center gap-1.5 text-base font-medium text-[var(--estado-tinta)]">
          <Check className="h-5 w-5" aria-hidden="true" />
          Guardado <span className="codigo font-semibold">{guardado.codigo}</span>
          {/* La etiqueta para pegar en el pedazo (76). */}
          <a
            href={`/etiquetas-de-retazos?r=${guardado.id}&formato=rollo`}
            target="_blank"
            className="ml-1 inline-flex h-11 items-center rounded-lg px-2 text-base font-medium text-acento-texto hover:underline"
          >
            Etiqueta
          </a>
        </span>
      ) : (
        <button
          type="button"
          disabled={pendiente}
          onClick={() =>
            empezar(async () => {
              const r = await guardarRetazo({ corte, largo, ancho });
              if (r.error) toast.error(r.error, { id: `retal-${corte}` });
              else {
                toast.success(r.ok, { id: `retal-${corte}`, duration: 10_000, classNames: { title: "text-base" } });
                router.refresh();
              }
            })
          }
          className="inline-flex h-11 items-center gap-2 rounded-lg bg-card px-3.5 text-base font-medium shadow-[var(--sombra-hoja)] hover:bg-muted disabled:opacity-50"
        >
          {pendiente ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" /> : <Plus className="h-5 w-5" aria-hidden="true" />}
          Guardar como retazo
        </button>
      )}
    </li>
  );
}
