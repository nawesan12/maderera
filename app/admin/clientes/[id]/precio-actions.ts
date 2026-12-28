"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { esUuid } from "@/lib/uuid";

/**
 * El precio de un cliente desde su ficha (casos de la dueña, 12): la lista
 * general, una de las listas o un porcentaje propio sobre la general. Lo
 * guarda Go (`PrecioEspecialDelCliente`), solo el admin, con la bitácora.
 */
export async function cambiarPrecioDelCliente(
  customerId: string,
  eleccion: { lista: string | null } | { porcentaje: number },
): Promise<{ ok?: string; error?: string }> {
  if (!esUuid(customerId)) return { error: "Esa ficha ya no está: recargá la pantalla." };
  const r = await (await api()).PUT("/api/v1/admin/clientes/{id}/precio", {
    params: { path: { id: customerId } },
    body: "porcentaje" in eleccion ? { porcentaje: eleccion.porcentaje } : { lista: eleccion.lista },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar el precio.") };
  revalidatePath("/admin/clientes");
  revalidatePath(`/admin/clientes/${customerId}`);
  revalidatePath("/mostrador");
  return { ok: r.data.ok };
}
