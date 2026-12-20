"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

export interface EstadoOpinion {
  ok?: string;
  error?: string;
}

/**
 * La reseña desde el enlace del pedido entregado (casos, 34): el token del
 * enlace o la sesión del dueño autorizan, sin entrar a ninguna cuenta. Queda
 * pendiente hasta que alguien de la maderera la publica.
 */
export async function opinarDelPedido(_previo: EstadoOpinion, formData: FormData): Promise<EstadoOpinion> {
  const numero = String(formData.get("numero") ?? "").slice(0, 40);
  const token = String(formData.get("token") ?? "").slice(0, 64);
  const texto = String(formData.get("texto") ?? "").trim().slice(0, 1000);
  const r = await (await api()).POST("/api/v1/pedidos/{numero}/resenas", {
    params: { path: { numero } },
    body: {
      productId: String(formData.get("productId") ?? "").slice(0, 40),
      estrellas: Number(formData.get("estrellas")) || 0,
      ...(token ? { t: token } : {}),
      ...(texto ? { texto } : {}),
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos guardarla. Probá de nuevo en un momento.") };
  revalidatePath("/admin/contenido");
  if (r.data.slug) revalidatePath(`/catalogo/${r.data.slug}`);
  updateTag(ETIQUETAS.catalogo);
  return { ok: r.data.ok };
}
