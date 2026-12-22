import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ChevronRight, ShoppingCart } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { ventasConElPrecio } from "@/lib/dal/admin/precios";
import { fechaHora, formatearMonto, plural } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";
import { VolverCambio } from "../../volver-cambio";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "A quién se le vendió" };

/**
 * «El precio estaba mal cargado y ya se vendió: ¿a quién?» (casos, quinta
 * tanda, 93).
 *
 * Desde «Últimos cambios» de Precios: lo que se vendió de esa medida mientras
 * rigió ese precio, cada pedido con su cliente y el precio al que salió. Cada
 * renglón lleva al pedido, donde están **Devolver** y **Anular venta** si hay
 * que corregir, y a la ficha del cliente para llamarlo. Si el precio sigue
 * mal, se vuelve al de antes desde acá.
 */
export default async function VentasDelCambioPage({ params }: { params: Promise<{ id: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/precios", usuario.staffRole)) notFound();
  const { id } = await params;
  if (!/^[0-9a-f-]{36}$/i.test(id)) notFound();
  const datos = await ventasConElPrecio(id);
  if (!datos) notFound();
  const { cambio, ventas, hasta } = datos;
  const nombre = `${cambio.producto}${cambio.medida ? ` ${cambio.medida}` : ""}`;
  const total = ventas.reduce((t, v) => t + v.subtotal, 0);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/precios"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a precios
      </Link>

      <EncabezadoPanel
        titulo={nombre}
        resumen={`${cambio.lista} · ${cambio.precioAnterior ? `${formatearMonto(Number(cambio.precioAnterior))} → ` : ""}${formatearMonto(
          Number(cambio.precioNuevo),
        )} · desde el ${fechaHora.format(cambio.createdAt)}${hasta ? ` hasta el ${fechaHora.format(hasta)}` : ""}`}
      >
        {cambio.sePuedeVolver && cambio.precioAnterior && (
          <VolverCambio
            id={cambio.id}
            producto={nombre}
            antes={formatearMonto(Number(cambio.precioAnterior))}
            ahora={formatearMonto(Number(cambio.precioNuevo))}
          />
        )}
      </EncabezadoPanel>

      {ventas.length === 0 ? (
        <Vacio icono={ShoppingCart} titulo={hasta ? "Con ese precio no se vendió nada" : "Con este precio no se vendió nada todavía"} />
      ) : (
        <section className="space-y-3">
          <p className="text-base text-muted-foreground">
            {/* Go trae hasta 1000: si llega al tope, son las últimas. */}
            {ventas.length >= 1000 ? "Las últimas 1000 ventas" : plural(ventas.length, "venta", "ventas")} · {formatearMonto(total)}
          </p>
          <ul className="tarjeta divide-y divide-border/60 overflow-hidden">
            {ventas.map((v) => (
              <li key={`${v.pedidoId}-${v.precioUnitario}`} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
                <Link href={`/admin/pedidos/${v.pedidoId}`} className="min-w-0 flex-1 basis-56 hover:text-brand-orange">
                  <p className="text-base font-semibold">
                    {v.numero} · {v.cliente}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {fechaHora.format(v.fecha)} · {formatearCantidad(v.cantidad)} × {formatearMonto(v.precioUnitario)}
                  </p>
                </Link>
                <span className="tabular text-base font-semibold">{formatearMonto(v.subtotal)}</span>
                {v.clienteId && (
                  <Link
                    href={`/admin/clientes/${v.clienteId}`}
                    className="inline-flex min-h-11 items-center gap-1 rounded-lg border px-3 text-base font-medium hover:bg-muted"
                  >
                    Ficha
                    <ChevronRight className="h-4 w-4 text-texto-3" aria-hidden="true" />
                  </Link>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
