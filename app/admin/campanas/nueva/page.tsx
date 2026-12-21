import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaffRole } from "@/lib/dal/session";
import { RUBROS_CLIENTE } from "@/lib/rubros-cliente";
import { SEGMENTO_TODOS } from "@/lib/campanas/segmento";
import { estadoDeCampanas } from "@/lib/dal/admin/campanas";
import { EditorDeCampana } from "../editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Nueva campaña" };

/**
 * `?sinComprar=3` arranca con «los que no compran hace más de 3 meses» (desde
 * Dejaron de comprar) y `?tipo=profesional`, con los profesionales: la oferta
 * a los carpinteros y constructoras sale con el segmento ya elegido.
 */
export default async function NuevaCampanaPage({
  searchParams,
}: {
  searchParams: Promise<{ tipo?: string; sinComprar?: string }>;
}) {
  await requireStaffRole("admin");
  const q = await searchParams;
  const meses = Math.round(Number(q.sinComprar));
  const segmento: typeof SEGMENTO_TODOS = {
    ...SEGMENTO_TODOS,
    ...(q.tipo === "profesional" || q.tipo === "particular" ? { tipo: q.tipo as "profesional" | "particular" } : {}),
    ...(meses >= 1 && meses <= 60 ? { actividad: { tipo: "sinComprar" as const, meses } } : {}),
  };
  const { motivo } = await estadoDeCampanas();
  return (
    <div>
      <Link href="/admin/campanas" className="mb-3 inline-flex items-center gap-1.5 text-base text-muted-foreground hover:text-foreground">
        <ArrowLeft className="h-4 w-4" /> Campañas
      </Link>
      <EncabezadoPanel titulo="Nueva campaña" />
      <EditorDeCampana
        inicial={{ asunto: "", adelanto: "", cuerpo: "", imagenUrl: "", botonTexto: "", botonUrl: "", segmento }}
        rubros={RUBROS_CLIENTE.map((r) => ({ valor: r.valor, etiqueta: r.etiqueta }))}
        impedimento={motivo}
      />
    </div>
  );
}
