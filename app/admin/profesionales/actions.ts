"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * Aprobar y rechazar solicitudes de acceso profesional. Lo hace la API de Go
 * (backend/internal/profesionales): en una transacción vincula o crea la
 * ficha (gana la del CUIT y la cuenta web se muda a ella), asigna la lista y
 * el límite, marca el perfil, deja la bitácora y avisa por correo.
 *
 * Los descuentos por volumen no existen: el negocio no los da (ver la nota
 * en la historia de este archivo).
 */

export interface EstadoProfesionales {
  error?: string;
  ok?: string;
}

function refrescar() {
  revalidatePath("/admin/profesionales");
  revalidatePath("/admin/clientes");
  revalidatePath("/profesionales");
}

function resultado(r: { data?: { ok: string }; error?: unknown }): EstadoProfesionales {
  if (r.data) refrescar();
  return r.data ? { ok: r.data.ok } : { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
}

export async function aprobarSolicitud(_previo: EstadoProfesionales, formData: FormData): Promise<EstadoProfesionales> {
  return resultado(
    await (await api()).POST("/api/v1/admin/profesionales/aprobacion", {
      body: {
        id: formData.get("id"),
        priceListId: formData.get("priceListId"),
        limiteCredito: formData.get("limiteCredito"),
        condicionIva: formData.get("condicionIva"),
        diasCredito: formData.get("diasCredito"),
      },
    }),
  );
}

export async function rechazarSolicitud(_previo: EstadoProfesionales, formData: FormData): Promise<EstadoProfesionales> {
  return resultado(
    await (await api()).POST("/api/v1/admin/profesionales/rechazo", {
      body: { id: formData.get("id"), motivo: formData.get("motivo") },
    }),
  );
}

/** Un link de acceso nuevo para un profesional aprobado sin clave. */
export async function linkDeAcceso(
  id: string,
): Promise<{ url?: string; nombre?: string; telefono?: string; error?: string }> {
  const r = await (await api()).POST("/api/v1/admin/profesionales/{id}/enlace", { params: { path: { id } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo generar el link.") };
  return r.data;
}

/** Marca un pedido del catálogo de Moldava como atendido (o lo vuelve). */
export async function atenderPedidoDelCatalogo(id: string, atendido: boolean): Promise<EstadoProfesionales> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/catalogo-moldava/{id}", {
    params: { path: { id } },
    body: { atendido },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo guardar.") };
  revalidatePath("/admin/profesionales");
  revalidatePath("/admin/catalogo-moldava");
  return { ok: atendido ? "Atendido." : "Vuelve a pendientes." };
}
