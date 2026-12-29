"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Desconectar una app de Claude: Go revoca la conexión y borra sus tokens,
 * así que deja de andar en el pedido siguiente (backend/internal/conector).
 * El admin corta cualquiera desde /admin/claude; cada uno, las suyas desde
 * Mi cuenta.
 */

export interface EstadoDesconectar {
  ok?: string;
  error?: string;
}

export async function desconectarDeClaude(id: string): Promise<EstadoDesconectar> {
  const r = await (await api()).DELETE("/api/v1/admin/claude/{id}", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo desconectar.") };
  revalidatePath("/admin/claude");
  return { ok: r.data.ok };
}

export async function desconectarMiClaude(id: string): Promise<EstadoDesconectar> {
  const r = await (await api()).DELETE("/api/v1/admin/mi-cuenta/claude/{id}", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo desconectar.") };
  revalidatePath("/admin/mi-contrasena");
  return { ok: r.data.ok };
}
