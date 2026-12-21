"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { RolStaff } from "@/lib/roles";

/* El personal: alta, puesto y baja. Lo hace la API de Go (backend/internal/clientes/personal.go). */

export interface EstadoPersonal {
  error?: string;
  ok?: string;
  /** El link con que elige su contraseña (también le llega por correo). */
  enlace?: string;
  nombre?: string;
}

function revalidar() {
  revalidatePath("/admin/personal");
  // El alta de un vendedor lo suma a Vendedores.
  revalidatePath("/admin/clientes/vendedores");
}

export async function darDeAlta(_previo: EstadoPersonal, formData: FormData): Promise<EstadoPersonal> {
  const r = await (await api()).POST("/api/v1/admin/personal", {
    body: {
      nombre: (formData.get("nombre") as string | null) ?? "",
      correo: (formData.get("correo") as string | null) ?? "",
      rol: ((formData.get("rol") as string | null) ?? "vendedor") as RolStaff,
      hasta: (formData.get("hasta") as string | null) || undefined,
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  revalidar();
  return { ok: r.data.ok, enlace: r.data.enlace, nombre: r.data.nombre };
}

export async function cambiarPuesto(id: string, rol: RolStaff): Promise<EstadoPersonal> {
  const r = await (await api()).POST("/api/v1/admin/personal/{id}/puesto", {
    params: { path: { id } },
    body: { rol },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cambiar el puesto.") };
  revalidar();
  return { ok: r.data.ok };
}

/**
 * Blanquear: la contraseña vieja deja de servir, se cierran sus sesiones y la
 * nueva la elige la persona con el link (también va a su correo).
 */
export async function blanquearClave(id: string): Promise<EstadoPersonal> {
  const r = await (await api()).POST("/api/v1/admin/personal/{id}/clave", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo blanquear la contraseña.") };
  revalidar();
  return { ok: r.data.ok, enlace: r.data.enlace, nombre: r.data.nombre };
}

/** El PIN no se puede ver: se borra y lo vuelve a cargar su dueño. */
export async function borrarPin(id: string): Promise<EstadoPersonal> {
  const r = await (await api()).DELETE("/api/v1/admin/personal/{id}/pin", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo borrar el PIN.") };
  revalidar();
  return { ok: r.data.ok };
}

/** Vuelve con el puesto que tenía; la contraseña, con el link. */
export async function reactivar(id: string): Promise<EstadoPersonal> {
  const r = await (await api()).POST("/api/v1/admin/personal/{id}/reactivar", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo volver a dar de alta.") };
  revalidar();
  return { ok: r.data.ok, enlace: r.data.enlace, nombre: r.data.nombre };
}

export async function darDeBaja(id: string): Promise<EstadoPersonal> {
  const r = await (await api()).POST("/api/v1/admin/personal/{id}/baja", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo dar la baja.") };
  revalidar();
  return { ok: r.data.ok };
}

/** El último día de un empleado de temporada; vacío la saca (casos, 54). */
export async function fijarHasta(id: string, hasta: string): Promise<EstadoPersonal> {
  const r = await (await api()).PUT("/api/v1/admin/personal/{id}/hasta", { params: { path: { id } }, body: { hasta } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la fecha.") };
  revalidar();
  return { ok: r.data.ok };
}
