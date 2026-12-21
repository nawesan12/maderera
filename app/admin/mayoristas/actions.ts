"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { importeDelCampo, importeIlegible, porcentajeParaMandar } from "@/lib/formato";

/** Las listas mayoristas (casos de la cuarta tanda, 66). Las guarda Go, solo el admin. */
export interface EstadoMayorista {
  error?: string;
  ok?: string;
}

function formulario(formData: FormData) {
  const pct = porcentajeParaMandar(String(formData.get("porcentaje") ?? ""));
  const minimo = String(formData.get("pedidoMinimo") ?? "").replace(/\$/g, "");
  return {
    minimoIlegible: importeIlegible(minimo),
    nombre: String(formData.get("nombre") ?? "").trim(),
    porcentaje: pct === "" ? null : Number(pct),
    pedidoMinimo: importeDelCampo(minimo),
  };
}

function refrescar() {
  revalidatePath("/admin/mayoristas");
  revalidatePath("/admin/precios/listas");
  updateTag(ETIQUETAS.catalogo);
}

export async function crearListaMayorista(_previo: EstadoMayorista, formData: FormData): Promise<EstadoMayorista> {
  const { minimoIlegible, ...body } = formulario(formData);
  if (minimoIlegible) return { error: "El pedido mínimo tiene que ser un monto, por ejemplo 300.000." };
  if (body.porcentaje !== null && !Number.isFinite(body.porcentaje)) return { error: "El porcentaje tiene que ser un número." };
  const r = await (await api()).POST("/api/v1/admin/mayoristas/listas", { body });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  refrescar();
  return { ok: `Lista «${body.nombre}» creada.` };
}

export async function guardarListaMayorista(_previo: EstadoMayorista, formData: FormData): Promise<EstadoMayorista> {
  const { minimoIlegible, ...body } = formulario(formData);
  if (minimoIlegible) return { error: "El pedido mínimo tiene que ser un monto, por ejemplo 300.000." };
  if (body.porcentaje !== null && !Number.isFinite(body.porcentaje)) return { error: "El porcentaje tiene que ser un número." };
  const r = await (await api()).PUT("/api/v1/admin/mayoristas/listas/{id}", {
    params: { path: { id: String(formData.get("id") ?? "") } },
    body,
  });
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  refrescar();
  return { ok: "Guardado." };
}

/** Le manda al revendedor la lista de Moldava con sus precios, por correo. */
export async function mandarMoldavaPorCorreo(clienteId: string): Promise<EstadoMayorista> {
  const r = await (await api()).POST("/api/v1/admin/mayoristas/clientes/{id}/correo", {
    params: { path: { id: clienteId } },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo mandar.") };
  return { ok: `Lista mandada a ${r.data.para}.` };
}
