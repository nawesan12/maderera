"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { esUuid } from "@/lib/uuid";

/**
 * Resolver lo que el cliente pidió desde el seguimiento (casos, 30):
 * «aplicar» pone la dirección nueva; «descartar» la cierra sin cambiar nada.
 * Go pide el permiso de Pedidos y deja la bitácora.
 */
export async function resolverSolicitud(
  pedidoId: string,
  solicitudId: string,
  accion: "aplicar" | "hecha" | "descartar",
): Promise<{ ok?: string; error?: string }> {
  if (!esUuid(pedidoId) || !esUuid(solicitudId)) return { error: "No encontramos el pedido." };
  const r = await (await api()).POST("/api/v1/admin/pedidos/{id}/solicitudes/{solicitud}", {
    params: { path: { id: pedidoId, solicitud: solicitudId } },
    body: { accion },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  revalidatePath(`/admin/pedidos/${pedidoId}`);
  return { ok: r.data.ok };
}
