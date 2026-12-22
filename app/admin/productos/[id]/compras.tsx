import Link from "next/link";
import { Truck } from "lucide-react";
import { comprasDelProducto } from "@/lib/dal/admin/proveedores";
import { fechaCorta, formatearMonto } from "@/lib/formato";

const cantidad = (n: number) => n.toLocaleString("es-AR", { maximumFractionDigits: 2 });

/**
 * «¿A cuánto lo compré la última vez y a quién?» (casos de compras,
 * proveedores y precios, 7), en la ficha del producto: las últimas compras y,
 * de cada proveedor activo, lo que dice su última lista, del más barato al
 * más caro. Los costos van sin IVA. Solo para quien entra a Compras.
 */
export async function ComprasDeLaFicha({ productId }: { productId: string }) {
  const { ultimas, listas } = await comprasDelProducto(productId);
  if (ultimas.length === 0 && listas.length === 0) return null;

  return (
    <section className="tarjeta p-5" aria-labelledby="compras-del-producto">
      <h2 id="compras-del-producto" className="flex items-center gap-2 text-lg font-semibold">
        <Truck className="h-5 w-5 text-texto-3" aria-hidden="true" />
        Compras
        <span className="text-base font-normal text-muted-foreground">· costos sin IVA</span>
      </h2>

      {listas.length > 0 && (
        <div className="mt-3">
          <h3 className="text-base font-medium text-muted-foreground">Lo que piden hoy</h3>
          <ul className="mt-1 divide-y divide-linea">
            {listas.map((l, i) => (
              <li key={`${l.supplierId}-${l.medida}-${i}`} className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 py-2">
                <span className="min-w-0 text-base">
                  <Link href={`/admin/proveedores/${l.supplierId}`} className="font-medium hover:text-brand-orange">
                    {l.proveedor}
                  </Link>
                  {l.medida && <span className="text-muted-foreground"> · {l.medida}</span>}
                </span>
                <span className="text-right">
                  <span className="tabular text-lg font-semibold">{formatearMonto(l.costo)}</span>
                  <span className="block text-sm text-muted-foreground">lista del {fechaCorta.format(new Date(l.desde))}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {ultimas.length > 0 && (
        <div className="mt-4">
          <h3 className="text-base font-medium text-muted-foreground">Últimas compras</h3>
          <ul className="mt-1 divide-y divide-linea">
            {ultimas.map((c, i) => (
              <li key={`${c.recepcionId}-${i}`} className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 py-2">
                <span className="min-w-0 text-base">
                  <Link href={`/admin/recepciones/${c.recepcionId}`} className="font-medium hover:text-brand-orange">
                    {fechaCorta.format(new Date(c.fecha))}
                  </Link>{" "}
                  {c.proveedor}
                  <span className="block text-sm text-muted-foreground">
                    {cantidad(c.cantidad)}
                    {c.medida ? ` · ${c.medida}` : ""}
                  </span>
                </span>
                <span className="tabular text-lg font-semibold">{formatearMonto(c.costo)}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
