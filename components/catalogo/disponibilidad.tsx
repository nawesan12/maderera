import Link from "next/link";
import type { StockLevel } from "@/lib/stock-level";
import type { DISPONIBILIDAD, TextosDe } from "@/lib/sitio/editables/catalogo";

/**
 * Hay o no hay, en cada sucursal activa, sin cantidades (notas del 9/11/2026:
 * la ficha dice dónde retirarlo). Las sucursales vienen de `branches`, en su
 * orden: una nueva aparece sola (hallazgo 35). Lo usa la ficha con
 * `stock_visible` encendido.
 */
export function DisponibilidadPorSucursal({
  stock,
  textos,
}: {
  stock: readonly { sucursal: string; nombre: string; nivel: StockLevel }[];
  /** «Hay», «Quedan pocas», «Sin stock»: se editan en el panel. */
  textos: TextosDe<typeof DISPONIBILIDAD>;
}) {
  return (
    <ul className="space-y-1.5 text-sm">
      {stock.map(({ sucursal, nombre, nivel }) => {
        const hay = nivel !== "sin-stock";
        return (
          <li key={sucursal} className="flex items-center justify-between gap-3">
            {/* La sucursal lleva a su página: la dirección, el horario y
                cómo llegar (casos del cliente web, 3). */}
            <Link
              href={`/sucursales/${sucursal}`}
              className="-my-2 inline-flex min-h-10 items-center underline decoration-linea underline-offset-4 transition-colors hover:text-acento-texto"
            >
              {nombre}
            </Link>
            <span className={`flex items-center gap-1.5 ${hay ? "" : "text-muted-foreground"}`}>
              <span
                className={`h-2 w-2 rounded-full ${hay ? "bg-brand-green" : "bg-muted-foreground/40"}`}
                aria-hidden="true"
              />
              {hay ? (nivel === "bajo" ? textos.pocas : textos.hay) : textos.sinStock}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
