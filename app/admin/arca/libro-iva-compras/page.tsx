import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, Download } from "lucide-react";
import { requireStaffRole } from "@/lib/dal/session";
import { Descarga } from "@/components/admin/descarga";
import { MisComprobantes } from "./mis-comprobantes";
import { libroIvaCompras } from "@/lib/dal/admin/compras-fiscal";
import { leerPeriodoMensual, mesADeclarar } from "@/lib/periodos";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { fechaCorta } from "@/lib/formato";
import {
  daCreditoFiscal,
  nombreComprobanteCompra,
  numeroDeCompra,
} from "@/lib/fiscal/comprobantes-compra";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Libro IVA compras" };

const moneda = new Intl.NumberFormat("es-AR", {
  style: "currency",
  currency: "ARS",
});

/** Las columnas de importes; las que no son «siempre» salen si el mes tiene algo. */
const COLUMNAS = [
  { clave: "neto", titulo: "Neto (sin IVA)", siempre: true },
  { clave: "iva21", titulo: "IVA 21%", siempre: true },
  { clave: "iva105", titulo: "IVA 10,5%", siempre: false },
  { clave: "iva27", titulo: "IVA 27%", siempre: false },
  { clave: "percepciones", titulo: "Percepciones", siempre: false },
] as const;

/**
 * El libro IVA compras.
 *
 * Espejo del de ventas, con una diferencia que gobierna la lectura: allá el IVA
 * es débito —lo que hay que depositar— y acá es crédito —lo que se descuenta—.
 * La posición del mes es la resta de los dos.
 *
 * La columna de crédito computable no es decorativa: **la B y la C no
 * discriminan IVA y no dan crédito**, aunque tengan un importe cargado.
 * Sumarlas al crédito del mes es el error que más caro sale de todo el libro.
 */
export default async function LibroIvaComprasPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string }>;
}) {
  const esContador = (await requireStaffRole("admin", "contador")).staffRole === "contador";

  const { periodo: crudo } = await searchParams;
  // Sin mes elegido, el que se declara (el anterior), como ARCA.
  const periodo = leerPeriodoMensual(crudo ?? mesADeclarar(), new Date());
  const etiqueta = new Date(periodo.anio, periodo.mes - 1, 1).toLocaleDateString(
    "es-AR",
    { month: "long", year: "numeric" },
  );

  const libro = await libroIvaCompras(periodo.desde, periodo.hasta);
  const columnas = COLUMNAS.filter((c) => c.siempre || libro.filas.some((f) => f[c.clave] !== 0));

  const computable = libro.filas
    .filter((f) => daCreditoFiscal(f.tipo))
    .reduce((s, f) => s + f.iva21 + f.iva105 + f.iva27, 0);

  const total = libro.totales.iva21 + libro.totales.iva105 + libro.totales.iva27;

  return (
    <div className="space-y-6">
      <div>
        <Link
          href={esContador ? `/admin/cierre?periodo=${periodo.clave}` : `/admin/arca?periodo=${periodo.clave}`}
          className="inline-flex min-h-11 items-center gap-1.5 text-base font-medium text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="h-4 w-4" />
          {esContador ? "Cierre del mes" : "ARCA"}
        </Link>

        <header className="mt-2 flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 className="text-[26px] font-bold tracking-tight">
              Libro IVA compras
            </h1>
            <p className="mt-1 text-base text-muted-foreground">
              {etiqueta} · {libro.filas.length} comprobantes
            </p>
          </div>

          <div className="flex flex-wrap gap-2">
            {/* El mismo selector de mes que el libro de ventas, el cierre y
                los impuestos: antes eran tres formas distintas de elegirlo. */}
            <SelectorDeMes actual={periodo.clave} />

            <Descarga
              href={`/admin/arca/libro-iva-compras/exportar?periodo=${periodo.clave}`}
              texto="CSV"
              clase="border border-linea hover:bg-hundida"
            />
            {/* El mismo .zip que el libro de ventas: la RG 4597 lleva los dos. */}
            <a
              href={`/admin/arca/libro-iva/digital?periodo=${periodo.clave}`}
              className="inline-flex h-11 items-center gap-1.5 rounded-lg border border-linea px-4 text-base font-medium hover:bg-hundida"
            >
              <Download className="h-4 w-4" />
              Libro IVA Digital
            </a>
          </div>
        </header>
      </div>

      {/* El cruce con ARCA, arriba de los totales: es lo que se hace antes
          de mandar el libro (entrega B). */}
      <MisComprobantes conEnlaces={!esContador} />

      <section className="grid gap-3 sm:grid-cols-3">
        <article className="tarjeta p-4">
          <p className="text-sm text-muted-foreground">Neto de compras</p>
          <p className="tabular mt-0.5 text-2xl font-bold">
            {moneda.format(libro.totales.neto)}
          </p>
        </article>
        <article className="tarjeta p-4">
          <p className="text-sm text-muted-foreground">IVA crédito computable</p>
          <p className="tabular mt-0.5 text-2xl font-bold">
            {moneda.format(computable)}
          </p>
          {Math.abs(total - computable) >= 0.01 && (
            <p className="mt-1 text-sm text-muted-foreground">
              {moneda.format(total - computable)} en comprobantes que no
              discriminan IVA: no se computa.
            </p>
          )}
        </article>
        <article className="tarjeta p-4">
          <p className="text-sm text-muted-foreground">Percepciones sufridas</p>
          <p className="tabular mt-0.5 text-2xl font-bold">
            {moneda.format(libro.totales.percepciones)}
          </p>
        </article>
      </section>

      {libro.filas.length === 0 ? (
        <p className="tarjeta px-5 py-14 text-center text-base text-muted-foreground">
          No hay comprobantes de compra cargados en {etiqueta}.
        </p>
      ) : (
        <>
        {/* En el teléfono, un renglón por comprobante: número y tipo, el
            proveedor abajo y a la derecha el total con su neto e IVA, sin
            las columnas vacías. La tabla apilada medía nueve renglones por
            comprobante y cortaba «Compro…» (M2S4-032). */}
        <ul className="tarjeta divide-y divide-linea sm:hidden">
          {libro.filas.map((f) => {
            const iva = f.iva21 + f.iva105 + f.iva27;
            return (
              <li key={f.id} className="flex items-start justify-between gap-3 px-4 py-3">
                <div className="min-w-0">
                  <p className="text-base">
                    <span className="codigo">{numeroDeCompra(f.puntoVenta, f.numero)}</span>{" "}
                    <span className="whitespace-nowrap text-sm text-muted-foreground">{abreviatura(f.tipo)}</span>
                  </p>
                  <p className="break-words text-base">{f.proveedor}</p>
                  <p className="tabular text-sm text-muted-foreground">
                    {fechaCorta.format(f.fechaEmision)}
                    {!daCreditoFiscal(f.tipo) && " · sin crédito"}
                  </p>
                </div>
                <div className="shrink-0 text-right">
                  <p className="tabular text-base font-medium">{moneda.format(f.total)}</p>
                  <p className="tabular text-sm text-muted-foreground">neto {moneda.format(f.neto)}</p>
                  {iva !== 0 && <p className="tabular text-sm text-muted-foreground">IVA {moneda.format(iva)}</p>}
                  {f.percepciones !== 0 && (
                    <p className="tabular text-sm text-muted-foreground">perc. {moneda.format(f.percepciones)}</p>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
        <div className="tarjeta hidden sm:block">
          {/* Sin ancho mínimo: si no entra, se apila (tablas-apilables). Solo
              las columnas con algo en el mes y el CUIT bajo el proveedor, como
              el de ventas (panel sin objeciones, 17/12/2026). */}
          <table className="w-full text-base">
            <thead>
              <tr className="border-b border-linea text-left text-sm uppercase tracking-wide text-muted-foreground">
                <th className="px-3 py-3 font-semibold">Fecha</th>
                <th className="px-3 py-3 font-semibold">Comprobante</th>
                <th className="px-3 py-3 font-semibold">Proveedor</th>
                {columnas.map((c) => (
                  <th key={c.clave} className="px-3 py-3 text-right font-semibold">
                    {c.titulo}
                  </th>
                ))}
                <th className="px-3 py-3 text-right font-semibold">Total</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-linea">
              {libro.filas.map((f) => (
                <tr key={f.id}>
                  <td className="tabular whitespace-nowrap px-3 py-3 text-muted-foreground">
                    {fechaCorta.format(f.fechaEmision)}
                  </td>
                  <td className="px-3 py-3">
                    <span className="tabular block">
                      {numeroDeCompra(f.puntoVenta, f.numero)}
                    </span>
                    <span className="block text-sm text-muted-foreground">
                      {nombreComprobanteCompra(f.tipo)}
                      {!daCreditoFiscal(f.tipo) && " · sin crédito fiscal"}
                    </span>
                  </td>
                  <td className="px-3 py-3">
                    <span className="block">{f.proveedor}</span>
                    {f.cuit && <span className="tabular block text-sm text-muted-foreground">{f.cuit}</span>}
                  </td>
                  {columnas.map((c) => (
                    <Importe key={c.clave} valor={f[c.clave]} />
                  ))}
                  <td className="tabular whitespace-nowrap px-3 py-3 text-right font-medium">
                    {moneda.format(f.total)}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr className="border-t-2 border-linea bg-hundida font-semibold">
                <td colSpan={3} className="px-3 py-3.5">
                  Totales del período
                </td>
                {columnas.map((c) => (
                  <Importe key={c.clave} valor={libro.totales[c.clave]} />
                ))}
                <td className="tabular whitespace-nowrap px-3 py-3.5 text-right">
                  {moneda.format(libro.totales.total)}
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
        </>
      )}
    </div>
  );
}

/** «FC A», «NC A»: el tipo corto para el renglón del teléfono. */
function abreviatura(tipo: string): string {
  const letra = tipo.slice(-1).toUpperCase();
  if (tipo.startsWith("factura_")) return `FC ${letra}`;
  if (tipo.startsWith("nota_credito_")) return `NC ${letra}`;
  if (tipo.startsWith("nota_debito_")) return `ND ${letra}`;
  return nombreComprobanteCompra(tipo);
}

function Importe({ valor }: { valor: number }) {
  return (
    <td className="tabular whitespace-nowrap px-3 py-3 text-right">
      {valor === 0 ? (
        <span className="text-muted-foreground">—</span>
      ) : (
        moneda.format(valor)
      )}
    </td>
  );
}
