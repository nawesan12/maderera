import { relations } from "drizzle-orm";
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

/**
 * Cómo se vende cada producto. Determina qué unidad muestra el catálogo, con qué
 * unidad opera la calculadora y qué se imprime en la factura, así que las tres
 * partes tienen que hablar el mismo idioma.
 */
export const unitOfSale = pgEnum("unit_of_sale", [
  "unidad",
  "metro_lineal",
  "metro_cuadrado",
  /**
   * La tabla de deck.
   *
   * El deck se vendía por metro cuadrado y la clienta lo cambió: cada tabla con
   * su medida y su precio. Cobrar por m² obligaba a alguien a convertir a
   * tablas enteras en el mostrador, y esa cuenta salía distinta cada vez.
   */
  "tabla",
  "placa",
  "rollo",
  "par",
  "juego",
  "kg",
  "litro",
  /**
   * La tira de moldura o listón de Moldava (la clienta, 8/12/2026): se vende
   * entera, de 3,05 m (los contramarcos también de 2,15 m). El largo es la
   * medida, no la unidad: «2 tiras de 3,05 m», nunca «6,1 m».
   */
  "tira",
]);

/**
 * Cómo se vende una placa.
 *
 * De la clienta (30/9/2026): «hay placas que se venden sí o sí enteras o por la
 * mitad, o por metro cuadrado». Es una propiedad del producto —un fenólico se
 * vende entero, un MDF admite media placa— y no de la venta, así que no se
 * decide en el mostrador cada vez.
 *
 * - `entera`: solo la placa completa.
 * - `entera_o_media`: además media placa, cortada al largo o al ancho, al
 *   porcentaje de `precioMediaPct`.
 * - `metro_cuadrado`: el precio de lista es por m² y se pide en m²; el stock
 *   sigue contándose en placas, que es lo que hay en el depósito.
 *
 * Solo tiene sentido para `unit = 'placa'`; en el resto se ignora.
 */
export const formaDeVenta = pgEnum("forma_de_venta", [
  "entera",
  "entera_o_media",
  "metro_cuadrado",
]);

export const categories = pgTable(
  "categories",
  {
    id: uuid().primaryKey().defaultRandom(),
    slug: text().notNull(),
    name: text().notNull(),
    description: text().notNull().default(""),
    /** Nombre del ícono de lucide-react, ej. "Home", "Layers". */
    icon: text(),
    image: text(),
    sortOrder: integer().notNull().default(0),
    active: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [uniqueIndex("categories_slug_idx").on(t.slug)],
);

/**
 * Los rubros de adentro de una categoría.
 *
 * Existían como `products.subcategory`, texto libre escrito a mano en cada
 * producto. Con eso no se puede navegar: dos productos del mismo rubro escritos
 * distinto —"Colas vinílicas" y "colas vinilicas"— son dos rubros para el
 * sistema y ninguno para quien busca.
 *
 * La clienta trajo los 43 rubros con los que la ferretería ya trabajaba en el
 * sitio anterior. Ferretería sola son ~1000 SKUs según el brief: sin un nivel
 * más de navegación, esa categoría es una grilla de mil productos donde nadie
 * encuentra un tarugo.
 */
export const subcategories = pgTable(
  "subcategories",
  {
    id: uuid().primaryKey().defaultRandom(),
    categoryId: uuid()
      .notNull()
      .references(() => categories.id, { onDelete: "cascade" }),
    slug: text().notNull(),
    name: text().notNull(),
    sortOrder: integer().notNull().default(0),
    active: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [
    // El slug es único dentro de la categoría y no en toda la tabla: "membranas"
    // puede existir en Ferretería y en Techos, y son rubros distintos.
    uniqueIndex("subcategories_categoria_slug_idx").on(t.categoryId, t.slug),
    index("subcategories_categoria_idx").on(t.categoryId),
  ],
);

export const products = pgTable(
  "products",
  {
    id: uuid().primaryKey().defaultRandom(),
    slug: text().notNull(),
    name: text().notNull(),
    categoryId: uuid()
      .notNull()
      .references(() => categories.id, { onDelete: "restrict" }),
    /**
     * El rubro, como texto.
     *
     * Se conserva junto a `subcategoryId` porque es de donde salieron los
     * rubros al migrarlos, y porque un producto puede estar cargado con un
     * rubro que todavía no existe como fila. La navegación usa la relación; el
     * texto queda como respaldo de lo que alguien escribió.
     */
    subcategory: text(),
    subcategoryId: uuid().references(() => subcategories.id, {
      onDelete: "set null",
    }),
    description: text().notNull().default(""),
    /** Marca propia del cliente (Moldava) o de terceros. */
    brand: text(),
    unit: unitOfSale().notNull().default("unidad"),
    /** Ver `formaDeVenta`. Solo cuenta si `unit` es `placa`. */
    formaDeVenta: formaDeVenta().notNull().default("entera"),
    /**
     * Precio de la media placa, en porcentaje del precio de la entera.
     *
     * Editable por producto a pedido de Nahuel: la media no siempre vale la
     * mitad —el corte y la mitad que queda en el depósito tienen su costo—, y
     * cada material lo resuelve distinto. Se aplica sobre la lista que
     * corresponda, así que el profesional paga su media placa con su precio.
     */
    precioMediaPct: numeric({ precision: 5, scale: 2, mode: "number" })
      .notNull()
      .default(62.5),
    /**
     * Las fracciones que se venden además de la entera (00479): «1/2», «1/3»,
     * «2/3», «1/4», «3/4». Cada una en la proporción de `precioMediaPct`.
     */
    fracciones: text().array().notNull().default([]),
    /**
     * Qué atributos tienen sus variantes (00490), en el orden fijo de
     * `lib/catalogo/atributos.ts`: medida, largo, ancho, espesor, material,
     * color, terminacion, calidad y libre. Vacío: se deducen de lo cargado.
     */
    atributos: text().array().notNull().default([]),
    /** El nombre del atributo libre: «Presentación», «Tipo». */
    atributoLibre: text(),
    /**
     * Alicuota de IVA con la que se factura este producto.
     *
     * Vive en el producto y no en la linea de factura porque es una propiedad
     * de la mercaderia, no de la venta: la madera va al 21 %, pero hay
     * excepciones estables que no se pueden estar recordando en cada
     * comprobante.
     */
    alicuotaIva: numeric({ precision: 4, scale: 2 }).notNull().default("21"),
    /**
     * Recargo por elaboración, en porcentaje sobre el costo.
     *
     * De la clienta: "hay costo con elaboración y sin elaboración". El costo
     * promedio que lleva `variant_costs` es el de compra; lo que se maquina en
     * planta —cepillado, corte a medida— cuesta además este porcentaje. El
     * ajuste masivo de precios lo usa cuando la base elegida es "costo con
     * elaboración". Nulo o cero: el producto no se elabora.
     */
    recargoElaboracionPct: numeric({ precision: 6, scale: 2 }),
    /**
     * A qué cuenta imputa este producto en el sistema contable.
     *
     * De las notas de la clienta: "en productos agregar subrubros, tipos de
     * IVA, imputaciones, código SKU". Las otras tres existían; esta no.
     *
     * **Es texto libre y no una tabla de cuentas**, a propósito y por ahora: el
     * plan de cuentas lo maneja el contador y todavía no lo dio. Modelar un
     * plan entero —con jerarquía, códigos y validaciones— para descubrir
     * después que usan otro esquema es trabajo que hay que tirar. Un texto con
     * la lista de lo ya usado como sugerencia deja cargar desde hoy y no
     * condiciona lo que venga: cuando llegue el plan real, esta columna es de
     * dónde se migra.
     */
    imputacion: text(),
    featured: boolean().notNull().default(false),
    /**
     * Se fabrica a pedido: no tiene stock y no debería mostrarse como agotado.
     *
     * Son los maquinados especiales del brief —escaleras a medida, tirantes en
     * medidas que no vienen de origen y se elaboran en planta—. Sin esta marca
     * la ficha solo puede decir "sin stock", que para este producto es falso:
     * no falta, se hace.
     */
    aPedido: boolean().notNull().default(false),
    active: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    cuidados: text(),
    usos: text(),
    /** A la vista en el sitio, sin precio ni compra: «Consultar» (00750). */
    soloConsulta: boolean().notNull().default(false),
    /* 01161: la clave del alta contra los reintentos y la huella de lo que se mandó. */
    clave: text(),
    huella: text(),
  },
  (t) => [
    uniqueIndex("products_slug_idx").on(t.slug),
    index("products_category_idx").on(t.categoryId),
    index("products_subcategory_idx").on(t.subcategoryId),
    index("products_imputacion_idx").on(t.imputacion),
  ],
);

/**
 * Una variante es lo que realmente se vende, se stockea y se factura: una placa de
 * 18 mm y una de 5,5 mm no comparten ni precio ni stock.
 *
 * `label` es el texto que ve la gente ('2" x 4" x 3.60m'), mientras que
 * largoMm/anchoMm/espesorMm son los mismos datos en números para que la calculadora
 * de materiales pueda operar con ellos. Quedan nullable porque hay productos sin
 * dimensiones (una bisagra, un litro de laca).
 */
export const productVariants = pgTable(
  "product_variants",
  {
    id: uuid().primaryKey().defaultRandom(),
    productId: uuid()
      .notNull()
      .references(() => products.id, { onDelete: "cascade" }),
    sku: text().notNull(),
    label: text().notNull(),
    largoMm: integer(),
    anchoMm: integer(),
    espesorMm: integer(),
    material: text(),
    color: text(),
    /**
     * Terminación de la pieza: laqueada, cruda, cepillada, melamínica.
     *
     * Del brief, a "qué variantes cambian el precio de un mismo producto":
     * espesor, medida, color, tipo o calidad, marca, largo y **terminación**.
     * Las primeras cinco ya estaban; estas dos faltaban y terminaban metidas
     * dentro del `label`, donde no se pueden filtrar ni comparar.
     */
    terminacion: text(),
    /** Tipo o calidad: primera, segunda, estándar, premium. */
    calidad: text(),
    sortOrder: integer().notNull().default(0),
    active: boolean().notNull().default(true),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    codigoBarras: text(),
    /** El valor del atributo libre del producto (00490): «1 litro», «#12 x 2 1/2"». */
    valorLibre: text(),
    /** El espesor con decimales (00490); `espesorMm` es su redondeo, por disparador. */
    espesorExactoMm: numeric({ precision: 7, scale: 2 }),
  },
  (t) => [
    uniqueIndex("product_variants_sku_idx").on(t.sku),
    index("product_variants_product_idx").on(t.productId),
  ],
);

export const productImages = pgTable(
  "product_images",
  {
    id: uuid().primaryKey().defaultRandom(),
    productId: uuid()
      .notNull()
      .references(() => products.id, { onDelete: "cascade" }),
    url: text().notNull(),
    alt: text(),
    sortOrder: integer().notNull().default(0),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    /* Columnas que goose sumó después y el espejo no tenía (ver scripts/espejo-drizzle.ts). */
    origenBiblioteca: text(),
    variantId: uuid(),
  },
  (t) => [index("product_images_product_idx").on(t.productId)],
);

/**
 * Productos sugeridos (cláusula 1.3).
 *
 * Dos relaciones distintas y por eso el tipo: **complementario** es lo que hace
 * falta para usar el producto —los clavos del machimbre, el sellador del deck— y
 * es lo que sube el ticket; **similar** es la alternativa cuando lo que se está
 * mirando no convence o no hay stock.
 *
 * Se cargan a mano porque el criterio lo tiene el vendedor: ninguna heurística
 * sabe que a un deck de grandis le corresponde ese fijador y no otro. Cuando no
 * hay ninguna cargada, la ficha cae a otros productos de la misma categoría,
 * que es mejor que no mostrar nada.
 */
export const tipoRelacion = pgEnum("tipo_relacion_producto", [
  "complementario",
  "similar",
]);

export const relatedProducts = pgTable(
  "related_products",
  {
    id: uuid().primaryKey().defaultRandom(),
    productId: uuid()
      .notNull()
      .references(() => products.id, { onDelete: "cascade" }),
    relatedProductId: uuid()
      .notNull()
      .references(() => products.id, { onDelete: "cascade" }),
    tipo: tipoRelacion().notNull().default("complementario"),
    orden: integer().notNull().default(0),
  },
  (t) => [
    uniqueIndex("related_products_par_idx").on(
      t.productId,
      t.relatedProductId,
      t.tipo,
    ),
    index("related_products_producto_idx").on(t.productId, t.tipo),
  ],
);

export const categoriesRelations = relations(categories, ({ many }) => ({
  products: many(products),
}));

export const productsRelations = relations(products, ({ one, many }) => ({
  category: one(categories, {
    fields: [products.categoryId],
    references: [categories.id],
  }),
  variants: many(productVariants),
  images: many(productImages),
}));

export const productVariantsRelations = relations(productVariants, ({ one }) => ({
  product: one(products, {
    fields: [productVariants.productId],
    references: [products.id],
  }),
}));

export const productImagesRelations = relations(productImages, ({ one }) => ({
  product: one(products, {
    fields: [productImages.productId],
    references: [products.id],
  }),
}));

export type Category = typeof categories.$inferSelect;
export type Subcategory = typeof subcategories.$inferSelect;
export type Product = typeof products.$inferSelect;
export type ProductVariant = typeof productVariants.$inferSelect;
export type ProductImage = typeof productImages.$inferSelect;
export type RelatedProduct = typeof relatedProducts.$inferSelect;
