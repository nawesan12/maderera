import "server-only";

import createClient from "openapi-fetch";
import { conPasoASeguir, esSesionCerrada, SESION_CERRADA, traducirMensaje, tituloDelProblema } from "@/lib/api/mensajes";
import { cookies, headers } from "next/headers";
import { connection } from "next/server";
import { unstable_rethrow } from "next/navigation";
import { cache } from "react";
import type { paths } from "./tipos";

/**
 * El cliente de la API de Go para el lado del servidor de Next (Server
 * Components y server actions). Ver docs/go/PLAN.md, «Cómo cambia Next».
 *
 * Le pasa a Go lo que Go necesita saber de quien pide: la cookie de sesión,
 * la IP (para los límites de intentos) y el navegador. Next y Go están en la
 * misma red de Docker y Go solo cree el X-Forwarded-For de una IP privada
 * (internal/plataforma), así que el que manda Next vale.
 *
 * Los tipos de cada ruta salen del contrato OpenAPI: si Go cambia una
 * respuesta, esto deja de compilar.
 */
export const API_URL = process.env.API_URL ?? "http://127.0.0.1:8080";

/**
 * Las cabeceras que Go necesita de quien pide. Se leen **antes** de armar el
 * cliente, a propósito: openapi-fetch con middlewares genera un id al azar
 * (Math.random) antes de llamarlos, y con cacheComponents eso, antes de leer
 * la petición, rompe el prerender. Leyendo primero, la página ya es dinámica.
 */
export async function cabecerasDelPedido(): Promise<Record<string, string>> {
  const h = await headers();
  /*
   * Y se espera también a la petición: leer las cabeceras deja la página en la
   * etapa «runtime», donde un Date.now() posterior —en la página o en
   * openapi-fetch— cuenta como prerender. En `next dev` cada página del panel
   * tiraba «Date.now() while prerendering» y el overlay recargaba en loop con
   * cada compilación, hasta no dejar iniciar sesión (mes 23). En producción
   * no cambia nada: estas páginas ya eran dinámicas.
   */
  await connection();
  const out: Record<string, string> = {};
  const cookie = await cookieDelPedido(h);
  if (cookie) out.cookie = cookie;
  const ip = h.get("x-forwarded-for") ?? h.get("x-real-ip");
  if (ip) out["x-forwarded-for"] = ip;
  const agente = h.get("user-agent");
  if (agente) out["user-agent"] = agente;
  return out;
}

/**
 * La cookie para mandarle a Go. Normalmente sale de cookies(), que dentro de
 * una server action ya ve lo que la acción escribió.
 *
 * **Si cookies() falla, se usa la cabecera del pedido.** Pasa en `next dev`
 * cuando un formulario se manda antes de que la página termine de cargar
 * (acción «MPA») y la acción no revalida nada, por ejemplo al devolver un
 * error de validación: Next arma la página entera todavía en la fase de la
 * acción y cookies() tira «Invariant: Received an underlying cookies object
 * that does not match». Sin esto, guardar un WhatsApp inválido en Textos del
 * sitio tiraba el panel entero (mes 23, M2S2-089).
 */
async function cookieDelPedido(h: Awaited<ReturnType<typeof headers>>): Promise<string> {
  try {
    return (await cookies()).toString();
  } catch (error) {
    // Lo que Next usa para controlar el render (el prerender que se corta,
    // una redirección) tiene que seguir de largo.
    unstable_rethrow(error);
    return h.get("cookie") ?? "";
  }
}

/**
 * Un cliente por pedido (cache de React), con las cabeceras de ese pedido.
 *
 *   const { data } = await (await api()).GET("/api/v1/sesion");
 *
 * Sin caché: es la respuesta de esta persona en este momento. En desarrollo
 * Next avisa («uncached data») en las páginas que la esperan fuera de un
 * <Suspense>: es cierto —esa navegación no es instantánea— y ya pasaba con
 * las consultas a la base, que Next no veía. Ver docs/go/progreso.md.
 */
export const api = cache(async () =>
  createClient<paths>({ baseUrl: API_URL, cache: "no-store", headers: await cabecerasDelPedido() }),
);

/**
 * El cliente **sin la sesión**, para lo que Next guarda en su caché compartida
 * (cachearPublico): la portada, el catálogo, las fichas a precio de público.
 *
 * No manda la cookie a propósito, y las rutas que dependen de la lista se
 * piden con `publico=true`: una respuesta con los precios de un profesional
 * guardada en esa caché se le serviría a cualquiera. No lee nada de la
 * petición, así que sirve también en el prerender del build.
 */
export const apiPublica = createClient<paths>({ baseUrl: API_URL, cache: "no-store" });

/**
 * Como `apiPublica` —sin la cookie, a precio de público—, pero con la IP de
 * quien mira: para lo público que **no** se cachea (la búsqueda libre del
 * catálogo), que Go frena por IP. Sin la IP, todas las visitas compartirían
 * un solo cupo. Lee la petición, así que no sirve en el prerender.
 */
export const apiPublicaDelVisitante = cache(async () => {
  const h = await headers();
  await connection();
  const out: Record<string, string> = {};
  const ip = h.get("x-forwarded-for") ?? h.get("x-real-ip");
  if (ip) out["x-forwarded-for"] = ip;
  const agente = h.get("user-agent");
  if (agente) out["user-agent"] = agente;
  return createClient<paths>({ baseUrl: API_URL, cache: "no-store", headers: out });
});

/**
 * Para lo que solo puede pedir el servidor de Next: los precios de una lista
 * dada (`lista=<id>`), sin la cookie de nadie, para guardarlos en la caché por
 * lista. Va con el secreto que comparte con la API (API_SECRETO_INTERNO); sin
 * él, Go contesta 403. Nunca se usa con datos de una persona.
 */
export const apiInterna = createClient<paths>({
  baseUrl: API_URL,
  cache: "no-store",
  headers: { Authorization: `Bearer ${process.env.API_SECRETO_INTERNO ?? ""}` },
});

/**
 * Lo que devolvió la API, o un error si no. Para las lecturas: en la API un
 * error es de verdad (la base, un bug), y una página que lo tape mostraría un
 * catálogo vacío como si lo estuviera.
 */
export function datos<T>(r: { data?: T; error?: unknown; response: Response }): T {
  if (r.data === undefined) {
    throw new Error(`La API respondió ${r.response.status} en ${new URL(r.response.url).pathname}`);
  }
  return r.data;
}

/**
 * Para mandar un formulario con archivos (multipart) como llegó a la server
 * action: openapi-fetch lo serializa como JSON si no se le dice otra cosa.
 *
 *   { body: soloCampos(formData) as never, ...comoFormulario }
 */
export const comoFormulario = { bodySerializer: (b: unknown) => b as FormData };

export { soloCampos } from "./formulario";

/** El problem+json de la API (RFC 9457), con los errores por campo. */
export interface Problema {
  title: string;
  status: number;
  detail?: string;
  errores?: Record<string, string>;
}

/** El primer mensaje para mostrar de un problema: el de un campo, o el general. */
export function mensajeDe(p: Problema | undefined, porDefecto = "Algo falló. Probá de nuevo en un momento."): string {
  if (!p) return conPasoASeguir(porDefecto);
  if (esSesionCerrada(p.status, p.detail)) return SESION_CERRADA;
  const [campo, deCampo] = p.errores ? (Object.entries(p.errores)[0] ?? []) : [];
  if (deCampo) return traducirMensaje(deCampo, campo);
  return p.detail ? traducirMensaje(p.detail) : tituloDelProblema(p.title, p.status, porDefecto);
}

/**
 * Pasa al navegador las cookies que puso Go (la de sesión, al entrar o al
 * registrarse). Solo sirve dentro de una server action o un route handler,
 * que es donde Next deja escribir cookies.
 *
 * **El valor se decodifica antes de guardarlo**: Next lo vuelve a pasar por
 * encodeURIComponent al escribirlo, y la cookie de Go ya viene codificada
 * (la firma lleva `=` como `%3D`). Sin esto quedaría `%253D` y la firma no
 * verificaría nunca.
 */
export async function copiarCookies(respuesta: Response): Promise<void> {
  const almacen = await cookies();
  for (const linea of respuesta.headers.getSetCookie()) {
    const [par, ...atributos] = linea.split(";").map((p) => p.trim());
    const igual = par.indexOf("=");
    const nombre = par.slice(0, igual);
    const valor = decodeURIComponent(par.slice(igual + 1));
    const opciones: Parameters<typeof almacen.set>[2] = { path: "/" };
    for (const a of atributos) {
      const [clave, v] = a.split("=");
      switch (clave.toLowerCase()) {
        case "max-age":
          opciones.maxAge = Number(v);
          break;
        case "httponly":
          opciones.httpOnly = true;
          break;
        case "secure":
          opciones.secure = true;
          break;
        case "samesite":
          opciones.sameSite = v.toLowerCase() as "lax" | "strict" | "none";
          break;
        case "path":
          opciones.path = v;
          break;
      }
    }
    if (opciones.maxAge !== undefined && opciones.maxAge < 0) almacen.delete(nombre);
    else almacen.set(nombre, valor, opciones);
  }
}
