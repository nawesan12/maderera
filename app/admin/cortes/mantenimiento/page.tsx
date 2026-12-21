import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { DECIDEN_EN_LA_COLA } from "@/lib/roles";
import { NuevoMantenimiento, TarjetaDeMantenimiento } from "./tarjetas";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Mantenimiento de las máquinas" };

/**
 * Cambiar la sierra a tiempo (casos de la cuarta tanda, 78): cada tarea con
 * los metros cortados desde la última vez y cuánto falta. Los metros los
 * suma cada corte que sale de la máquina; «Hecho» pone el contador en cero.
 */
export default async function MantenimientoPage() {
  const usuario = await requireStaff();
  const [tareas, sucursales] = await Promise.all([
    (async () => datos(await (await api()).GET("/api/v1/admin/cortes/mantenimiento")))(),
    listarSucursalesPublicas(),
  ]);
  const decide = usuario.staffRole !== null && DECIDEN_EN_LA_COLA.includes(usuario.staffRole);
  const atrasadas = tareas.filter((t) => t.estado !== "bien").length;

  return (
    <div className="space-y-6">
      <Link
        href={decide ? "/admin/cortes" : "/taller"}
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        {decide ? "Volver a cortes" : "Volver al taller"}
      </Link>

      <EncabezadoPanel
        titulo="Mantenimiento"
        resumen={tareas.length === 0 ? undefined : atrasadas > 0 ? `${atrasadas} para hacer ya` : "Todo al día"}
      >
        <NuevoMantenimiento sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))} />
      </EncabezadoPanel>

      {tareas.length === 0 ? (
        <p className="tarjeta-hundida rounded-xl px-5 py-6 text-base font-medium">
          Todavía no hay tareas. Sumá «Afilar la sierra» con cada cuántos metros.
        </p>
      ) : (
        <ul className="grid gap-4 lg:grid-cols-2">
          {tareas.map((t) => (
            <TarjetaDeMantenimiento key={t.id} t={t} sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))} />
          ))}
        </ul>
      )}
    </div>
  );
}
