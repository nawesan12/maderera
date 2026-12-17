"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, comoFormulario, mensajeDe, soloCampos, type Problema } from "@/lib/api/servidor";
import type { Bloque } from "@/lib/bloques/bloques";

/*
 * La página «Nosotros» desde el panel (17/12/2026). La guarda la API de Go
 * (backend/internal/contenido/nosotros.go); acá quedan las invalidaciones:
 * /nosotros y la portada (la franja de marcas) leen la etiqueta `contenido`.
 */

function refrescar() {
  updateTag(ETIQUETAS.contenido);
  revalidatePath("/nosotros");
  revalidatePath("/");
  revalidatePath("/admin/contenido/nosotros");
}

export interface Resultado {
  error?: string;
  /** El campo del error, para mostrarlo al lado. */
  campo?: string;
  id?: string;
}

function fallo(p: unknown, porDefecto: string): Resultado {
  const problema = p as Problema | undefined;
  return { error: mensajeDe(problema, porDefecto), campo: Object.keys(problema?.errores ?? {})[0] };
}

/** Título, bajada y foto: salen en el sitio en ese momento. */
export async function guardarEncabezado(formData: FormData): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/nosotros/encabezado", {
    body: formData as never,
    ...comoFormulario,
  });
  if (r.error) return fallo(r.error, "No se pudo guardar. Probá de nuevo.");
  refrescar();
  return {};
}

/** El relato: borrador (lo guarda el editor solo) o publicado. */
export async function guardarRelato(bloques: Bloque[], publicar: boolean): Promise<{ error?: string; sinPublicar?: boolean }> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/nosotros/relato", {
    body: { bloques: Array.isArray(bloques) ? bloques : [], publicar: publicar === true },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar el texto.") };
  if (publicar) refrescar();
  return { sinPublicar: r.data.sinPublicar };
}

export async function subirFotoDeNosotros(formData: FormData): Promise<{ error?: string; foto?: { id: string; url: string; alt: string } }> {
  const archivo = formData.get("archivo");
  if (!(archivo instanceof File)) return { error: "Elegí una foto." };
  const datos = new FormData();
  datos.append("archivo", archivo);
  const alt = formData.get("alt");
  if (typeof alt === "string") datos.append("alt", alt.slice(0, 200));
  const r = await (await api()).POST("/api/v1/admin/contenido/nosotros/fotos", { body: datos as never, ...comoFormulario });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la foto.") };
  revalidatePath("/admin/contenido/nosotros");
  return { foto: r.data };
}

export async function borrarFotoDeNosotros(id: string): Promise<Resultado> {
  const r = await (await api()).DELETE("/api/v1/admin/contenido/nosotros/fotos/{id}", {
    params: { path: { id: String(id).slice(0, 40) } },
  });
  if (r.error) return fallo(r.error, "Esa foto ya no está.");
  refrescar();
  return {};
}

/** Crea (sin `id`) o guarda una marca, con su logo. */
export async function guardarPartner(formData: FormData): Promise<Resultado> {
  const id = String(formData.get("id") ?? "").slice(0, 40);
  const cuerpo = soloCampos(formData, "id");
  const cliente = await api();
  if (id) {
    const r = await cliente.PUT("/api/v1/admin/contenido/partners/{id}", {
      params: { path: { id } },
      body: cuerpo as never,
      ...comoFormulario,
    });
    if (r.error) return fallo(r.error, "No se pudo guardar la marca.");
    refrescar();
    return { id };
  }
  const r = await cliente.POST("/api/v1/admin/contenido/partners", { body: cuerpo as never, ...comoFormulario });
  if (!r.data) return fallo(r.error, "No se pudo agregar la marca.");
  refrescar();
  return { id: r.data.id };
}

export async function borrarPartner(id: string): Promise<Resultado> {
  const r = await (await api()).DELETE("/api/v1/admin/contenido/partners/{id}", {
    params: { path: { id: String(id).slice(0, 40) } },
  });
  if (r.error) return fallo(r.error, "Esa marca ya no está.");
  refrescar();
  return {};
}

export async function ordenarPartners(ids: string[]): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/orden-de-partners", {
    body: { ids: Array.isArray(ids) ? ids.slice(0, 200).map((x) => String(x).slice(0, 40)) : [] },
  });
  if (r.error) return fallo(r.error, "No se pudo guardar el orden.");
  refrescar();
  return {};
}
