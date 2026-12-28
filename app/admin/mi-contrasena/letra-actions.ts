"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { TAMANOS_DE_LETRA, type TamanoDeLetra } from "@/lib/letra";

/** Guarda el tamaño de letra del panel de quien está (casos, 70). */
export async function cambiarMiLetra(tamano: TamanoDeLetra): Promise<{ error?: string }> {
  if (!TAMANOS_DE_LETRA.some((t) => t.valor === tamano)) return { error: "Ese tamaño no existe: elegí uno de la lista." };
  const r = await (await api()).PUT("/api/v1/admin/mi-letra", { body: { tamano } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar. Probá de nuevo.") };
  revalidatePath("/admin", "layout");
  return {};
}
