import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, ExternalLink } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { textos } from "@/lib/sitio/textos";
import { SUCURSALES } from "@/lib/sucursales";
import { CargarCierre, ListaDeCierres } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cierres y feriados" };

/**
 * «Cerramos por vacaciones / feriado» (casos de la dueña, 5). Un solo lugar
 * para el período: de acá salen la franja de arriba del sitio (una semana
 * antes y mientras dura), el horario especial de Sucursales y lo que contesta
 * el bot de WhatsApp. Pasado el último día todo vuelve solo.
 */
export default async function CierresPage() {
  await requireStaff();
  const [cierres, tx] = await Promise.all([
    (async () => datos(await (await api()).GET("/api/v1/admin/contenido/cierres")))(),
    textos(),
  ]);
  const proximos = cierres.filter((c) => c.fase !== "pasado");
  const resumen =
    proximos.length === 0
      ? "Abierto como siempre"
      : proximos.some((c) => c.fase === "durante" && !c.cierraA)
        ? `${proximos.find((c) => c.fase === "durante" && !c.cierraA)?.sucursalNombre ?? "Todo"} cerrado hoy`
        : `${proximos.length} ${proximos.length === 1 ? "cierre cargado" : "cierres cargados"}`;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a Tienda y contenido
      </Link>

      <EncabezadoPanel titulo="Cierres y feriados" resumen={resumen}>
        <a
          href="/sucursales"
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-11 items-center gap-1.5 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          Ver en el sitio
          <ExternalLink className="h-4 w-4" />
        </a>
      </EncabezadoPanel>

      <CargarCierre
        sucursales={SUCURSALES.map((s) => ({ slug: s.slug, nombre: s.nombre }))}
        plantillas={{
          durante: tx.t("avisos.cierre.durante"),
          antes: tx.t("avisos.cierre.antes"),
          unDia: tx.t("avisos.cierre.un-dia"),
          reducido: tx.t("avisos.cierre.reducido"),
          reducidoVarios: tx.t("avisos.cierre.reducido-varios"),
        }}
      />

      <ListaDeCierres cierres={cierres} />
    </div>
  );
}
