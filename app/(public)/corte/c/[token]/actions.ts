"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

export interface EstadoSeguimiento {
  ok?: string;
  error?: string;
}

/** El cliente acepta el precio de su corte desde el enlace (casos, 29). */
export async function aceptarCorte(token: string): Promise<EstadoSeguimiento> {
  const t = String(token).slice(0, 40);
  const r = await (await api()).POST("/api/v1/cortes/consulta/{token}/aceptar", { params: { path: { token: t } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos guardarlo. Probá de nuevo o escribinos por WhatsApp.") };
  revalidatePath(`/corte/c/${t}`);
  return { ok: r.data.ok };
}

/**
 * Quien atiende le pone el precio al corte: el del presupuesto con la lista
 * general, o el que escribe. Go pide el permiso de la cola de corte.
 */
export async function cotizarCorte(_previo: EstadoSeguimiento, formData: FormData): Promise<EstadoSeguimiento> {
  const t = String(formData.get("token") ?? "").slice(0, 40);
  // «120.000» o «120000,50», como se escribe acá.
  const total = String(formData.get("total") ?? "").trim().replace(/[$\s]/g, "").replace(/\./g, "").replace(",", ".").slice(0, 20);
  const r = await (await api()).POST("/api/v1/admin/cortes/consulta/{token}/cotizar", {
    params: { path: { token: t } },
    body: total ? { total } : {},
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  revalidatePath(`/corte/c/${t}`);
  return { ok: r.data.ok };
}
