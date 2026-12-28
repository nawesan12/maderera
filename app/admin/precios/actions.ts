"use server";

import { parsearImporte, porcentajeParaMandar } from "@/lib/formato";
import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, comoFormulario, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Los precios del panel. Los cambia la API de Go (backend/internal/precios):
 * cada cambio queda en el historial (los masivos y las importaciones, en un
 * lote), y la planilla se lee y se compara con la base allá. Acá queda pasar
 * los formularios y revalidar.
 */

export interface EstadoPrecios {
  error?: string;
  ok?: string;
  /** El precio cambia demasiado (más del triple o menos de un tercio): la pregunta, y no se guardó. */
  confirmar?: string;
}

function refrescar() {
  revalidatePath("/admin/precios");
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
}

const texto = (formData: FormData, campo: string) => String(formData.get(campo) ?? "");

export async function editarPrecio(_previo: EstadoPrecios, formData: FormData): Promise<EstadoPrecios> {
  const r = await (await api()).POST("/api/v1/admin/precios/editar", {
    body: {
      variantId: texto(formData, "variantId"),
      priceListId: texto(formData, "priceListId"),
      precio: texto(formData, "precio"),
      ...(formData.get("confirmar") === "1" ? { confirmar: true } : {}),
    },
  });
  if (r.error) {
    const p = r.error as Problema;
    // Un cero de más o de menos: se pregunta antes de guardar (casos, 39).
    if (p.errores?.confirmar) return { confirmar: p.errores.confirmar };
    return { error: mensajeDe(p, "Revisá el precio.") };
  }
  refrescar();
  return { ok: "Precio actualizado." };
}

/** Vuelve al precio de antes un cambio de «Últimos cambios» (casos, 39). */
export async function volverCambioDePrecio(id: string): Promise<EstadoPrecios> {
  const r = await (await api()).POST("/api/v1/admin/precios/historial/{id}/volver", { params: { path: { id } } });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo volver al precio de antes.") };
  refrescar();
  return { ok: (r.data as { ok?: string } | undefined)?.ok ?? "Volvió al precio de antes." };
}

/** Pone un precio en oferta hasta un día (M2S2-030). «70.000» son setenta mil. */
export async function ofertarPrecio(variantId: string, priceListId: string, precio: string, hasta: string): Promise<EstadoPrecios> {
  const n = parsearImporte(precio);
  if (!Number.isFinite(n) || n <= 0) return { error: "Ese precio no es válido: escribí solo el número, por ejemplo 12500." };
  const r = await (await api()).POST("/api/v1/admin/precios/oferta", {
    body: { variantId, priceListId, precio: String(n), hasta },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "Revisá la oferta.") };
  refrescar();
  return { ok: "Quedó en oferta." };
}

/** Termina la oferta y vuelve al precio de antes. */
export async function terminarOferta(variantId: string, priceListId: string): Promise<EstadoPrecios> {
  const r = await (await api()).POST("/api/v1/admin/precios/oferta/fin", { body: { variantId, priceListId } });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo terminar la oferta.") };
  refrescar();
  return { ok: "Volvió al precio de antes." };
}

function pedidoDeAjuste(formData: FormData) {
  return {
    porcentaje: porcentajeParaMandar(texto(formData, "porcentaje")),
    categoria: texto(formData, "categoria"),
    rubro: texto(formData, "rubro"),
    listaSlug: texto(formData, "listaSlug") || "ambas",
    base: texto(formData, "base") || "precio",
    redondeo: texto(formData, "redondeo") || "ninguno",
    motivo: texto(formData, "motivo"),
    proveedor: texto(formData, "proveedor"),
    marca: texto(formData, "marca"),
  };
}

export interface VistaDeAjuste {
  tocados: number;
  sinCosto: number;
  muestra: { producto: string; medida: string; lista: string; antes: string; despues: string }[];
  error?: string;
}

/** Cuántos precios toca el ajuste y cómo quedan, sin escribir nada. */
export async function previsualizarAjuste(formData: FormData): Promise<VistaDeAjuste> {
  const r = await (await api()).POST("/api/v1/admin/precios/ajuste/previa", { body: pedidoDeAjuste(formData) });
  if (!r.data) return { tocados: 0, sinCosto: 0, muestra: [], error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  return r.data;
}

/** Cancela un ajuste programado mientras no entró. */
export async function cancelarAjusteProgramado(id: string): Promise<EstadoPrecios> {
  const r = await (await api()).POST("/api/v1/admin/precios/ajuste/programados/{id}/cancelar", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo cancelar.") };
  revalidatePath("/admin/precios");
  return { ok: r.data.ok };
}

export async function deshacerUltimoAjuste(): Promise<EstadoPrecios> {
  const r = await (await api()).DELETE("/api/v1/admin/precios/ajuste/ultimo");
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo deshacer.") };
  refrescar();
  return { ok: r.data.ok };
}

export async function ajustarPrecios(_previo: EstadoPrecios, formData: FormData): Promise<EstadoPrecios> {
  // Programado (casos, 56): queda guardado y lo aplica el worker a la hora.
  if (texto(formData, "cuando") === "programar") {
    const p = await (await api()).POST("/api/v1/admin/precios/ajuste/programados", {
      body: { ...pedidoDeAjuste(formData), para: texto(formData, "para") },
    });
    if (!p.data) return { error: mensajeDe(p.error as Problema | undefined, "Revisá los datos.") };
    revalidatePath("/admin/precios");
    return { ok: p.data.ok };
  }
  const r = await (await api()).POST("/api/v1/admin/precios/ajuste", { body: pedidoDeAjuste(formData) });
  // «No se encontraron precios» llega como 422, pero el ajuste ya corrió:
  // se revalida igual.
  refrescar();
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  return { ok: r.data.ok };
}

export interface FilaPrevia {
  linea: number;
  sku: string;
  producto?: string;
  medida?: string;
  generalActual?: string;
  generalNuevo?: string;
  profesionalActual?: string;
  profesionalNuevo?: string;
  estado: "cambia" | "igual" | "sin-sku" | "error";
  detalle?: string;
}

export interface VistaPreviaImportacion {
  filas: FilaPrevia[];
  cambian: number;
  iguales: number;
  problemas: number;
  error?: string;
}

export async function previsualizarImportacion(formData: FormData): Promise<VistaPreviaImportacion> {
  const archivo = formData.get("archivo");
  if (!(archivo instanceof File) || archivo.size === 0) {
    return { filas: [], cambian: 0, iguales: 0, problemas: 0, error: "Elegí un archivo." };
  }
  const datos = new FormData();
  datos.append("archivo", archivo);
  const r = await (await api()).POST("/api/v1/admin/precios/importar/previa", { body: datos as never, ...comoFormulario });
  if (!r.data) {
    return { filas: [], cambian: 0, iguales: 0, problemas: 0, error: mensajeDe(r.error as Problema | undefined, "No se pudo leer la planilla.") };
  }
  return r.data;
}

export async function confirmarImportacion(_previo: EstadoPrecios, formData: FormData): Promise<EstadoPrecios> {
  const crudo = formData.get("cambios");
  if (typeof crudo !== "string" || crudo.length === 0) return { error: "No hay cambios para aplicar: cambiá algún precio primero." };
  let cambios: {
    sku: string;
    generalNuevo?: string;
    profesionalNuevo?: string;
    generalActual?: string;
    profesionalActual?: string;
  }[];
  try {
    cambios = JSON.parse(crudo);
  } catch {
    return { error: "No hay cambios para aplicar: cambiá algún precio primero." };
  }
  if (!Array.isArray(cambios) || cambios.length === 0) return { error: "No hay cambios para aplicar: cambiá algún precio primero." };
  const r = await (await api()).POST("/api/v1/admin/precios/importar", { body: { cambios } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No hay cambios para aplicar.") };
  refrescar();
  return { ok: r.data.ok };
}
