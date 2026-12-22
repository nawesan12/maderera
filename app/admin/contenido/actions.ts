"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";
import type { CuponDeSalida } from "@/lib/cupon-de-salida";

/*
 * Los ajustes del sitio y la moderación de reseñas. Los hace la API de Go
 * (backend/internal/contenido), que exige el rol del admin; acá queda volver
 * a armar lo que Next tiene guardado.
 */

export interface EstadoContenido {
  error?: string;
  ok?: string;
  /** Los mensajes por campo, para mostrarlos al lado de cada uno. */
  errores?: Record<string, string>;
}

function refrescar() {
  updateTag(ETIQUETAS.ajustes);
  updateTag(ETIQUETAS.contenido);
  revalidatePath("/admin/contenido");
  revalidatePath("/");
}

export async function guardarAjuste(_previo: EstadoContenido, formData: FormData): Promise<EstadoContenido> {
  const clave = String(formData.get("clave") ?? "");
  const r = await (await api()).PUT("/api/v1/admin/contenido/ajustes/{clave}", {
    params: { path: { clave } },
    body: { valor: String(formData.get("valor") ?? "") },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo guardar.") };
  refrescar();
  return { ok: "Guardado." };
}

/**
 * Prende o apaga la tienda online o la disponibilidad (migración 00093). La API
 * de Go valida el valor y lo anota en la bitácora.
 *
 * **Además de los ajustes se rearma el catálogo y todo el sitio**: con la
 * tienda apagada Go deja de mandar los precios, pero lo que Next ya tenía
 * guardado los seguiría mostrando hasta vencer.
 */
export async function cambiarInterruptor(
  clave: "tienda_activa" | "stock_visible",
  encender: boolean,
): Promise<EstadoContenido> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/ajustes/{clave}", {
    params: { path: { clave } },
    body: { valor: encender ? "si" : "no" },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo cambiar.") };
  refrescar();
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/", "layout");
  return { ok: encender ? "Listo, quedó encendido." : "Listo, quedó apagado." };
}

/**
 * El aviso «No te vayas» entero (migraciones 00520 y 00973). Go lo valida y
 * lo guarda en una transacción: o queda todo o nada, y un solo renglón en la
 * bitácora.
 */
export async function guardarCuponDeSalida(cupon: CuponDeSalida): Promise<EstadoContenido> {
  // Campo por campo: lo que manda el navegador puede traer de más.
  const body = {
    activo: cupon.activo === true,
    titulo: String(cupon.titulo ?? ""),
    texto: String(cupon.texto ?? ""),
    codigo: String(cupon.codigo ?? ""),
    porcentaje: Math.trunc(Number(cupon.porcentaje)) || 0,
    horas: Math.trunc(Number(cupon.horas)) || 0,
    mensaje: String(cupon.mensaje ?? ""),
    boton: String(cupon.boton ?? ""),
    destino: cupon.destino === "pagina" ? ("pagina" as const) : ("whatsapp" as const),
    enlace: String(cupon.enlace ?? ""),
    cerrar: String(cupon.cerrar ?? ""),
  };
  const r = await (await api()).PUT("/api/v1/admin/contenido/cupon-de-salida", { body });
  if (r.error) {
    const p = r.error as Problema;
    return { error: mensajeDe(p, "No se pudo guardar."), errores: p.errores };
  }
  refrescar();
  return { ok: body.activo ? "Guardado. El aviso está encendido." : "Guardado. El aviso está apagado." };
}

export async function moderarResena(_previo: EstadoContenido, formData: FormData): Promise<EstadoContenido> {
  const estado = String(formData.get("estado") ?? "") as "publicada" | "rechazada" | "pendiente";
  const motivo = String(formData.get("motivo") ?? "").trim();
  const r = await (await api()).POST("/api/v1/admin/contenido/resenas/{id}/moderar", {
    params: { path: { id: String(formData.get("id") ?? "") } },
    body: { estado, ...(motivo ? { motivo } : {}) },
  });
  if (!r.data) {
    return {
      error: mensajeDe(r.error as Problema, "No pudimos identificar esa reseña. Recargá la pantalla y probá de nuevo."),
    };
  }
  refrescar();
  if (r.data.slug) revalidatePath(`/catalogo/${r.data.slug}`);
  updateTag(ETIQUETAS.catalogo);
  return {
    ok:
      estado === "publicada"
        ? "Reseña publicada."
        : estado === "rechazada"
          ? "Reseña rechazada. No se muestra en el sitio."
          : "Reseña vuelta a pendiente.",
  };
}

/**
 * La foto de una categoría: su recuadro en la portada y su renglón del menú
 * Categorías. La guarda la API de Go (backend/internal/productos), que borra
 * la anterior si era una subida.
 */
export async function cambiarFotoDeCategoria(id: string, formData: FormData): Promise<EstadoContenido> {
  const archivo = formData.get("archivo");
  if (!(archivo instanceof File) || archivo.size === 0) return { error: "Elegí una imagen." };
  const cuerpo = new FormData();
  cuerpo.append("archivo", archivo);
  const r = await (await api()).PUT("/api/v1/admin/categorias/{id}/imagen", {
    params: { path: { id } },
    body: cuerpo as never,
    bodySerializer: (b: unknown) => b as FormData,
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo cambiar la foto.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/");
  revalidatePath("/admin/contenido");
  return { ok: "Foto cambiada." };
}
