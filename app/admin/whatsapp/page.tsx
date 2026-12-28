import type { Metadata } from "next";
import Link from "next/link";
import { Maximize2 } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { VistaWhatsapp } from "./vista";

import { boton } from "@/components/ui/boton";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "WhatsApp" };

export default async function WhatsappPage({
  searchParams,
}: {
  searchParams: Promise<{ chat?: string; filtro?: string; q?: string }>;
}) {
  const { chat, filtro, q } = await searchParams;

  return (
    <div className="space-y-5">
      <EncabezadoPanel
        titulo="WhatsApp"
      >
        <Link
          href="/atencion"
          className={boton({ tono: "secundario" })}
        >
          <Maximize2 className="h-5 w-5" />
          Pantalla completa
        </Link>
      </EncabezadoPanel>

      <VistaWhatsapp chat={chat} filtro={filtro} q={q} />
    </div>
  );
}
