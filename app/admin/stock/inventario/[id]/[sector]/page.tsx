import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { conteosDelSector, verInventario } from "@/lib/dal/admin/inventario";
import { esUuid } from "@/lib/uuid";
import { ContarSector } from "./contar";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Contar" };

/**
 * Contar un sector desde el teléfono (casos, 57): buscar (o escanear el
 * código), escribir cuánto hay y seguir. Varios cuentan a la vez, cada uno
 * en su sector.
 */
export default async function ContarSectorPage({ params }: { params: Promise<{ id: string; sector: string }> }) {
  const { id, sector } = await params;
  if (!esUuid(id) || !esUuid(sector)) notFound();
  const [inv, conteos] = await Promise.all([verInventario(id), conteosDelSector(id, sector)]);
  const s = inv?.sectores?.find((x) => x.id === sector);
  if (!inv || !s || !conteos) notFound();

  return (
    <div className="mx-auto max-w-xl">
      <Link
        href={`/admin/stock/inventario/${id}`}
        className="mb-1 inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-4 w-4" aria-hidden="true" />
        {inv.sucursal} · {inv.numero}
      </Link>
      <h1 className="mb-4">{s.nombre}</h1>
      <ContarSector
        id={id}
        sector={sector}
        abierto={inv.estado === "abierto"}
        terminado={Boolean(s.terminadoAt)}
        conteos={conteos.map((c) => ({
          variantId: c.variantId,
          producto: c.producto,
          medida: c.medida,
          sku: c.sku,
          unidad: c.unidad,
          cantidad: c.cantidad,
          quien: c.quien,
        }))}
      />
    </div>
  );
}
