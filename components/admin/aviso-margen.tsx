import Link from "next/link";
import { TrendingUp } from "lucide-react";
import { plural } from "@/components/admin/formato";

export type MargenJusto = "bajo-costo" | "poco-margen" | null | undefined;

/**
 * «Subió el costo» (casos de la dueña, 47): en la recepción confirmada y en
 * la factura de compra que la cubre, cuando lo que entró más caro dejó el
 * precio de lista bajo el costo o con poco margen. Lleva a Precios con ese
 * grupo ya elegido, donde se cambia el precio en el renglón.
 */
export function AvisoDeMargen({ renglones }: { renglones: { nombre: string; margen: MargenJusto }[] }) {
  const justos = renglones.filter((r) => r.margen === "bajo-costo" || r.margen === "poco-margen");
  if (justos.length === 0) return null;
  const bajo = justos.filter((r) => r.margen === "bajo-costo").length;
  const estado = bajo > 0 ? "bajo-costo" : "poco-margen";
  const nombres = [...new Set(justos.map((r) => r.nombre))];
  return (
    <section
      className={`${bajo > 0 ? "estado-problema" : "estado-espera"} rounded-xl bg-[var(--estado-fondo)] p-4 text-[var(--estado-tinta)]`}
      aria-label="Subió el costo"
    >
      <p className="flex items-start gap-2 text-base font-semibold">
        <TrendingUp className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
        <span>
          Subió el costo:{" "}
          {bajo > 0
            ? `${plural(bajo, "medida quedó", "medidas quedaron")} bajo el costo`
            : `${plural(justos.length, "medida quedó", "medidas quedaron")} con poco margen`}
        </span>
      </p>
      <p className="mt-1 text-base [overflow-wrap:anywhere]">{nombres.slice(0, 4).join(" · ")}{nombres.length > 4 ? ` y ${nombres.length - 4} más` : ""}</p>
      <Link
        href={`/admin/precios?estado=${estado}`}
        className="boton-accion mt-3 inline-flex min-h-11 items-center justify-center rounded-lg px-4 text-base font-semibold"
      >
        Revisar precios
      </Link>
    </section>
  );
}
