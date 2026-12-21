import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { catalogoMayorista } from "@/lib/dal/mayorista";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { PEDIDO_MAYORISTA } from "@/lib/sitio/editables/cuenta";
import { PedidoMayorista } from "./pedido";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Pedido mayorista" };

/**
 * El pedido mayorista de Moldava (casos de la cuarta tanda, 66).
 *
 * Lo ve solo el revendedor con una lista mayorista en su ficha: el catálogo
 * de Moldava con sus precios y el pedido mínimo. No pasa por la tienda (que
 * puede estar apagada) ni por la caché: el precio es de él.
 */
export default async function MoldavaMayoristaPage() {
  const [catalogo, tx] = await Promise.all([catalogoMayorista(), textos()]);
  if (!catalogo) notFound();
  return <PedidoMayorista catalogo={catalogo} textos={resolver(tx.t, PEDIDO_MAYORISTA)} />;
}
