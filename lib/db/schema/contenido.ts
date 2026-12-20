import {
  boolean,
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

import { customers } from "./customers";
import { products } from "./catalog";
import { orders } from "./sales";

/**
 * Contenido editable del sitio: reseñas, ajustes y avisos.
 *
 * **El blog y los testimonios salieron el 7/9/2026**, por pedido de la clienta.
 * Las seis notas las había escrito el prototipo y estaban publicadas con la
 * maderera como autora; los cuatro testimonios eran personas inventadas y ya
 * estaban ocultos. El contenido del blog quedó respaldado fuera del repo antes
 * de borrarlo.
 *
 * Lo que la gente opina sobre los productos ahora sale de las reseñas de
 * compra verificada: es el mismo dato sin el problema de tener que conseguir a
 * alguien que lo firme.
 */

/**
 * En qué estado está una reseña.
 *
 * Nace pendiente y alguien de la casa la publica o la rechaza. No se publica
 * sola: una reseña es un texto de un tercero que aparece firmado en el sitio,
 * y el día que entre un insulto o el teléfono de un competidor va a estar ahí
 * hasta que alguien lo vea.
 */
export const estadoResena = pgEnum("estado_resena", [
  "pendiente",
  "publicada",
  "rechazada",
]);

/**
 * Reseñas de producto, de compra verificada.
 *
 * La clienta pidió "agregar reseñas". Lo que existía eran testimonios cargados
 * a mano desde el panel, y los cuatro que traía el prototipo están ocultos
 * porque eran personas inventadas.
 *
 * **Solo puede reseñar quien compró.** Cada fila apunta al pedido entregado que
 * la habilita, y esa es toda la diferencia entre una reseña y un formulario de
 * comentarios: sin el pedido detrás, la primera reseña falsa la escribe
 * cualquiera con un navegador, y la segunda la escribe la competencia.
 *
 * El índice único sobre (pedido, producto) impide dos reseñas del mismo
 * producto en la misma compra. Se puede reseñar otra vez si se vuelve a
 * comprar, que es razonable: es otra experiencia.
 */
export const productReviews = pgTable(
  "product_reviews",
  {
    id: uuid().primaryKey().defaultRandom(),
    productId: uuid()
      .notNull()
      .references(() => products.id, { onDelete: "cascade" }),
    /** Quién la escribió, si tiene ficha: la de un pedido sin cuenta llega por el enlace del pedido (00822). */
    customerId: uuid().references(() => customers.id, { onDelete: "cascade" }),
    /** El pedido entregado que la habilita. Es lo que la hace verificada. */
    orderId: uuid()
      .notNull()
      .references(() => orders.id, { onDelete: "cascade" }),
    /** De 1 a 5. Se valida antes de guardar. */
    estrellas: integer().notNull(),
    texto: text().notNull().default(""),
    /** Con qué nombre se publica. Se copia del cliente al crear la reseña. */
    nombre: text().notNull(),
    estado: estadoResena().notNull().default("pendiente"),
    /** Por qué se rechazó. Queda para poder explicarlo. */
    motivoRechazo: text(),
    resueltoPor: text(),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [
    uniqueIndex("product_reviews_pedido_producto_idx").on(t.orderId, t.productId),
    index("product_reviews_producto_idx").on(t.productId, t.estado),
    index("product_reviews_estado_idx").on(t.estado, t.createdAt),
  ],
);

export type ProductReview = typeof productReviews.$inferSelect;

/**
 * Ajustes del sitio, como pares clave-valor.
 *
 * Textos y números que el negocio quiere poder cambiar sin pedir un deploy: el
 * teléfono de WhatsApp, la leyenda del envío gratis, el aviso de la barra
 * superior. Como tabla de claves y no como columnas porque cada ajuste nuevo no
 * puede costar una migración.
 */
export const siteSettings = pgTable("site_settings", {
  clave: text().primaryKey(),
  valor: text().notNull().default(""),
  descripcion: text(),
  updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
});

export type SiteSetting = typeof siteSettings.$inferSelect;


/* -------------------------------------------------------------------------- */
/* Banners                                                                     */
/* -------------------------------------------------------------------------- */

/**
 * Dónde puede aparecer un banner.
 *
 * Son lugares concretos y contados, no un sistema de "zonas" configurable: un
 * espacio publicitario que se puede poner en cualquier parte termina con seis
 * banners peleándose la portada. Cada ubicación tiene un tamaño y un rol.
 */
export const ubicacionBanner = pgEnum("ubicacion_banner", [
  /** La franja de texto de arriba de todo. Sin imagen: es un aviso corto. */
  "franja",
  /** Debajo del hero de la portada, ancho completo. El lugar de la promoción. */
  "portada",
  /** Arriba del listado del catálogo. */
  "catalogo",
]);

/**
 * Los banners de promoción.
 *
 * **Por qué hacía falta.** La maderera cambia precios todas las semanas, tiene
 * promociones con MODO y con tarjetas bancarizadas y no bancarizadas, y hace
 * descuentos por pagar de contado. Nada de eso se podía anunciar: el sitio no
 * tenía un solo lugar donde poner un aviso, así que una promoción vigente por
 * quince días exigía un despliegue —o directamente no se anunciaba—.
 *
 * **La vigencia es lo que hace que sirva.** Un banner con fecha de fin se
 * apaga solo. Sin eso, el "30 % los martes con MODO" se queda tres meses
 * después de que terminó la promoción, y eso es peor que no haberlo puesto:
 * alguien llega al mostrador a reclamar un descuento que no existe.
 */
/**
 * Las promociones bancarias y por medio de pago.
 *
 * **Por qué es una tabla y no texto en la portada.** La clienta pidió que el
 * inicio muestre los medios de pago y las promociones de los bancos, y trajo
 * la lista real: BNA con MODO, Point de Mercado Pago, Clover del Hipotecario,
 * Tarjeta Fava, Naranja, Clipper. Cada una tiene **su propia vigencia** —"hasta
 * el 31/01/27", "hasta el 22/10/26", "hasta nuevo aviso"— y esas fechas
 * cambian todos los meses. Como texto fijo, la portada anunciaría en noviembre
 * el reintegro que venció en octubre, y ese reclamo llega al mostrador.
 *
 * Distinto de `banners`: el banner es un cartel libre que rota; esto es la
 * grilla estable de "con qué me conviene pagar", con un renglón por medio.
 */
/**
 * Quién pone la plata de un beneficio.
 *
 * **Es la diferencia entre anunciar y regalar.** Un reintegro de MODO o del
 * Hipotecario lo paga el banco: el cliente abona el total y el banco se lo
 * devuelve después. Descontarlo en el mostrador sería que la maderera ponga de
 * su bolsillo una plata que iba a poner otro, y sobre el 15 % de una venta de
 * placas eso es mucho.
 *
 * Al revés también: el 10 % de contado lo pone la maderera y **sí** se
 * descuenta. Ese vive en `payment_discounts`, que es la única tabla que mueve
 * precios. Acá el campo existe para que al cargar una promoción haya que
 * decidirlo, y para que la pantalla del mostrador pueda decir cuál se descuenta
 * y cuál no.
 */
export const quienPagaPromo = pgEnum("quien_paga_promo", ["banco", "nosotros"]);

export const bankPromotions = pgTable(
  "bank_promotions",
  {
    id: uuid().primaryKey().defaultRandom(),
    /** Con qué se paga: "Banco Nación", "Mercado Pago", "Tarjeta Fava"… */
    medio: text().notNull(),
    /** El gancho en una línea: "12 cuotas sin interés con MODO BNA". */
    titulo: text().notNull(),
    /** La letra del beneficio: condiciones, topes, qué tarjetas entran. */
    detalle: text().notNull().default(""),
    /** Qué días corre: "Todos los días", "Sólo jueves". Vacío no muestra nada. */
    dias: text().notNull().default(""),
    /**
     * El logo del banco o de la billetera.
     *
     * Lo pidió la clienta —"poner flyers o logos"— y tiene una razón que se ve
     * en la pantalla: una grilla de ocho tarjetas de texto es una lista que
     * nadie lee, y el cliente reconoce a su banco por el logo antes que por el
     * nombre. Es opcional: sin logo la tarjeta se ve como hasta ahora, con el
     * medio escrito.
     */
    imagenUrl: text(),
    /** Hasta cuándo. Vacía es "hasta nuevo aviso" y no vence sola. */
    vigenciaHasta: timestamp({ withTimezone: true }),
    /** Desde cuándo sale (00751). Vacía es desde ya. */
    vigenciaDesde: timestamp({ withTimezone: true }),
    /** Lo que descuenta la que pone la maderera (00751). */
    porcentaje: numeric({ precision: 5, scale: 2 }),
    /**
     * Quién pone la plata.
     *
     * Arranca en `banco`, que es el lado seguro: no descontar de más. Si una
     * promoción quedara mal marcada como del banco, el peor caso es que el
     * cliente reclame y alguien lo revise; al revés, la maderera regala el
     * descuento sin enterarse.
     */
    quienPaga: quienPagaPromo().notNull().default("banco"),
    orden: integer().notNull().default(0),
    activo: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("bank_promotions_activo_idx").on(t.activo, t.orden)],
);

export type BankPromotion = typeof bankPromotions.$inferSelect;

/**
 * Las reseñas del negocio, las que se ven en Google.
 *
 * **No son las mismas que `product_reviews`.** Aquéllas son de compra
 * verificada y hablan de un producto: «la melamina vino impecable». Éstas
 * hablan del negocio —la atención, el corte, la entrega— y son las que alguien
 * lee antes de decidir si compra acá. La clienta las pidió al pedir «sumar
 * reseñas de Google».
 *
 * **De dónde salen: de los dos lados.** Las que se cargan a mano desde el panel
 * —copiadas de Google, elegidas por el equipo— y las que trae la API de Google
 * Places si hay clave configurada. El `origen` las distingue, y el `externoId`
 * evita que la misma reseña entre dos veces cuando la API la vuelve a traer.
 *
 * No llevan JSON-LD: marcar como propias reseñas que están publicadas en Google
 * va contra sus reglas de datos estructurados, y el castigo es a todo el sitio.
 */
export const origenResena = pgEnum("origen_resena", ["manual", "google"]);

export const businessReviews = pgTable(
  "business_reviews",
  {
    id: uuid().primaryKey().defaultRandom(),
    autor: text().notNull(),
    /** De 1 a 5, como las pone Google. */
    estrellas: integer().notNull(),
    texto: text().notNull(),
    /** Cuándo la escribieron. Una reseña de 2019 se lee distinto que la de ayer. */
    fecha: timestamp({ withTimezone: true }).notNull().defaultNow(),
    origen: origenResena().notNull().default("manual"),
    /** El id que le da Google, para no traerla dos veces. */
    externoId: text(),
    /** La foto del autor, si Google la da. */
    fotoUrl: text(),
    /** Se muestra en el sitio. Se carga apagada: alguien la lee antes. */
    publicada: boolean().notNull().default(false),
    orden: integer().notNull().default(0),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /**
     * De qué local es: «casa-central» o «aserradero» (CHECK de la 00550).
     * Null es la maderera en general.
     */
    sucursal: text(),
  },
  (t) => [
    index("business_reviews_publicada_idx").on(t.publicada, t.orden),
    uniqueIndex("business_reviews_externo_idx").on(t.externoId),
  ],
);

export type BusinessReview = typeof businessReviews.$inferSelect;

export const banners = pgTable(
  "banners",
  {
    id: uuid().primaryKey().defaultRandom(),
    ubicacion: ubicacionBanner().notNull(),
    /**
     * El chip de arriba del título: "Promoción", "Nuevo", "-15%".
     *
     * Es lo que hace que un banner se lea como una promoción y no como un
     * cartel institucional. Corto —dos o tres palabras—: más largo deja de ser
     * una etiqueta y compite con el título.
     */
    etiqueta: text().notNull().default(""),
    titulo: text().notNull(),
    bajada: text().notNull().default(""),
    /** A dónde lleva. Vacío lo deja sin enlace. */
    enlace: text(),
    textoEnlace: text().notNull().default(""),
    /**
     * La imagen de fondo. Opcional: un banner de texto sobre el color de marca
     * se ve mejor que una foto mal recortada, y es lo que el equipo va a poder
     * armar solo desde el celular.
     */
    imagenUrl: text(),
    /**
     * La misma pieza diseñada para el celular (00477). Opcional: sin ella el
     * teléfono recorta `imagenUrl`.
     */
    imagenMovilUrl: text(),
    /**
     * Dónde va el texto en el carrusel, horizontal y vertical (00481):
     * «izquierda-medio», «derecha-abajo»… Por omisión, donde estuvo siempre.
     */
    posicionTexto: text().notNull().default("izquierda-medio"),
    /** Desde cuándo se muestra. Vacío es "ya". */
    desde: timestamp({ withTimezone: true }),
    /** Hasta cuándo. Vacío es "hasta que lo apaguen". */
    hasta: timestamp({ withTimezone: true }),
    orden: integer().notNull().default(0),
    activo: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [index("banners_ubicacion_idx").on(t.ubicacion, t.activo, t.orden)],
);
