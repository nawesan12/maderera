import { redirect } from "next/navigation";
import type { Metadata } from "next";

// El nombre de la pestaña del navegador (objeciones de la dueña, 21/12).
export const metadata: Metadata = { title: "Compras" };

/** Compras no tiene pantalla propia: la entrada son las órdenes. */
export default function ComprasPage() {
  redirect("/admin/compras/ordenes");
}
