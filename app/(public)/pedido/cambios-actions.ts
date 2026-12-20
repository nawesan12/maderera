"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

export interface EstadoCambio {
  ok?: string;
  error?: string;
}

/**
 * El cliente pide cambiar la dirección o cancelar un pedido que no salió
 * (casos, 30). Go lo autoriza como al seguimiento —el token del enlace o la
 * sesión del dueño— y le avisa al local; el pedido no cambia solo.
 */
export async function pedirCambio(_previo: EstadoCambio, formData: FormData): Promise<EstadoCambio> {
  const numero = String(formData.get("numero") ?? "").slice(0, 40);
  const tipo = String(formData.get("tipo") ?? "");
  if (!numero || (tipo !== "direccion" && tipo !== "cancelar")) return { error: "No entendimos qué querés cambiar." };
  const token = String(formData.get("token") ?? "").slice(0, 64);
  const r = await (await api()).POST("/api/v1/pedidos/{numero}/solicitud", {
    params: { path: { numero } },
    body: {
      tipo,
      ...(token ? { t: token } : {}),
      direccion: String(formData.get("direccion") ?? "").slice(0, 400),
      motivo: String(formData.get("motivo") ?? "").slice(0, 600),
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos mandarlo. Probá de nuevo o escribinos por WhatsApp.") };
  revalidatePath(`/pedido/${numero}`);
  revalidatePath(`/mi-cuenta/pedidos/${numero}`);
  return { ok: r.data.ok };
}
