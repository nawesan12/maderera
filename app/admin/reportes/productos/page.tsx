import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, PackageCheck, TrendingUp } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { productosQueSeMueven } from "@/lib/dal/admin/crecer";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { fechaCorta, formatearMonto, plural } from "@/lib/formato";
import { OfertaDelPrecio } from "@/app/admin/precios/oferta";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Lo que se vende y lo quieto" };

// Las cantidades con coma, como en Stock.
const cantidad = (n: number) => n.toLocaleString("es-AR", { maximumFractionDigits: 2 });

/**
 * ¿Qué no se mueve? (casos de la dueña, 46).
 *
 * Arriba lo que más plata trajo en los últimos 90 días —el mismo número que
 * Reportes «Por producto» con ese período—; abajo lo que tiene stock y no se
 * vendió en esos 90 días, de la plata más grande parada a la más chica, con
 * la oferta a un toque. Por sucursal: lo que en una se vende puede estar
 * quieto en la otra.
 */
export default async function ProductosQueSeMuevenPage({
  searchParams,
}: {
  searchParams: Promise<{ sucursal?: string }>;
}) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/reportes/productos", usuario.staffRole)) notFound();
  const params = await searchParams;
  const sucursales = await listarSucursalesPublicas();
  const sucursal = sucursales.find((s) => s.id === params.sucursal);
  const datos = await productosQueSeMueven(sucursal?.id);
  const tope = Math.max(...datos.masVendidos.map((p) => p.total), 1);
  const enReportes = `/admin/reportes?periodo=trimestre&corte=producto${sucursal ? `&sucursal=${sucursal.id}` : ""}`;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/reportes"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a reportes
      </Link>

      <EncabezadoPanel
        titulo="Lo que se vende y lo quieto"
        resumen={`Últimos 90 días${sucursal ? ` · ${sucursal.nombre}` : ""}`}
      />

      {sucursales.length > 1 && (
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Sucursal">
          {[{ id: "", nombre: "Las dos" }, ...sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))].map((s) => {
            const actual = (sucursal?.id ?? "") === s.id;
            return (
              <Link
                key={s.id || "todas"}
                href={s.id ? `/admin/reportes/productos?sucursal=${s.id}` : "/admin/reportes/productos"}
                aria-current={actual ? "page" : undefined}
                className={`inline-flex min-h-11 items-center whitespace-nowrap rounded-lg px-4 text-base font-medium transition-colors ${
                  actual ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                {s.nombre}
              </Link>
            );
          })}
        </div>
      )}

      <section className="tarjeta p-5" aria-labelledby="mas-vendido">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h2 id="mas-vendido" className="flex items-center gap-2 text-lg font-semibold">
            <TrendingUp className="h-5 w-5 text-texto-3" aria-hidden="true" />
            Lo más vendido
          </h2>
          <Link href={enReportes} className="inline-flex min-h-11 items-center text-base font-medium underline-offset-2 hover:underline">
            Ver todo en Reportes
          </Link>
        </div>
        {datos.masVendidos.length === 0 ? (
          <p className="mt-3 text-base text-muted-foreground">Sin ventas en los últimos 90 días.</p>
        ) : (
          <ol className="mt-3 space-y-3">
            {datos.masVendidos.map((p, i) => (
              <li
                key={p.variantId}
                className="grid grid-cols-[1.75rem_minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-1 sm:grid-cols-[1.75rem_minmax(0,18rem)_minmax(0,1fr)_auto] sm:items-center"
              >
                <span className="tabular text-right text-base text-texto-3">{i + 1}</span>
                <span className="min-w-0">
                  {p.productId ? (
                    <Link href={`/admin/productos/${p.productId}`} className="text-base font-medium hover:text-brand-orange">
                      {p.producto}
                    </Link>
                  ) : (
                    <span className="text-base font-medium">{p.producto}</span>
                  )}
                  <span className="block text-sm text-muted-foreground">
                    {[p.medida, `${cantidad(p.unidades)} u.`].filter(Boolean).join(" · ")}
                  </span>
                </span>
                {/* La barra en su propio carril: el ojo ve quién se lleva la plata
                    sin leer números. */}
                <span
                  className="col-span-2 col-start-2 row-start-2 h-2.5 overflow-hidden rounded-full bg-hundida sm:col-span-1 sm:col-start-3 sm:row-start-1"
                  aria-hidden="true"
                >
                  <span className="block h-full rounded-full bg-brand-orange/70" style={{ width: `${Math.max((p.total / tope) * 100, 1)}%` }} />
                </span>
                <span className="tabular col-start-3 row-start-1 text-right text-base font-semibold sm:col-start-4">
                  {formatearMonto(p.total)}
                </span>
              </li>
            ))}
          </ol>
        )}
      </section>

      <section aria-labelledby="quieto" className="space-y-3">
        <div className="tarjeta p-5">
          <h2 id="quieto" className="text-lg font-semibold">
            Quieto hace más de 90 días
          </h2>
          <p className="tabular mt-1 text-3xl font-bold">{formatearMonto(Math.round(datos.valorQuieto))}</p>
          <p className="text-base text-muted-foreground">
            parados en {plural(datos.cantidadQuietos, "medida", "medidas")}, al costo
            {datos.quietosSinCosto > 0 && (
              <span className="estado-problema font-medium text-[var(--estado-tinta)]">
                {" "}
                · {plural(datos.quietosSinCosto, "sin costo", "sin costo")}
              </span>
            )}
          </p>
        </div>

        {datos.quietos.length === 0 ? (
          <Vacio icono={PackageCheck} titulo="Todo lo que tiene stock se vendió en los últimos 90 días" />
        ) : (
          <ul className="tarjeta divide-y divide-linea overflow-hidden">
            {datos.quietos.map((q) => (
              <li key={q.variantId} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
                <div className="min-w-0 flex-1 basis-56">
                  <Link href={`/admin/productos/${q.productId}`} className="text-base font-medium hover:text-brand-orange">
                    {q.producto}
                  </Link>
                  <span className="text-base text-muted-foreground"> · {q.medida}</span>
                  <p className="text-sm text-muted-foreground">
                    {cantidad(q.stock)} en stock ·{" "}
                    {q.ultimaVenta ? `última venta ${fechaCorta.format(new Date(q.ultimaVenta))}` : "nunca se vendió"}
                  </p>
                </div>
                {q.sinCosto ? (
                  <p className="estado-problema text-right text-base font-medium text-[var(--estado-tinta)]">sin costo</p>
                ) : (
                  <p className="tabular text-right text-lg font-semibold">{formatearMonto(Math.round(q.valor))}</p>
                )}
                {datos.listaGeneral && (
                  <div className="flex w-full justify-end sm:w-auto">
                    <OfertaDelPrecio
                      grande
                      variantId={q.variantId}
                      priceListId={datos.listaGeneral}
                      producto={`${q.producto} ${q.medida}`}
                      precio={q.precio}
                      precioAnterior={q.precioAnterior}
                      ofertaHasta={q.ofertaHasta}
                    />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
        {datos.cantidadQuietos > datos.quietos.length && (
          <p className="text-base text-muted-foreground">
            {datos.quietos.length} de {datos.cantidadQuietos}, de la plata más grande a la más chica.
          </p>
        )}
      </section>
    </div>
  );
}
