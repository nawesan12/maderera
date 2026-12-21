"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * El pedido mayorista del revendedor. Los precios y el mínimo los vuelve a
 * calcular Go con la lista de su ficha: acá solo viajan qué y cuánto.
 */
export interface EstadoPedidoMayorista {
  error?: string;
  numero?: string;
  total?: number;
}

export async function mandarPedidoMayorista(pedido: {
  renglones: { varianteId: string; cantidad: number }[];
  entrega: "envio" | "retiro";
  direccion: string;
  notas: string;
}): Promise<EstadoPedidoMayorista> {
  const r = await (await api()).POST("/api/v1/mayorista/pedido", {
    body: {
      renglones: pedido.renglones.slice(0, 300),
      entrega: pedido.entrega === "retiro" ? "retiro" : "envio",
      direccion: pedido.direccion.slice(0, 300),
      notas: pedido.notas.slice(0, 1000),
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos mandar el pedido. Probá de nuevo.") };
  revalidatePath("/mi-cuenta/pedidos");
  return { numero: r.data.numero, total: r.data.total };
}
