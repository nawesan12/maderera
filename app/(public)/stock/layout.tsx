import type { Metadata } from "next";
import { metadatosDePagina } from "@/lib/seo";
import { textos } from "@/lib/sitio/textos";
import { STOCK } from "@/lib/sitio/editables/catalogo";

/** El título y la descripción se editan en el panel (Textos y fotos del sitio › Stock). */
export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    ...metadatosDePagina({
      titulo: tx.t(STOCK.seoTitulo.clave),
      descripcion: tx.t(STOCK.seoDescripcion.clave),
      ruta: "/stock",
    }),
    keywords: [
      "stock madera mar del plata",
      "disponibilidad productos maderera",
      "stock sucursales",
    ],
  };
}

export default function StockLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
