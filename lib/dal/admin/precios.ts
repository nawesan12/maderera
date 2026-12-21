import "server-only";

import { cache } from "react";
import { api, datos } from "@/lib/api/servidor";
import { consultaDeCatalogo, type FiltrosDeCatalogo } from "./products";

/**
 * Lo que lee el panel de precios. Lo sirve la API de Go
 * (backend/internal/precios): la grilla con las dos listas, el historial y las
 * listas. Las formas son las de antes: precios como texto.
 */

export interface FilaPrecio {
  variantId: string;
  productId: string;
  sku: string;
  producto: string;
  medida: string;
  categoria: string;
  categoriaSlug: string;
  unidad: string;
  imagen: string | null;
  precioGeneral: string;
  precioProfesional: string;
  /** Cuánto más barata es la profesional, en %; null si falta alguna. */
  brecha: number | null;
  actualizado: Date | null;
  /** Hace más de DIAS_PARA_REVISAR que no se toca. */
  desactualizado: boolean;
  /** El precio final que apenas cubre el costo; null sin costo cargado. */
  piso?: number | null;
  /** En oferta (lista general): el precio de antes y cuándo termina. */
  precioAnterior?: string | null;
  ofertaHasta?: string | null;
}

export const DIAS_PARA_REVISAR = 60;

/** Las filas de cada página de la grilla: es una tabla, entran más que en tarjetas. */
export const PRECIOS_POR_PAGINA = 50;

const ESTADOS_DE_PRECIO = ["sin-precio", "para-revisar", "al-dia", "bajo-costo", "poco-margen", "profesional-caro", "inactivos"] as const;
export type EstadoDePrecio = (typeof ESTADOS_DE_PRECIO)[number];

export function estadoDePrecio(v: string | undefined): EstadoDePrecio | undefined {
  return ESTADOS_DE_PRECIO.find((e) => e === v);
}

/** Una página de la grilla, con el total del filtro y los conteos de cada grupo. */
export async function listarPrecios(filtros: FiltrosDeCatalogo = {}) {
  const estado = estadoDePrecio(filtros.estado);
  const query = { ...consultaDeCatalogo(filtros, PRECIOS_POR_PAGINA), ...(estado ? { estado } : {}) };
  const r = datos(await (await api()).GET("/api/v1/admin/precios", { params: { query } }));
  return {
    ...r,
    filas: r.filas.map((f): FilaPrecio => ({ ...f, actualizado: f.actualizado ? new Date(f.actualizado) : null })),
  };
}

export async function historialDePrecios(limite = 40) {
  const filas = datos(await (await api()).GET("/api/v1/admin/precios/historial", { params: { query: { limite } } }));
  return filas.map((f) => ({ ...f, createdAt: new Date(f.createdAt) }));
}

/**
 * Lo que se vendió mientras rigió un precio del historial (casos, quinta
 * tanda, 93: «el precio estaba mal y ya se vendió»).
 */
export async function ventasConElPrecio(id: string) {
  const r = await (await api()).GET("/api/v1/admin/precios/historial/{id}/ventas", { params: { path: { id } } });
  if (!r.data) return null;
  return {
    ...r.data,
    cambio: { ...r.data.cambio, createdAt: new Date(r.data.cambio.createdAt) },
    hasta: r.data.hasta ? new Date(r.data.hasta) : null,
    ventas: r.data.ventas.map((v) => ({ ...v, fecha: new Date(v.fecha) })),
  };
}

/**
 * Las listas de un solo cliente: su «X % menos que la general» desde la
 * ficha (casos de la dueña, 12). No se ofrecen ni se editan como listas.
 */
export const PREFIJO_LISTA_DE_CLIENTE = "cliente-";

/** Todas las listas con las de un solo cliente, la general primero. */
export const listasDePreciosConLasDeClientes = cache(async () => {
  const filas = datos(await (await api()).GET("/api/v1/admin/precios/listas"));
  return filas.map((f) => ({ ...f, createdAt: new Date(f.createdAt) }));
});

/** Todas las listas, la general primero, con cuántos precios propios tiene cada una. */
export const listarListasDePrecios = cache(async () =>
  (await listasDePreciosConLasDeClientes()).filter((l) => !l.slug.startsWith(PREFIJO_LISTA_DE_CLIENTE)),
);

export async function rubrosParaAjuste() {
  return datos(await (await api()).GET("/api/v1/admin/precios/rubros"));
}

/** Todos los escalones de descuento por medio de pago, también los apagados. */
export async function descuentosDePago() {
  const filas = datos(await (await api()).GET("/api/v1/admin/precios/descuentos"));
  return filas.map((f) => ({ ...f, createdAt: new Date(f.createdAt) }));
}

/** Los ajustes que esperan su día y los de los últimos 30 días (casos, 56). */
export async function ajustesProgramados() {
  const filas = datos(await (await api()).GET("/api/v1/admin/precios/ajuste/programados"));
  return filas.map((f) => ({ ...f, para: new Date(f.para), aplicadoAt: f.aplicadoAt ? new Date(f.aplicadoAt) : null }));
}

/** El último ajuste masivo, para ofrecer deshacerlo. Null si no hay. */
export async function ultimoAjuste() {
  const u = datos(await (await api()).GET("/api/v1/admin/precios/ajuste/ultimo"));
  return u ? { ...u, cuando: new Date(u.cuando) } : null;
}
