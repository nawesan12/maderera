import Link from "next/link";
import { ArrowLeft, ChevronRight, ClipboardCheck } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { fechaHora, plural } from "@/components/admin/formato";
import { listarInventarios } from "@/lib/dal/admin/inventario";
import { listarSucursales } from "@/lib/dal/admin/inventory";
import { AbrirInventario } from "./abrir";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Inventario" };

/**
 * El inventario anual por sectores (casos de la tercera tanda, 57): se abre
 * uno por sucursal, cada uno cuenta su sector desde el teléfono y al cerrar
 * se ajusta el stock de una sola vez.
 */
export default async function InventarioPage() {
  const [inventarios, sucursales] = await Promise.all([listarInventarios(), listarSucursales()]);
  const abiertos = inventarios.filter((i) => i.estado === "abierto");
  const anteriores = inventarios.filter((i) => i.estado !== "abierto");
  const sinAbrir = sucursales.filter((s) => s.active && !abiertos.some((i) => i.sucursalId === s.id));

  return (
    <div className="mx-auto max-w-3xl">
      <Link
        href="/admin/stock"
        className="mb-2 inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-4 w-4" aria-hidden="true" />
        Stock
      </Link>
      <EncabezadoPanel
        titulo="Inventario"
        resumen={abiertos.length > 0 ? plural(abiertos.length, "abierto", "abiertos") : undefined}
      />

      {abiertos.length > 0 && (
        <ul className="mb-8 space-y-3">
          {abiertos.map((i) => {
            const terminados = (i.sectores ?? []).filter((s) => s.terminadoAt).length;
            const total = (i.sectores ?? []).length;
            return (
              <li key={i.id}>
                <Link
                  href={`/admin/stock/inventario/${i.id}`}
                  className="tarjeta-atencion flex items-center gap-4 rounded-xl px-5 py-4 transition-shadow hover:shadow-md"
                >
                  <ClipboardCheck className="h-6 w-6 shrink-0 text-acento-texto" aria-hidden="true" />
                  <span className="min-w-0 flex-1">
                    <span className="block text-lg font-semibold">
                      {i.sucursal} <span className="codigo text-base font-normal text-muted-foreground">{i.numero}</span>
                    </span>
                    <span className="block text-base text-muted-foreground">
                      {terminados} de {plural(total, "sector", "sectores")} contados · {plural(i.medidas, "medida")}
                    </span>
                  </span>
                  <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                </Link>
              </li>
            );
          })}
        </ul>
      )}

      {sinAbrir.length > 0 ? (
        <AbrirInventario sucursales={sinAbrir.map((s) => ({ id: s.id, nombre: s.name }))} />
      ) : (
        abiertos.length === 0 && <Vacio icono={ClipboardCheck} titulo="No hay sucursales activas" />
      )}

      {anteriores.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Anteriores</h2>
          <ul className="tarjeta divide-y overflow-hidden rounded-xl">
            {anteriores.map((i) => (
              <li key={i.id}>
                <Link href={`/admin/stock/inventario/${i.id}`} className="flex min-h-14 items-center gap-3 px-4 py-3 hover:bg-muted">
                  <span className="min-w-0 flex-1">
                    <span className="block text-base">
                      {i.sucursal} <span className="codigo text-sm text-muted-foreground">{i.numero}</span>
                    </span>
                    <span className="block text-sm text-muted-foreground">
                      {i.estado === "cerrado"
                        ? `Cerrado ${i.cerradoAt ? fechaHora.format(i.cerradoAt) : ""} · ${plural(i.ajustes ?? 0, "ajuste")}`
                        : `Anulado ${i.cerradoAt ? fechaHora.format(i.cerradoAt) : ""}`}
                    </span>
                  </span>
                  <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
