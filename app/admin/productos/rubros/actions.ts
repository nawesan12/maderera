"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Las categorías y sus subcategorías (la tabla `subcategories`; en el código
 * les seguimos diciendo «rubros»). Las guarda la API de Go
 * (backend/internal/productos): acá solo se pasan los datos y se refresca.
 *
 * Son funciones que se llaman desde el cliente y no acciones de formulario:
 * la pantalla cambia antes de que conteste el servidor (el orden al soltar,
 * el nombre al apretar Enter) y vuelve atrás si algo falla.
 */

export interface Resultado {
  error?: string;
  ok?: string;
}

/**
 * Lo que se cambia acá se ve en el sitio enseguida: el menú de categorías y
 * los filtros por subcategoría salen de la caché pública con la etiqueta
 * `catalogo`.
 */
function refrescar() {
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/productos", "layout");
  revalidatePath("/catalogo");
}

/** Lo que llega del navegador es texto suelto: nada de confiar en el tipo. */
function texto(v: unknown, largo = 200): string {
  return typeof v === "string" ? v.slice(0, largo) : "";
}

function fallo(r: { error?: unknown }, porDefecto: string): Resultado {
  return { error: mensajeDe(r.error as Problema, porDefecto) };
}

/**
 * Crea una subcategoría al final de su categoría y devuelve su id, para que
 * el desplegable que la creó la deje elegida (`ElegirSubcategoria`).
 */
export async function crearSubcategoria(
  categoryId: string,
  nombre: string,
): Promise<{ id?: string; nombre?: string; error?: string }> {
  const name = texto(nombre, 120).trim();
  const r = await (await api()).POST("/api/v1/admin/rubros", {
    body: { categoryId: texto(categoryId, 40), name },
  });
  if (!r.data) return fallo(r, "No se pudo crear. Probá de nuevo.");
  refrescar();
  return { id: r.data.id, nombre: name };
}

export async function renombrarSubcategoria(id: string, nombre: string): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/rubros/{id}", {
    params: { path: { id: texto(id, 40) } },
    body: { name: texto(nombre, 120) },
  });
  if (r.error) return fallo(r, "Revisá el nombre.");
  refrescar();
  return { ok: "Nombre cambiado." };
}

export async function ordenarSubcategorias(categoryId: string, ids: string[]): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/categorias/{id}/orden-de-rubros", {
    params: { path: { id: texto(categoryId, 40) } },
    body: { ids: Array.isArray(ids) ? ids.slice(0, 500).map((x) => texto(x, 40)) : [] },
  });
  if (r.error) return fallo(r, "No se pudo guardar el orden.");
  refrescar();
  return { ok: "Orden guardado." };
}

export async function moverSubcategoria(id: string, categoryId: string): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/rubros/{id}/mover", {
    params: { path: { id: texto(id, 40) } },
    body: { categoryId: texto(categoryId, 40) },
  });
  if (!r.data) return fallo(r, "No se pudo pasar a esa categoría.");
  refrescar();
  return { ok: r.data.ok };
}

/** Con productos, `destino` es la subcategoría a la que pasan. */
export async function borrarSubcategoria(id: string, destino?: string): Promise<Resultado> {
  const r = await (await api()).DELETE("/api/v1/admin/rubros/{id}", {
    params: { path: { id: texto(id, 40) }, query: destino ? { destino: texto(destino, 40) } : {} },
  });
  if (!r.data) return fallo(r, "No se pudo borrar.");
  refrescar();
  return { ok: r.data.ok };
}

export async function prenderSubcategoria(id: string, activo: boolean): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/rubros/{id}/activo", {
    params: { path: { id: texto(id, 40) } },
    body: { activo: activo === true },
  });
  if (r.error) return fallo(r, "Esa subcategoría ya no existe.");
  refrescar();
  return { ok: activo ? "Prendida: se ve en el sitio." : "Apagada: no se ve en el sitio." };
}

/** Les asigna la subcategoría a los productos que la nombran como texto. */
export async function engancharSubcategoria(id: string): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/rubros/{id}/enganchar", {
    params: { path: { id: texto(id, 40) } },
  });
  if (!r.data) return { error: "Esa subcategoría ya no existe: recargá la pantalla." };
  refrescar();
  return { ok: r.data.ok };
}

export async function crearCategoria(nombre: string): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/categorias", { body: { name: texto(nombre, 120) } });
  if (r.error) return fallo(r, "Revisá el nombre.");
  refrescar();
  return { ok: "Categoría agregada." };
}

export async function renombrarCategoria(id: string, nombre: string): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/categorias/{id}", {
    params: { path: { id: texto(id, 40) } },
    body: { name: texto(nombre, 120) },
  });
  if (r.error) return fallo(r, "Revisá el nombre.");
  refrescar();
  return { ok: "Nombre cambiado." };
}
