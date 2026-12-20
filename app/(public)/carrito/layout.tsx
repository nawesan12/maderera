import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
  title: tx.t("carrito.seo.titulo"),
  description: tx.t("carrito.seo.descripcion.parrafo"),
  keywords: [
    "presupuesto madera",
    "presupuesto sin cargo",
    "materiales construcción mar del plata",
    "presupuesto online maderera",
  ],
  openGraph: {
    title: tx.t("carrito.seo.titulo"),
    description: tx.t("carrito.seo.compartir.parrafo"),
  },
  };
}

export default function CarritoLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
