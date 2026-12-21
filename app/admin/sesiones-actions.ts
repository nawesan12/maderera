"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Las sesiones abiertas (casos de la tercera tanda, 51: «perdí el celular»).
 * Las cierra Go (backend/internal/auth/sesiones.go): borrar la fila corta el
 * panel en ese aparato en el próximo toque.
 */

export interface SesionAbierta {
  id: string;
  dispositivo: string;
  ip: string | null;
  desde: string;
  usada: string;
  actual: boolean;
}

export interface EstadoSesiones {
  ok?: string;
  error?: string;
}

export async function cerrarMiSesion(id: string): Promise<EstadoSesiones> {
  const r = await (await api()).DELETE("/api/v1/sesion/sesiones/{id}", { params: { path: { id } } });
  if (r.error) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cerrar.") };
  revalidatePath("/admin/mi-contrasena");
  return { ok: "Sesión cerrada." };
}

export async function cerrarMisOtrasSesiones(): Promise<EstadoSesiones> {
  const r = await (await api()).DELETE("/api/v1/sesion/sesiones");
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudieron cerrar.") };
  revalidatePath("/admin/mi-contrasena");
  const n = r.data.cerradas;
  return { ok: n === 0 ? "No había otras sesiones." : n === 1 ? "Se cerró 1 sesión." : `Se cerraron ${n} sesiones.` };
}

export async function sesionesDePersonal(id: string): Promise<SesionAbierta[] | EstadoSesiones> {
  const r = await (await api()).GET("/api/v1/admin/personal/{id}/sesiones", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudieron leer.") };
  return r.data;
}

export async function cerrarSesionDePersonal(id: string, sesion: string): Promise<EstadoSesiones> {
  const r = await (await api()).DELETE("/api/v1/admin/personal/{id}/sesiones/{sesion}", {
    params: { path: { id, sesion } },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cerrar.") };
  return { ok: r.data.ok };
}

export async function cerrarSesionesDePersonal(id: string): Promise<EstadoSesiones> {
  const r = await (await api()).DELETE("/api/v1/admin/personal/{id}/sesiones", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudieron cerrar.") };
  return { ok: r.data.ok };
}
