"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { components } from "@/lib/api/tipos/cuentas";

/*
 * La ficha del cliente y su cuenta corriente. Lo hace la API de Go
 * (backend/internal/clientes): el alta (frena un CUIT que ya es de otra
 * ficha), el movimiento a mano (solo el admin), vincular la cuenta web,
 * bloquear la cuenta corriente y el plazo de pago.
 */

export interface EstadoCliente {
  error?: string;
  ok?: string;
}

const campo = (formData: FormData, nombre: string) => (formData.get(nombre) as string | null) ?? undefined;

function resultado(r: { data?: { ok: string }; error?: unknown }, porDefecto?: string): EstadoCliente {
  return r.data ? { ok: r.data.ok } : { error: mensajeDe(r.error as Problema | undefined, porDefecto) };
}

export async function guardarCliente(_previo: EstadoCliente, formData: FormData): Promise<EstadoCliente> {
  const r = await (await api()).POST("/api/v1/admin/clientes", {
    body: {
      id: campo(formData, "id") || undefined,
      nombre: campo(formData, "nombre") ?? "",
      razonSocial: campo(formData, "razonSocial"),
      cuit: campo(formData, "cuit"),
      condicionIva: campo(formData, "condicionIva"),
      tipo: campo(formData, "tipo"),
      email: campo(formData, "email"),
      telefono: campo(formData, "telefono"),
      direccion: campo(formData, "direccion"),
      rubro: campo(formData, "rubro"),
      asesor: campo(formData, "asesor"),
      sellerId: campo(formData, "sellerId"),
      limiteCredito: campo(formData, "limiteCredito"),
      priceListId: campo(formData, "priceListId"),
      notas: campo(formData, "notas"),
    },
  });
  if (r.data) revalidatePath("/admin/clientes", "layout");
  // El alta abre la ficha nueva: el plazo, el presupuesto o la venta siguen
  // desde ahí, y quedarse en la lista obligaba a buscarlo otra vez.
  const nuevo = r.data && !campo(formData, "id") ? (r.data as { id?: string }).id : undefined;
  if (nuevo) redirect(`/admin/clientes/${nuevo}`);
  return resultado(r, "Revisá los datos.");
}

export async function registrarMovimiento(_previo: EstadoCliente, formData: FormData): Promise<EstadoCliente> {
  const r = await (await api()).POST("/api/v1/admin/clientes/{id}/movimientos", {
    params: { path: { id: campo(formData, "customerId") ?? "" } },
    body: {
      tipo: campo(formData, "tipo") ?? "",
      monto: campo(formData, "monto") ?? "",
      detalle: campo(formData, "detalle"),
      fecha: campo(formData, "fecha"),
    },
  });
  if (r.data) revalidatePath("/admin/clientes");
  return resultado(r, "Revisá los datos.");
}

/** Le abre la cuenta web a un cliente del panel y le manda el link (M2S1-097). */
export async function invitarAlPortal(customerId: string): Promise<EstadoCliente> {
  const r = await (await api()).POST("/api/v1/admin/clientes/{id}/invitacion", {
    params: { path: { id: customerId } },
  });
  if (r.data) revalidatePath(`/admin/clientes/${customerId}`);
  return resultado(r, "No se pudo mandar la invitación.");
}

export async function vincularCuentaWeb(_previo: EstadoCliente, formData: FormData): Promise<EstadoCliente> {
  const r = await (await api()).POST("/api/v1/admin/clientes/{id}/cuenta-web", {
    params: { path: { id: campo(formData, "customerId") ?? "" } },
    body: { cuentaWebId: campo(formData, "cuentaWebId") ?? "" },
  });
  if (r.data) {
    revalidatePath("/admin/clientes");
    revalidatePath("/mi-cuenta", "layout");
  }
  return resultado(r, "No pudimos encontrar esos dos clientes. Recargá la pantalla y probá de nuevo.");
}

/*
 * Unir dos fichas del mismo cliente (31/12/2026, solo el admin): buscar la
 * otra, ver qué tiene cada una y unir eligiendo cuál queda. Lo hace Go
 * (clientes/unir.go).
 */
export type CandidataParaUnir = components["schemas"]["CandidataParaUnir"];
export type UnionDeFichas = components["schemas"]["UnionDeFichas"];

export async function buscarParaUnir(customerId: string, busqueda: string): Promise<CandidataParaUnir[]> {
  const texto = busqueda.trim().slice(0, 200);
  if (!texto) return [];
  const r = await (await api()).GET("/api/v1/admin/clientes/{id}/unir/candidatas", {
    params: { path: { id: customerId }, query: { busqueda: texto } },
  });
  return r.data ?? [];
}

export async function prepararUnion(
  customerId: string,
  con: string,
): Promise<{ union?: UnionDeFichas; error?: string }> {
  const r = await (await api()).GET("/api/v1/admin/clientes/{id}/unir", {
    params: { path: { id: customerId }, query: { con } },
  });
  return r.data ? { union: r.data } : { error: mensajeDe(r.error as Problema | undefined, "No pudimos abrir esas fichas. Recargá la pantalla.") };
}

export async function unirFichas(customerId: string, con: string, queda: string): Promise<EstadoCliente & { id?: string }> {
  const r = await (await api()).POST("/api/v1/admin/clientes/{id}/unir", {
    params: { path: { id: customerId } },
    body: { con, queda },
  });
  if (r.data) {
    revalidatePath("/admin/clientes", "layout");
    revalidatePath("/mi-cuenta", "layout");
    return { ok: r.data.ok, id: r.data.id };
  }
  return { error: mensajeDe(r.error as Problema | undefined, "No se pudieron unir. Recargá la pantalla y probá de nuevo.") };
}

export async function bloquearCuentaCorriente(customerId: string, bloquear: boolean, motivo: string): Promise<EstadoCliente> {
  const r = await (await api()).PUT("/api/v1/admin/clientes/{id}/bloqueo", {
    params: { path: { id: customerId } },
    body: { bloquear, motivo },
  });
  if (r.data) {
    revalidatePath("/admin/clientes");
    revalidatePath(`/admin/clientes/${customerId}`);
  }
  return resultado(r, "No se pudo actualizar la cuenta.");
}

/**
 * Un cliente que cerró o falleció (casos, quinta tanda, 89): baja sin borrar
 * nada, o volver a activarlo. Lo hace Go (clientes.DarDeBaja).
 */
export async function darDeBajaAlCliente(
  customerId: string,
  baja: boolean,
  motivo?: "cerro" | "fallecio" | "no-compra",
): Promise<EstadoCliente> {
  const r = await (await api()).PUT("/api/v1/admin/clientes/{id}/baja", {
    params: { path: { id: customerId } },
    body: { baja, ...(motivo ? { motivo } : {}) },
  });
  if (r.data) {
    revalidatePath("/admin/clientes");
    revalidatePath(`/admin/clientes/${customerId}`);
  }
  return resultado(r, "No se pudo dar de baja.");
}

export async function cambiarPlazoDePago(customerId: string, dias: number): Promise<EstadoCliente> {
  if (!Number.isFinite(dias)) return { error: "El plazo va en días: escribí un número de 0 a 365." };
  const r = await (await api()).PUT("/api/v1/admin/clientes/{id}/plazo", {
    params: { path: { id: customerId } },
    body: { dias },
  });
  if (r.data) {
    revalidatePath("/admin/clientes");
    revalidatePath(`/admin/clientes/${customerId}`);
  }
  return resultado(r, "El plazo va en días, de 0 a 365.");
}

/**
 * Borra los datos personales de un cliente que lo pidió (Ley 25.326). La
 * ficha queda como «Cliente anonimizado» y los comprobantes quedan.
 */
export async function anonimizarCliente(customerId: string, confirmacion: string): Promise<EstadoCliente> {
  const r = await (await api()).POST("/api/v1/admin/clientes/{id}/anonimizar", {
    params: { path: { id: customerId } },
    body: { confirmacion },
  });
  if (r.data) {
    revalidatePath("/admin/clientes");
    revalidatePath(`/admin/clientes/${customerId}`);
  }
  return resultado(r, "No se pudieron borrar los datos.");
}

/**
 * Le saca el acceso a la cuenta web de un cliente a una persona que el
 * titular había invitado (casos del portal y el reparto, 6): el empleado que
 * se fue y el titular no avisó. Go corta sus sesiones al instante y lo deja
 * en la bitácora del cliente.
 */
export async function sacarAccesoDePersona(customerId: string, persona: string): Promise<EstadoCliente> {
  const r = await (await api()).DELETE("/api/v1/admin/clientes/{id}/personas/{persona}", {
    params: { path: { id: customerId, persona } },
  });
  if (r.data) revalidatePath(`/admin/clientes/${customerId}`);
  return resultado(r, "No se pudo sacar el acceso. Recargá la pantalla y probá de nuevo.");
}
