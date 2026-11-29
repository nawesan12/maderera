"use server";

import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * El pedido del catálogo de Moldava: nombre y WhatsApp, y vuelve la dirección
 * del PDF. Go lo guarda, avisa a la maderera y lo frena por IP y por número
 * (backend/internal/contenido/catalogo.go).
 */
export interface EstadoCatalogo {
  error?: string;
  campo?: string;
  url?: string;
  valores?: { nombre: string; telefono: string };
}

export async function pedirCatalogo(_previo: EstadoCatalogo, datos: FormData): Promise<EstadoCatalogo> {
  const valores = {
    nombre: String(datos.get("nombre") ?? "").trim(),
    telefono: String(datos.get("telefono") ?? "").trim(),
  };
  const r = await (await api()).POST("/api/v1/contenido/catalogo-moldava", { body: valores });
  if (!r.data) {
    const problema = r.error as Problema | undefined;
    return {
      error: mensajeDe(problema, "Revisá los datos."),
      campo: problema?.errores ? Object.keys(problema.errores)[0] : undefined,
      valores,
    };
  }
  return { url: r.data.url, valores };
}
