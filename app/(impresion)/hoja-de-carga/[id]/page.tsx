import type { Metadata } from "next";
import { Suspense } from "react";
import { notFound } from "next/navigation";
import { getSession } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { giraDelViaje } from "@/lib/dal/admin/gira";
import { loQueLleva } from "@/lib/reparto/carga";
import { cantidadConUnidad } from "@/lib/formato";
import { moneda } from "@/components/admin/formato";
import { Logotipo } from "@/components/marca";
import { BotonImprimir } from "@/components/impresion/boton-imprimir";

export const metadata: Metadata = {
  title: "Planilla de carga",
  robots: { index: false, follow: false },
};

/**
 * La planilla de carga de la gira (casos de la cuarta tanda, 67): lo que
 * falta llevar de todas las paradas, sumado, con un casillero para tildar al
 * cargar, y abajo qué lleva cada parada. La abre quien entra a Reparto.
 */
export default function HojaDeCargaPage({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p className="p-8 text-base text-muted-foreground">Preparando la planilla…</p>}>
      <Contenido params={params} />
    </Suspense>
  );
}

async function Contenido({ params }: { params: Promise<{ id: string }> }) {
  const sesion = await getSession();
  if (!sesion || sesion.role !== "staff" || !puedeEntrar("/admin/reparto", sesion.staffRole)) notFound();
  const { id } = await params;
  const gira = await giraDelViaje(id);
  if (!gira) notFound();
  // Con el número de parada de la gira: la entregada no corre la cuenta.
  const activas = gira.paradas.flatMap((p, i) =>
    p.activa && p.activa.estado !== "entregado" ? [{ ...p.activa, parada: i + 1 }] : [],
  );
  const dia = new Date(`${gira.fecha}T00:00:00Z`).toLocaleDateString("es-AR", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  });

  return (
    <div className="hoja-de-carga min-h-screen bg-white text-[#1c1a17]">
      <style>{`
        .hoja-de-carga .hoja { max-width: 190mm; margin: 0 auto; padding: 12mm 0; }
        .hoja-de-carga tr, .hoja-de-carga .parada { break-inside: avoid; }
        @page { size: A4; margin: 12mm; }
        @media print { .hoja-de-carga .hoja { padding: 0; } .hoja-de-carga .no-imprimir { display: none; } }
      `}</style>
      <div className="no-imprimir sticky top-0 z-10 flex justify-end border-b bg-white/95 px-6 py-3">
        <BotonImprimir />
      </div>
      <div className="hoja space-y-6 px-4">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b-2 border-[#1c1a17] pb-4">
          <div>
            <Logotipo className="mb-3 h-10 w-auto text-[#505052]" />
            <h1 className="text-[26pt] font-bold leading-none">Planilla de carga</h1>
            <p className="mt-1 text-[14pt] first-letter:uppercase">{dia}</p>
          </div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-[12pt]">
            <dt className="text-[#6b6660]">Chofer</dt>
            <dd className="min-w-40 border-b border-[#bbb] font-semibold">{gira.chofer || " "}</dd>
            <dt className="text-[#6b6660]">Camión</dt>
            <dd className="border-b border-[#bbb] font-semibold">{gira.vehiculo || " "}</dd>
            <dt className="text-[#6b6660]">Paradas</dt>
            <dd className="font-semibold">{activas.length}</dd>
            {gira.aCobrar > 0 && (
              <>
                <dt className="text-[#6b6660]">A cobrar</dt>
                <dd className="font-semibold">{moneda.format(gira.aCobrar)}</dd>
              </>
            )}
          </dl>
        </header>

        {gira.carga.length === 0 ? (
          <p className="text-[14pt]">No queda nada para cargar.</p>
        ) : (
          <table className="w-full border-collapse text-[12pt]">
            <thead>
              <tr className="border-b-2 border-[#1c1a17] text-left">
                <th className="w-10 py-2" aria-label="Cargado" />
                <th className="py-2">Producto</th>
                {/* Con aire entre las dos: «1» y «10 m2» se leían «1 10 m2»
                    (revisión de lo impreso, 23/12/2026). */}
                <th className="py-2 pl-4 text-right">Paradas</th>
                <th className="py-2 pl-6 text-right">Total</th>
              </tr>
            </thead>
            <tbody>
              {gira.carga.map((r) => (
                <tr key={`${r.descripcion}-${r.unidad}`} className="border-b border-[#e0dcd5]">
                  <td className="py-2 text-[14pt]">☐</td>
                  <td className="py-2">{r.descripcion}</td>
                  <td className="py-2 pl-4 text-right tabular-nums">{r.paradas}</td>
                  <td className="whitespace-nowrap py-2 pl-6 text-right text-[13pt] font-bold tabular-nums">
                    {cantidadConUnidad(r.cantidad, r.unidad, r.descripcion)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        {activas.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-[15pt] font-bold">Qué baja en cada parada</h2>
            {activas.map((p) => (
              <div key={p.id} className="parada rounded-lg border border-[#d9d4cc] p-3 text-[11pt]">
                <p className="font-bold">
                  {p.parada}. {p.cliente} · {p.numero}
                </p>
                <p className="text-[#5c564f]">{p.direccionEntrega ?? "Sin dirección"}</p>
                <ul className="mt-1">
                  {loQueLleva(p).map((r, k) => (
                    <li key={k} className="flex justify-between gap-4">
                      <span>{r.descripcion}</span>
                      <span className="font-semibold tabular-nums">{cantidadConUnidad(r.pendiente, r.unidad, r.descripcion)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </section>
        )}
      </div>
    </div>
  );
}
