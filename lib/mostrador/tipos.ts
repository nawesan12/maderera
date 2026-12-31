/**
 * Los tipos que comparten la pantalla del mostrador y sus acciones.
 *
 * La lógica que los usaba en el servidor (venta.ts, buscar.ts, caja.ts) se
 * mudó a Go (backend/internal/mostrador, internal/caja): quedan acá las
 * formas, para que la pantalla no dependa de un módulo de servidor.
 */

/** El despiece que se cargó en el mostrador, para que nazca el trabajo. */
export interface CorteDeMostrador {
  variantId: string | null;
  materialDescripcion: string;
  cantoDescripcion: string | null;
  /** La medida de la placa, para que el taller rehaga el mismo plano. */
  placaLargoMm: number | null;
  placaAnchoMm: number | null;
  /** De qué sale: placa entera (null) o media, y en qué sentido partida. */
  mitad: "largo" | "ancho" | null;
  placas: number;
  pasadas: number;
  /** El acomodo corregido a mano, como JSON. */
  acomodoManual: string | null;
  piezas: {
    largoMm: number;
    anchoMm: number;
    cantidad: number;
    respetaVeta: number;
    cantoLargo: number;
    cantoAncho: number;
    etiqueta: string | null;
    aclaracion: string | null;
  }[];
  /** El ancho de la sierra con que se armó el plano. */
  anchoSierraMm?: number | null;
  /** Un corte que ya estaba en la cola sin venta: se cobra y se ata a esta. */
  existente?: string | null;
}

/** Una variante del buscador del mostrador (o de la copia local). */
export interface ResultadoDeMostrador {
  variantId: string;
  sku: string;
  producto: string;
  medida: string;
  unidad: string;
  precio: number;
  /** Lo que hay en la sucursal donde se está vendiendo. */
  stock: number;
  /** Opcionales: la copia local no los guarda. */
  largoMm?: number | null;
  anchoMm?: number | null;
  color?: string | null;
  categoria?: string | null;
  formaDeVenta?: "entera" | "entera_o_media" | "metro_cuadrado";
  precioMediaPct?: number;
  /** Las fracciones que vende además de la entera (products.fracciones). */
  fracciones?: string[];
  /** El de antes de una oferta vigente, para tacharlo. */
  precioAnterior?: number | null;
  /** Lo disponible en las otras sucursales, solo donde hay (la copia local no lo tiene). */
  enOtras?: { sucursal: string; disponible: number }[];
}

/** Una fila del cierre Z: cuánto entró por cada medio. */
/** Las tarjetas del turno por tarjeta y lote: lo que dice el cierre del posnet (casos del mostrador, 22). */
export interface LoteDelTurno {
  medio: "debito" | "credito";
  tarjeta: string;
  lote: string;
  cupones: number;
  total: number;
  pedidos: string;
}

export interface RenglonDelCierre {
  medioPago: string;
  cantidad: number;
  /** En negativo si es una devolución. */
  total: number;
  /**
   * Ventas anuladas durante este turno. La venta anulada sigue en el Z del
   * turno en que se vendió: el cierre de un turno no cambia después. Y las
   * devoluciones parciales hechas en este turno.
   */
  devolucion: boolean;
  /** Quién cobró el recibo, si no es quien abrió el turno. */
  quien?: string | null;
  /** Lo cobrado por recibos durante el turno. */
  cobranza?: boolean;
  /** El cobro es de un pedido, no de la cuenta. */
  dePedido?: boolean;
  /** Los pedidos de las devoluciones, o los recibos que cobró otra persona. */
  pedidos?: string | null;
}

