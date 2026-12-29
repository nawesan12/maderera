import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * Las conexiones con Claude (el conector MCP, backend/internal/conector).
 * Go decide quién ve qué: el admin, las de todos; cada uno, las suyas.
 */

export type ConexionDeClaude = Esquemas["ConexionDeClaude"];
export type ConexionesDeClaude = Esquemas["ConexionesDeClaude"];

export async function conexionesConClaude(): Promise<ConexionesDeClaude> {
  return datos(await (await api()).GET("/api/v1/admin/claude"));
}

export async function misConexionesConClaude(): Promise<ConexionesDeClaude> {
  return datos(await (await api()).GET("/api/v1/admin/mi-cuenta/claude"));
}
