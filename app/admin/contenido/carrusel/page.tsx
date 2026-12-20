import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { requireStaff } from "@/lib/dal/session";
import { fechaParaInput, listarBannersDelPanel } from "@/lib/dal/admin/contenido";
import { listarCategorias } from "@/lib/dal/catalog";
import { diapositivaDe, hoyEnArgentina } from "./diapositiva";
import { EditorDelCarrusel } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Carrusel de la portada" };

/**
 * El carrusel de la portada, con su editor propio (9/12/2026).
 *
 * Son los banners de ubicación `portada`, los mismos de «Avisos y
 * promociones»; allá quedan el aviso de bienvenida y el de arriba del
 * catálogo. El carrusel se sacó de esa lista porque es lo primero que se ve
 * del sitio y se edita mirándolo: en orden, uno al lado del otro y con la
 * foto de verdad, no como un formulario por banner.
 */
export default async function CarruselPage() {
  await requireStaff();
  const [filas, categorias] = await Promise.all([listarBannersDelPanel(), listarCategorias().catch(() => [])]);
  // A dónde puede llevar una diapositiva, con nombres y no con direcciones
  // (casos de la dueña, 7: «elige el enlace»).
  const destinos = [
    { texto: "El catálogo", enlace: "/catalogo" },
    ...categorias.map((c) => ({ texto: c.name, enlace: `/catalogo?cat=${c.slug}` })),
    { texto: "Ofertas", enlace: "/catalogo?ofertas=1" },
    { texto: "Cortes a medida", enlace: "/corte" },
    { texto: "Profesionales", enlace: "/profesionales" },
    { texto: "Sucursales", enlace: "/sucursales" },
    { texto: "Contacto", enlace: "/contacto" },
  ];
  const diapositivas = filas
    .filter((b) => b.ubicacion === "portada")
    .map((b) => diapositivaDe({ ...b, desde: fechaParaInput(b.desde), hasta: fechaParaInput(b.hasta) }));

  return (
    <div className="space-y-4">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Volver a Tienda y contenido
      </Link>
      <EditorDelCarrusel inicial={diapositivas} hoy={hoyEnArgentina()} destinos={destinos} />
    </div>
  );
}
