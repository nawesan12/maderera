"use server";

import { revalidatePath } from "next/cache";
import { esPresentacion, nombreDePresentacion } from "@/lib/ventas/forma-de-venta";
import { redirect } from "next/navigation";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { z } from "zod";
import { verifySession } from "@/lib/dal/session";
import { miPedido } from "@/lib/dal/cuenta";
import { agregarVarios, vaciarCarrito } from "@/app/(public)/carrito-actions";

/* -------------------------------------------------------------------------- */
/* Confirmar el correo                                                         */
/* -------------------------------------------------------------------------- */

export interface EstadoReenvio {
  error?: string;
  ok?: boolean;
}

/**
 * Vuelve a mandar «Confirmá tu correo» (backend/internal/auth/verificar.go).
 * Sale solo a la casilla de la cuenta, con el freno del ingreso.
 */
export async function reenviarVerificacion(_previo: EstadoReenvio, _formData: FormData): Promise<EstadoReenvio> {
  let r;
  try {
    r = await (await api()).POST("/api/v1/sesion/correo");
  } catch {
    return { error: "No pudimos mandarlo. Probá en un rato." };
  }
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos mandarlo. Probá en un rato.") };
  return { ok: true };
}

export interface EstadoAccion {
  error?: string;
  ok?: string;
}

/* -------------------------------------------------------------------------- */
/* Presupuestos                                                                */
/* -------------------------------------------------------------------------- */

export async function responderPresupuesto(
  _previo: EstadoAccion,
  formData: FormData,
): Promise<EstadoAccion> {
  const numero = String(formData.get("numero") ?? "").trim().slice(0, 40);
  if (!numero) return { error: "No pudimos guardar tu respuesta. Probá de nuevo." };
  const r = await (await api()).POST("/api/v1/cuenta/presupuestos/{numero}/respuesta", {
    params: { path: { numero } },
    body: {
      respuesta: String(formData.get("respuesta") ?? ""),
      motivo: String(formData.get("motivo") ?? "").slice(0, 60) || undefined,
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos guardar tu respuesta. Probá de nuevo.") };
  revalidatePath("/mi-cuenta", "layout");
  revalidatePath("/admin/presupuestos");
  // Desde el Resumen la tarjeta se va con la respuesta: se sigue en el
  // detalle, que dice qué pasa ahora y enlaza el pedido. La navegación la
  // hace la acción y no un efecto del cliente, que se desmontaba con la
  // tarjeta antes de navegar (H215).
  if (formData.get("desde") === "resumen") redirect(`/mi-cuenta/presupuestos/${encodeURIComponent(numero)}`);
  return { ok: r.data.ok };
}

/* -------------------------------------------------------------------------- */
/* Volver a pedir                                                              */
/* -------------------------------------------------------------------------- */

/**
 * Carga en el presupuesto en curso lo mismo que tenía un pedido anterior.
 *
 * En una maderera la compra se repite: la misma obra vuelve a pedir tres
 * chapas y dos tirantes cada quince días. Retipearlo desde el catálogo es
 * donde aparecen los errores de medida.
 *
 * Los precios NO se copian del pedido viejo: `agregarAlCarrito` toma el de
 * lista de hoy. Un pedido de hace tres meses no fija el precio de hoy.
 */
export async function repetirPedido(
  _previo: EstadoAccion,
  formData: FormData,
): Promise<EstadoAccion> {
  const numero = z.string().trim().min(1).safeParse(formData.get("numero"));
  if (!numero.success) return { error: "No encontramos ese pedido." };

  const pedido = await miPedido(numero.data);
  if (!pedido) return { error: "No encontramos ese pedido." };

  // Con algo ya en el carrito se elige: reemplazarlo o sumar. Sumaba sin
  // avisar y el pedido salía con el doble de latas (mes simulado, M2S4-015).
  if (formData.get("modo") === "reemplazar") {
    const vaciado = await vaciarCarrito();
    if (vaciado.error) return { error: vaciado.error };
  }

  // Lo que se devolvió no se repite: PED-1125 llevó 2 latas, devolvió 1, y
  // «Volver a pedir» cargaba 2 (mes 23).
  const devuelto = new Map(pedido.devuelto.map((d) => [d.orderItemId, d.cantidad]));
  const renglones = pedido.items
    .map((item) => {
      // Con su fracción: sin ella, «Volver a pedir» de una media placa la
      // cargaba como placa entera, al precio de la entera. El nombre de la
      // fracción sale de la descripción, que el carrito ya lo agrega aparte.
      const presentacion = esPresentacion(item.presentacion) ? item.presentacion : undefined;
      const fraccion = presentacion ? nombreDePresentacion(presentacion) : null;
      return {
      variantId: item.variantId ?? undefined,
      descripcion: fraccion && item.descripcion.endsWith(` — ${fraccion}`)
        ? item.descripcion.slice(0, -` — ${fraccion}`.length)
        : item.descripcion,
      presentacion,
      unidad: item.unidad,
      cantidad: Math.round((Number(item.cantidad) - (devuelto.get(item.id) ?? 0)) * 100) / 100,
      origen: "repetido",
      };
    })
    .filter((r) => r.cantidad > 0);
  if (renglones.length === 0) return { error: "Devolviste todo lo de este pedido." };

  const resultado = await agregarVarios(renglones);

  if (resultado.error) return { error: resultado.error };

  // Al carrito, con las líneas cargadas: la pantalla quedaba igual y no se
  // sabía si había funcionado (M2S3-079).
  redirect("/carrito");
}

/* -------------------------------------------------------------------------- */
/* Mis datos                                                                   */
/* -------------------------------------------------------------------------- */

export async function guardarMisDatos(
  _previo: EstadoAccion,
  formData: FormData,
): Promise<EstadoAccion> {
  const campo = (n: string) => (formData.get(n) as string | null) || undefined;
  const r = await (await api()).PUT("/api/v1/cuenta/datos", {
    body: {
      nombre: (formData.get("nombre") as string | null) ?? "",
      telefono: campo("telefono"),
      razonSocial: campo("razonSocial"),
      cuit: campo("cuit"),
      condicionIva: (formData.get("condicionIva") as string | null) ?? "",
    },
  });
  if (r.response.status === 401) redirect("/ingresar?volver=/mi-cuenta/datos");
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá los datos.") };
  revalidatePath("/mi-cuenta", "layout");
  return { ok: r.data.ok };
}

/* -------------------------------------------------------------------------- */
/* Direcciones                                                                 */
/* -------------------------------------------------------------------------- */

/** Se aborta la transacción cuando el id editado no es de esta persona. */
export async function guardarDireccion(
  _previo: EstadoAccion,
  formData: FormData,
): Promise<EstadoAccion> {
  const campo = (n: string) => (formData.get(n) as string | null) || undefined;
  const r = await (await api()).POST("/api/v1/cuenta/direcciones", {
    body: {
      id: campo("id"),
      etiqueta: (formData.get("etiqueta") as string | null) ?? "",
      calle: (formData.get("calle") as string | null) ?? "",
      localidad: (formData.get("localidad") as string | null) ?? "",
      codigoPostal: campo("codigoPostal"),
      notas: campo("notas"),
      predeterminada: formData.get("predeterminada") === "on",
    },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "Revisá la dirección.") };
  revalidatePath("/mi-cuenta/direcciones");
  return { ok: r.data.ok };
}

export async function borrarDireccion(
  _previo: EstadoAccion,
  formData: FormData,
): Promise<EstadoAccion> {
  const r = await (await api()).DELETE("/api/v1/cuenta/direcciones/{id}", {
    params: { path: { id: String(formData.get("id") ?? "") || "-" } },
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No encontramos esa dirección.") };
  revalidatePath("/mi-cuenta/direcciones");
  return { ok: r.data.ok };
}

export async function cambiarNovedades(recibir: boolean): Promise<{ ok?: string; error?: string }> {
  await verifySession();
  // Lo hace Go (backend/internal/campanas): a la dirección de la cuenta y a
  // la de la ficha.
  const r = await (await api()).PUT("/api/v1/mi-cuenta/novedades", { body: { recibir } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  revalidatePath("/mi-cuenta/datos");
  return { ok: r.data.ok };
}

/**
 * Pide que borren sus datos (Ley 25.326; casos del portal y el reparto, 9).
 * Go lo anota en la ficha y le avisa al panel; lo hace un administrador.
 */
export async function pedirBorrarMisDatos(): Promise<{ ok?: string; error?: string }> {
  await verifySession();
  const r = await (await api()).POST("/api/v1/cuenta/borrar-mis-datos");
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined) };
  revalidatePath("/mi-cuenta/datos");
  return { ok: r.data.ok };
}

/* -------------------------------------------------------------------------- */
/* La clave                                                                    */
/* -------------------------------------------------------------------------- */

/**
 * Pone o cambia la clave (backend/internal/auth). La actual va vacía cuando
 * Go lo permite: la cuenta no tiene clave, o se entró con un link hace menos
 * de media hora (el «olvidé mi clave»). Cierra las otras sesiones.
 */
export async function cambiarClave(_previo: EstadoAccion, formData: FormData): Promise<EstadoAccion> {
  const actual = String(formData.get("actual") ?? "");
  const nueva = String(formData.get("nueva") ?? "");
  if (nueva.length < 8) return { error: "La contraseña necesita 8 caracteres o más: elegí una más larga." };
  if (nueva !== String(formData.get("repetida") ?? "")) return { error: "Las dos contraseñas no coinciden: escribí la misma en los dos campos." };
  try {
    const r = await (await api()).PUT("/api/v1/sesion/clave", { body: { nueva, ...(actual ? { actual } : {}) } });
    if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos guardar la contraseña.") };
  } catch {
    return { error: "No pudimos guardar la contraseña. Probá en un rato." };
  }
  revalidatePath("/mi-cuenta/datos");
  return { ok: "Listo, ya podés entrar con tu correo y esta contraseña." };
}

/* -------------------------------------------------------------------------- */
/* Personas con acceso (casos del portal y el reparto, 6)                      */
/* -------------------------------------------------------------------------- */

/*
 * Go decide todo: solo el titular invita, cambia permisos o saca gente, y
 * el link de la invitación va solo al correo de la persona (el titular nunca
 * lo ve). Acá se arma el pedido y se devuelve el mensaje.
 */

export interface EstadoInvitacion {
  error?: string;
  errores?: Record<string, string>;
  ok?: string;
  /** El nombre y el celular de la invitada, para avisarle por WhatsApp. */
  invitada?: { nombre: string; telefono: string | null; correo: string };
  /** Lo que escribió, para no perderlo si algo no anduvo. */
  valores?: { nombre: string; correo: string; telefono: string };
}

const permisosDelFormulario = (formData: FormData) => ({
  precios: formData.get("precios") === "on" || formData.get("pedidos") === "on",
  pedidos: formData.get("pedidos") === "on",
  cuenta: formData.get("cuenta") === "on" || formData.get("pagar") === "on",
  pagar: formData.get("pagar") === "on",
});

export async function invitarPersona(_previo: EstadoInvitacion, formData: FormData): Promise<EstadoInvitacion> {
  const nombre = String(formData.get("nombre") ?? "").trim().slice(0, 200);
  const correo = String(formData.get("correo") ?? "").trim().slice(0, 200);
  const telefono = String(formData.get("telefono") ?? "").trim().slice(0, 60);
  let r;
  try {
    r = await (await api()).POST("/api/v1/cuenta/personas", {
      body: { nombre, correo, telefono: telefono || undefined, permisos: permisosDelFormulario(formData) },
    });
  } catch {
    return { error: "No pudimos mandar la invitación. Probá en un rato.", valores: { nombre, correo, telefono } };
  }
  if (!r.data) {
    const p = r.error as Problema | undefined;
    return {
      error: mensajeDe(p, "No pudimos mandar la invitación. Probá de nuevo."),
      errores: p?.errores,
      valores: { nombre, correo, telefono },
    };
  }
  revalidatePath("/mi-cuenta/personas");
  return {
    ok: `Listo. Le mandamos un correo a ${r.data.correo}: queda sumada cuando acepte la invitación.`,
    invitada: { nombre: r.data.nombre, telefono: r.data.telefono ?? null, correo: r.data.correo },
  };
}

export async function cambiarPermisos(
  persona: string,
  permisos: { precios: boolean; pedidos: boolean; cuenta: boolean; pagar: boolean },
): Promise<{ ok?: string; error?: string; permisos?: typeof permisos }> {
  const r = await (await api()).PUT("/api/v1/cuenta/personas/{id}", {
    params: { path: { id: persona.slice(0, 64) } },
    body: permisos,
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos guardar el cambio. Probá de nuevo.") };
  revalidatePath("/mi-cuenta/personas");
  return { ok: "Guardado.", permisos: r.data };
}

export async function sacarAcceso(persona: string): Promise<{ ok?: string; error?: string }> {
  const r = await (await api()).DELETE("/api/v1/cuenta/personas/{id}", { params: { path: { id: persona.slice(0, 64) } } });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No pudimos sacarle el acceso. Probá de nuevo.") };
  revalidatePath("/mi-cuenta/personas");
  return { ok: r.data.ok };
}

/** Cambia la cuenta que ve la sesión (quien está en más de una). */
export async function elegirCuenta(formData: FormData): Promise<void> {
  const id = String(formData.get("cuenta") ?? "").slice(0, 64);
  if (id) await (await api()).POST("/api/v1/cuenta/cuentas/{id}", { params: { path: { id } } });
  revalidatePath("/", "layout");
  redirect("/mi-cuenta");
}
