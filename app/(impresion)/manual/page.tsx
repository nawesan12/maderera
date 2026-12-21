import type { Metadata } from "next";
import { Suspense } from "react";
import { notFound } from "next/navigation";
import { AlertTriangle } from "lucide-react";
import { getSession } from "@/lib/dal/session";
import { manualPara } from "@/lib/manual";
import { NOMBRE_DEL_PUESTO } from "@/lib/manual-puestos";
import { Logotipo } from "@/components/marca";
import { ICONO_DE_SECCION, TextoDelPaso } from "@/components/manual/piezas";
import { BotonImprimir } from "@/components/impresion/boton-imprimir";

export const metadata: Metadata = {
  title: "Manual de uso",
  robots: { index: false, follow: false },
};

/**
 * El manual entero, para imprimir o guardar en PDF: tapa, índice y una
 * pregunta por hoja, con el mismo número que en el índice. Sale de los mismos
 * archivos que /admin/ayuda.
 */
export default function ManualImpresoPage({ searchParams }: { searchParams: Promise<{ puesto?: string }> }) {
  return (
    <Suspense fallback={<p className="p-8 text-base text-muted-foreground">Preparando el manual…</p>}>
      <Contenido searchParams={searchParams} />
    </Suspense>
  );
}

const PUESTOS = ["vendedor", "deposito", "aserradero", "contador"] as const;

async function Contenido({ searchParams }: { searchParams: Promise<{ puesto?: string }> }) {
  const sesion = await getSession();
  if (!sesion || sesion.role !== "staff") notFound();
  // El de un puesto (?puesto=vendedor), para dárselo a cada uno; sin puesto,
  // el entero. Quien no es admin imprime el suyo.
  const { puesto: pedido } = await searchParams;
  const puesto =
    sesion.staffRole !== "admin" ? sesion.staffRole : PUESTOS.find((p) => p === pedido) ?? null;
  const secciones = await manualPara(puesto);

  return (
    <div className="manual-impreso min-h-screen bg-white text-[#1c1a17]">
      <style>{`
        .manual-impreso { font-size: 15pt; }
        .manual-impreso .hoja { max-width: 190mm; margin: 0 auto; padding: 14mm 0; }
        .manual-impreso .pregunta { break-before: page; }
        .manual-impreso .paso { break-inside: avoid; }
        .manual-impreso .paso img { max-height: 105mm; width: auto; max-width: 100%; }
        @page { size: A4; margin: 14mm 16mm; }
        @media print {
          .manual-impreso .hoja { padding: 0; }
          .manual-impreso .no-imprimir { display: none; }
        }
      `}</style>

      <div className="no-imprimir sticky top-0 z-10 flex justify-end border-b bg-white/95 px-6 py-3">
        <BotonImprimir />
      </div>

      <section className="hoja flex min-h-[250mm] flex-col justify-between">
        <Logotipo className="h-16 w-auto text-[#505052]" />
        <div>
          <h1 className="text-[44pt] font-bold leading-none tracking-tight">Manual de uso</h1>
          <p className="mt-4 text-[18pt] text-[#5c564f]">
            {puesto ? NOMBRE_DEL_PUESTO[puesto] : "Cómo hacer cada cosa en el panel, paso a paso."}
          </p>
        </div>
        <p className="text-[12pt] text-[#5c564f]">
          {new Date().toLocaleDateString("es-AR", { month: "long", year: "numeric" })}
        </p>
      </section>

      <section className="hoja pregunta">
        <h2 className="mb-6 text-[26pt] font-bold">Índice</h2>
        <ol className="grid grid-cols-2 gap-x-10 gap-y-6">
          {secciones.map((s, i) => (
            <li key={s.slug} className="break-inside-avoid">
              <h3 className="text-[14pt] font-bold">
                {i + 1}. {s.titulo}
              </h3>
              <ol className="mt-1 space-y-0.5 text-[11pt] text-[#3d3934]">
                {s.paginas.map((p, j) => (
                  <li key={p.slug}>
                    <span className="tabular-nums text-[#8a8177]">
                      {i + 1}.{j + 1}
                    </span>{" "}
                    {p.pregunta}
                  </li>
                ))}
              </ol>
            </li>
          ))}
        </ol>
      </section>

      {secciones.map((s, i) => {
        const Icono = ICONO_DE_SECCION[s.slug];
        return s.paginas.map((p, j) => (
          <section key={p.slug} className="hoja pregunta">
            <p className="flex items-center gap-2 text-[12pt] font-semibold uppercase tracking-wide text-[#b4520f]">
              {Icono && <Icono className="h-5 w-5" aria-hidden />}
              {i + 1}.{j + 1} · {s.titulo}
            </p>
            <h2 className="mt-2 text-[26pt] font-bold leading-tight">{p.pregunta}</h2>
            {p.tipo === "pantalla" && (
              <div className="mt-4 space-y-4">
                {p.descripcion && <p className="text-[16pt] leading-snug">{p.descripcion}</p>}
                {p.imagen && (
                  // eslint-disable-next-line @next/next/no-img-element -- captura fija para imprimir
                  <img src={p.imagen} alt="" className="max-h-[120mm] rounded-lg border border-[#d9d4cc]" />
                )}
                <ul className="space-y-2">
                  {p.partes.map((parte, k) => (
                    <li key={k} className="paso leading-snug">
                      • <TextoDelPaso texto={parte} />
                    </li>
                  ))}
                </ul>
              </div>
            )}
            <ol className="mt-6 space-y-6">
              {p.pasos.map((paso, k) => (
                <li key={k} className="paso space-y-3">
                  <div className="flex items-start gap-3">
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#e8620f] text-[14pt] font-bold text-white">
                      {k + 1}
                    </span>
                    <p className="pt-0.5 leading-snug">
                      <TextoDelPaso texto={paso.texto} />
                    </p>
                  </div>
                  {paso.imagen && (
                    // eslint-disable-next-line @next/next/no-img-element -- captura fija para imprimir
                    <img src={paso.imagen} alt="" className="ml-12 h-auto rounded-lg border border-[#d9d4cc]" style={{ maxWidth: "calc(100% - 3rem)" }} />
                  )}
                </li>
              ))}
            </ol>
            {p.ojo && (
              <p className="paso mt-6 flex items-start gap-3 rounded-lg border-2 border-[#e8a33d] bg-[#fdf3e1] px-4 py-3">
                <AlertTriangle className="mt-1 h-5 w-5 shrink-0 text-[#a8640a]" aria-hidden />
                <span>
                  <TextoDelPaso texto={p.ojo} />
                </span>
              </p>
            )}
          </section>
        ));
      })}
    </div>
  );
}
