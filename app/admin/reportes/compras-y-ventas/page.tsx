import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, PackageOpen, Search } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { nombreDelMes } from "@/lib/mes";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { compradoYVendido } from "@/lib/dal/admin/crecer";
import { cantidadConUnidad, formatearMonto } from "@/lib/formato";

import { boton } from "@/components/ui/boton";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Comprado y vendido" };

/**
 * Lo comprado contra lo vendido de cada medida en el mes (casos de compras,
 * proveedores y precios, 22): «este mes entraron 30 placas de fenólico,
 * ¿cuántas salieron?». Lo comprado son las recepciones confirmadas al costo
 * neto, menos lo devuelto al proveedor; lo vendido, lo mismo que Reportes
 * «Por producto», sin IVA. Mezcla los dos circuitos: el contador no entra.
 */
export default async function CompradoYVendidoPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string; buscar?: string }>;
}) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/reportes/compras-y-ventas", usuario.staffRole)) notFound();
  const params = await searchParams;
  const periodo = /^\d{4}-\d{2}$/.test(params.periodo ?? "") ? params.periodo : undefined;
  const buscar = (params.buscar ?? "").trim();
  const datos = await compradoYVendido(periodo, buscar || undefined);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/reportes"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a reportes
      </Link>

      <EncabezadoPanel titulo="Comprado y vendido" resumen={nombreDelMes(datos.mes)} />

      <div className="flex flex-wrap items-end gap-3">
        <SelectorDeMes actual={datos.mes} />
        <form method="get" className="flex min-w-0 flex-[1_1_16rem] gap-2" role="search">
          <input type="hidden" name="periodo" value={datos.mes} />
          <label htmlFor="buscar" className="sr-only">
            Buscar un producto
          </label>
          <input
            id="buscar"
            name="buscar"
            defaultValue={buscar}
            placeholder="Fenólico, MDF 18…"
            className="h-11 min-w-0 flex-1 rounded-lg border bg-background px-3 text-base"
          />
          <button
            type="submit"
            className={boton({ tono: "secundario", tamano: "grande" })}
          >
            <Search className="h-4 w-4" aria-hidden />
            Buscar
          </button>
        </form>
      </div>

      {/* Los dos números grandes arriba: lo que se gastó en mercadería y lo
          que se vendió, los dos sin IVA. */}
      {/* Uno debajo del otro en el teléfono: un mes de $ 1.000 millones no
          entra en media pantalla de 375 (recorrido del 31/12). */}
      <dl className="grid gap-3 sm:grid-cols-2">
        <div className="tarjeta p-4">
          <dt className="text-base text-muted-foreground">Comprado</dt>
          <dd className="tabular text-2xl font-bold sm:text-3xl">{formatearMonto(datos.costoComprado)}</dd>
          <dd className="text-sm text-muted-foreground">al costo, sin IVA</dd>
        </div>
        <div className="tarjeta p-4">
          <dt className="text-base text-muted-foreground">Vendido</dt>
          <dd className="tabular text-2xl font-bold sm:text-3xl">{formatearMonto(datos.ventaNeta)}</dd>
          <dd className="text-sm text-muted-foreground">sin IVA</dd>
        </div>
      </dl>

      {datos.filas.length === 0 ? (
        <Vacio
          icono={PackageOpen}
          titulo={buscar ? `Nada de «${buscar}» entró ni salió en ${nombreDelMes(datos.mes)}` : `Sin compras ni ventas en ${nombreDelMes(datos.mes)}`}
        />
      ) : (
        <ul className="tarjeta divide-y divide-linea overflow-hidden">
          {datos.filas.map((f) => {
            const descripcion = `${f.producto} ${f.medida}`;
            const sobra = f.comprado - f.vendido;
            return (
              <li key={f.variantId} className="space-y-2 px-4 py-3">
                <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <Link href={`/admin/productos/${f.productId}`} className="min-w-0 text-base font-semibold hover:text-acento-texto">
                    {f.producto}
                    {f.medida && <span className="font-normal text-muted-foreground"> · {f.medida}</span>}
                  </Link>
                  {/* Lo físico, con lo reservado y el acopio adentro: Stock
                      dice «disponibles», que es menos (cuadre, 22/12/2026). */}
                  <span className="text-sm text-muted-foreground">Hoy hay {cantidadConUnidad(f.stock, f.unidad, descripcion)} en el galpón</span>
                </div>
                <dl className="grid grid-cols-2 gap-3">
                  <div>
                    <dt className="text-sm text-muted-foreground">Entró</dt>
                    <dd className="tabular text-lg font-semibold">{cantidadConUnidad(f.comprado, f.unidad, descripcion)}</dd>
                    <dd className="tabular text-sm text-muted-foreground">{formatearMonto(f.costoComprado)}</dd>
                  </div>
                  <div>
                    <dt className="text-sm text-muted-foreground">Salió</dt>
                    <dd className="tabular text-lg font-semibold">{cantidadConUnidad(f.vendido, f.unidad, descripcion)}</dd>
                    <dd className="tabular text-sm text-muted-foreground">{formatearMonto(f.ventaNeta)}</dd>
                  </div>
                </dl>
                {sobra !== 0 && (
                  <p className={`text-sm font-medium ${sobra > 0 ? "estado-info" : "estado-espera"}`}>
                    {sobra > 0
                      ? `Entró más de lo que salió: ${cantidadConUnidad(sobra, f.unidad, descripcion)}`
                      : `Salió más de lo que entró: ${cantidadConUnidad(-sobra, f.unidad, descripcion)}`}
                  </p>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {datos.hayMas && (
        <p className="text-base text-muted-foreground">Se muestran las que más plata movieron. Buscá para ver otra.</p>
      )}
    </div>
  );
}
