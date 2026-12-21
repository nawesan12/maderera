"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * El mantenimiento de las máquinas (casos de la cuarta tanda, 78). Lo lleva
 * Go (backend/internal/cortes/mantenimiento.go): los metros salen de los
 * cortes terminados y «Hecho» pone el contador en cero, con la bitácora.
 */

export interface ResultadoMantenimiento {
  ok?: string;
  error?: string;
  campo?: string;
}

function refrescar() {
  revalidatePath("/admin/cortes/mantenimiento");
  revalidatePath("/taller");
}

export async function guardarMantenimiento(datos: {
  id?: string;
  maquina: string;
  tarea: string;
  sucursal?: string;
  cadaMetros: number;
}): Promise<ResultadoMantenimiento> {
  const r = await (await api()).POST("/api/v1/admin/cortes/mantenimiento", {
    body: { ...datos, cadaMetros: Number.isFinite(datos.cadaMetros) ? Math.max(0, Math.round(datos.cadaMetros)) : 0 },
  });
  if (!r.data) {
    const p = r.error as Problema | undefined;
    return { error: mensajeDe(p, "Revisá los datos."), campo: Object.keys(p?.errores ?? {})[0] };
  }
  refrescar();
  return { ok: datos.id ? "Guardado." : `${datos.tarea.trim()}: el contador arranca en cero.` };
}

export async function hacerMantenimiento(id: string, nota: string): Promise<ResultadoMantenimiento> {
  const r = await (await api()).POST("/api/v1/admin/cortes/mantenimiento/{id}/hecho", {
    params: { path: { id } },
    body: nota.trim() ? { nota: nota.trim() } : {},
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo anotar.") };
  refrescar();
  return { ok: r.data.ok };
}

export async function borrarMantenimiento(id: string): Promise<ResultadoMantenimiento> {
  const r = await (await api()).DELETE("/api/v1/admin/cortes/mantenimiento/{id}", { params: { path: { id } } });
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo sacar.") };
  refrescar();
  return { ok: "Sacado de la lista." };
}
