import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { requireStaff } from "@/lib/dal/session";
import { nosotrosDelPanel } from "@/lib/dal/admin/contenido";
import type { Bloque } from "@/lib/bloques/bloques";
import { EditorDeNosotros } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Nosotros y marcas" };

/**
 * La página «Nosotros» del sitio, editable entera (17/12/2026): el
 * encabezado, el texto por bloques con sus fotos, y las marcas con las que
 * trabaja la maderera. Lo guarda la API de Go, que exige el rol de
 * /admin/contenido.
 */
export default async function NosotrosDelPanelPage() {
  await requireStaff();
  const p = await nosotrosDelPanel();
  return (
    <div className="space-y-4">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Volver a Tienda y contenido
      </Link>
      <EditorDeNosotros
        titulo={p.titulo}
        bajada={p.bajada}
        fotoUrl={p.fotoUrl}
        borrador={p.borrador as Bloque[]}
        sinPublicar={p.sinPublicar}
        fotos={p.fotos}
        marcas={p.partners.map((m) => ({ id: m.id, nombre: m.nombre, logoUrl: m.logoUrl, enlace: m.enlace, activa: m.activa }))}
      />
    </div>
  );
}
