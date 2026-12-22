"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, apiPublica, comoFormulario, mensajeDe, type Problema } from "@/lib/api/servidor";
import { requireStaff } from "@/lib/dal/session";
import { CAMPOS } from "@/lib/sitio/editables";

/*
 * Los textos, fotos y enlaces del sitio (17/12/2026). Los guarda la API de Go
 * (backend/internal/contenido/textos.go); acá quedan dos cosas: que la clave
 * sea una de las que el sitio conoce, y revalidar todo el sitio, porque un
 * texto del menú o del pie sale en todas las páginas.
 */

function refrescar() {
  updateTag(ETIQUETAS.contenido);
  // El sitio público entero, pero no el panel: revalidar desde la raíz
  // rearmaba esta pantalla en cada campo y se perdía la búsqueda escrita.
  revalidatePath("/(public)", "layout");
}

export interface Resultado {
  error?: string;
  /** La dirección de la foto subida. */
  url?: string;
}

/** Guarda un texto o un enlace. Vacío vuelve al original. */
export async function guardarTextoDelSitio(clave: string, valor: string): Promise<Resultado> {
  if (typeof clave !== "string" || !CAMPOS.has(clave)) return { error: "Ese texto ya no existe. Recargá la pantalla." };
  const r = await (await api()).PUT("/api/v1/admin/contenido/textos/{clave}", {
    params: { path: { clave } },
    body: { valor: typeof valor === "string" ? valor.slice(0, 6000) : "" },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar. Probá de nuevo.") };
  refrescar();
  return {};
}

export async function subirImagenDelSitio(formData: FormData): Promise<Resultado> {
  const clave = formData.get("clave");
  const imagen = formData.get("imagen");
  if (typeof clave !== "string" || !CAMPOS.has(clave)) return { error: "Esa foto ya no existe. Recargá la pantalla." };
  if (!(imagen instanceof File)) return { error: "Elegí una foto." };
  const datos = new FormData();
  datos.append("imagen", imagen);
  const r = await (await api()).POST("/api/v1/admin/contenido/textos/{clave}/imagen", {
    params: { path: { clave } },
    body: datos as never,
    ...comoFormulario,
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo subir la foto.") };
  refrescar();
  return { url: r.data.url };
}

/*
 * A dónde puede llevar un botón (22/12/2026): en vez de escribir la
 * dirección, se elige de una lista. Son datos públicos, pero se piden con la
 * sesión del panel para que esto no sea un buscador abierto.
 */
export interface DestinoBuscado {
  nombre: string;
  ruta: string;
  grupo: string;
}

/** Las categorías, las sucursales y los eventos, para la lista de destinos. */
export async function destinosDelSitio(): Promise<DestinoBuscado[]> {
  await requireStaff();
  const [categorias, sucursales, eventos] = await Promise.all([
    apiPublica.GET("/api/v1/catalogo/categorias").then((r) => r.data ?? []).catch(() => []),
    apiPublica.GET("/api/v1/contenido/sucursales").then((r) => r.data ?? []).catch(() => []),
    apiPublica.GET("/api/v1/contenido/eventos").then((r) => r.data ?? []).catch(() => []),
  ]);
  return [
    ...categorias.map((c) => ({ nombre: c.name, ruta: `/catalogo?cat=${c.slug}`, grupo: "Categorías" })),
    ...sucursales.map((s) => ({ nombre: s.nombre, ruta: `/sucursales/${s.slug}`, grupo: "Sucursales" })),
    ...eventos.map((e) => ({ nombre: e.titulo, ruta: `/eventos/${e.slug}`, grupo: "Eventos" })),
  ];
}

/** Productos por nombre, para un botón que lleva a uno. */
export async function buscarProductosParaEnlace(q: string): Promise<DestinoBuscado[]> {
  await requireStaff();
  const busqueda = typeof q === "string" ? q.trim().slice(0, 80) : "";
  if (busqueda.length < 2) return [];
  const r = await apiPublica
    .GET("/api/v1/catalogo/productos", { params: { query: { busqueda, limite: 12, sinFotos: true } } })
    .catch(() => null);
  return (r?.data ?? []).map((p) => ({ nombre: p.name, ruta: `/catalogo/${p.slug}`, grupo: "Productos" }));
}
