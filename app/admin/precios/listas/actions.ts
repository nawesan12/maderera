"use server";

import { porcentajeParaMandar } from "@/lib/formato";
import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/* El «general ± N %» de una lista derivada. Lo guarda la API de Go (solo el admin). */

export interface EstadoLista {
  error?: string;
  ok?: string;
}

export async function ajustarPorcentajeDeLista(_previo: EstadoLista, formData: FormData): Promise<EstadoLista> {
  const r = await (await api()).PUT("/api/v1/admin/precios/listas/{id}/porcentaje", {
    params: { path: { id: String(formData.get("id") ?? "") } },
    body: { porcentaje: porcentajeParaMandar(String(formData.get("porcentaje") ?? "")) },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "El porcentaje tiene que estar entre −50 y 50.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/precios/listas");
  return { ok: r.data.ok };
}

/**
 * Los descuentos por cantidad de una lista (panel sin objeciones,
 * 17/12/2026): antes solo se cargaban en la base.
 */
export async function crearEscala(_previo: EstadoLista, formData: FormData): Promise<EstadoLista> {
  const r = await (await api()).POST("/api/v1/admin/precios/escalas", {
    body: {
      listaId: String(formData.get("listaId") ?? ""),
      categoriaId: String(formData.get("categoriaId") ?? ""),
      desde: String(formData.get("desde") ?? ""),
      porcentaje: String(formData.get("porcentaje") ?? ""),
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los números.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/precios/listas");
  return { ok: r.data.ok };
}

export async function borrarEscala(id: string): Promise<EstadoLista> {
  const r = await (await api()).DELETE("/api/v1/admin/precios/escalas/{id}", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo borrar.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/precios/listas");
  return { ok: r.data.ok };
}
