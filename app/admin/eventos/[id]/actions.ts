"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, comoFormulario, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { Bloque } from "@/lib/bloques/bloques";

/*
 * Las fotos y la crónica de un evento. Las guarda la API de Go
 * (backend/internal/profesionales/fotos.go): las fotos en el disco de
 * subidas, la crónica validada por internal/bloques. Acá quedan las
 * invalidaciones del sitio: la ficha, /eventos (la portada y «Así fueron»)
 * y el sitemap leen lo mismo.
 */

function refrescar(eventId: string) {
  updateTag(ETIQUETAS.eventos);
  revalidatePath("/eventos");
  revalidatePath("/eventos/[slug]", "page");
  revalidatePath("/admin/eventos");
  revalidatePath(`/admin/eventos/${eventId}`);
}

export interface ResultadoFoto {
  error?: string;
  foto?: { id: string; url: string; alt: string | null };
}

export async function subirFotoDeEvento(formData: FormData): Promise<ResultadoFoto> {
  const archivo = formData.get("archivo");
  const eventId = formData.get("eventId");
  if (!(archivo instanceof File)) return { error: "Elegí una imagen." };
  if (typeof eventId !== "string" || !eventId) return { error: "Falta el evento: recargá la pantalla y probá de nuevo." };
  const datos = new FormData();
  datos.append("archivo", archivo);
  const r = await (await api()).POST("/api/v1/admin/eventos/{id}/fotos", {
    params: { path: { id: eventId } },
    body: datos as never,
    ...comoFormulario,
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la foto.") };
  refrescar(eventId);
  return { foto: { id: r.data.id, url: r.data.url, alt: r.data.alt } };
}

/** Deja la galería en ese orden: la primera es la portada. */
export async function ordenarFotos(eventId: string, ids: string[]): Promise<{ error?: string }> {
  const r = await (await api()).PUT("/api/v1/admin/eventos/{id}/fotos", {
    params: { path: { id: eventId } },
    body: { ids },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar el orden.") };
  refrescar(eventId);
  return {};
}

export async function describirFoto(fotoId: string, alt: string): Promise<{ error?: string }> {
  const r = await (await api()).PUT("/api/v1/admin/eventos-fotos/{fotoId}", {
    params: { path: { fotoId } },
    body: { alt },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la descripción.") };
  refrescar(r.data.eventId);
  return {};
}

export async function borrarFoto(fotoId: string): Promise<{ error?: string }> {
  const r = await (await api()).DELETE("/api/v1/admin/eventos-fotos/{fotoId}", { params: { path: { fotoId } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Esa foto ya no está.") };
  refrescar(r.data.eventId);
  return {};
}

/**
 * Guarda la crónica. Sin publicar, es el borrador que el editor guarda solo
 * mientras se escribe: no toca el sitio, así que no invalida nada.
 */
export async function guardarCronica(
  eventId: string,
  bloques: Bloque[],
  publicar: boolean,
): Promise<{ error?: string; sinPublicar?: boolean }> {
  const r = await (await api()).PUT("/api/v1/admin/eventos/{id}/cronica", {
    params: { path: { id: eventId } },
    body: { bloques, publicar },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la crónica.") };
  if (publicar) refrescar(eventId);
  return { sinPublicar: r.data.sinPublicar };
}
