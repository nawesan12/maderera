import { relations } from "drizzle-orm";
import {
  boolean,
  date,
  index,
  integer,
  numeric,
  pgEnum,
  pgTable,
  text,
  timestamp,
  uniqueIndex,
  uuid,
} from "drizzle-orm/pg-core";
import { branches } from "./inventory";
import { customers, sellers } from "./customers";
import { productVariants } from "./catalog";
import { condicionIva } from "./profiles";

/* -------------------------------------------------------------------------- */
/* Presupuestos                                                                */
/* -------------------------------------------------------------------------- */

export const estadoPresupuesto = pgEnum("estado_presupuesto", [
  "pendiente",
  "revision",
  "enviado",
  "aceptado",
  "rechazado",
  "vencido",
]);

/**
 * De dónde salió: el presupuestador del sitio, la calculadora o el mostrador.
 *
 * `express` es el del portal de profesionales (cláusula 1.7): mismo objeto, pero
 * con un compromiso de respuesta en 24 horas. No es un tipo distinto de
 * presupuesto, es una promesa distinta sobre cuándo se contesta, y por eso va
 * como origen y no como tabla aparte.
 */
export const origenPresupuesto = pgEnum("origen_presupuesto", [
  "sitio",
  "calculadora",
  "mostrador",
  "telefono",
  "express",
  "whatsapp",
]);

export const quotes = pgTable(
  "quotes",
  {
    id: uuid().primaryKey().defaultRandom(),
    /** Número visible, del estilo P-2026-0421. */
    numero: text().notNull(),
    customerId: uuid().references(() => customers.id, { onDelete: "set null" }),
    /** Datos de contacto de quien pidió, aunque todavía no sea cliente cargado. */
    contactoNombre: text().notNull(),
    contactoEmail: text(),
    contactoTelefono: text(),
    branchId: uuid().references(() => branches.id, { onDelete: "set null" }),
    estado: estadoPresupuesto().notNull().default("pendiente"),
    origen: origenPresupuesto().notNull().default("mostrador"),
    subtotal: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    total: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    notas: text(),
    asesor: text(),
    /** El vendedor de la operación. Se hereda del cliente y se puede cambiar. */
    sellerId: uuid().references(() => sellers.id, { onDelete: "set null" }),
    /** Hasta cuándo vale. Los precios se mueven y un presupuesto viejo no obliga. */
    validoHasta: timestamp({ withTimezone: true }),
    /**
     * Cuándo vence el compromiso de respuesta.
     *
     * Solo lo tienen los express. Sirve para ordenar la cola por urgencia real
     * y para que el panel muestre en rojo lo que se está por pasar de hora: un
     * SLA que nadie ve es un SLA que no se cumple.
     */
    respondeHasta: timestamp({ withTimezone: true }),
    /**
     * Para cuándo lo necesita el cliente.
     *
     * El brief lo pone entre los datos mínimos que hay que pedir, junto con
     * las medidas, la cantidad y el material. No es lo mismo que
     * `respondeHasta`: eso es cuándo contestamos nosotros, esto es cuándo lo
     * necesita la obra. Ordena la cola por lo que de verdad apura, que muchas
     * veces no es lo que entró primero.
     */
    necesitaPara: timestamp({ withTimezone: true }),
    /** Por qué se perdió (al rechazarlo): Precio, Se lo llevó otro… */
    motivoRechazo: text(),
    createdByUserId: text(),
    /** La persona de la cuenta que lo pidió, si no fue el titular (01040). */
    personaUserId: text(),
    /** La persona de la cuenta que lo aceptó o rechazó, si no fue el titular (01040). */
    respondidoPorUserId: text(),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /** La clave por intento del presupuesto del mostrador: el doble toque no emite dos (00350). */
    claveMostrador: text(),
    /** El token del enlace al PDF que se le manda al cliente (00800). */
    publicToken: uuid().notNull().defaultRandom(),
    /** De dónde vino quien lo pidió en el sitio: el link con origen (00920). */
    vinoDe: text(),
    /* 01161: la clave del alta contra los reintentos y la huella de lo que se mandó. */
    clave: text(),
    huella: text(),
  },
  (t) => [
    uniqueIndex("quotes_numero_idx").on(t.numero),
    index("quotes_customer_idx").on(t.customerId),
    index("quotes_estado_idx").on(t.estado),
    index("quotes_created_idx").on(t.createdAt),
    index("quotes_necesita_idx").on(t.necesitaPara),
  ],
);

/**
 * Línea de presupuesto.
 *
 * Guarda la descripción y el precio del momento además del `variantId`. Un
 * presupuesto es una oferta con fecha: si después cambia el precio de lista o se
 * da de baja el producto, el papel que recibió el cliente tiene que seguir
 * diciendo lo mismo.
 */
export const quoteItems = pgTable(
  "quote_items",
  {
    id: uuid().primaryKey().defaultRandom(),
    quoteId: uuid()
      .notNull()
      .references(() => quotes.id, { onDelete: "cascade" }),
    variantId: uuid().references(() => productVariants.id, {
      onDelete: "set null",
    }),
    descripcion: text().notNull(),
    unidad: text().notNull().default("unidad"),
    cantidad: numeric({ precision: 12, scale: 2 }).notNull(),
    precioUnitario: numeric({ precision: 12, scale: 2 }).notNull(),
    subtotal: numeric({ precision: 12, scale: 2 }).notNull(),
    /** Media placa al largo o al ancho; `null` es la unidad tal cual. */
    presentacion: text(),
    notas: text(),
    orden: integer().notNull().default(0),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    precioLista: numeric({ precision: 12, scale: 2 }),
  },
  (t) => [index("quote_items_quote_idx").on(t.quoteId)],
);

/* -------------------------------------------------------------------------- */
/* Pedidos                                                                     */
/* -------------------------------------------------------------------------- */

export const estadoPedido = pgEnum("estado_pedido", [
  "pendiente",
  "preparando",
  "listo",
  "en-camino",
  "entregado",
  "cancelado",
]);

export const tipoEntrega = pgEnum("tipo_entrega", ["retiro", "envio"]);

export const origenPedido = pgEnum("origen_pedido", [
  "tienda",
  "mostrador",
  "telefono",
  "presupuesto",
]);

export const medioPago = pgEnum("medio_pago", [
  "mercado_pago",
  "transferencia",
  "efectivo",
  // Débito y crédito van separados a propósito: en el mostrador se rinden
  // distinto —el débito acredita al otro día y el crédito según el plan— y
  // juntarlos en "tarjeta" obligaría a desarmarlos después a mano.
  "debito",
  "credito",
  "cuenta_corriente",
  /**
   * Cheque o e-Cheq, en el mostrador (30/9/2026). El cheque en sí —banco,
   * número, fecha— vive en `cheques`, atado a este renglón por
   * `cheques.orderPaymentId`, y entra a la cartera al cobrar.
   */
  "cheque",
]);

export const estadoPago = pgEnum("estado_pago", [
  "pendiente",
  "pagado",
  "parcial",
  "rechazado",
  "reintegrado",
]);

export const orders = pgTable(
  "orders",
  {
    id: uuid().primaryKey().defaultRandom(),
    // Un pedido de la lista mayorista (00940): lo marca Go.
    mayorista: boolean().notNull().default(false),
    // Cancelado por vencer sin pagar (01090): lo marca el worker de Go.
    vencidoAt: timestamp({ withTimezone: true }),
    numero: text().notNull(),
    /**
     * Token de la página de seguimiento.
     *
     * El número de pedido es consecutivo y sin huecos —`PED-1000`, `PED-1001`,
     * `PED-1002`— porque se dice por teléfono y va en el remito. Eso lo vuelve
     * enumerable: con el número solo alcanzando para abrir `/pedido/…`,
     * cualquiera recorría la secuencia y se llevaba el nombre, el teléfono, la
     * dirección y la compra de **cada cliente de la maderera**.
     *
     * Así que el número identifica y el token autoriza. Quien tiene el enlace
     * ve su pedido —es lo que hace falta para el carrito sin cuenta— y quien
     * no lo tiene no ve nada, salvo que tenga sesión y el pedido sea suyo.
     */
    publicToken: uuid().notNull().defaultRandom(),
    customerId: uuid().references(() => customers.id, { onDelete: "set null" }),
    quoteId: uuid().references(() => quotes.id, { onDelete: "set null" }),
    contactoNombre: text().notNull(),
    contactoEmail: text(),
    contactoTelefono: text(),
    branchId: uuid().references(() => branches.id, { onDelete: "set null" }),
    estado: estadoPedido().notNull().default("pendiente"),
    origen: origenPedido().notNull().default("mostrador"),
    tipoEntrega: tipoEntrega().notNull().default("retiro"),
    direccionEntrega: text(),
    /** Zona de envío elegida, para poder explicar el costo cobrado. */
    zonaEnvio: text(),
    costoEnvio: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    /** El envío se pasó a pedido con «Sin cargo»: no es un flete por cotizar. */
    fleteSinCargo: boolean().notNull().default(false),
    subtotal: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    /**
     * Descuento sobre el total, en plata.
     *
     * Se guarda aparte y no se deduce de `subtotal - total` porque en el medio
     * está el costo de envío: `total = subtotal + envío − descuento`, y con dos
     * incógnitas en una resta no se reconstruye ninguna.
     */
    descuento: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    /** Por qué se hizo. Un descuento sin motivo no se puede revisar después. */
    descuentoMotivo: text(),
    total: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    medioPago: medioPago(),
    estadoPago: estadoPago().notNull().default("pendiente"),
    /** El vendedor de la operación. Se hereda del cliente y se puede cambiar. */
    sellerId: uuid().references(() => sellers.id, { onDelete: "set null" }),
    notas: text(),
    /**
     * Clave que trae la pantalla del mostrador para que una venta no se cobre
     * dos veces.
     *
     * En el mostrador el riesgo no es el reintento de un proveedor sino la
     * mano: se toca "Cobrar", la pantalla tarda un segundo y se vuelve a tocar.
     * Sin esto salen dos pedidos, se descuenta dos veces el stock y se le cobra
     * dos veces al cliente que está parado ahí.
     *
     * La clave la genera el navegador al empezar la venta y viaja con ella. El
     * índice único es la garantía real: dos envíos simultáneos no pueden
     * insertar los dos, gane el que gane la carrera.
     */
    claveMostrador: text(),

    /**
     * El número que se llevó el cliente cuando la venta se hizo sin internet.
     *
     * Del estilo `CAJA1-017`, asignado por la máquina. El `numero` definitivo
     * lo pone el servidor al sincronizar, pero el papel que quedó en la mano
     * dice este, y por eso se conserva: es la única forma de encontrar la venta
     * cuando alguien vuelve con el ticket provisorio.
     */
    numeroProvisorio: text(),

    /**
     * La hora real en que se cobró, según el reloj del mostrador.
     *
     * `createdAt` se escribe con este valor **acotado** —nunca en el futuro,
     * nunca más de siete días atrás— porque de ahí salen las ventas del día y
     * el cierre de caja: si la conexión vuelve al otro día, las ventas de ayer
     * aparecerían como de hoy y la caja no cerraría. El valor crudo queda acá
     * para que un reloj mal puesto se pueda ver.
     */
    cobradaAt: timestamp({ withTimezone: true }),

    /** Cuándo llegó al servidor. `null` significa que nació en línea. */
    sincronizadaAt: timestamp({ withTimezone: true }),
    createdByUserId: text(),
    /** La persona de la cuenta que lo pidió, si no fue el titular (01040). */
    personaUserId: text(),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    anulacionAutorizadaPor: text(),
    autorizadoPor: text(),
    bajoListaSinAutorizar: boolean().notNull().default(false),
    creditoSinAutorizar: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    dejadoDeCobrar: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    entregarEl: date(),
    huellaMostrador: text(),
    mercaderiaNoVolvio: boolean().notNull().default(false),
    /** Con qué salió la venta del mostrador: «interno» o «fiscal» (migración 00230). */
    comprobante: text(),
    /** Cuándo cuenta como vendida: la primera entrega o factura (migración 00275). */
    vendidoAt: timestamp({ withTimezone: true }),
    /** La primera entrega, la primera factura y la cancelación: de ahí sale vendidoAt según la regla (migración 00320). */
    entregadoAt: timestamp({ withTimezone: true }),
    facturadoAt: timestamp({ withTimezone: true }),
    canceladoAt: timestamp({ withTimezone: true }),
    /** Lo que un pedido partido cargó a la cuenta corriente; el resto, con medioPago (00311). */
    aCuenta: numeric({ precision: 12, scale: 2 }),
    /** Con cuánto pagó en efectivo, para el vuelto del ticket (00350). */
    efectivoRecibido: numeric({ precision: 12, scale: 2 }),
    /** La sucursal de la caja que la cobró, si no es branchId: la venta de un corte de otra sucursal (00452). */
    cajaBranchId: uuid().references(() => branches.id, { onDelete: "set null" }),
    /** El admin que firmó con su PIN la salida sin cobrar, cuánto faltaba y cuándo (00465). */
    salidaAutorizadaPor: text(),
    salidaSinCobrar: numeric({ precision: 12, scale: 2 }),
    salidaAutorizadaAt: timestamp({ withTimezone: true }),
    /** Cuándo se le pidió la reseña al cliente: una sola vez por pedido (00822). */
    resenaPedidaAt: timestamp({ withTimezone: true }),
    /** De dónde vino quien compró en el sitio: el link con origen (00920). */
    vinoDe: text(),
    /** El pedido del bot de WhatsApp: la conversación que lo pidió y el mensaje que lo cerró (01080). */
    botConversacionId: uuid(),
    botEntranteId: text(),
    /**
     * La factura que pidió en la tienda (01330): consumidor final elegido a
     * propósito, o a un CUIT con su razón social, domicilio fiscal y correo.
     * Null es «no pidió nada»: sale con la ficha. Manda sobre la ficha al
     * facturar (backend/internal/facturacion, PedidoParaFacturar).
     */
    facturaCondicionIva: condicionIva(),
    facturaCuit: text(),
    facturaRazonSocial: text(),
    facturaCalle: text(),
    facturaLocalidad: text(),
    facturaProvincia: text(),
    facturaCodigoPostal: text(),
    facturaEmail: text(),
  },

  (t) => [
    uniqueIndex("orders_numero_idx").on(t.numero),
    uniqueIndex("orders_clave_mostrador_idx").on(t.claveMostrador),
    /*
     * Segunda línea de defensa contra una caja que duplique su contador, y lo
     * que permite buscar por el número que el cliente tiene en la mano.
     */
    uniqueIndex("orders_numero_provisorio_idx").on(t.numeroProvisorio),
    index("orders_customer_idx").on(t.customerId),
    index("orders_estado_idx").on(t.estado),
    index("orders_created_idx").on(t.createdAt),
  ],
);

export const orderItems = pgTable(
  "order_items",
  {
    id: uuid().primaryKey().defaultRandom(),
    orderId: uuid()
      .notNull()
      .references(() => orders.id, { onDelete: "cascade" }),
    variantId: uuid().references(() => productVariants.id, {
      onDelete: "set null",
    }),
    descripcion: text().notNull(),
    unidad: text().notNull().default("unidad"),
    cantidad: numeric({ precision: 12, scale: 2 }).notNull(),
    precioUnitario: numeric({ precision: 12, scale: 2 }).notNull(),
    subtotal: numeric({ precision: 12, scale: 2 }).notNull(),
    /** Media placa al largo o al ancho; `null` es la unidad tal cual. */
    presentacion: text(),
    /**
     * Cuánto stock descuenta cada unidad de esta línea.
     *
     * Casi siempre 1. Una media placa descuenta 0,5; un m² de una placa que se
     * vende por metro cuadrado descuenta 1 / área de la placa. **Se congela al
     * vender**, como el precio: si mañana el producto cambia de forma de venta,
     * el acopio que se retire en tres semanas tiene que descontar lo que se
     * vendió, no lo que diga el producto ese día. `unidadesDeStock()` en
     * `lib/ventas/forma-de-venta.ts` es la única cuenta que lo usa.
     */
    stockPorUnidad: numeric({ precision: 12, scale: 6, mode: "number" })
      .notNull()
      .default(1),

    /**
     * El costo de la variante **en el momento de la venta**.
     *
     * Congelado acá además de estar en la variante, por la misma razón que el
     * precio: el promedio ponderado se recalcula con cada recepción, y leer el
     * costo de hoy para una venta de marzo reescribiría el margen de marzo cada
     * vez que llega un camión.
     *
     * `null` en todo lo anterior al módulo de compras. No se rellena hacia
     * atrás: el único valor posible sería el costo de hoy, y eso pintaría de
     * margen inventado seis meses de ventas.
     */
    costoUnitario: numeric({ precision: 14, scale: 4 }),

    /**
     * La alícuota con la que se vendió esta línea.
     *
     * El margen es neto contra neto y el subtotal de arriba es **final**:
     * compararlo con el costo sin desagregar infla el margen un 21 %
     * sistemático. Y la constante 21 no alcanza porque la maderera vende
     * algunos ítems al 10,5 %.
     */
    alicuotaIva: numeric({ precision: 5, scale: 2 }),

    orden: integer().notNull().default(0),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    delCorte: boolean().notNull().default(false),
    precioLista: numeric({ precision: 12, scale: 2 }),
    /* 00340: el corte cuyas pasadas se sumaron al pedido (FK en goose). */
    cuttingOrderId: uuid(),
  },
  (t) => [index("order_items_order_idx").on(t.orderId)],
);

/**
 * Cada cambio de estado, con quién lo hizo.
 *
 * "¿Quién dijo que este pedido estaba listo?" es una pregunta que aparece sola
 * cuando el cliente llega al mostrador y la mercadería no está preparada.
 */
export const orderStatusHistory = pgTable(
  "order_status_history",
  {
    id: uuid().primaryKey().defaultRandom(),
    orderId: uuid()
      .notNull()
      .references(() => orders.id, { onDelete: "cascade" }),
    estado: estadoPedido().notNull(),
    nota: text(),
    createdByUserId: text(),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("order_status_history_order_idx").on(t.orderId)],
);

/**
 * Cómo se pagó una venta, renglón por renglón.
 *
 * Dos pedidos de la clienta en uno. "Fiscalmente les piden el código de que se
 * pagó con qué: nro de lote, nro de valor" —el cupón de la tarjeta— y "poder
 * adjuntar varias formas de pago": la compra que se paga mitad en efectivo y
 * mitad con débito hoy se guarda como un solo `medioPago` y la caja cierra con
 * una diferencia inventada.
 *
 * `orders.medioPago` sigue existiendo como el medio principal —el de mayor
 * importe— porque todo el cierre de caja y los reportes históricos leen de ahí.
 * Esta tabla es el detalle; para una venta de un solo pago dicen lo mismo.
 */
export const orderPayments = pgTable(
  "order_payments",
  {
    id: uuid().primaryKey().defaultRandom(),
    orderId: uuid()
      .notNull()
      .references(() => orders.id, { onDelete: "cascade" }),
    medio: medioPago().notNull(),
    importe: numeric({ precision: 12, scale: 2 }).notNull(),
    /** Nro de lote del cierre de la terminal. Solo tarjetas. */
    nroLote: text(),
    /** Nro de cupón o valor. Solo tarjetas. */
    nroCupon: text(),
    /** Qué tarjeta o banco: "Visa Galicia", "Naranja". Texto libre. */
    tarjeta: text(),
    /**
     * En cuántas cuotas se pagó. Uno es "un pago".
     *
     * **No cambia lo que se cobra.** Las cuotas sin interés las financia el
     * banco o la tarjeta: la maderera cobra el total igual. Se guarda porque
     * va en el comprobante y porque es lo que permite conciliar después contra
     * la liquidación de la terminal, donde una venta en doce cuotas se acredita
     * distinto de una en un pago.
     *
     * Solo tiene sentido en crédito; en efectivo o transferencia queda en uno.
     */
    cuotas: integer().notNull().default(1),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("order_payments_order_idx").on(t.orderId)],
);

export type OrderPayment = typeof orderPayments.$inferSelect;

/* -------------------------------------------------------------------------- */
/* Cortes de placa                                                             */
/* -------------------------------------------------------------------------- */

export const estadoCorte = pgEnum("estado_corte", [
  "en-cola",
  "en-proceso",
  "terminado",
  "retirado",
  /*
   * La venta que lo pidió se anuló.
   *
   * No se borra el trabajo: queda con su despiece y su historia, como todo lo
   * demás que se deshace en este sistema. Lo que cambia es que sale de la cola,
   * porque cortar las piezas de una venta que ya no existe es material tirado.
   */
  "cancelado",
]);

/**
 * En qué sentido se parte una placa cuando se vende por la mitad.
 *
 * `largo` deja la veta entera: el corte corre paralelo al largo y salen dos
 * mitades de 2750 × 915. `ancho` corta la veta: salen dos de 1375 × 1830.
 */
export const mitadDePlaca = pgEnum("mitad_placa", ["largo", "ancho"]);

export const cuttingOrders = pgTable(
  "cutting_orders",
  {
    id: uuid().primaryKey().defaultRandom(),
    numero: text().notNull(),
    customerId: uuid().references(() => customers.id, { onDelete: "set null" }),
    orderId: uuid().references(() => orders.id, { onDelete: "set null" }),
    contactoNombre: text().notNull(),
    branchId: uuid().references(() => branches.id, { onDelete: "set null" }),
    /** Placa que se va a cortar. */
    variantId: uuid().references(() => productVariants.id, {
      onDelete: "set null",
    }),
    materialDescripcion: text().notNull(),
    /**
     * La medida de la placa de este trabajo, en milímetros.
     *
     * Normalmente sale de la variante del catálogo, y estas dos columnas están
     * en nulo. Se cargan cuando la medida es otra: material que trajo el
     * cliente, un retazo grande que ya estaba cortado, o una placa importada
     * que no mide lo de plaza. Antes, sin variante, el plano se armaba con
     * 1830 × 2750 y la pantalla avisaba «medida supuesta»; lo que faltaba era
     * poder escribir la de verdad.
     */
    placaLargoMm: integer(),
    placaAnchoMm: integer(),
    /**
     * Si el trabajo sale de media placa, y en qué sentido se parte.
     *
     * La maderera vende media placa, y no es lo mismo partirla a lo largo que
     * al ancho: de una 2750 × 1830 salen dos de 2750 × 915 o dos de 1375 × 1830,
     * y qué piezas entran cambia por completo. Lo elige quien carga el trabajo
     * —no lo decide el sistema— porque depende de la placa que haya en el
     * depósito y de cómo corre el dibujo cuando es de color.
     *
     * Nulo es placa entera, que es el caso normal.
     */
    mitad: mitadDePlaca(),
    placas: integer().notNull().default(1),
    /**
     * Pasadas de sierra del trabajo, para poder cobrarlo.
     *
     * El corte se cobra **por pasada** (del brief: $1.200 la placa, $1.400 el
     * tablero de madera, con precio propio para mayoristas). Cuántas pasadas
     * lleva un despiece no lo sabe la plataforma: lo resuelve el optimizador de
     * la seccionadora al armar el patrón. Así que lo carga quien opera, después
     * de optimizar, y recién ahí el cargo es real.
     *
     * Cero significa "todavía no se midió", no "sale gratis".
     */
    pasadas: integer().notNull().default(0),
    /** Las de antes de que el taller las corrigiera al terminar: «Deshacer» las devuelve (00466). */
    pasadasPrevias: integer(),
    /** Los metros de sierra del plano, anotados al terminar (00960): el mantenimiento de la máquina. */
    metrosCorte: numeric({ precision: 10, scale: 2 }),
    /**
     * Qué tapacanto lleva el trabajo: color y espesor ("blanco 0,45 mm").
     *
     * Va a nivel del trabajo porque el canto es uno para todo el despiece; la
     * excepción puntual se anota en la aclaración de la pieza, igual que en la
     * planilla que el taller usa hoy.
     */
    cantoDescripcion: text(),
    /**
     * Las piezas que alguien mandó a mano a una placa, como JSON.
     *
     * `[{ indice, unidad, placa, girada? }]`. El acomodo lo calcula la
     * plataforma, pero quien mira la placa puede corregirlo —"esta puerta que
     * salga de la placa nueva, no de la que tiene el borde golpeado"— y esa
     * decisión tiene que sobrevivir al guardado. Sin esto, mover una pieza y
     * apretar Guardar la devolvía al automático sin avisar.
     *
     * Va como texto y no como columnas porque es una lista de largo variable
     * que solo se lee entera, igual que `cuttingExportProfiles.columnas`.
     *
     * **No guarda coordenadas**: ver `PiezaFijada` en `lib/cortes/plano.ts`.
     * Un punto exacto no se puede reconstruir y además permitiría armar
     * patrones que la seccionadora no puede cortar.
     */
    acomodoManual: text(),
    /**
     * Lo que se come la sierra en **este** trabajo, en mm.
     *
     * De la clienta (30/9/2026): «hacer que los 5 mm que saca la máquina por
     * corte sean editables». Era un solo número para todo el sistema, y peor:
     * los trabajos no lo guardaban, así que cambiarlo en la configuración
     * redibujaba los planos viejos —y su precio— con un disco que no era el
     * que los cortó. Ahora nace con el valor de la configuración y quien arma
     * el trabajo lo puede cambiar.
     */
    anchoSierraMm: numeric({ precision: 4, scale: 1, mode: "number" }).notNull().default(5),
    /**
     * Con qué versión del motor se armó el plano de este trabajo.
     *
     * El plano no se guarda: se rehace en la ficha, el PDF y la hoja del
     * taller. Cuando el motor mejora (1/10/2026, la búsqueda de
     * `lib/cortes/plano.ts`), un trabajo viejo se redibujaría distinto de lo
     * que se cobró y de lo que el taller ya tiene impreso. Cada trabajo se
     * dibuja con el motor con el que nació: 1 = las ocho combinaciones
     * fijas, 2 = con búsqueda.
     */
    motorPlano: integer().notNull().default(2),
    estado: estadoCorte().notNull().default("en-cola"),
    urgente: integer().notNull().default(0),
    notas: text(),
    createdByUserId: text(),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    contactoTelefono: text(),
    retiraEl: date(),
    /* 00240: cuándo salió de la máquina, la reposición sin cargo y por qué se anuló. */
    terminadoAt: timestamp({ withTimezone: true }),
    sinCargo: boolean().notNull().default(false),
    motivoAnulado: text(),
    /* 00340: el pedido aparte con las pasadas, si el suyo ya no se tocaba (FK en goose). */
    cargoOrderId: uuid(),
    /* 00390: el total que se le dijo al cliente al tomar el corte suelto. */
    totalTomado: numeric({ precision: 14, scale: 2, mode: "number" }),
    /* 00600: qué se vendió de cada placa del plano («entera», «1/4-cruz»…). */
    fracciones: text().array(),
    /* 00459: el pedido del corte que se rehace (FK en goose). */
    rehacerDe: uuid(),
    /* 01161: la clave del alta contra los reintentos y la huella de lo que se mandó. */
    clave: text(),
    huella: text(),
  },
  (t) => [
    uniqueIndex("cutting_orders_numero_idx").on(t.numero),
    index("cutting_orders_estado_idx").on(t.estado),
  ],
);

/**
 * Piezas a cortar.
 *
 * Las medidas van en milímetros y en columnas separadas, no como texto libre:
 * son los números que después necesita el optimizador de la máquina para armar
 * el patrón de corte. Guardarlas como "60x40 (x4)" obligaría a volver a
 * tipearlas.
 */
export const cuttingItems = pgTable(
  "cutting_items",
  {
    id: uuid().primaryKey().defaultRandom(),
    cuttingOrderId: uuid()
      .notNull()
      .references(() => cuttingOrders.id, { onDelete: "cascade" }),
    largoMm: integer().notNull(),
    anchoMm: integer().notNull(),
    cantidad: integer().notNull().default(1),
    /** Si la veta tiene que correr en un sentido, no se puede rotar la pieza. */
    respetaVeta: integer().notNull().default(0),
    /**
     * Cuántos lados de esa medida llevan tapacanto: 0, 1 o 2.
     *
     * Así carga la planilla real del taller ("puede ser 0, 1 si lleva canto un
     * solo lado, o 2 si lleva ambos"). Antes era un sí/no y una pieza con canto
     * en los dos largos no se podía decir.
     */
    cantoLargo: integer().notNull().default(0),
    cantoAncho: integer().notNull().default(0),
    /** Excepción puntual de la pieza: otro color o espesor de canto. */
    aclaracion: text(),
    etiqueta: text(),
    orden: integer().notNull().default(0),
  },
  (t) => [index("cutting_items_order_idx").on(t.cuttingOrderId)],
);

/**
 * Cómo se le arma el archivo a la máquina de corte.
 *
 * Una fila por perfil, editable desde el panel. Va a la base y no a una
 * constante del código porque **todavía no vimos un archivo real del taller**:
 * no sabemos qué programa usan para optimizar, ni qué columnas espera. Dejarlo
 * escrito en el código obligaría a un deploy para acertarle, y va a haber que
 * probar varias veces contra la máquina hasta que importe limpio.
 *
 * Es la misma decisión que se tomó con la migración desde el sistema anterior,
 * y por la misma razón.
 */
export const cuttingExportProfiles = pgTable(
  "cutting_export_profiles",
  {
    id: uuid().primaryKey().defaultRandom(),
    nombre: text().notNull(),
    /** Con qué programa se probó. Se completa después de la visita al taller. */
    programa: text(),
    separador: text().notNull().default(";"),
    conEncabezado: boolean().notNull().default(true),
    unidad: text().notNull().default("mm"),
    decimal: text().notNull().default(","),
    valorSi: text().notNull().default("Sí"),
    valorNo: text().notNull().default("No"),
    finDeLinea: text().notNull().default("crlf"),
    /** Las columnas y su orden, como JSON: `[{clave, encabezado}]`. */
    columnas: text().notNull(),
    /** El que se usa cuando el operador aprieta "Exportar" sin elegir. */
    porDefecto: boolean().notNull().default(false),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [uniqueIndex("cutting_export_profiles_nombre_idx").on(t.nombre)],
);

export type CuttingExportProfile = typeof cuttingExportProfiles.$inferSelect;

/* -------------------------------------------------------------------------- */
/* Relaciones                                                                  */
/* -------------------------------------------------------------------------- */

export const quotesRelations = relations(quotes, ({ one, many }) => ({
  customer: one(customers, {
    fields: [quotes.customerId],
    references: [customers.id],
  }),
  branch: one(branches, { fields: [quotes.branchId], references: [branches.id] }),
  items: many(quoteItems),
}));

export const quoteItemsRelations = relations(quoteItems, ({ one }) => ({
  quote: one(quotes, { fields: [quoteItems.quoteId], references: [quotes.id] }),
  variant: one(productVariants, {
    fields: [quoteItems.variantId],
    references: [productVariants.id],
  }),
}));

export const ordersRelations = relations(orders, ({ one, many }) => ({
  customer: one(customers, {
    fields: [orders.customerId],
    references: [customers.id],
  }),
  quote: one(quotes, { fields: [orders.quoteId], references: [quotes.id] }),
  branch: one(branches, { fields: [orders.branchId], references: [branches.id] }),
  items: many(orderItems),
  historial: many(orderStatusHistory),
}));

export const orderItemsRelations = relations(orderItems, ({ one }) => ({
  order: one(orders, { fields: [orderItems.orderId], references: [orders.id] }),
  variant: one(productVariants, {
    fields: [orderItems.variantId],
    references: [productVariants.id],
  }),
}));

export const cuttingOrdersRelations = relations(
  cuttingOrders,
  ({ one, many }) => ({
    customer: one(customers, {
      fields: [cuttingOrders.customerId],
      references: [customers.id],
    }),
    branch: one(branches, {
      fields: [cuttingOrders.branchId],
      references: [branches.id],
    }),
    piezas: many(cuttingItems),
  }),
);

export const cuttingItemsRelations = relations(cuttingItems, ({ one }) => ({
  cuttingOrder: one(cuttingOrders, {
    fields: [cuttingItems.cuttingOrderId],
    references: [cuttingOrders.id],
  }),
}));

export type Quote = typeof quotes.$inferSelect;
export type QuoteItem = typeof quoteItems.$inferSelect;
export type Order = typeof orders.$inferSelect;
export type OrderItem = typeof orderItems.$inferSelect;
export type CuttingOrder = typeof cuttingOrders.$inferSelect;
export type CuttingItem = typeof cuttingItems.$inferSelect;
