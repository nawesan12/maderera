import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";
import { cortesDelPedido } from "@/lib/dal/admin/cortes";
import { Hoja, MUESTRA_DEL_BUILD } from "../../preparando";
import { requireStaffRole } from "@/lib/dal/session";
import { quienEntra } from "@/lib/roles";
import { obtenerPedido } from "@/lib/dal/admin/ventas";
import { configuracionFiscalActual } from "@/lib/dal/admin/facturacion";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { ajustesDelSitio } from "@/lib/dal/contenido";
import { TicketImpreso } from "@/components/impresion/ticket";
import type { DocumentoTicket } from "@/lib/mostrador/ticket";

export const metadata: Metadata = {
  title: "Ticket",
  robots: { index: false, follow: false },
};


/**
 * El papel que se lleva el cliente de una venta de mostrador.
 *
 * **No es un comprobante fiscal y lo dice.** Cuando la venta sale con factura,
 * lo que se imprime es la factura, que ya tiene su propia hoja. Esto es para la
 * otra mitad de las ventas: alguien compra tres tirantes, paga y quiere algo
 * con qué volver si el largo no era el que pidió.
 *
 * Va en 80 mm porque eso es lo que hay en un mostrador. Si se imprime en A4
 * igual sale bien: es una columna angosta centrada, no una hoja rota.
 *
 * Solo el personal. Un ticket lleva el detalle de la venta y el nombre del
 * cliente, y no hay ninguna razón para que sea una dirección que cualquiera
 * pueda recorrer probando números.
 */
export async function generateStaticParams() {
  return MUESTRA_DEL_BUILD;
}

export default function TicketPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return (
    <Hoja que="pedido" params={params}>
      <Contenido params={params} />
    </Hoja>
  );
}

async function Contenido({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  // El ticket lleva los importes: quien entra a Pedidos, no el aserradero.
  await requireStaffRole(...(quienEntra("/admin/pedidos") ?? []));

  const { id } = await params;
  const pedido = await obtenerPedido(id);
  if (!pedido) notFound();

  const anulada = pedido.estado === "cancelado";
  // Con factura viva, el papel que vale es la factura: el ticket «no válido
  // como factura» de una venta facturada podía circular igual (mes simulado,
  // M2S1-083). La anulada imprime su ticket marcado.
  if (pedido.facturaId && !anulada) redirect(`/comprobante/${pedido.facturaId}`);

  const [sucursales, ajustes, cortes, fiscal] = await Promise.all([
    listarSucursalesPublicas(),
    ajustesDelSitio(),
    cortesDelPedido(id).catch(() => []),
    // El CUIT y la condición frente al IVA, de la misma fuente que la
    // factura. Si la configuración no contesta, el ticket sale igual.
    configuracionFiscalActual().catch(() => null),
  ]);

  const sucursal =
    sucursales.find((s) => s.nombre === pedido.sucursal) ?? sucursales[0] ?? null;

  /*
   * El mismo documento y el mismo componente que usa el ticket local.
   *
   * Antes el JSX vivía acá y la versión offline habría sido una copia: dos
   * papeles con el mismo nombre que se separan a la primera corrección. Ahora
   * las dos entradas arman un `DocumentoTicket` y lo dibuja `TicketImpreso`.
   */
  const documento: DocumentoTicket = {
    numero: pedido.numero,
    provisorio: false,
    numeroProvisorio: pedido.numeroProvisorio ?? null,
    fecha: new Date(pedido.createdAt).toISOString(),
    sucursal: {
      nombre: sucursal?.nombre ?? pedido.sucursal ?? "",
      direccion: sucursal?.direccion ?? null,
      telefono: sucursal?.telefono ?? null,
    },
    emisor: {
      razonSocial: fiscal?.razonSocial || "Maderera Juan B. Justo",
      cuit: fiscal?.cuit || null,
      condicionIva: fiscal?.condicionIva ?? null,
    },
    cliente: pedido.empresa || pedido.cliente,
    items: pedido.items.map((item) => ({
      descripcion: item.descripcion,
      cantidad: Number(item.cantidad),
      unidad: item.unidad,
      precioUnitario: Number(item.precioUnitario),
      subtotal: Number(item.subtotal),
      presentacion: item.presentacion,
    })),
    subtotal: Number(pedido.subtotal ?? pedido.total),
    descuento: Number(pedido.descuento ?? 0),
    descuentoMotivo: pedido.descuentoMotivo ?? null,
    costoEnvio: Number(pedido.costoEnvio ?? 0),
    total: Number(pedido.total),
    medioPago: pedido.medioPago ?? null,
    pagos: pedido.pagos.map((p) => ({
      medio: p.medio,
      importe: Number(p.importe),
      tarjeta: p.tarjeta,
      nroLote: p.nroLote,
      nroCupon: p.nroCupon,
      cuotas: p.cuotas,
    })),
    // Solo lo que de verdad va a la cuenta: un pedido del panel sin cobrar,
    // en efectivo y sin cliente, salía «Queda en cuenta corriente» (recorrido
    // de stock, 31/12). Lo que falta cobrar de un pedido no es deuda en la cuenta.
    enCuentaCorriente:
      (pedido.estadoPago === "pendiente" || pedido.estadoPago === "parcial") &&
      (pedido.medioPago === "cuenta_corriente" ||
        (pedido.aCuenta ?? 0) > 0 ||
        pedido.pagos.some((p) => p.medio === "cuenta_corriente")),
    importeEnCuenta:
      pedido.pagos.filter((p) => p.medio === "cuenta_corriente").reduce((s, p) => s + Number(p.importe), 0) ||
      (pedido.aCuenta ?? 0),
    // Una venta de mostrador que quedó "listo" es un acopio: se cobró y la
    // mercadería espera los retiros.
    acopio: pedido.origen === "mostrador" && pedido.estado === "listo",
    whatsapp: ajustes.whatsapp_principal ?? null,
    anulada,
    recibido: pedido.efectivoRecibido ?? null,
    cortes: cortes.filter((c) => c.estado !== "cancelado").map((c) => ({ numero: c.numero, piezas: c.piezas })),
  };


  return <TicketImpreso documento={documento} />;
}
