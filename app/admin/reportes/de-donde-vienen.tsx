import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { formatearMonto } from "@/components/admin/formato";
import { ventasPorOrigen } from "@/lib/dal/admin/presencia";
import { degradar } from "@/lib/degradar";
import type { Periodo } from "@/lib/periodos";
import { etiquetaDeOrigen } from "@/lib/sitio/origenes";

/**
 * «De dónde vienen» (casos de la cuarta tanda, 63): por cada link con origen
 * (Instagram, un volante…), cuántos entraron y qué hicieron después en el
 * sitio —consultas, presupuestos, compras— en el período del reporte. «Sin
 * link» es lo que llegó directo. Solo el admin: mezcla los dos circuitos.
 */
export async function DeDondeVienen({ periodo }: { periodo: Periodo }) {
  const filas = await degradar("las ventas por origen", () => ventasPorOrigen(periodo), []);
  const conLink = filas.filter((f) => f.origen !== "directo");

  return (
    <section id="de-donde-vienen" className="tarjeta scroll-mt-24 overflow-hidden" aria-labelledby="titulo-de-donde">
      <div className="flex flex-wrap items-center justify-between gap-3 px-5 pt-5">
        <h2 id="titulo-de-donde" className="text-lg font-semibold">
          De dónde vienen
        </h2>
        <Link href="/admin/sitio#links" className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-acento-texto hover:underline">
          Armar un link para Instagram o una campaña
          <ArrowRight className="h-5 w-5" aria-hidden />
        </Link>
      </div>
      {conLink.length === 0 ? (
        <p className="px-5 pb-5 pt-2 text-base text-muted-foreground">
          En este período nadie entró desde un link de Instagram o de una campaña.
        </p>
      ) : (
        <div className="mt-3 overflow-x-auto">
          <table className="w-full text-base">
            <thead>
              <tr className="border-y border-linea text-left text-sm text-muted-foreground">
                <th className="px-5 py-2 font-medium">Origen</th>
                <th className="px-3 py-2 text-right font-medium">Visitas</th>
                <th className="px-3 py-2 text-right font-medium">Consultas</th>
                <th className="px-3 py-2 text-right font-medium">Presupuestos</th>
                <th className="px-3 py-2 text-right font-medium">Compras</th>
                <th className="px-5 py-2 text-right font-medium">Vendido</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-linea">
              {filas.map((f) => (
                <tr key={f.origen} className={f.origen === "directo" ? "text-muted-foreground" : undefined}>
                  <td className="px-5 py-3 font-medium">{etiquetaDeOrigen(f.origen)}</td>
                  <td className="tabular px-3 py-3 text-right">{f.origen === "directo" ? "—" : f.visitas.toLocaleString("es-AR")}</td>
                  <td className="tabular px-3 py-3 text-right">{f.consultas}</td>
                  <td className="tabular px-3 py-3 text-right">{f.presupuestos}</td>
                  <td className="tabular px-3 py-3 text-right">{f.pedidos}</td>
                  <td className="tabular px-5 py-3 text-right font-semibold">{formatearMonto(f.vendido)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
