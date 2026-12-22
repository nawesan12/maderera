"use server";

import { revalidatePath, updateTag } from "next/cache";
import { api, comoFormulario, mensajeDe, soloCampos, type Problema } from "@/lib/api/servidor";
import { ETIQUETAS } from "@/lib/cache-publico";

/*
 * La lista de precios de un proveedor: la planilla que mande cada uno, leída
 * con su perfil. Lee, aparea y aplica la API de Go (backend/internal/compras,
 * con el lector de internal/planilla).
 */

export interface FilaPrevia {
  codigo: string;
  descripcion: string;
  costo: number;
  precioSugerido: number;
  /** A qué variante nuestra corresponde. Null si no se pudo aparear. */
  variantId: string | null;
  nuestro: string | null;
  precioActual: number | null;
  /** El costo de la planilla sin IVA, y el último que se conocía. */
  costoNeto: number;
  costoAnterior: number | null;
  /** sube, baja, igual, nuevo, sin_sugerido; vacío si no se apareó. */
  cambio: string;
  /** El precio como vino, en una lista en dólares. */
  enDolares?: number;
  /** Cuántas de las nuestras trae el código (la caja de 100): costo y precio ya son por una. */
  unidades?: number;
}

export interface VistaPreviaProveedor {
  filas: FilaPrevia[];
  problemas: { fila: number; motivo: string }[];
  /** Cuántas se van a actualizar y cuántas quedan sin aparear. */
  apareadas: number;
  sinAparear: number;
  sinCambios?: number;
  /** Los encabezados que trae el archivo, para poder armar el perfil. */
  columnas: string[];
  error?: string;
  /** El dólar con el que se pasó a pesos una lista en US$. */
  cotizacion?: number;
}

/** Lee el archivo del proveedor y muestra qué va a pasar, sin tocar nada. */
export async function previsualizarLista(formData: FormData): Promise<VistaPreviaProveedor> {
  const r = await (await api()).POST("/api/v1/admin/compras/lista-proveedor/vista-previa", {
    body: soloCampos(formData) as never,
    ...comoFormulario,
  });
  if (!r.data) {
    return {
      filas: [],
      problemas: [],
      apareadas: 0,
      sinAparear: 0,
      columnas: [],
      error: mensajeDe(r.error as Problema | undefined),
    };
  }
  return r.data;
}

export interface EstadoLista {
  error?: string;
  ok?: string;
}

/** Aplica la lista: guarda el perfil, los códigos y los precios nuevos. */
export async function aplicarLista(_previo: EstadoLista, formData: FormData): Promise<EstadoLista> {
  const campos: Record<string, string> = {};
  for (const [clave, valor] of formData) {
    if (!clave.startsWith("$") && typeof valor === "string") campos[clave] = valor;
  }
  const r = await (await api()).POST("/api/v1/admin/compras/lista-proveedor/aplicar", { body: campos });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá el perfil.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/precios");
  revalidatePath(`/admin/proveedores/${r.data.supplierId}`);
  return { ok: r.data.ok };
}

/** Deshace la última lista aplicada del proveedor (casos, 58). */
export async function deshacerLista(supplierId: string): Promise<EstadoLista> {
  const r = await (await api()).POST("/api/v1/admin/compras/lista-proveedor/deshacer", { body: { supplierId } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo deshacer.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/admin/precios");
  revalidatePath(`/admin/proveedores/${supplierId}`);
  return { ok: r.data.ok };
}

/**
 * Dice que un código de la lista del proveedor es una de nuestras medidas
 * (casos de compras, 3 y 4): la próxima vista previa ya lo trae apareado.
 */
export async function aparearCodigo(
  supplierId: string,
  codigo: string,
  variantId: string,
  unidades = 1,
): Promise<EstadoLista & { nuestro?: string }> {
  const r = await (await api()).POST("/api/v1/admin/compras/lista-proveedor/aparear", {
    body: { supplierId, codigo, variantId, unidades },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo aparear.") };
  revalidatePath(`/admin/proveedores/${supplierId}`);
  return { ok: r.data.ok, nuestro: r.data.nuestro };
}
