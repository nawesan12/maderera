import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ShieldCheck } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { perdidasDelAnio } from "@/lib/dal/admin/perdidas";
import { listarSucursales } from "@/lib/dal/admin/inventory";
import { fechaCorta, formatearMonto, hoyEnArgentina, plural } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Roturas y robos" };

const MESES = ["ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"];

/**
 * «¿Cuánto perdimos este año en roturas y robos?» (casos, quinta tanda, 95 y
 * 96).
 *
 * Cada baja a mano de Stock —rotura, robo, faltante, lo que faltó al contar o
 * en el inventario— ya quedaba en el libro con el costo del día. Acá se suma
 * al costo: por motivo, mes a mes y renglón por renglón, de este año o del
 * pasado y por sucursal. Lo que sobró al contar no compensa: se mira lo que se
 * fue.
 */
export default async function PerdidasPage({
  searchParams,
}: {
  searchParams: Promise<{ anio?: string; sucursal?: string }>;
}) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/stock/perdidas", usuario.staffRole)) notFound();
  const params = await searchParams;
  const esteAnio = Number(hoyEnArgentina().slice(0, 4));
  const anio = Number(params.anio) === esteAnio - 1 ? esteAnio - 1 : esteAnio;
  const [sucursales, datos] = await Promise.all([listarSucursales(), perdidasDelAnio(anio, params.sucursal)]);
  const activas = sucursales.filter((s) => s.active);
  const sucursal = activas.find((s) => s.slug === params.sucursal)?.slug;
  const maximo = Math.max(1, ...datos.porMes.map((m) => m.valor));

  const enlace = (cambios: { anio?: number; sucursal?: string | null }) => {
    const q = new URLSearchParams();
    const a = cambios.anio ?? anio;
    const s = cambios.sucursal === undefined ? sucursal : cambios.sucursal;
    if (a !== esteAnio) q.set("anio", String(a));
    if (s) q.set("sucursal", s);
    const t = q.toString();
    return `/admin/stock/perdidas${t ? `?${t}` : ""}`;
  };
  const chip = (activo: boolean) =>
    `inline-flex min-h-11 items-center whitespace-nowrap rounded-lg px-4 text-base font-medium transition-colors ${
      activo ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
    }`;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/stock"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a stock
      </Link>

      <EncabezadoPanel titulo="Roturas y robos" />

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Año">
        {[esteAnio, esteAnio - 1].map((a) => (
          <Link key={a} href={enlace({ anio: a })} aria-current={a === anio ? "page" : undefined} className={chip(a === anio)}>
            {a}
          </Link>
        ))}
        <span className="mx-1 hidden w-px self-stretch bg-border sm:block" aria-hidden="true" />
        <Link href={enlace({ sucursal: null })} aria-current={!sucursal ? "page" : undefined} className={chip(!sucursal)}>
          Las dos
        </Link>
        {activas.map((s) => (
          <Link key={s.slug} href={enlace({ sucursal: s.slug })} aria-current={sucursal === s.slug ? "page" : undefined} className={chip(sucursal === s.slug)}>
            {s.name}
          </Link>
        ))}
      </div>

      {datos.renglones.length === 0 ? (
        <Vacio icono={ShieldCheck} titulo={`Sin roturas, robos ni faltantes en ${anio}`} />
      ) : (
        <>
          <section className="grid gap-3 sm:grid-cols-3">
            <article className="tarjeta p-4 sm:col-span-3 lg:col-span-1">
              <p className="text-sm text-muted-foreground">Se perdió en {anio}, al costo</p>
              <p className="tabular mt-0.5 text-3xl font-bold text-saldo-debe">{formatearMonto(datos.total)}</p>
              {datos.sinCosto > 0 && (
                <p className="mt-1 text-base text-muted-foreground">
                  y {plural(datos.sinCosto, "baja sin costo cargado", "bajas sin costo cargado")}
                </p>
              )}
            </article>
            <ul className="grid gap-3 sm:col-span-3 sm:grid-cols-3 lg:col-span-2">
              {datos.porMotivo.map((m) => (
                <li key={m.motivo} className="tarjeta p-4">
                  <p className="text-base font-medium">{m.motivo}</p>
                  <p className="tabular mt-0.5 text-2xl font-bold">{formatearMonto(m.valor)}</p>
                  <p className="text-sm text-muted-foreground">{plural(m.renglones, "vez", "veces")}</p>
                </li>
              ))}
            </ul>
          </section>

          <section className="tarjeta p-5">
            <h2 className="text-base font-semibold">Mes a mes</h2>
            <ol className="mt-3 grid grid-cols-12 items-end gap-1" style={{ height: "8rem" }}>
              {datos.porMes.map((m, i) => (
                <li key={m.mes} className="flex h-full flex-col items-center justify-end gap-1">
                  <span
                    className="w-full rounded-t bg-saldo-debe/70"
                    style={{ height: `${Math.round((m.valor / maximo) * 100)}%`, minHeight: m.valor > 0 ? 3 : 0 }}
                    title={`${MESES[i]}: ${formatearMonto(m.valor)}`}
                  />
                  <span className="text-xs text-muted-foreground">{MESES[i]}</span>
                </li>
              ))}
            </ol>
          </section>

          <section>
            <h2 className="mb-2 text-base font-semibold">Una por una</h2>
            <ul className="tarjeta divide-y divide-border/60 overflow-hidden">
              {datos.renglones.map((r) => (
                <li key={r.id} className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-4 py-3">
                  <div className="min-w-0 flex-1 basis-56">
                    <p className="text-base font-medium">
                      {r.producto}
                      {r.medida && <span className="text-muted-foreground"> · {r.medida}</span>}
                    </p>
                    <p className="text-sm text-muted-foreground">
                      {fechaCorta.format(r.fecha)} · {r.motivo} · {r.sucursal}
                      {r.quien && ` · ${r.quien}`}
                      {r.detalle && ` · ${r.detalle}`}
                    </p>
                  </div>
                  <p className="tabular text-base">
                    {formatearCantidad(r.cantidad)}
                    <span className="ml-3 font-semibold">{r.valor === null ? "sin costo" : formatearMonto(r.valor)}</span>
                  </p>
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </div>
  );
}
