import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, Check, ChevronRight } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { fechaHora, plural } from "@/components/admin/formato";
import { diferenciasDelInventario, verInventario } from "@/lib/dal/admin/inventario";
import { unidadConcordada } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";
import { esUuid } from "@/lib/uuid";
import { CerrarInventario, SumarSector } from "./acciones";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Inventario" };

/**
 * Un inventario: los sectores, cada uno un botón grande que lleva a contarlo
 * en el teléfono, y abajo lo contado contra el galpón con «Ajustar el stock»
 * (casos, 57).
 */
export default async function InventarioDetallePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!esUuid(id)) notFound();
  const inv = await verInventario(id);
  if (!inv) notFound();
  const abierto = inv.estado === "abierto";
  const dif = abierto ? await diferenciasDelInventario(id) : null;
  const distintas = dif?.filas.filter((f) => f.diferencia !== 0) ?? [];
  const sectores = inv.sectores ?? [];
  const terminados = sectores.filter((s) => s.terminadoAt).length;
  const cant = (n: number, f: { unidad: string; producto: string; medida: string }) =>
    `${formatearCantidad(n)} ${unidadConcordada(n, f.unidad, `${f.producto} ${f.medida}`)}`;

  return (
    <div className="mx-auto max-w-3xl">
      <Link
        href="/admin/stock/inventario"
        className="mb-2 inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-4 w-4" aria-hidden="true" />
        Inventario
      </Link>
      <EncabezadoPanel
        titulo={`Inventario de ${inv.sucursal}`}
        resumen={
          abierto
            ? `${inv.numero} · ${terminados} de ${plural(sectores.length, "sector", "sectores")} contados`
            : inv.estado === "cerrado"
              ? `${inv.numero} · cerrado ${inv.cerradoAt ? fechaHora.format(inv.cerradoAt) : ""}${inv.cerradoPor ? ` por ${inv.cerradoPor}` : ""} · ${plural(inv.ajustes ?? 0, "medida ajustada", "medidas ajustadas")}`
              : `${inv.numero} · anulado, el stock quedó como estaba`
        }
      />

      <section aria-labelledby="sectores" className="mb-8">
        <h2 id="sectores" className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
          Sectores
        </h2>
        <ul className="grid gap-3 sm:grid-cols-2">
          {sectores.map((s) => {
            const contenido = (
              <>
                <span className="min-w-0 flex-1">
                  <span className="flex items-center gap-2 text-lg font-semibold">
                    {s.nombre}
                    {s.terminadoAt && <Check className="h-5 w-5 text-brand-green" aria-label="Terminado" />}
                  </span>
                  <span className="block text-base text-muted-foreground">
                    {s.medidas === 0 ? "Sin contar" : plural(s.medidas, "medida contada", "medidas contadas")}
                  </span>
                  {s.quienes.length > 0 && <span className="block truncate text-sm text-muted-foreground">{s.quienes.join(", ")}</span>}
                </span>
                {abierto && <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />}
              </>
            );
            return (
              <li key={s.id}>
                {abierto ? (
                  <Link
                    href={`/admin/stock/inventario/${inv.id}/${s.id}`}
                    className={`${s.terminadoAt ? "tarjeta" : "tarjeta-atencion"} flex min-h-20 items-center gap-3 rounded-xl px-5 py-4 transition-shadow hover:shadow-md`}
                  >
                    {contenido}
                  </Link>
                ) : (
                  <div className="tarjeta flex min-h-20 items-center gap-3 rounded-xl px-5 py-4">{contenido}</div>
                )}
              </li>
            );
          })}
        </ul>
        {abierto && <SumarSector id={inv.id} />}
      </section>

      {abierto && dif && (
        <section aria-labelledby="diferencias">
          <h2 id="diferencias" className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
            Lo contado contra el sistema
          </h2>
          <p className="mb-3 text-base">
            {plural(dif.contadas, "medida contada", "medidas contadas")} · {plural(distintas.length, "con diferencia", "con diferencia")}
            {dif.sinContar > 0 && <span className="text-muted-foreground"> · {dif.sinContar} con stock sin contar quedan como están</span>}
          </p>
          {distintas.length > 0 && (
            <ul className="tarjeta mb-4 divide-y overflow-hidden rounded-xl">
              {distintas.map((f) => (
                <li key={f.variantId} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
                  <span className="min-w-0 flex-[1_1_14rem]">
                    <span className="block text-base">
                      {f.producto} {f.medida}
                    </span>
                    <span className="block text-sm text-muted-foreground">{f.sectores}</span>
                  </span>
                  <span className="tabular text-right">
                    <span className="block text-sm text-muted-foreground">
                      {formatearCantidad(f.sistema)} → {formatearCantidad(f.contado)}
                    </span>
                    <span className={`block text-lg font-semibold ${f.diferencia < 0 ? "text-saldo-debe" : "text-saldo-favor"}`}>
                      {f.diferencia > 0 ? "+" : "−"}
                      {cant(Math.abs(f.diferencia), f)}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          )}
          <CerrarInventario
            id={inv.id}
            numero={inv.numero}
            diferencias={distintas.length}
            contadas={dif.contadas}
            faltanSectores={sectores.length - terminados}
          />
        </section>
      )}

      {inv.estado === "cerrado" && (
        <Link
          href="/admin/stock"
          className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium hover:bg-muted"
        >
          Ver el stock
        </Link>
      )}
    </div>
  );
}
