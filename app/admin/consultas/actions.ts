"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/** Contestada, descartada o de vuelta a nueva (Consultas del sitio, casos 65). */
export async function marcarConsulta(id: string, estado: "nueva" | "contestada" | "descartada"): Promise<{ error?: string }> {
  if (!/^[0-9a-f-]{36}$/i.test(id) || !["nueva", "contestada", "descartada"].includes(estado)) {
    return { error: "Esa consulta ya no está. Recargá la pantalla." };
  }
  const r = await (await api()).POST("/api/v1/admin/consultas/{id}/estado", {
    params: { path: { id } },
    body: { estado },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar. Probá de nuevo.") };
  revalidatePath("/admin/consultas");
  return {};
}
