import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, ExternalLink } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { ajuste } from "@/lib/dal/contenido";
import { textos } from "@/lib/sitio/textos";
import { SUCURSAL_DEL_WHATSAPP, SUCURSALES } from "@/lib/sucursales";
import { telefonoLegible } from "@/lib/formato";
import { EditorDeContacto } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Teléfonos y horarios" };

/**
 * «Cambiamos el número de WhatsApp» (casos de la dueña, 4): el teléfono, el
 * WhatsApp, la dirección y el horario de cada local, en una sola pantalla.
 * El resto del sitio los lee de acá; ningún texto los tiene escritos.
 */
export default async function ContactoPage() {
  await requireStaff();
  const [tx, whatsapp] = await Promise.all([textos(), ajuste("whatsapp_principal")]);
  const sucursales = SUCURSALES.map((s) => {
    const t = (campo: string) => tx.t(`sucursal.${s.slug}.${campo}`);
    return {
      slug: s.slug,
      nombre: t("nombre"),
      direccion: t("direccion"),
      telefono: t("telefono"),
      // La que atiende el WhatsApp del sitio no tiene uno propio.
      whatsapp: s.slug === SUCURSAL_DEL_WHATSAPP ? null : telefonoLegible(t("whatsapp")),
      horario: t("horario"),
    };
  });

  return (
    <div className="space-y-6">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a Tienda y contenido
      </Link>

      <EncabezadoPanel titulo="Teléfonos y horarios" resumen="Encabezado · pie · WhatsApp · Contacto · Sucursales · bot · presupuestos">
        <a
          href="/contacto"
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-11 items-center gap-1.5 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          Ver en el sitio
          <ExternalLink className="h-4 w-4" />
        </a>
      </EncabezadoPanel>

      <EditorDeContacto whatsapp={telefonoLegible(whatsapp)} sucursales={sucursales} />
    </div>
  );
}
