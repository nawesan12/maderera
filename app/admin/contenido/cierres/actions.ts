"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Los cierres del local (vacaciones, feriados). Los guarda Go
 * (backend/internal/contenido/cierres.go) con su línea en la bitácora; acá
 * queda invalidar el sitio: la franja de arriba y Sucursales.
 */

function refrescar() {
  updateTag(ETIQUETAS.contenido);
  revalidatePath("/admin/contenido/cierres");
  revalidatePath("/sucursales");
  revalidatePath("/", "layout");
}

export async function crearCierre(datos: {
  desde: string;
  hasta: string;
  sucursal: string | null;
  motivo: string;
  /** Horario reducido, «13»; vacío es cerrado el día entero. */
  cierraA?: string;
}): Promise<{ error?: string; campo?: string }> {
  const r = await (await api()).POST("/api/v1/admin/contenido/cierres", { body: datos });
  if (r.error) {
    const p = r.error as Problema;
    return { error: mensajeDe(p, "Revisá las fechas."), campo: Object.keys(p.errores ?? {})[0] };
  }
  refrescar();
  return {};
}

export async function borrarCierre(id: string): Promise<{ error?: string }> {
  const r = await (await api()).DELETE("/api/v1/admin/contenido/cierres/{id}", { params: { path: { id } } });
  if (r.error) return { error: mensajeDe(r.error as Problema, "Ese cierre ya no está.") };
  refrescar();
  return {};
}
