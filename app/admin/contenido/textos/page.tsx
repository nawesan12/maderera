import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { requireStaff } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { EditorDeTextos } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Textos y fotos del sitio" };

/**
 * Todos los textos, fotos y enlaces del sitio público, por página y sección
 * (17/12/2026: la clienta, «editar absolutamente toda la plataforma»). Lo
 * editable y su valor de siempre está en lib/sitio/editables; acá llega lo
 * que ya se cambió, sin caché, para editar sobre lo último.
 */
export default async function TextosDelSitioPage({
  searchParams,
}: {
  searchParams: Promise<{ seccion?: string; parte?: string }>;
}) {
  await requireStaff();
  // Desde «Editar esta página» llega la página del sitio (y a veces la
  // sección) que hay que abrir.
  const { seccion, parte } = await searchParams;
  const guardados = datos(await (await api()).GET("/api/v1/contenido/textos"));
  return (
    <div className="space-y-4">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Volver a Tienda y contenido
      </Link>
      <EditorDeTextos guardados={guardados} paginaInicial={seccion} parteInicial={parte} />
    </div>
  );
}
