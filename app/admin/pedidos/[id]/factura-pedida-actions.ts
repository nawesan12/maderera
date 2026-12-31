"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { CAMPOS_DE_FACTURA, camposDeFactura, type CampoDeFactura, type DatosDeFactura } from "@/lib/checkout/factura";
import { esUuid } from "@/lib/uuid";

/**
 * Corregir la factura que pidió el pedido antes de facturarlo (recorrido de
 * la compra web, 31/12/2026): un CUIT o una razón social mal escritos en la
 * tienda, o la A pedida después de comprar. Lo valida Go con las reglas de
 * la compra (internal/facturapedida); la factura sale con esto, no con la
 * ficha.
 */
export async function corregirFacturaPedida(
  id: string,
  f: DatosDeFactura,
): Promise<{ ok?: string; error?: string; campo?: CampoDeFactura }> {
  if (!esUuid(id)) return { error: "No encontramos el pedido: recargá la pantalla." };
  const r = await (await api()).PUT("/api/v1/admin/facturacion/pedidos/{id}/factura-pedida", {
    params: { path: { id } },
    body: camposDeFactura(f),
  });
  if (!r.data) {
    const p = r.error as Problema | undefined;
    const [campo, mensaje] = Object.entries(p?.errores ?? {})[0] ?? [];
    if (campo && mensaje) return { error: mensaje, campo: (CAMPOS_DE_FACTURA as string[]).includes(campo) ? (campo as CampoDeFactura) : undefined };
    return { error: mensajeDe(p) };
  }
  revalidatePath(`/admin/pedidos/${id}`);
  return { ok: r.data.ok };
}
