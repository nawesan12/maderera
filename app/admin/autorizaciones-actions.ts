"use server";

import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/*
 * Las autorizaciones que el mostrador pide a distancia (casos del mostrador,
 * 9 y 10): la dueña las ve en su inicio y las resuelve con su sesión. Go
 * exige que sea admin.
 */

export type AutorizacionPedida = Esquemas["AutorizacionADistancia"];

export async function autorizacionesPedidas(): Promise<AutorizacionPedida[]> {
  const r = await (await api()).GET("/api/v1/autorizaciones");
  return r.data ?? [];
}

export async function resolverAutorizacion(id: string, autorizar: boolean): Promise<{ ok?: string; error?: string }> {
  const r = await (await api()).POST("/api/v1/autorizaciones/{id}", { params: { path: { id } }, body: { autorizar } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo responder.") };
  return { ok: r.data.estado === "autorizada" ? "Autorizado." : "No autorizado." };
}
