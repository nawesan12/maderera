"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/*
 * Los retazos (casos del equipo, 25). Los guarda y los saca de la lista Go
 * (backend/internal/cortes/retazos.go), con su línea en la bitácora.
 */

export type Retazo = Esquemas["Retazo"];

export interface ResultadoRetazo {
  ok?: string;
  error?: string;
  campo?: string;
  retazo?: Retazo;
}

function refrescar(corte?: string | null) {
  revalidatePath("/admin/retazos");
  if (corte) revalidatePath(`/admin/cortes/${corte}`);
}

export async function guardarRetazo(datos: {
  largo: number;
  ancho: number;
  material?: string;
  sucursal?: string;
  corte?: string;
  notas?: string;
}): Promise<ResultadoRetazo> {
  const r = await (await api()).POST("/api/v1/admin/retazos", { body: datos });
  if (!r.data) {
    const p = r.error as Problema | undefined;
    return { error: mensajeDe(p, "Revisá la medida."), campo: Object.keys(p?.errores ?? {})[0] };
  }
  refrescar(datos.corte);
  return { ok: `Guardado: ${r.data.codigo}. Escribilo en el pedazo.`, retazo: r.data };
}

export async function cambiarRetazo(id: string, estado: "disponible" | "vendido" | "descartado"): Promise<ResultadoRetazo> {
  const r = await (await api()).POST("/api/v1/admin/retazos/{id}/estado", { params: { path: { id } }, body: { estado } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Ese retazo ya no está.") };
  refrescar(r.data.corteId);
  const que = { vendido: "vendido", descartado: "tirado", disponible: "de vuelta en la lista" }[estado];
  return { ok: `${r.data.codigo}: ${que}.`, retazo: r.data };
}
