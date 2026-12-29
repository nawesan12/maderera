import type { Metadata } from "next";
import { connection } from "next/server";
import { notFound } from "next/navigation";
import { staffOrNull } from "@/lib/dal/session";
import { datosParaTransferir } from "@/lib/dal/pagos";
import { numeroWhatsapp } from "@/lib/whatsapp/enlace";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { PAGO } from "@/lib/sitio/editables/compra";
import { BloquePago, type AvisoDeMuestra, type EstadoDelPago } from "@/components/pagos/bloque-pago";

/* Espera la sesión: es solo para el personal. */
export const instant = false;

export const metadata: Metadata = { title: "Muestra del pago", robots: { index: false, follow: false } };

const NUMERO = "PED-0000";
const TOTAL = 204_732;

interface Caso {
  titulo: string;
  medioPago: string | null;
  estadoPedido?: string;
  estadoPago?: string;
  saldo?: number;
  cobro?: EstadoDelPago | null;
  disponible?: boolean;
  muestra?: AvisoDeMuestra;
}

const cobro = (estado: string, proveedor: string, motivoRechazo: string | null = null): EstadoDelPago => ({
  estado,
  proveedor,
  monto: TOTAL,
  comprobanteUrl: null,
  motivoRechazo,
});

/**
 * Cada estado del bloque de pago de un pedido, uno debajo del otro, con los
 * componentes de verdad: es lo que muestra la vista previa de Textos y fotos
 * para los textos `pago.*`. Apuntaba a la lista de Mi cuenta (o, sin campo
 * elegido, a la confirmación de la compra, que sin tienda lleva al catálogo y
 * en desarrollo tiraba el error del redirect), y ningún `pago.*` se veía
 * (recorrido del 29/12). Los avisos que aparecen al tocar «Informar el
 * pago» (el tope y el comprobante que falta) se muestran ya abiertos.
 *
 * Solo para el personal: un cliente no tiene nada que hacer acá, y el pedido
 * de muestra no existe (Go rechaza lo que se mande).
 */
export default async function MuestraDelPago() {
  if (!(await staffOrNull())) notFound();
  await connection();
  const [tx, banco, whatsapp] = await Promise.all([textos(), datosParaTransferir(), numeroWhatsapp()]);
  const t = resolver(tx.t, PAGO);

  const casos: Caso[] = [
    { titulo: "Por transferencia", medioPago: "transferencia" },
    { titulo: "Si informa más de lo que se puede", medioPago: "transferencia", muestra: "tope" },
    {
      titulo: "Si no eligió el comprobante, con uno anterior rechazado",
      medioPago: "transferencia",
      cobro: cobro("rechazado", "transferencia", "el importe no coincide"),
      muestra: "sin-archivo",
    },
    { titulo: "Con Mercado Pago", medioPago: "mercado_pago", disponible: true },
    {
      titulo: "Con Mercado Pago, después de un pago rechazado",
      medioPago: "mercado_pago",
      disponible: true,
      cobro: cobro("rechazado", "mercado_pago", "fondos insuficientes"),
    },
    { titulo: "Mercado Pago pendiente", medioPago: "mercado_pago", cobro: cobro("pendiente", "mercado_pago") },
    { titulo: "Comprobante en revisión", medioPago: "transferencia", cobro: cobro("en_revision", "transferencia") },
    {
      titulo: "Comprobante en revisión, pedido entregado",
      medioPago: "transferencia",
      estadoPedido: "entregado",
      cobro: cobro("en_revision", "transferencia"),
    },
    { titulo: "Pagado", medioPago: "transferencia", estadoPago: "pagado", estadoPedido: "preparando", cobro: cobro("aprobado", "transferencia") },
    { titulo: "A cuenta corriente", medioPago: "cuenta_corriente" },
    { titulo: "Se paga al retirar", medioPago: "efectivo" },
    { titulo: "Pedido cancelado", medioPago: "transferencia", estadoPedido: "cancelado" },
  ];

  return (
    <div className="min-h-screen bg-sitio-alt">
      <div className="mx-auto max-w-2xl space-y-8 px-4 py-10 sm:px-6 sm:py-12">
        <h1 className="text-2xl font-bold">Cómo se ve el pago de un pedido</h1>
        {casos.map((c) => (
          <section key={c.titulo} className="space-y-2">
            <h2 className="text-sm font-semibold text-muted-foreground">{c.titulo}</h2>
            <BloquePago
              numero={NUMERO}
              token=""
              total={TOTAL}
              saldo={c.saldo ?? (c.estadoPago === "pagado" ? 0 : TOTAL)}
              estadoPedido={c.estadoPedido ?? "pendiente"}
              medioPago={c.medioPago}
              estadoPago={c.estadoPago ?? "pendiente"}
              cobro={c.cobro ?? null}
              banco={banco}
              enVivo
              disponible={c.disponible ?? false}
              textos={t}
              whatsapp={whatsapp}
              muestra={c.muestra}
            />
          </section>
        ))}
      </div>
    </div>
  );
}
