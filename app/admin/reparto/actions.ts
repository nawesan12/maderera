"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

export interface ViajeParaGuardar {
  id?: string;
  /** «2026-12-01». */
  fecha: string;
  chofer: string;
  vehiculo: string;
  /** Los pedidos, en el orden de las paradas. */
  pedidos: string[];
  /** Camión propio o un fletero de afuera, con lo que se le paga (80). */
  flete?: "propio" | "tercerizado";
  fletero?: string;
  costoFlete?: number | null;
}

/** Guarda un viaje del reparto con sus paradas en orden (Go las reemplaza). */
export async function guardarViaje(v: ViajeParaGuardar): Promise<{ id?: string; error?: string }> {
  const r = await (await api()).PUT("/api/v1/admin/reparto/viajes", {
    body: {
      ...(v.id ? { id: v.id } : {}),
      fecha: v.fecha,
      chofer: v.chofer,
      vehiculo: v.vehiculo,
      pedidos: v.pedidos,
      ...(v.flete ? { flete: v.flete } : {}),
      ...(v.fletero !== undefined ? { fletero: v.fletero } : {}),
      ...(v.costoFlete != null ? { costoFlete: v.costoFlete } : {}),
    },
  });
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar el viaje.") };
  revalidatePath("/admin/reparto");
  return { id: (r.data as { id: string }).id };
}

export async function borrarViaje(id: string): Promise<{ error?: string }> {
  const r = await (await api()).DELETE("/api/v1/admin/reparto/viajes/{id}", { params: { path: { id } } });
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo borrar el viaje.") };
  revalidatePath("/admin/reparto");
  return {};
}
