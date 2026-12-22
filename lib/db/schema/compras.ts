import { relations, sql } from "drizzle-orm";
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
import { user } from "./auth";
import { productVariants } from "./catalog";
import { condicionIva } from "./profiles";

/**
 * Compras: proveedores y lo que se les debe.
 *
 * **Tres reglas gobiernan todo este módulo, y las tres invierten algo que en
 * ventas ya está escrito al revés.** Van acá arriba porque si no quedan
 * explícitas se rompen solas, y cada una de las tres roturas se ve recién dos
 * meses después, en un número que no cierra.
 *
 * 1. **En ventas el precio es final; en compras el número base es el neto.** El
 *    catálogo guarda precios con IVA adentro y `lib/fiscal/impuestos.ts` lo
 *    desagrega; el proveedor factura al revés: neto, después IVA. Todo lo de
 *    compras usa `agregarIva()` y nunca `desagregar()`. Cruzarlos es de donde
 *    salen los márgenes inflados un 21 %.
 *
 * 2. **En clientes, positivo = el cliente debe. En proveedores, positivo = le
 *    debemos.** Es el espejo natural, pero cambia de signo según quién mira, y
 *    copiar una consulta de cuenta corriente sin invertirlo da un saldo con el
 *    signo cambiado que igual parece razonable.
 *
 * 3. **El promedio ponderado no es reversible.** Anular una recepción baja la
 *    cantidad y **no toca el costo**: revertir la mezcla exigiría recalcular
 *    toda la historia posterior, y la historia posterior ya se usó para decidir
 *    precios.
 */

export const estadoProveedor = pgEnum("estado_proveedor", [
  "activo",
  "inactivo",
]);

/**
 * El proveedor.
 *
 * Es el espejo de `customers` menos cuatro cosas que no tienen sentido de este
 * lado: `userId` (un proveedor no se loguea en el sitio), `priceListId` (no se
 * le vende), `tipo` y `limiteCredito` (el tope de crédito lo pone él, no
 * nosotros). Y suma tres que solo existen acá: los días de pago acordados, el
 * CBU donde se le transfiere y con quién se habla.
 */
export const suppliers = pgTable(
  "suppliers",
  {
    id: uuid().primaryKey().defaultRandom(),
    nombre: text().notNull(),
    razonSocial: text(),
    cuit: text(),
    condicionIva: condicionIva().notNull().default("responsable_inscripto"),
    email: text(),
    telefono: text(),
    direccion: text(),
    rubro: text(),

    /** Con quién se habla del otro lado. Un proveedor es una persona. */
    contacto: text(),

    /** Días acordados de pago. Cero es contra entrega. */
    diasPago: integer().notNull().default(0),

    /** Para transferirle. Se guarda tal cual lo mandó, sin normalizar. */
    cbu: text(),
    aliasCbu: text(),

    estado: estadoProveedor().notNull().default("activo"),
    /**
     * Convenios vigentes con este proveedor, por escrito.
     *
     * La clienta: "que se detalle… los convenios, así queda todo por escrito".
     * Es prosa —"nos guarda precio de lista por 15 días", "flete sin cargo
     * desde 50 placas"— y no filas: cada convenio es distinto del anterior.
     * Las condiciones repetibles van en `supplier_terms`.
     */
    convenios: text(),
    notas: text(),

    /**
     * Su código en el sistema anterior, igual que en clientes: es lo único que
     * permite volver a correr la importación sin duplicar la lista, y el
     * nombre por el que la maderera lo va a seguir llamando.
     */
    codigoLegacy: text(),

    active: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true })
      .notNull()
      .defaultNow()
      .$onUpdate(() => new Date()),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    condicionGanancias: text(),
    exentoGananciasHasta: date(),
  },
  (t) => [
    index("suppliers_nombre_idx").on(t.nombre),
    index("suppliers_cuit_idx").on(t.cuit),
    uniqueIndex("suppliers_codigo_legacy_idx").on(t.codigoLegacy),
  ],
);

/**
 * Con qué acepta cobrar un proveedor. Modalidades bancarias y de caja; lo que
 * no entra acá no es una modalidad, es otra conversación.
 */
export const modalidadDePago = pgEnum("modalidad_de_pago", [
  "transferencia",
  "cheque",
  "echeq",
  "efectivo",
  "otro",
]);

/**
 * Las condiciones de pago que ofrece un proveedor, una por renglón.
 *
 * De la clienta: "los proveedores tienen distintas formas de pago, y a veces
 * por condiciones de pago tienen bonificaciones… que quede todo por escrito".
 * Hasta ahora esto vivía en la cabeza de quien paga o en una nota de texto:
 * "transferencia a 30 días 5 % de bonificación" y "echeq a 60 sin descuento"
 * son dos filas de esta tabla, y el formulario de pago las puede mostrar.
 */
export const supplierTerms = pgTable(
  "supplier_terms",
  {
    id: uuid().primaryKey().defaultRandom(),
    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "cascade" }),
    modalidad: modalidadDePago().notNull(),
    /** A cuántos días. Cero es contado / contra entrega. */
    plazoDias: integer().notNull().default(0),
    /** Bonificación que otorga por pagar así, en %. Cero: sin descuento. */
    bonificacionPct: numeric({ precision: 6, scale: 2 }).notNull().default("0"),
    /** La letra: topes, desde qué monto, qué banco pide. */
    detalle: text(),
    activo: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("supplier_terms_supplier_idx").on(t.supplierId)],
);

export type SupplierTerm = typeof supplierTerms.$inferSelect;

export const tipoMovimientoProveedor = pgEnum("tipo_movimiento_proveedor", [
  /** Nos facturó: la deuda sube. */
  "factura",
  /** Le pagamos: la deuda baja. */
  "pago",
  /** Nos acreditó una devolución o un error: la deuda baja. */
  "nota_credito",
  /** Nos cargó algo más sobre una factura ya emitida: la deuda sube. */
  "nota_debito",
  "ajuste",
]);

/**
 * La cuenta corriente del proveedor.
 *
 * Espejo de `accountMovements` con **el signo invertido**: positivo es lo que
 * le debemos. El saldo tampoco se guarda acá, se suma, por la misma razón: un
 * saldo cacheado se desincroniza en cuanto algo falla a la mitad, y esa
 * diferencia se descubre discutiendo por teléfono.
 *
 * A diferencia de la cuenta de clientes, la referencia a la factura es una **FK
 * real** y no texto libre. Acá importa más: el proveedor llama y pregunta por
 * la 0003-00001274, y hay que poder ir de ese número al movimiento y al revés
 * sin buscar por una cadena que alguien tipeó a mano.
 */
export const supplierMovements = pgTable(
  "supplier_movements",
  {
    id: uuid().primaryKey().defaultRandom(),
    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "cascade" }),

    tipo: tipoMovimientoProveedor().notNull(),

    /** Con signo, como en el resto del proyecto: el saldo es una suma sola. */
    monto: numeric({ precision: 12, scale: 2 }).notNull(),

    detalle: text(),

    /**
     * Cómo lo nombra el proveedor: "0003-00001274". Se guarda además de la FK
     * porque un movimiento puede referirse a un comprobante que todavía no se
     * cargó, y porque es lo que se busca cuando llaman.
     */
    referencia: text(),

    createdByUserId: text().references(() => user.id),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    goodsReceiptId: uuid(),
    purchaseInvoiceId: uuid(),
    supplierPaymentId: uuid(),
    /** El cheque que le dimos y rebotó (goose 00250). */
    chequeId: uuid(),
    /** La factura a la que se aplica un ajuste que baja la deuda (goose 00401). */
    aplicaAId: uuid(),
    /** El ajuste al que se aplica otro ajuste (goose 00462, FK a esta tabla). */
    aplicaAAjusteId: uuid(),
  },
  (t) => [
    index("supplier_movements_supplier_idx").on(t.supplierId),
    index("supplier_movements_created_idx").on(t.createdAt),
  ],
);

/* -------------------------------------------------------------------------- */
/* Órdenes de compra                                                           */
/* -------------------------------------------------------------------------- */

export const estadoOrdenCompra = pgEnum("estado_orden_compra", [
  "borrador",
  /** Mandada al proveedor. Es lo que se está esperando. */
  "enviada",
  /** Llegó algo, pero no todo. */
  "parcial",
  "completa",
  "anulada",
]);

/**
 * Lo que se le pidió al proveedor.
 *
 * Existe por una pregunta que hoy no tiene respuesta en ningún lado: **qué
 * está por llegar**. Sin eso, el encargado que ve tres placas en el estante no
 * sabe si pedir más o si el camión sale mañana, y termina pidiendo de nuevo lo
 * que ya venía en camino.
 *
 * El estado se deriva de lo recibido y no se elige a mano: `parcial` cuando
 * llegó algo, `completa` cuando llegó todo. Dejarlo a criterio de quien carga
 * garantiza que a los dos meses la mitad de las órdenes viejas sigan
 * "enviadas".
 */
export const purchaseOrders = pgTable(
  "purchase_orders",
  {
    id: uuid().primaryKey().defaultRandom(),

    numero: text().notNull(),

    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "restrict" }),
    branchId: uuid().notNull(),

    estado: estadoOrdenCompra().notNull().default("borrador"),

    /** Cuándo prometieron entregar. Es lo que se mira para reclamar. */
    fechaPrometida: timestamp({ withTimezone: true }),

    notas: text(),
    enviadaAt: timestamp({ withTimezone: true }),

    createdByUserId: text().references(() => user.id),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true })
      .notNull()
      .defaultNow()
      .$onUpdate(() => new Date()),
  },
  (t) => [
    uniqueIndex("purchase_orders_numero_idx").on(t.numero),
    index("purchase_orders_supplier_idx").on(t.supplierId),
    index("purchase_orders_estado_idx").on(t.estado),
  ],
);

/**
 * Cada renglón pedido, con cuánto llegó.
 *
 * `cantidadRecibida` es una **suma guardada**, algo que este proyecto evita por
 * doctrina. Se justifica igual que `inventory.reservado`: sin ella, cada
 * pantalla que quiera mostrar "faltan 12 de 40" tendría que recorrer todas las
 * recepciones de esa orden, y la lista de lo pendiente es de las que más se
 * miran. Se mantiene en la misma transacción que confirma la recepción.
 */
export const purchaseOrderItems = pgTable(
  "purchase_order_items",
  {
    id: uuid().primaryKey().defaultRandom(),
    purchaseOrderId: uuid()
      .notNull()
      .references(() => purchaseOrders.id, { onDelete: "cascade" }),

    variantId: uuid().notNull(),
    descripcion: text().notNull(),

    cantidad: numeric({ precision: 14, scale: 4 }).notNull(),
    cantidadRecibida: numeric({ precision: 14, scale: 4 })
      .notNull()
      .default("0"),

    /** Lo pactado, neto. Puede no ser lo que después facturen. */
    costoUnitario: numeric({ precision: 14, scale: 4 }).notNull(),
    alicuotaIva: numeric({ precision: 5, scale: 2 }).notNull().default("21"),

    orden: integer().notNull().default(0),
  },
  (t) => [index("purchase_order_items_order_idx").on(t.purchaseOrderId)],
);

export const purchaseOrdersRelations = relations(
  purchaseOrders,
  ({ one, many }) => ({
    proveedor: one(suppliers, {
      fields: [purchaseOrders.supplierId],
      references: [suppliers.id],
    }),
    items: many(purchaseOrderItems),
  }),
);

export const purchaseOrderItemsRelations = relations(
  purchaseOrderItems,
  ({ one }) => ({
    orden: one(purchaseOrders, {
      fields: [purchaseOrderItems.purchaseOrderId],
      references: [purchaseOrders.id],
    }),
  }),
);

export type PurchaseOrder = typeof purchaseOrders.$inferSelect;
export type PurchaseOrderItem = typeof purchaseOrderItems.$inferSelect;

/* -------------------------------------------------------------------------- */
/* Recepciones                                                                 */
/* -------------------------------------------------------------------------- */

export const estadoRecepcion = pgEnum("estado_recepcion", [
  /** Se está cargando. No tocó el stock ni el costo todavía. */
  "borrador",
  "confirmada",
  "anulada",
]);

/**
 * La mercadería que entró, con el remito en la mano.
 *
 * Es el documento que ingresa stock **y** mueve el costo, y son dos cosas
 * distintas que pasan juntas: el stock es físico y el costo es plata. Por eso
 * la recepción tiene estado: mientras es borrador no tocó nada, y confirmar es
 * el acto que mueve las dos cosas en una transacción.
 *
 * **La factura es otro documento.** Llega después, a veces por otro camino y
 * con otro número, y a veces cubre tres remitos. Mezclarlas obligaría a esperar
 * la factura para poder vender lo que ya está en el depósito.
 */
export const goodsReceipts = pgTable(
  "goods_receipts",
  {
    id: uuid().primaryKey().defaultRandom(),

    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "restrict" }),

    /** Adónde entró. El stock es por sucursal aunque el costo no lo sea. */
    branchId: uuid().notNull(),

    /** Como lo numeró el proveedor: "0002-00034512". */
    numeroRemito: text(),

    /**
     * De qué orden de compra viene, si viene de alguna.
     *
     * Es opcional a propósito: la mitad de las entregas de una maderera llegan
     * sin orden, pedidas por teléfono. Obligar a crear una orden para poder
     * anotar lo que ya está en el patio sería trabar la carga por un formalismo.
     */
    purchaseOrderId: uuid().references(() => purchaseOrders.id, {
      onDelete: "set null",
    }),

    /** Cuándo entró de verdad, que puede no ser cuándo se cargó. */
    fecha: timestamp({ withTimezone: true }).notNull().defaultNow(),

    /**
     * Flete y demás gastos de la entrega, netos.
     *
     * Se reparten entre las líneas en proporción a su valor: el flete de un
     * camión con veinte tablas y un tornillo no se divide en dos.
     */
    gastos: numeric({ precision: 12, scale: 2 }).notNull().default("0"),

    estado: estadoRecepcion().notNull().default("borrador"),
    notas: text(),

    confirmadaAt: timestamp({ withTimezone: true }),
    confirmadaPor: text().references(() => user.id),

    createdByUserId: text().references(() => user.id),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [
    index("goods_receipts_supplier_idx").on(t.supplierId),
    index("goods_receipts_fecha_idx").on(t.fecha),
    /*
     * Un remito por proveedor. Es lo que impide cargar dos veces la misma
     * entrega, que además de duplicar el stock **corrompe el costo promedio**,
     * y el costo promedio no se puede revertir.
     */
    // Sin las anuladas (goose 00250): una anulada no ocupa su remito.
    uniqueIndex("goods_receipts_remito_idx")
      .on(t.supplierId, t.numeroRemito)
      .where(sql`estado <> 'anulada'`),
  ],
);

/**
 * Cada renglón de la recepción, con la cuenta del costo escrita.
 *
 * Guarda **los cuatro números que explican la mezcla**: cuánto había y a
 * cuánto, cuánto costó lo que entró con los gastos adentro, y con qué costo
 * quedó. Es lo que permite auditar una recepción de hace ocho meses sin rehacer
 * toda la historia posterior, que es exactamente lo que no se puede hacer
 * porque el promedio ponderado no es reversible.
 */
export const goodsReceiptItems = pgTable(
  "goods_receipt_items",
  {
    id: uuid().primaryKey().defaultRandom(),
    receiptId: uuid()
      .notNull()
      .references(() => goodsReceipts.id, { onDelete: "cascade" }),

    variantId: uuid().notNull(),

    cantidad: numeric({ precision: 14, scale: 4 }).notNull(),

    /** Lo que facturó el proveedor por unidad, **neto**. */
    costoUnitario: numeric({ precision: 14, scale: 4 }).notNull(),

    /** Con qué IVA vino. Hace falta para el libro de compras. */
    alicuotaIva: numeric({ precision: 5, scale: 2 }).notNull().default("21"),

    /** Qué renglón de la orden cubre, para poder descontarlo de lo pendiente. */
    purchaseOrderItemId: uuid().references(() => purchaseOrderItems.id, {
      onDelete: "set null",
    }),

    /* ---- La cuenta, escrita al confirmar ---- */

    /** El costo unitario con la parte de flete que le tocó. */
    costoConGastos: numeric({ precision: 14, scale: 4 }),
    cantidadAnterior: numeric({ precision: 14, scale: 4 }),
    costoAnterior: numeric({ precision: 14, scale: 4 }),
    costoResultante: numeric({ precision: 14, scale: 4 }),

    orden: integer().notNull().default(0),
  },
  (t) => [index("goods_receipt_items_receipt_idx").on(t.receiptId)],
);

export const goodsReceiptsRelations = relations(
  goodsReceipts,
  ({ one, many }) => ({
    proveedor: one(suppliers, {
      fields: [goodsReceipts.supplierId],
      references: [suppliers.id],
    }),
    items: many(goodsReceiptItems),
  }),
);

export const goodsReceiptItemsRelations = relations(
  goodsReceiptItems,
  ({ one }) => ({
    recepcion: one(goodsReceipts, {
      fields: [goodsReceiptItems.receiptId],
      references: [goodsReceipts.id],
    }),
  }),
);

export type GoodsReceipt = typeof goodsReceipts.$inferSelect;
export type GoodsReceiptItem = typeof goodsReceiptItems.$inferSelect;

/* -------------------------------------------------------------------------- */
/* Facturas de compra                                                          */
/* -------------------------------------------------------------------------- */

/**
 * Los comprobantes que **recibimos**, no los que emitimos.
 *
 * Enum propio y no el de ventas por dos razones concretas: acá llegan tipos que
 * la maderera nunca emite —la M que ARCA le asigna a un proveedor observado, y
 * el ticket de la ferretería de la esquina— y no llega ninguno de los que sí
 * emite. Compartir el enum de ventas obligaría a agregarle valores que no
 * puede tomar, y eso convierte una restricción real en decorado.
 */
export const tipoComprobanteCompra = pgEnum("tipo_comprobante_compra", [
  "factura_a",
  "factura_b",
  "factura_c",
  "factura_m",
  "nota_credito_a",
  "nota_credito_b",
  "nota_credito_c",
  "nota_debito_a",
  "nota_debito_b",
  "nota_debito_c",
  "ticket",
  "otro",
]);

/**
 * Lo que nos facturó el proveedor.
 *
 * **Es la capa fiscal, no la de gestión.** La recepción dice qué entró al
 * depósito y a qué costo; la factura dice qué crédito fiscal se puede computar
 * y cuánto hay que pagar. Llegan por caminos distintos y a veces una factura
 * cubre tres remitos, así que son dos documentos y no uno.
 *
 * El índice único sobre proveedor + tipo + punto de venta + número **es lo que
 * impide computar dos veces el mismo crédito fiscal**, que es la forma más
 * común de romper una posición de IVA: la factura llega por mail, alguien la
 * carga, llega en papel, alguien la vuelve a cargar, y el IVA del mes sale
 * mal por el doble de esa factura.
 */
export const purchaseInvoices = pgTable(
  "purchase_invoices",
  {
    id: uuid().primaryKey().defaultRandom(),

    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "restrict" }),

    tipo: tipoComprobanteCompra().notNull(),
    puntoVenta: integer().notNull().default(0),
    numero: integer().notNull().default(0),

    fechaEmision: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /** Vencimiento del pago. Sale de `suppliers.diasPago` y se puede corregir. */
    fechaVencimiento: timestamp({ withTimezone: true }),

    /**
     * El CAE del proveedor.
     *
     * Se guarda para poder constatarlo contra ARCA más adelante. Hoy no se
     * verifica: el webservice de constatación es otro servicio y el
     * certificado autoriza servicio por servicio.
     */
    cae: text(),

    /* Importes, **netos primero**: así es como factura un proveedor. */
    neto: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    iva21: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    iva105: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    iva27: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    exento: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    /** Percepciones que nos hicieron: IVA, IIBB, ganancias. */
    percepciones: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    total: numeric({ precision: 12, scale: 2 }).notNull().default("0"),

    /** Si vino con un remito cargado, cuál. */
    receiptId: uuid().references(() => goodsReceipts.id, {
      onDelete: "set null",
    }),
    /** De una nota de crédito, la factura a la que se aplicó (goose 00250). */
    aplicaAId: uuid(),

    observaciones: text(),
    createdByUserId: text().references(() => user.id),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true })
      .notNull()
      .defaultNow()
      .$onUpdate(() => new Date()),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    anuladaAt: timestamp({ withTimezone: true }),
    anuladaPorUserId: text(),
    motivoAnulacion: text(),
    percepcionIibb: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
    percepcionIva: numeric({ precision: 12, scale: 2 }).notNull().default("0"),
  },
  (t) => [
    uniqueIndex("purchase_invoices_numeracion_idx").on(
      t.supplierId,
      t.tipo,
      t.puntoVenta,
      t.numero,
    ),
    index("purchase_invoices_fecha_idx").on(t.fechaEmision),
    index("purchase_invoices_supplier_idx").on(t.supplierId),
  ],
);

export const purchaseInvoicesRelations = relations(
  purchaseInvoices,
  ({ one }) => ({
    proveedor: one(suppliers, {
      fields: [purchaseInvoices.supplierId],
      references: [suppliers.id],
    }),
    recepcion: one(goodsReceipts, {
      fields: [purchaseInvoices.receiptId],
      references: [goodsReceipts.id],
    }),
  }),
);

export type PurchaseInvoice = typeof purchaseInvoices.$inferSelect;

export const suppliersRelations = relations(suppliers, ({ many }) => ({
  movimientos: many(supplierMovements),
  recepciones: many(goodsReceipts),
  facturas: many(purchaseInvoices),
  ordenes: many(purchaseOrders),
}));

export const supplierMovementsRelations = relations(
  supplierMovements,
  ({ one }) => ({
    proveedor: one(suppliers, {
      fields: [supplierMovements.supplierId],
      references: [suppliers.id],
    }),
  }),
);

export type Supplier = typeof suppliers.$inferSelect;
export type SupplierMovement = typeof supplierMovements.$inferSelect;


/**
 * Cómo viene la lista de precios de cada proveedor.
 *
 * De las notas de la clienta: *"siempre los proveedores les envían PDFs
 * dispersos, Excels, todos distintos, etc. eso rompería el flujo al subir los
 * cambios de precios al sistema"*.
 *
 * Tiene razón, y el problema no es leer el archivo —eso ya lo hace
 * `lib/planilla.ts`— sino que la importación de precios espera **una** planilla
 * con columnas fijas y matchea por el SKU propio. Un proveedor manda su código,
 * otro pone el precio en la cuarta columna y otro trae el neto en vez del
 * final.
 *
 * El perfil guarda ese acuerdo una vez: qué columna es cada cosa, y si el
 * precio que manda es final o hay que sumarle IVA. Es el mismo patrón que el
 * formato de exportación de la seccionadora, y por el mismo motivo: no se puede
 * escribir de memoria el formato de cada proveedor, pero sí se puede construir
 * el mecanismo y dejar que alguien lo defina en pantalla la primera vez.
 *
 * **El PDF queda afuera.** `lib/planilla.ts` lee CSV y .xlsx y rechaza PDF a
 * propósito: extraer una tabla de un PDF es adivinar, y adivinar precios de
 * compra es la peor clase de error silencioso. Esos hay que pasarlos a
 * planilla.
 */
export const supplierPriceProfiles = pgTable(
  "supplier_price_profiles",
  {
    id: uuid().primaryKey().defaultRandom(),
    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "cascade" }),
    nombre: text().notNull().default("Lista de precios"),
    /**
     * Qué columna del archivo es cada campo, por nombre de encabezado.
     *
     * Se guarda el nombre y no el número de columna: el proveedor agrega una
     * columna en el medio y el número deja de servir, pero "Codigo" sigue
     * llamándose "Codigo".
     */
    columnaCodigo: text().notNull(),
    columnaPrecio: text().notNull(),
    /** Opcional: sirve para que la vista previa muestre de qué producto habla. */
    columnaDescripcion: text(),
    /**
     * Si el precio de la planilla viene sin IVA.
     *
     * Importa: los precios del sistema se guardan finales con IVA incluido, y
     * cargar un neto como si fuera final deja toda la lista un 21 % barata.
     */
    precioEsNeto: boolean().notNull().default(false),
    /** Qué porcentaje se le suma al costo para llegar al precio de venta. */
    margenPorcentaje: numeric({ precision: 5, scale: 2 }).notNull().default("0"),
    activo: boolean().notNull().default(true),
    /** ARS o USD (goose 01030): la lista en dólares se pasa a pesos con la cotización del día. */
    moneda: text().notNull().default("ARS"),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("supplier_price_profiles_proveedor_idx").on(t.supplierId)],
);

/**
 * El código con el que cada proveedor llama a una de nuestras variantes.
 *
 * Es lo que permite que la segunda importación no haya que mapearla de nuevo.
 * Sin esto, el match tiene que ser por SKU propio —que el proveedor no
 * conoce— o por nombre, que nunca coincide.
 */
export const supplierVariantCodes = pgTable(
  "supplier_variant_codes",
  {
    id: uuid().primaryKey().defaultRandom(),
    supplierId: uuid()
      .notNull()
      .references(() => suppliers.id, { onDelete: "cascade" }),
    variantId: uuid()
      .notNull()
      .references(() => productVariants.id, { onDelete: "cascade" }),
    /** Tal cual lo escribe el proveedor en su planilla. */
    codigo: text().notNull(),
    /** El último costo neto que trajo su lista (la orden lo sugiere). */
    costoNeto: numeric({ precision: 14, scale: 4 }),
    costoAt: timestamp({ withTimezone: true }),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /** Cuántas de las nuestras trae (goose 01031): la caja de 100 tornillos que se vende por unidad. */
    unidades: numeric({ precision: 12, scale: 4 }).notNull().default("1"),
  },
  (t) => [
    uniqueIndex("supplier_variant_codes_idx").on(t.supplierId, t.codigo),
    index("supplier_variant_codes_variante_idx").on(t.variantId),
  ],
);

export type SupplierPriceProfile = typeof supplierPriceProfiles.$inferSelect;
export type SupplierVariantCode = typeof supplierVariantCodes.$inferSelect;
