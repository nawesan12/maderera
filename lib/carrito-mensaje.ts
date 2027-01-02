import { cantidadConUnidad } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";
import { nombreDePresentacion, type Presentacion } from "@/lib/ventas/forma-de-venta";

/**
 * El renglón de un producto en el presupuesto que se manda por WhatsApp.
 *
 * Con la parte de la placa: la media o el tercio salían como «1 placa» y la
 * sucursal cotizaba la entera (clientes del sitio, 2/1/2027).
 */
export function renglonParaWhatsapp(item: {
  descripcion: string;
  cantidad: number;
  unidad: string | null;
  presentacion?: Presentacion | string | null;
}): string {
  const parte = item.presentacion ? nombreDePresentacion(item.presentacion as Presentacion) : null;
  return parte
    ? `· ${item.descripcion} — ${parte}: ${formatearCantidad(item.cantidad)}`
    : `· ${item.descripcion}: ${cantidadConUnidad(item.cantidad, item.unidad, item.descripcion)}`;
}
