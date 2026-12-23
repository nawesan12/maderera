/**
 * El papel que se lleva el cliente.
 *
 * Es un dato puro, sin base y sin servidor, y esa es la razón de que exista:
 * cuando la venta se hace sin internet, el ticket tiene que poder armarse e
 * imprimirse con lo que hay en pantalla. La página de servidor que ya existía
 * para reimprimir sigue igual; ahora las dos arman el mismo documento y lo
 * dibuja el mismo componente.
 */

import {
  aCentavos,
  importePorMedio,
  normalizarPagos,
  totalDeLaVenta,
  type LineaDeVenta,
  type MedioDeMostrador,
  type PagoDeVenta,
} from "./importes";

const FECHA_DEL_TICKET = new Intl.DateTimeFormat("es-AR", {
  timeZone: "America/Argentina/Buenos_Aires",
  day: "2-digit",
  month: "2-digit",
  year: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

/**
 * La fecha del papel, en hora argentina y en 24 h. El ticket se arma en el
 * servidor, que corre en UTC, y salía tres horas adelantado («4:08 a. m.» de
 * una venta de la 01:08; mes simulado, H029): una venta de las 22 salía con
 * el día siguiente.
 */
export function fechaDelTicket(iso: string): string {
  return FECHA_DEL_TICKET.format(new Date(iso));
}

export interface LineaDelTicket {
  descripcion: string;
  cantidad: number;
  unidad: string;
  precioUnitario: number;
  subtotal: number;
  /** Media placa: «2 medias placas», no «2 placas» (mes simulado, M2S1-084). */
  presentacion?: string | null;
}

export interface DocumentoTicket {
  /** `PED-1206` cuando ya se sincronizó, o `CAJA1-017` mientras tanto. */
  numero: string;
  /** Si el número todavía es el de la caja y no el definitivo. */
  provisorio: boolean;
  /** El provisorio, cuando ya hay definitivo: el cliente puede volver con ese papel. */
  numeroProvisorio: string | null;
  /** ISO. */
  fecha: string;
  sucursal: { nombre: string; direccion: string | null; telefono: string | null };
  /**
   * Quién vende. La razón social, el CUIT y la condición frente al IVA salen
   * de la configuración fiscal (la misma fuente que la factura); sin conexión
   * puede no haberlos, y el ticket sale sin esa línea.
   */
  emisor: { razonSocial: string; cuit: string | null; condicionIva?: string | null };
  cliente: string;
  items: LineaDelTicket[];
  subtotal: number;
  descuento: number;
  descuentoMotivo: string | null;
  /** El flete del pedido, que no es un renglón: sin él el papel no cierra. */
  costoEnvio?: number;
  total: number;
  medioPago: string | null;
  /**
   * Cómo se pagó, renglón por renglón, con lote y cupón para las tarjetas.
   * Con un solo renglón el papel dice "Pago: Débito", como siempre; con más,
   * lista cada uno con su importe.
   */
  pagos: {
    medio: string;
    importe: number;
    tarjeta: string | null;
    nroLote: string | null;
    nroCupon: string | null;
    cuotas?: number | null;
  }[];
  enCuentaCorriente: boolean;
  /** Cuánto quedó en el libro: en un pago partido no es el total. */
  importeEnCuenta: number;
  /** La mercadería queda en depósito: el papel lo tiene que gritar. */
  acopio: boolean;
  whatsapp: string | null;
  /** La venta se anuló: el papel lo dice bien grande (M2S1-083). */
  anulada?: boolean;
  /** Con cuánto pagó en efectivo: el papel dice el vuelto (M3S1-061). */
  recibido?: number | null;
  /** Los cortes de la venta, con sus piezas: con eso vuelve a retirar (M2S3-095). */
  cortes?: { numero: string; piezas: number }[];
}

export interface ContextoDelTicket {
  sucursal: { nombre: string; direccion: string | null; telefono: string | null };
  /**
   * Quién vende. La razón social, el CUIT y la condición frente al IVA salen
   * de la configuración fiscal (la misma fuente que la factura); sin conexión
   * puede no haberlos, y el ticket sale sin esa línea.
   */
  emisor: { razonSocial: string; cuit: string | null; condicionIva?: string | null };
  whatsapp: string | null;
}

/**
 * Arma el documento con lo que hay en pantalla, antes de que exista el pedido.
 *
 * El total sale de las líneas ya con el descuento repartido —las mismas que se
 * mandan al servidor—, así que el papel y la venta no pueden discrepar.
 */
export function documentoDeVenta(
  venta: {
    numero: string;
    provisorio: boolean;
    cobradaAt: string;
    contactoNombre: string;
    medioPago: string;
    pagos?: PagoDeVenta[];
    acopio?: boolean;
    descuento?: number;
    descuentoMotivo?: string | null;
    /** Las mismas líneas que se mandan a cobrar, sin recortar. */
    lineas: LineaDeVenta[];
    recibido?: number | null;
  },
  contexto: ContextoDelTicket,
): DocumentoTicket {
  const items = venta.lineas.map((l) => ({
    ...l,
    subtotal: aCentavos(l.cantidad * l.precioUnitario),
  }));

  /*
   * El total sale de `totalDeLaVenta`, la misma función que usa el cobro.
   *
   * Tener una cuenta propia acá, aunque sea "la misma fórmula", es cómo el
   * papel y el sistema terminan discrepando por un centavo con cantidades
   * fraccionadas —2,5 m² a $33,33— y esa diferencia se discute en el
   * mostrador, donde el papel siempre gana.
   */
  const subtotal = totalDeLaVenta(venta.lineas);
  const descuento = aCentavos(venta.descuento ?? 0);
  const total = aCentavos(subtotal - descuento);

  // La misma normalización que el cobro: el papel y la venta no pueden
  // contarse los pagos distinto.
  const pagos = normalizarPagos(
    venta.pagos,
    venta.medioPago as MedioDeMostrador,
    total,
  );
  const importeEnCuenta = importePorMedio(pagos, "cuenta_corriente");

  return {
    numero: venta.numero,
    provisorio: venta.provisorio,
    numeroProvisorio: null,
    fecha: venta.cobradaAt,
    sucursal: contexto.sucursal,
    emisor: contexto.emisor,
    cliente: venta.contactoNombre,
    items,
    subtotal,
    descuento,
    descuentoMotivo: venta.descuentoMotivo ?? null,
    total,
    medioPago: venta.medioPago,
    pagos: pagos.map((p) => ({
      medio: p.medio,
      importe: p.importe,
      // Un cheque se nombra por su banco y su número, igual que la tarjeta por
      // su marca y su cupón: es lo que se busca después.
      tarjeta: p.medio === "cheque" ? (p.cheque?.banco ?? null) : (p.tarjeta ?? null),
      nroLote: p.nroLote ?? null,
      nroCupon: p.medio === "cheque" ? (p.cheque?.numero ?? null) : (p.nroCupon ?? null),
      cuotas: p.cuotas ?? null,
    })),
    enCuentaCorriente: importeEnCuenta > 0,
    importeEnCuenta,
    acopio: venta.acopio ?? false,
    whatsapp: contexto.whatsapp,
    recibido: venta.recibido ?? null,
  };

}
