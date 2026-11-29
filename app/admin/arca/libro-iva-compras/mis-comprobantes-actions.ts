"use server";

import { api, comoFormulario, mensajeDe, soloCampos, type Problema } from "@/lib/api/servidor";
import type { components } from "@/lib/api/tipos/compras";

export type CruceMisComprobantes = components["schemas"]["CruceMisComprobantes"];

/** Cruza el archivo de Mis Comprobantes de ARCA con lo cargado. No guarda nada. */
export async function cruzarMisComprobantes(_previo: CruceMisComprobantes | null, formData: FormData): Promise<CruceMisComprobantes> {
  const r = await (await api()).POST("/api/v1/admin/compras/mis-comprobantes", {
    body: soloCampos(formData) as never,
    ...comoFormulario,
  });
  if (!r.data) {
    return { desde: "", hasta: "", coinciden: 0, faltanAca: [], noEstanEnArca: [], distintoTotal: [], error: mensajeDe(r.error as Problema | undefined) };
  }
  return r.data;
}
