"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * La bandeja de WhatsApp en el menú del panel (ajuste «whatsapp_bandeja»,
 * 01420). Con el número en la app WhatsApp Business no entra nada; cuando
 * vuelva a la Cloud API, se prende acá y la bandeja reaparece. Go exige admin
 * y lo anota en la bitácora.
 */
export async function cambiarBandeja(mostrar: boolean): Promise<{ error?: string }> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/ajustes/{clave}", {
    params: { path: { clave: "whatsapp_bandeja" } },
    body: { valor: mostrar ? "si" : "no" },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo guardar.") };
  updateTag(ETIQUETAS.ajustes);
  revalidatePath("/admin", "layout");
  return {};
}
