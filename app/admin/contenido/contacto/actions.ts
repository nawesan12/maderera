"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import { CAMPOS } from "@/lib/sitio/editables";
import { aWaId } from "@/lib/whatsapp/numeros";

/*
 * Teléfonos y horarios (casos de la dueña, 4): un solo formulario para lo que
 * antes estaba en dos pantallas —el WhatsApp del sitio en Tienda y contenido,
 * y cada sucursal en Textos y fotos—. Guarda en los mismos lugares de
 * siempre: el ajuste `whatsapp_principal` y las claves `sucursal.<slug>.*`,
 * que leen el encabezado, el pie, el botón flotante, Contacto, Sucursales, el
 * bot, los presupuestos y los correos.
 */

export interface CambiosDeContacto {
  /** El WhatsApp del sitio (y de Casa Central), como se dicta. */
  whatsapp?: string;
  /** Por clave `sucursal.<slug>.<campo>`, el valor nuevo. */
  campos: Record<string, string>;
}

export async function guardarContacto(c: CambiosDeContacto): Promise<{ error?: string; campo?: string }> {
  const cliente = await api();
  if (c.whatsapp !== undefined) {
    const r = await cliente.PUT("/api/v1/admin/contenido/ajustes/{clave}", {
      params: { path: { clave: "whatsapp_principal" } },
      body: { valor: c.whatsapp },
    });
    if (r.error) return { error: mensajeDe(r.error as Problema, "Revisá el WhatsApp."), campo: "whatsapp" };
  }
  for (const [clave, crudo] of Object.entries(c.campos)) {
    if (!/^sucursal\.[a-z0-9-]+\.(direccion|telefono|whatsapp|horario)$/.test(clave) || !CAMPOS.has(clave)) {
      return { error: "Ese dato ya no existe. Recargá la pantalla." };
    }
    let valor = crudo.trim();
    if (clave.endsWith(".whatsapp") && valor !== "") {
      const wa = aWaId(valor);
      if (!wa) return { error: "Poné el WhatsApp con la característica, por ejemplo 223 506-0817.", campo: clave };
      valor = wa;
    }
    const r = await cliente.PUT("/api/v1/admin/contenido/textos/{clave}", {
      params: { path: { clave } },
      body: { valor: valor.slice(0, 300) },
    });
    if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo guardar."), campo: clave };
  }
  updateTag(ETIQUETAS.ajustes);
  updateTag(ETIQUETAS.contenido);
  revalidatePath("/(public)", "layout");
  revalidatePath("/admin/contenido/contacto");
  return {};
}
