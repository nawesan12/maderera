import { Suspense } from "react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, Download } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { FiltroPeriodo } from "@/components/admin/filtro-periodo";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { compararSucursales } from "@/lib/dal/admin/crecer";
import { leerPeriodo, resolverPeriodo } from "@/lib/periodos";
import { formatearMonto, formatearPorcentaje } from "@/components/admin/formato";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Sucursales lado a lado" };

// Sin centavos: es para comparar, y el Excel lleva el número entero.
const pesos = (n: number) => formatearMonto(Math.round(n));
const cantidad = (n: number) => n.toLocaleString("es-AR", { maximumFractionDigits: 2 });

/**
 * Las dos sucursales lado a lado (casos de la dueña, 50).
 *
 * Arriba los números del período en columnas —lo vendido, las operaciones,
 * el ticket promedio y el margen—, con el que gana en negrita; abajo lo más
 * fuerte de cada una. Son las filas de Reportes «Por sucursal» con el mismo
 * período (lo prueba Go), y se bajan a Excel. Al contador, solo lo facturado
 * entero, como en Reportes.
 */
export default async function SucursalesLadoALadoPage({ searchParams }: { searchParams: Promise<{ periodo?: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/reportes/sucursales", usuario.staffRole)) notFound();
  const soloFacturado = usuario.staffRole === "contador";
  const params = await searchParams;
  const clave = leerPeriodo(params.periodo);
  const periodo = resolverPeriodo(clave);
  const { sucursales } = await compararSucursales(periodo);
  // En el teléfono el rótulo va en su propio renglón y los importes, uno al
  // lado del otro: con el rótulo como columna, «$ 30.548.297» se partía.
  const columnas = { "--cols": Math.max(sucursales.length, 1) } as React.CSSProperties;
  const grilla =
    "grid grid-cols-[repeat(var(--cols),minmax(0,1fr))] sm:grid-cols-[minmax(9rem,1fr)_repeat(var(--cols),minmax(0,1fr))]";
  const excel = `/admin/reportes/sucursales/exportar?formato=xlsx${params.periodo ? `&periodo=${params.periodo}` : ""}`;
  const hayVentas = sucursales.some((s) => s.operaciones !== 0 || Math.abs(s.total) >= 0.005);

  const filas: { etiqueta: string; valor: (s: (typeof sucursales)[number]) => number | null; texto: (n: number) => string }[] = [
    { etiqueta: "Vendido", valor: (s) => s.total, texto: pesos },
    { etiqueta: "Operaciones", valor: (s) => s.operaciones, texto: cantidad },
    { etiqueta: "Ticket promedio", valor: (s) => (s.operaciones > 0 ? s.ticket : null), texto: pesos },
    { etiqueta: "Margen", valor: (s) => s.margen ?? null, texto: pesos },
  ];
  const tope = Math.max(...sucursales.flatMap((s) => s.fuertes.map((f) => f.total)), 1);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/reportes?corte=sucursal"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a reportes
      </Link>

      <EncabezadoPanel titulo="Sucursales lado a lado">
        <a
          href={excel}
          title="Bajar en planilla de Excel"
          className="inline-flex h-11 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Download className="h-5 w-5" aria-hidden="true" />
          Excel
        </a>
      </EncabezadoPanel>

      {soloFacturado && <p className="text-base text-texto-2">Solo las ventas que salieron facturadas enteras.</p>}

      <Suspense fallback={null}>
        <FiltroPeriodo actual={clave} conDias />
      </Suspense>

      {!hayVentas ? (
        <div className="tarjeta-hundida rounded-xl px-4 py-6 text-center text-base">No hay ventas en este período</div>
      ) : (
        <>
          <section className="tarjeta overflow-hidden" aria-label="Los números de cada sucursal">
            <div role="table" className="text-base">
              <div role="row" className={`${grilla} border-b border-linea bg-muted/50`} style={columnas}>
                <span role="columnheader" className="hidden px-3 py-2.5 sm:block sm:px-5" />
                {sucursales.map((s) => (
                  <span key={s.id} role="columnheader" className="px-3 py-2.5 text-right font-semibold [overflow-wrap:anywhere] sm:px-5">
                    {s.nombre}
                  </span>
                ))}
              </div>
              {filas.map((f) => {
                const valores = sucursales.map(f.valor);
                const mayor = Math.max(...valores.map((v) => v ?? -Infinity));
                return (
                  <div key={f.etiqueta} role="row" className={`${grilla} border-b border-linea last:border-0`} style={columnas}>
                    <span role="rowheader" className="col-span-full px-3 pt-3 text-sm text-muted-foreground sm:col-span-1 sm:px-5 sm:py-3 sm:text-base">
                      {f.etiqueta}
                    </span>
                    {valores.map((v, i) => (
                      <span
                        key={sucursales[i].id}
                        role="cell"
                        className={`tabular whitespace-nowrap px-3 pb-3 pt-1 text-right sm:px-5 sm:py-3 ${
                          v !== null && v === mayor && sucursales.length > 1 ? "font-bold" : ""
                        } ${f.etiqueta === "Vendido" ? "text-lg sm:text-xl" : ""}`}
                      >
                        {v === null ? "—" : f.texto(v)}
                        {f.etiqueta === "Margen" && v !== null && sucursales[i].netoCosteado > 0 && (
                          <span className="block text-sm font-normal text-muted-foreground">
                            {formatearPorcentaje((v / sucursales[i].netoCosteado) * 100)}
                          </span>
                        )}
                      </span>
                    ))}
                  </div>
                );
              })}
              {/* Cuánto se lleva cada una del total, en una sola barra. */}
              <div role="row" className="px-3 py-4 sm:px-5">
                <div className="flex h-3 overflow-hidden rounded-full bg-hundida" aria-hidden="true">
                  {sucursales.map((s, i) => (
                    <span
                      key={s.id}
                      className={i % 2 === 0 ? "bg-brand-orange/80" : "bg-texto-3/60"}
                      style={{ width: `${Math.max(s.participa, 0)}%` }}
                    />
                  ))}
                </div>
                <p role="cell" className="mt-2 flex flex-wrap justify-between gap-x-4 text-base text-muted-foreground">
                  {sucursales.map((s, i) => (
                    <span key={s.id} className="inline-flex items-center gap-1.5">
                      <span
                        className={`inline-block h-2.5 w-2.5 rounded-full ${i % 2 === 0 ? "bg-brand-orange/80" : "bg-texto-3/60"}`}
                        aria-hidden="true"
                      />
                      {s.nombre} <span className="tabular font-medium text-foreground">{formatearPorcentaje(s.participa)}</span>
                    </span>
                  ))}
                </p>
              </div>
            </div>
          </section>

          <section aria-labelledby="fuertes" className="space-y-3">
            <h2 id="fuertes" className="text-lg font-semibold">
              Lo más fuerte de cada una
            </h2>
            <div className="grid gap-4 md:grid-cols-2">
              {sucursales.map((s) => (
                <article key={s.id} className="tarjeta p-5">
                  <h3 className="text-base font-semibold">{s.nombre}</h3>
                  {s.fuertes.length === 0 ? (
                    <p className="mt-2 text-base text-muted-foreground">Sin ventas de productos en el período.</p>
                  ) : (
                    <ol className="mt-3 space-y-3">
                      {s.fuertes.map((p, i) => (
                        <li key={p.variantId} className="grid grid-cols-[1.25rem_minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-1">
                          <span className="tabular text-right text-texto-3">{i + 1}</span>
                          <span className="min-w-0">
                            <span className="text-base font-medium">{p.producto}</span>
                            <span className="block text-sm text-muted-foreground">
                              {[p.medida, `${cantidad(p.unidades)} u.`].filter(Boolean).join(" · ")}
                            </span>
                          </span>
                          <span className="tabular text-right text-base font-semibold">{formatearMonto(p.total)}</span>
                          <span className="col-span-2 col-start-2 h-2 overflow-hidden rounded-full bg-hundida" aria-hidden="true">
                            <span
                              className="block h-full rounded-full bg-brand-orange/70"
                              style={{ width: `${Math.max((p.total / tope) * 100, 1)}%` }}
                            />
                          </span>
                        </li>
                      ))}
                    </ol>
                  )}
                </article>
              ))}
            </div>
          </section>
        </>
      )}
    </div>
  );
}
