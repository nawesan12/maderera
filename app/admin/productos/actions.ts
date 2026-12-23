"use server";

import { revalidatePath, updateTag } from "next/cache";
import { redirect } from "next/navigation";
import { ETIQUETAS } from "@/lib/cache-publico";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/*
 * La ficha de producto. La valida y la guarda la API de Go
 * (backend/internal/productos): el producto, sus medidas, los precios de las
 * dos listas y el stock de las dos sucursales en una transacción, con el
 * candado del stock y un movimiento por cada cantidad que cambió. Acá queda
 * pasar el formulario y revalidar.
 */

export interface EstadoFormulario {
  error?: string;
  campo?: string;
  /** El error es la pregunta por un precio con un cero de más: se ofrece «Sí, guardar así». */
  confirmar?: boolean;
}

const texto = (formData: FormData, campo: string) => String(formData.get(campo) ?? "");

/** El formulario como lo leía parsearFormulario: todo texto, lo valida Go. */
function cuerpo(formData: FormData) {
  const variantes = formData.get("variantes");
  // La clave del alta (revisión del 23/12): el reintento sin señal devuelve
  // el producto que ya se creó. Al editar no va.
  const clave = texto(formData, "id") ? "" : texto(formData, "clave");
  return {
    ...(clave ? { clave } : {}),
    name: texto(formData, "name"),
    slug: texto(formData, "slug"),
    categoryId: texto(formData, "categoryId"),
    subcategory: texto(formData, "subcategory"),
    subcategoryId: texto(formData, "subcategoryId"),
    description: texto(formData, "description"),
    brand: texto(formData, "brand"),
    unit: texto(formData, "unit"),
    formaDeVenta: texto(formData, "formaDeVenta") || "entera",
    // Con la coma como se escribe: Go lee todos los números de la ficha en
    // un solo lugar (NumeroDelCampo).
    precioMediaPct: texto(formData, "precioMediaPct") || "62,5",
    fracciones: formData.getAll("fracciones").map(String),
    alicuotaIva: texto(formData, "alicuotaIva") || "21",
    recargoElaboracionPct: texto(formData, "recargoElaboracionPct"),
    imputacion: texto(formData, "imputacion"),
    usos: texto(formData, "usos"),
    cuidados: texto(formData, "cuidados"),
    featured: formData.get("featured") === "on",
    aPedido: formData.get("aPedido") === "on",
    active: formData.get("active") === "on",
    imagen: texto(formData, "imagen"),
    atributos: formData.getAll("atributos").map(String),
    atributoLibre: texto(formData, "atributoLibre"),
    fotos: leerFotos(formData.get("fotos")),
    // «Sí, guardar así» después de la pregunta por un cero de más (casos, 39).
    ...(formData.get("confirmarPrecios") === "1" ? { confirmarPrecios: true } : {}),
    variantes: conCodigo(variantes ? JSON.parse(String(variantes)) : [], texto(formData, "name"), clave),
  };
}

/**
 * La variante sin código sale con uno armado del nombre (casos de la dueña,
 * 6: cargando desde el teléfono, «El código tiene que tener…» frenaba el
 * alta por un dato que ella no tiene). «Tirante de pino» → «TDP-LX3K-1».
 */
function conCodigo(variantes: { sku?: string; label?: string }[], nombre: string, clave = ""): never {
  const iniciales =
    nombre
      .normalize("NFD")
      .replace(/[^\p{L}\p{N} ]/gu, "")
      .split(/\s+/)
      .filter(Boolean)
      .map((p) => p[0])
      .join("")
      .toUpperCase()
      .slice(0, 5) || "PROD";
  // Con clave, la marca sale de ella: el reintento sin señal arma el mismo
  // código, y Go lo toma por el mismo alta en vez de «otros datos».
  const marca = (clave ? clave.replace(/-/g, "") : Date.now().toString(36)).toUpperCase().slice(-4);
  // `never`: es lo que vino del formulario, con el mismo tipo que lee la API.
  // Una sola variante sin nada que la distinga se muestra «Única» (el sitio
  // no la ofrece para elegir); con atributos, Go la arma de ellos.
  const sola = variantes.length === 1;
  return variantes.map((v, i) => {
    if (!v) return v;
    const sku = String(v.sku ?? "").trim() ? v.sku : `${iniciales}-${marca}-${i + 1}`;
    const label = sola && !String(v.label ?? "").trim() ? "Única" : v.label;
    return { ...v, sku, label };
  }) as never;
}

/** Las fotos del alta: el id de cada pendiente y la posición de su variante. */
function leerFotos(crudo: FormDataEntryValue | null): { id: string; variante?: number }[] {
  if (!crudo) return [];
  try {
    const lista = JSON.parse(String(crudo)) as { id: string; variante?: number }[];
    return Array.isArray(lista) ? lista.filter((f) => typeof f?.id === "string") : [];
  } catch {
    return [];
  }
}

export async function guardarProducto(_previo: EstadoFormulario, formData: FormData): Promise<EstadoFormulario> {
  const id = texto(formData, "id");
  const cliente = await api();
  const r = id
    ? await cliente.PUT("/api/v1/admin/productos/{id}", { params: { path: { id } }, body: cuerpo(formData) })
    : await cliente.POST("/api/v1/admin/productos", { body: cuerpo(formData) });
  if (r.error) {
    const p = r.error as Problema;
    // Un precio que pasa a más del triple o a menos de un tercio: se
    // pregunta, con el campo del precio para ir a él.
    if (p.errores?.confirmar) {
      const precio = Object.keys(p.errores).find((k) => k !== "confirmar");
      return { error: p.errores.confirmar, confirmar: true, ...(precio ? { campo: precio } : {}) };
    }
    const [campo] = Object.keys(p.errores ?? {});
    return { error: mensajeDe(p, "Revisá los datos del formulario."), ...(campo ? { campo } : {}) };
  }
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
  revalidatePath("/stock");
  revalidatePath("/admin/productos");
  revalidatePath("/admin/productos/rubros");
  // Después de guardar se queda con el producto: volver a la lista obligaba a
  // buscarlo de nuevo entre miles para cargarle las fotos.
  // El número distinto en cada alta hace que la ficha vuelva a empezar vacía.
  if (formData.get("despues") === "otro") redirect(`/admin/productos/nuevo?guardado=${Date.now()}`);
  const guardado = id || (r.data as { id?: string } | undefined)?.id;
  if (!guardado) redirect("/admin/productos?guardado=1");
  // Un número distinto en cada guardado: la ficha vuelve a armarse con lo
  // que quedó en la base (las medidas nuevas ya con su id). Con el mismo
  // URL quedaba el estado viejo, y el segundo guardado recreaba la medida.
  redirect(`/admin/productos/${guardado}?guardado=${Date.now()}${id ? "" : "&pestana=fotos"}`);
}

/** Vuelve a poner una medida que se sacó de la ficha, con su precio y su stock (casos, 40). */
export async function volverAPonerMedida(id: string, variante: string): Promise<{ error?: string; ok?: string }> {
  const r = await (await api()).POST("/api/v1/admin/productos/{id}/medidas/{variante}/volver", {
    params: { path: { id, variante } },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo volver a poner.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
  revalidatePath("/admin/productos");
  return { ok: r.data?.ok };
}

export async function alternarActivo(id: string, activo: boolean) {
  await (await api()).POST("/api/v1/admin/productos/{id}/activo", { params: { path: { id } }, body: { activo } });
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
  revalidatePath("/admin/productos");
  revalidatePath("/admin/productos/rubros");
}

/** Cómo sale el producto en el sitio: se vende, se consulta u oculto. */
export type EnElSitio = "vende" | "consulta" | "oculto";

export async function cambiarEnElSitio(id: string, modo: EnElSitio): Promise<{ error?: string }> {
  const r = await (await api()).POST("/api/v1/admin/productos/{id}/en-el-sitio", {
    params: { path: { id } },
    body: { modo },
  });
  if (r.error) return { error: mensajeDe(r.error as Problema, "No se pudo cambiar.") };
  updateTag(ETIQUETAS.catalogo);
  revalidatePath("/catalogo");
  revalidatePath("/admin/productos");
  revalidatePath(`/admin/productos/${id}`);
  return {};
}
