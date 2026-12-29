"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { Autorizacion } from "@/components/autorizacion/campo-pin";
import { esUuid } from "@/lib/uuid";

/**
 * «Me equivoqué: anulá esa venta» desde la ficha del pedido (casos de la
 * dueña, 13). Antes se anulaba solo desde «Ventas de hoy» del mostrador: una
 * venta de ayer, de una caja ya cerrada o vista desde el teléfono no tenía
 * botón. Es la misma anulación de Go (nada se borra: el stock vuelve, la
 * plata sale de la caja abierta, la deuda se cancela, los cheques vuelven) y,
 * si la venta tenía factura con CAE, se le hace la nota de crédito en el
 * mismo paso.
 */

export type Prevista = {
  numero: string;
  total: number;
  noSePuede: string;
  efectivo: number;
  sucursal: string;
  cajaAbierta: boolean;
  cuenta: number;
  porAfuera: number;
  cheques: string[];
  renglones: number;
  facturaId: string | null;
  factura: string | null;
  facturaSinCae: boolean;
  cortes: number;
  /** Los cortes de otro pedido que esta venta cobra (el pedido aparte). */
  cobraCortes: string[];
};

export async function preverAnulacion(id: string): Promise<Prevista | { error: string }> {
  if (!esUuid(id)) return { error: "No encontramos la venta: recargá la pantalla y buscala de nuevo." };
  const r = await (await api()).GET("/api/v1/mostrador/ventas/{id}/anular", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  return r.data;
}

export type ResultadoAnulacion = {
  ok?: string;
  error?: string;
  autorizacion?: Autorizacion;
  /** La nota de crédito que salió, o lo que quedó por hacer con la factura. */
  nota?: { id: string } | { pendiente: string; facturaId: string };
  porAfuera?: number;
};

export async function anularVentaDesdeElPedido(
  id: string,
  motivo: string,
  volvio: boolean,
  conNota: boolean,
  pin?: string,
): Promise<ResultadoAnulacion> {
  if (!esUuid(id)) return { error: "No encontramos la venta: recargá la pantalla y buscala de nuevo." };
  const cliente = await api();
  const r = await cliente.POST("/api/v1/mostrador/ventas/{id}/anular", {
    params: { path: { id } },
    body: { motivo, volvioLaMercaderia: volvio, ...(pin ? { pin } : {}) },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  if (r.data.autorizacion) return { error: r.data.error, autorizacion: r.data.autorizacion as Autorizacion };

  revalidatePath("/admin");
  revalidatePath("/admin/pedidos");
  revalidatePath(`/admin/pedidos/${id}`);
  revalidatePath("/admin/caja");
  revalidatePath("/admin/stock");
  revalidatePath("/mostrador");

  const res: ResultadoAnulacion = { ok: r.data.ok, porAfuera: r.data.porAfuera };
  const factura = r.data.facturaPendiente;
  if (factura) {
    // Con CAE, la nota de crédito por todo (Go la rechaza si la venta sigue
    // viva; ya no lo está). Sin CAE no hay nota posible: se da de baja desde
    // la factura, eligiendo qué pasa con la numeración.
    if (conNota && !r.data.facturaSinCae) {
      const n = await cliente.POST("/api/v1/admin/facturacion/comprobantes/{id}/anular", {
        params: { path: { id: factura } },
        body: { motivo: `Anulación de la venta: ${motivo}` },
      });
      if (n.data) {
        res.nota = { id: n.data.invoiceId };
        revalidatePath("/admin/facturacion");
      } else {
        res.nota = { pendiente: mensajeDe(n.error as Problema | undefined), facturaId: factura };
      }
    } else {
      res.nota = {
        pendiente: r.data.facturaSinCae ? "La factura no tiene CAE: dala de baja." : "Falta la nota de crédito.",
        facturaId: factura,
      };
    }
  }
  return res;
}
