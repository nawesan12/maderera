"use server";

import { revalidatePath, updateTag } from "next/cache";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, comoFormulario, mensajeDe, soloCampos, type Problema } from "@/lib/api/servidor";
import { fechaParaInput } from "@/lib/dal/admin/contenido";
import { diapositivaDe, type Campo, type Diapositiva } from "./diapositiva";

/*
 * El editor del carrusel de la portada. Lo guarda la API de Go
 * (backend/internal/contenido), como cualquier banner; acá queda revalidar y
 * devolver las diapositivas como quedaron.
 *
 * Son funciones que llama el editor y no acciones de formulario: la pantalla
 * cambia antes de que conteste el servidor (el orden al soltar, el texto
 * mientras se escribe) y cada respuesta trae la lista entera, que es lo que
 * el editor toma como la verdad.
 */

export interface Resultado {
  error?: string;
  /** El campo del error, para mostrarlo al lado. */
  campo?: Campo;
  /** El id de la diapositiva nueva (al crear o duplicar). */
  id?: string;
  /** Las diapositivas como quedaron en la base. */
  diapositivas?: Diapositiva[];
}

function refrescar() {
  updateTag(ETIQUETAS.contenido);
  revalidatePath("/admin/contenido", "layout");
  revalidatePath("/");
}

/** Lo que llega del navegador es texto suelto: nada de confiar en el tipo. */
function texto(v: unknown, largo = 40): string {
  return typeof v === "string" ? v.slice(0, largo) : "";
}

async function leer(): Promise<Diapositiva[]> {
  const r = await (await api()).GET("/api/v1/admin/contenido/banners");
  return (r.data ?? [])
    .filter((b) => b.ubicacion === "portada")
    .map((b) =>
      diapositivaDe({
        ...b,
        desde: fechaParaInput(b.desde ? new Date(b.desde) : null),
        hasta: fechaParaInput(b.hasta ? new Date(b.hasta) : null),
      }),
    );
}

function fallo(p: unknown, porDefecto: string): Resultado {
  const problema = p as Problema | undefined;
  const campo = Object.keys(problema?.errores ?? {})[0];
  return {
    error: mensajeDe(problema, porDefecto),
    campo: (["titulo", "imagen", "enlace", "hasta", "bajada", "etiqueta", "textoEnlace"] as const).find((c) => c === campo),
  };
}

/** Crea (sin `id`) o guarda una diapositiva entera, con sus imágenes. */
export async function guardarDiapositiva(formData: FormData): Promise<Resultado> {
  const id = texto(formData.get("id"));
  const cuerpo = soloCampos(formData, "id");
  // Es el carrusel: no hay otra ubicación posible desde acá.
  cuerpo.set("ubicacion", "portada");
  const cliente = await api();
  if (id) {
    const r = await cliente.PUT("/api/v1/admin/contenido/banners/{id}", {
      params: { path: { id } },
      body: cuerpo as never,
      ...comoFormulario,
    });
    if (r.error) return fallo(r.error, "No se pudo guardar. Probá de nuevo.");
    refrescar();
    return { id, diapositivas: await leer() };
  }
  const r = await cliente.POST("/api/v1/admin/contenido/banners", { body: cuerpo as never, ...comoFormulario });
  if (!r.data) return fallo(r.error, "No se pudo crear. Probá de nuevo.");
  refrescar();
  return { id: r.data.id, diapositivas: await leer() };
}

export async function ordenarDiapositivas(ids: string[]): Promise<Resultado> {
  const r = await (await api()).PUT("/api/v1/admin/contenido/orden-de-banners", {
    body: { ubicacion: "portada", ids: Array.isArray(ids) ? ids.slice(0, 100).map((x) => texto(x)) : [] },
  });
  if (r.error) return { ...fallo(r.error, "No se pudo guardar el orden."), diapositivas: await leer() };
  refrescar();
  return { diapositivas: await leer() };
}

export async function prenderDiapositiva(id: string, activo: boolean): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/contenido/banners/{id}/activo", {
    params: { path: { id: texto(id) } },
    body: { activo: activo === true },
  });
  if (r.error) return fallo(r.error, "Esa diapositiva ya no está.");
  refrescar();
  return { diapositivas: await leer() };
}

export async function duplicarDiapositiva(id: string): Promise<Resultado> {
  const r = await (await api()).POST("/api/v1/admin/contenido/banners/{id}/duplicar", {
    params: { path: { id: texto(id) } },
  });
  if (!r.data) return fallo(r.error, "No se pudo duplicar.");
  refrescar();
  return { id: r.data.id, diapositivas: await leer() };
}

export async function borrarDiapositiva(id: string): Promise<Resultado> {
  const r = await (await api()).DELETE("/api/v1/admin/contenido/banners/{id}", {
    params: { path: { id: texto(id) } },
  });
  if (r.error) return fallo(r.error, "Esa diapositiva ya no está.");
  refrescar();
  return { diapositivas: await leer() };
}
