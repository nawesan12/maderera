"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/** Pedir la exportación completa (casos de la cuarta tanda, 75). Go la anota y la encola. */
export interface EstadoExportacion {
  error?: string;
  ok?: string;
}

export async function pedirExportacion(_previo: EstadoExportacion, datos: FormData): Promise<EstadoExportacion> {
  const formato = datos.get("formato") === "csv" ? ("csv" as const) : ("xlsx" as const);
  const r = await (await api()).POST("/api/v1/admin/exportaciones", { body: { formato } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo pedir. Probá de nuevo en un rato.") };
  revalidatePath("/admin/exportar");
  return { ok: "Pedida. Se arma en un par de minutos." };
}
