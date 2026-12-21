"use server";

import { revalidatePath, updateTag } from "next/cache";
import { redirect } from "next/navigation";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { ETIQUETAS } from "@/lib/cache-publico";

/*
 * El inventario por sectores (casos, 57). Lo hace la API de Go
 * (backend/internal/stock/inventario.go).
 */

export interface EstadoInventario {
  ok?: string;
  error?: string;
}

/** Abre uno en la sucursal con esos sectores y lleva a su pantalla. */
export async function abrirInventario(_previo: EstadoInventario, formData: FormData): Promise<EstadoInventario> {
  const sectores = String(formData.get("sectores") ?? "")
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean);
  const r = await (await api()).POST("/api/v1/admin/stock/inventarios", {
    body: { sucursalId: String(formData.get("sucursalId") ?? ""), sectores },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  revalidatePath("/admin/stock/inventario");
  redirect(`/admin/stock/inventario/${r.data.id}`);
}

/** Suma un sector a un inventario abierto. */
export async function sumarSector(id: string, nombre: string): Promise<EstadoInventario> {
  const r = await (await api()).POST("/api/v1/admin/stock/inventarios/{id}/sectores", {
    params: { path: { id } },
    body: { nombre },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo sumar el sector.") };
  revalidatePath(`/admin/stock/inventario/${id}`);
  return { ok: `Sector «${nombre.trim()}» sumado.` };
}

/** Anota cuánto hay de una medida en el sector; null lo saca. */
export async function contar(id: string, sector: string, variantId: string, cantidad: string | null): Promise<EstadoInventario> {
  const r = await (await api()).PUT("/api/v1/admin/stock/inventarios/{id}/sectores/{sector}/conteos", {
    params: { path: { id, sector } },
    body: { variantId, cantidad },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo anotar.") };
  revalidatePath(`/admin/stock/inventario/${id}/${sector}`);
  return { ok: r.data.ok };
}

/** Marca el sector como contado (o lo vuelve a abrir). */
export async function terminarSector(id: string, sector: string, terminado: boolean): Promise<EstadoInventario> {
  const r = await (await api()).POST("/api/v1/admin/stock/inventarios/{id}/sectores/{sector}/terminado", {
    params: { path: { id, sector } },
    body: { terminado },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo marcar.") };
  revalidatePath(`/admin/stock/inventario/${id}`);
  revalidatePath(`/admin/stock/inventario/${id}/${sector}`);
  return { ok: terminado ? "Sector terminado." : "Sector abierto otra vez." };
}

/** Ajusta el stock con lo contado, de una sola vez. */
export async function cerrarInventario(id: string): Promise<EstadoInventario> {
  const r = await (await api()).POST("/api/v1/admin/stock/inventarios/{id}/cerrar", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cerrar.") };
  revalidatePath("/admin/stock");
  revalidatePath("/admin/stock/inventario");
  revalidatePath(`/admin/stock/inventario/${id}`);
  updateTag(ETIQUETAS.catalogo);
  return { ok: r.data.ok };
}

/** Lo descarta sin tocar el stock. */
export async function anularInventario(id: string): Promise<EstadoInventario> {
  const r = await (await api()).POST("/api/v1/admin/stock/inventarios/{id}/anular", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo anular.") };
  revalidatePath("/admin/stock/inventario");
  revalidatePath(`/admin/stock/inventario/${id}`);
  return { ok: r.data.ok };
}
