import { relations } from "drizzle-orm";
import {
  date,
  index,
  pgEnum,
  pgTable,
  text,
  timestamp,
  uniqueIndex,
  uuid,
} from "drizzle-orm/pg-core";
import { user } from "./auth";
import { priceLists } from "./pricing";

/** Qué es esta persona para el negocio. */
export const userRole = pgEnum("user_role", [
  "cliente",
  "profesional",
  "staff",
]);

/**
 * Qué puede hacer dentro del panel. Solo aplica a `userRole = staff`.
 *
 * `aserradero` es quien opera la seccionadora. No es un depósito con otro
 * nombre: no toca stock ni pedidos, trabaja sobre la cola de cortes y baja el
 * archivo para la máquina. Tiene rol propio porque el menú se acota por rol, y
 * dejarlo como `deposito` le mostraría precios, cobros y clientes.
 */
export const staffRole = pgEnum("staff_role", [
  "admin",
  "vendedor",
  "deposito",
  "aserradero",
]);

/**
 * Condición frente al IVA del receptor. ARCA la exige en toda factura emitida
 * (`CondicionIVAReceptorId`, obligatorio desde abril de 2026), así que se pide
 * desde el registro y no en el momento de facturar.
 */
export const condicionIva = pgEnum("condicion_iva", [
  "responsable_inscripto",
  "monotributista",
  "exento",
  "consumidor_final",
  "no_categorizado",
]);

export const profiles = pgTable(
  "profiles",
  {
    id: uuid().primaryKey().defaultRandom(),
    userId: text()
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    role: userRole().notNull().default("cliente"),
    staffRole: staffRole(),
    /** Lista de precios que ve esta persona. Si es null, se usa la lista por defecto. */
    priceListId: uuid().references(() => priceLists.id, {
      onDelete: "set null",
    }),
    razonSocial: text(),
    cuit: text(),
    condicionIva: condicionIva().notNull().default("consumidor_final"),
    telefono: text(),
    rubro: text(),
    notas: text(),
    /** Cuándo dejó el personal y con qué puesto, para volver a habilitarlo. */
    personalBajaAt: timestamp({ withTimezone: true }),
    personalRolAnterior: staffRole(),
    /** El último día de un empleado de temporada y la fecha ya avisada (casos, 54; 00861). */
    personalHasta: date({ mode: "string" }),
    personalHastaAvisado: date({ mode: "string" }),
    createdAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
    updatedAt: timestamp({ withTimezone: true }).notNull().defaultNow(),
  },
  (t) => [
    uniqueIndex("profiles_user_idx").on(t.userId),
    index("profiles_cuit_idx").on(t.cuit),
    index("profiles_role_idx").on(t.role),
  ],
);

export const profilesRelations = relations(profiles, ({ one }) => ({
  user: one(user, {
    fields: [profiles.userId],
    references: [user.id],
  }),
  priceList: one(priceLists, {
    fields: [profiles.priceListId],
    references: [priceLists.id],
  }),
}));

export type Profile = typeof profiles.$inferSelect;
