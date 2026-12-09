import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * Eventos y sus inscriptos, para el panel (el ACCESO de /admin/eventos). Los
 * sirve la API de Go (backend/internal/profesionales/eventos.go), que también
 * resuelve `proximo`, `recaudado` (lo cobrado, también de quien no vino) y la asistencia.
 */

export type EventoAdmin = Omit<Esquemas["EventoAdmin"], "inicia" | "termina"> & { inicia: Date; termina: Date | null };

export async function listarEventos(): Promise<EventoAdmin[]> {
  const filas = datos(await (await api()).GET("/api/v1/admin/eventos"));
  return filas.map((e) => ({ ...e, inicia: new Date(e.inicia), termina: e.termina ? new Date(e.termina) : null }));
}

export type Asistente = Omit<Esquemas["AsistenteEvento"], "recordadoAt" | "createdAt"> & {
  recordadoAt: Date | null;
  createdAt: Date;
};

export async function asistentesDe(eventId: string): Promise<Asistente[]> {
  const filas = datos(
    await (await api()).GET("/api/v1/admin/eventos/{id}/asistentes", { params: { path: { id: eventId } } }),
  );
  return filas.map((a) => ({ ...a, recordadoAt: a.recordadoAt ? new Date(a.recordadoAt) : null, createdAt: new Date(a.createdAt) }));
}

export type FotoEvento = Esquemas["FotoEvento"];

/** La galería de un evento, en orden: la primera es la portada. */
export async function fotosDe(eventId: string): Promise<FotoEvento[]> {
  return datos(await (await api()).GET("/api/v1/admin/eventos/{id}/fotos", { params: { path: { id: eventId } } }));
}

export type Cronica = Omit<Esquemas["Cronica"], "actualizada"> & { actualizada: Date | null };

/** La crónica: el borrador que se escribe y la que ve el sitio. */
export async function cronicaDe(eventId: string): Promise<Cronica> {
  const c = datos(await (await api()).GET("/api/v1/admin/eventos/{id}/cronica", { params: { path: { id: eventId } } }));
  return { ...c, actualizada: c.actualizada ? new Date(c.actualizada) : null };
}

/** Un evento del panel, por su id (null si no existe). */
export async function eventoAdmin(eventId: string): Promise<EventoAdmin | null> {
  return (await listarEventos()).find((e) => e.id === eventId) ?? null;
}
