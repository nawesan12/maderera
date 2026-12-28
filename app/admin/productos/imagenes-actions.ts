"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, comoFormulario, mensajeDe, type Problema } from "@/lib/api/servidor";

/* Las fotos del producto. Las guarda la API de Go (backend/internal/productos). */

export interface ResultadoImagen {
  error?: string;
  url?: string;
  id?: string;
}

function refrescar(productId?: string) {
  revalidatePath("/admin/productos");
  if (productId) revalidatePath(`/admin/productos/${productId}`);
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
}

export async function subirImagen(formData: FormData): Promise<ResultadoImagen> {
  const archivo = formData.get("archivo");
  const productId = formData.get("productId");
  if (!(archivo instanceof File)) return { error: "Elegí una imagen." };
  if (typeof productId !== "string" || !productId) return { error: "Falta el producto: recargá la pantalla y probá de nuevo." };
  const datos = new FormData();
  datos.append("archivo", archivo);
  const r = await (await api()).POST("/api/v1/admin/productos/{id}/imagenes", {
    params: { path: { id: productId } },
    body: datos as never,
    ...comoFormulario,
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar la imagen.") };
  refrescar(productId);
  return { url: r.data.url, id: r.data.id };
}

export async function eliminarImagen(imagenId: string): Promise<ResultadoImagen> {
  const r = await (await api()).DELETE("/api/v1/admin/imagenes/{id}", { params: { path: { id: imagenId } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Esa imagen ya no está.") };
  refrescar(r.data.productId);
  return {};
}

/** Vuelve a poner una foto sacada en los últimos treinta días (casos, 40). */
export async function recuperarImagen(imagenId: string): Promise<ResultadoImagen> {
  const r = await (await api()).POST("/api/v1/admin/imagenes/{id}/recuperar", { params: { path: { id: imagenId } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Esa foto ya no se puede recuperar.") };
  refrescar(r.data.productId);
  return {};
}

export async function hacerPrincipal(imagenId: string): Promise<ResultadoImagen> {
  const r = await (await api()).POST("/api/v1/admin/imagenes/{id}/principal", { params: { path: { id: imagenId } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Esa imagen ya no está.") };
  refrescar(r.data.productId);
  return {};
}

/** Corre la foto un lugar antes (-1) o después (+1): la primera es la principal. */
export async function moverImagen(imagenId: string, hacia: -1 | 1): Promise<ResultadoImagen> {
  const r = await (await api()).POST("/api/v1/admin/imagenes/{id}/mover", {
    params: { path: { id: imagenId } },
    body: { hacia },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Esa imagen ya no está.") };
  refrescar(r.data.productId);
  return {};
}

/**
 * Una foto del alta, antes de que el producto exista (la clienta, 8/12/2026).
 * Queda pendiente en Go y pasa al producto en la misma transacción que lo
 * crea; la que no se reclama la borra el worker al día.
 */
export async function subirFotoPendiente(formData: FormData): Promise<ResultadoImagen> {
  const archivo = formData.get("archivo");
  if (!(archivo instanceof File)) return { error: "Elegí una imagen." };
  const datos = new FormData();
  datos.append("archivo", archivo);
  const r = await (await api()).POST("/api/v1/admin/fotos-pendientes", {
    body: datos as never,
    ...comoFormulario,
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo subir la foto.") };
  return { url: r.data.url, id: r.data.id };
}

/** La saca antes de guardar. Si ya no estaba, no es error. */
export async function borrarFotoPendiente(id: string): Promise<ResultadoImagen> {
  await (await api()).DELETE("/api/v1/admin/fotos-pendientes/{id}", { params: { path: { id } } });
  return {};
}

/** Ata la foto a una variante del producto (o la suelta con null). */
export async function fotoDeVariante(imagenId: string, varianteId: string | null): Promise<ResultadoImagen> {
  const r = await (await api()).POST("/api/v1/admin/imagenes/{id}/variante", {
    params: { path: { id: imagenId } },
    body: { varianteId },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cambiar la foto.") };
  refrescar(r.data.productId);
  return {};
}
