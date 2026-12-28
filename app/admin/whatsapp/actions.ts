"use server";

import { revalidatePath } from "next/cache";
import { api, comoFormulario, mensajeDe, type Problema } from "@/lib/api/servidor";
import { requireBandeja } from "@/lib/dal/admin/whatsapp";
import { documentoPdf, esTipoDeDocumento } from "@/lib/whatsapp/documentos";
import { parsearImporte } from "@/lib/formato";

/**
 * Las acciones de la bandeja. Las hace la API de Go (backend/internal/whatsapp),
 * que pide el rol de la bandeja y manda todo por EnviarYRegistrar: guarda
 * primero y manda después, y un mensaje que Meta rechaza queda en la
 * conversación como «no se envió», con el motivo y para reintentar.
 *
 * Lo que queda acá es lo que todavía es de otro módulo: los PDF de los papeles
 * (tanda 12), que se arman en Next y viajan a Go en el pedido, y el alta de la
 * ficha desde una conversación (clientes, tanda 4).
 */

export interface EstadoWhatsapp {
  error?: string;
  ok?: string;
  /** Hay que usar plantilla: fuera de la ventana, o Meta lo rechazó por eso. */
  requierePlantilla?: boolean;
  /**
   * Se pasó el tope de gasto del mes: no se mandó. La pantalla ofrece
   * mandarlo igual (vuelve con `confirmarTope=si`) o contestar desde el
   * teléfono, que es gratis.
   */
  requiereConfirmacionTope?: boolean;
}

function refrescar() {
  revalidatePath("/admin/whatsapp");
  revalidatePath("/atencion");
}

/** Lo que contestó Go, como lo espera la pantalla. */
function estado(r: { data?: unknown; error?: unknown; response: Response }): EstadoWhatsapp & { conversacionId?: string } {
  if (!r.response.ok) return { error: mensajeDe(r.error as Problema | undefined) };
  const d = (r.data ?? {}) as EstadoWhatsapp & { conversacionId?: string; mensajeId?: string };
  return {
    ...(d.error ? { error: d.error } : {}),
    ...(d.ok ? { ok: d.ok } : {}),
    ...(d.requierePlantilla ? { requierePlantilla: true } : {}),
    ...(d.requiereConfirmacionTope ? { requiereConfirmacionTope: true } : {}),
    ...(d.conversacionId ? { conversacionId: d.conversacionId } : {}),
  };
}

const texto = (formData: FormData, campo: string) => String(formData.get(campo) ?? "");

/** El PDF de un papel de la plataforma, como parte de un formulario para Go. */
async function conPdf(form: FormData, doc: { tipo: string; id: string }, conDescripcion = true) {
  if (!esTipoDeDocumento(doc.tipo) || !doc.id) return null;
  const pdf = await documentoPdf({ tipo: doc.tipo, id: doc.id });
  if (!pdf) return null;
  form.append("archivo", new Blob([new Uint8Array(pdf.contenido)], { type: "application/pdf" }), pdf.nombre);
  form.append("archivoNombre", pdf.nombre);
  // La plantilla no lleva descripción (el texto ya la dice en {{documento}}):
  // el contrato de Go no la declara y el envío fallaba con «part
  // descripcion: undefined» (M2S4-027).
  if (conDescripcion) form.append("descripcion", pdf.descripcion);
  return pdf;
}

/** Contesta con texto libre (dentro de la ventana), citando un mensaje si se eligió. */
export async function responder(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const citado = texto(formData, "citado").trim();
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/responder", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { cuerpo: texto(formData, "cuerpo"), ...(citado ? { citado } : {}), confirmarTope: formData.get("confirmarTope") === "si" },
  });
  refrescar();
  return estado(r);
}

/**
 * Manda una plantilla aprobada. Si lleva un PDF en el encabezado, se arma
 * acá (los PDF siguen en Next) y viaja con el pedido.
 */
export async function enviarPlantilla(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  await requireBandeja();
  const valores: Record<string, string> = {};
  for (const [clave, valor] of formData) {
    if (clave.startsWith("v:") && typeof valor === "string") valores[clave.slice(2)] = valor;
  }
  const form = new FormData();
  form.append("plantilla", texto(formData, "plantilla"));
  form.append("idioma", texto(formData, "idioma"));
  form.append("valores", JSON.stringify(valores));
  if (formData.get("confirmarTope") === "si") form.append("confirmarTope", "si");
  const elegido = texto(formData, "documento");
  if (elegido) {
    const [tipo, id] = elegido.split(":");
    if (!(await conPdf(form, { tipo, id }, false))) return { error: "No encontramos ese documento: recargá la pantalla y elegilo de nuevo." };
  }
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/plantilla", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: form as never,
    ...comoFormulario,
  });
  refrescar();
  return estado(r);
}

/**
 * Manda un papel de la plataforma: presupuesto, factura, remito, recibo,
 * resumen de cuenta o plano de corte. Dentro de la ventana sale como
 * documento con un epígrafe; fuera, con la plantilla que lleva el PDF.
 */
export async function enviarDocumento(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  await requireBandeja();
  const tipo = texto(formData, "tipo");
  const id = texto(formData, "id");
  if (!esTipoDeDocumento(tipo)) return { error: "Elegí qué documento mandar." };
  const form = new FormData();
  form.append("tipo", tipo);
  form.append("id", id);
  form.append("epigrafe", texto(formData, "epigrafe").slice(0, 1000));
  if (formData.get("confirmarTope") === "si") form.append("confirmarTope", "si");
  await conPdf(form, { tipo, id });
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/documento", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: form as never,
    ...comoFormulario,
  });
  refrescar();
  return estado(r);
}

/**
 * Manda un papel desde su propia pantalla (el remito, el presupuesto…), al
 * teléfono de la ficha. Go abre o reutiliza la conversación de ese número.
 */
export async function enviarDocumentoAlCliente(
  _previo: EstadoWhatsapp,
  formData: FormData,
): Promise<EstadoWhatsapp & { conversacionId?: string }> {
  await requireBandeja();
  const tipo = texto(formData, "tipo");
  const id = texto(formData, "id");
  if (!esTipoDeDocumento(tipo)) return { error: "No encontramos ese documento: recargá la pantalla y elegilo de nuevo." };
  const form = new FormData();
  form.append("tipo", tipo);
  form.append("id", id);
  form.append("telefono", texto(formData, "telefono"));
  if (formData.has("epigrafe")) form.append("epigrafe", texto(formData, "epigrafe"));
  if (formData.get("confirmarTope") === "si") form.append("confirmarTope", "si");
  const pdf = await conPdf(form, { tipo, id });
  if (!pdf) return { error: "No encontramos ese documento: recargá la pantalla y elegilo de nuevo." };
  if (pdf.customerId) form.append("customerId", pdf.customerId);
  if (pdf.telefono) form.append("telefonoDelDocumento", pdf.telefono);
  if (pdf.contacto) form.append("contacto", pdf.contacto);
  const r = await (await api()).POST("/api/v1/admin/whatsapp/documento-al-cliente", { body: form as never, ...comoFormulario });
  refrescar();
  return estado(r);
}

/** Vuelve a mandar un mensaje que no salió, tal cual se había pedido. */
export async function reintentarMensaje(mensajeId: string, confirmarTope = false): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/mensajes/{id}/reintentar", {
    params: { path: { id: mensajeId || "-" } },
    body: { confirmarTope },
  });
  refrescar();
  return estado(r);
}

/** Pone (o saca) un emoji sobre un mensaje del cliente. */
export async function reaccionar(mensajeId: string, emoji: string): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/mensajes/{id}/reaccion", {
    params: { path: { id: mensajeId || "-" } },
    body: { emoji: emoji.slice(0, 64) },
  });
  refrescar();
  return estado(r);
}

/** Vuelve a intentar bajar un adjunto que no llegó. */
export async function reintentarDescarga(mensajeId: string): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/mensajes/{id}/descarga", { params: { path: { id: mensajeId || "-" } } });
  refrescar();
  return estado(r);
}

/** Asigna la conversación a alguien del equipo (o la libera). */
export async function asignarConversacion(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/asignar", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { usuarioId: texto(formData, "usuarioId") },
  });
  refrescar();
  return estado(r);
}

/** Marca la conversación como resuelta, o la reabre. */
export async function cambiarEstadoConversacion(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/estado", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { estado: texto(formData, "estado") },
  });
  refrescar();
  return estado(r);
}

/** Busca fichas para vincular una conversación sin cliente. */
export async function buscarClientesParaVincular(textoBuscado: string) {
  const r = await (await api()).GET("/api/v1/admin/whatsapp/clientes", { params: { query: { q: textoBuscado.slice(0, 200) } } });
  return r.data ?? [];
}

/** Vincula la conversación con una ficha existente. */
export async function vincularCliente(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/vincular", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { customerId: texto(formData, "customerId") || null },
  });
  refrescar();
  return estado(r);
}

/**
 * Crea la ficha del cliente desde la conversación, con el teléfono ya puesto.
 * El alta de la ficha es de clientes (sigue en TS hasta su tanda); vincularla
 * a la conversación, de Go.
 */
export async function crearFichaDesdeConversacion(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  // La ficha, el correo, el vínculo y la bitácora los hace Go
  // (backend/internal/whatsapp/ficha.go), en una transacción.
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/ficha", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: {
      nombre: String(formData.get("nombre") ?? ""),
      documento: String(formData.get("documento") ?? ""),
      rubro: (formData.get("rubro") as string | null) || undefined,
      email: (formData.get("email") as string | null) || undefined,
    },
  });
  if (!r.response.ok || r.data?.error) return estado(r);
  refrescar();
  return estado(r);
}

/**
 * Da de baja (o de alta) los avisos de un número desde el panel: cuando lo
 * pide por teléfono o en el mostrador. Go deja quién lo cargó.
 */
export async function cambiarBaja(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/baja", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { baja: formData.get("baja") === "si" },
  });
  refrescar();
  return estado(r);
}

/** Empieza una conversación con un número que todavía no escribió. */
export async function abrirConversacion(
  _previo: EstadoWhatsapp & { conversacionId?: string },
  formData: FormData,
): Promise<EstadoWhatsapp & { conversacionId?: string }> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones", {
    body: { telefono: texto(formData, "telefono").slice(0, 100) },
  });
  refrescar();
  return estado(r);
}

/**
 * Simula que un cliente escribe. Solo en modo demostración: entra por la
 * misma ingesta que el webhook (incluido el «BAJA»). Con el simulador de
 * Meta conviene usar `scripts/whatsapp-webhook.ts`, que además firma el
 * payload.
 */
export async function simularEntrante(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const r = await (await api()).POST("/api/v1/admin/whatsapp/conversaciones/{id}/simular", {
    params: { path: { id: texto(formData, "conversacionId") || "-" } },
    body: { cuerpo: texto(formData, "cuerpo") },
  });
  refrescar();
  return estado(r);
}

/**
 * «Es el comprobante del pedido PED-…»: la foto o el PDF que mandó el
 * cliente queda como transferencia en revisión del pedido, como la que sube
 * desde la página del pedido. Go decide qué pedidos se pueden elegir (los de
 * ese teléfono o esa ficha), que no se cargue dos veces y el aviso al
 * cliente; lo hace quien cobra.
 */
export async function cargarComprobante(_previo: EstadoWhatsapp, formData: FormData): Promise<EstadoWhatsapp> {
  const importe = parsearImporte(texto(formData, "importe"));
  if (!Number.isFinite(importe) || importe <= 0) return { error: "Poné el importe de la transferencia." };
  const r = await (await api()).POST("/api/v1/admin/whatsapp/mensajes/{id}/comprobante", {
    params: { path: { id: texto(formData, "mensajeId") || "-" } },
    body: {
      pedidoId: texto(formData, "pedidoId").slice(0, 64),
      importe,
      avisar: formData.get("avisar") === "si",
      mensaje: texto(formData, "mensaje").slice(0, 4096),
      confirmarTope: formData.get("confirmarTope") === "si",
    },
  });
  refrescar();
  revalidatePath("/admin/pagos");
  return estado(r);
}
