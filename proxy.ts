import { NextResponse, type NextRequest } from "next/server";
import { SENAL_ESTADO } from "@/lib/senal-navegador";
import { preguntaVisible } from "@/lib/manual-indice";
import type { RolStaff } from "@/lib/roles";

/**
 * En Next.js 16 el middleware se llama Proxy.
 *
 * Acá solo se mira si existe la cookie de sesión: es un chequeo optimista para
 * evitarle a la gente sin login el viaje hasta el panel. NO valida la sesión ni
 * consulta el rol, porque el proxy corre en cada navegación —incluidas las
 * prefetch— y una consulta a la base en ese punto se paga en cada request.
 *
 * La verificación real (¿la sesión es válida?, ¿es personal de la empresa?) vive
 * en `requireStaff()` de `lib/dal/session.ts`, pegada al dato y sin atajos.
 */
export async function proxy(request: NextRequest) {
  if (request.nextUrl.pathname.startsWith("/pedido/")) return seguimiento(request);
  if (request.nextUrl.pathname === "/stock") return stockOculto(request);
  const hoja = request.nextUrl.pathname.match(/^\/(comprobante|remito)\/([0-9a-fA-F-]{36})\/?$/);
  if (hoja) return hojaAjena(request, hoja[1] as "comprobante" | "remito", hoja[2]);

  /*
   * El manifiesto del panel pasa sin sesión.
   *
   * El navegador lo pide **sin cookies** —es la regla para los manifiestos
   * salvo que el `<link>` diga lo contrario—, así que el proxy lo mandaba al
   * login y el teléfono recibía la página de ingreso en vez del JSON: «Syntax
   * error» en la consola y el panel no se podía instalar, que es justamente
   * lo que hace falta para recibir los avisos de compra. No tiene nada que
   * proteger: nombre, íconos y colores.
   */
  if (request.nextUrl.pathname.endsWith("/app.webmanifest")) {
    return NextResponse.next();
  }

  // Solo si está la cookie: si es válida lo decide Go en cada página
  // (lib/dal/session.ts). Es la de siempre, con el prefijo seguro en https.
  const sessionCookie =
    request.cookies.get("__Secure-better-auth.session_token") ??
    request.cookies.get("better-auth.session_token");

  // El sitio público no pide sesión: solo prende la señal si falta, en el
  // pedido y en la respuesta, para que el encabezado y el aviso al gremio
  // sepan quién mira desde la primera página. Sin esto, quien entraba con la
  // sesión abierta pero sin la señal veía «Ingresar» y «Estos son los precios
  // de público» en la portada, el catálogo y los eventos, hasta pasar por Mi
  // cuenta (mes simulado, M2S3-094 y M2S2-059).
  if (!esProtegida(request.nextUrl.pathname)) {
    if (!sessionCookie || request.cookies.has(SENAL_ESTADO)) return NextResponse.next();
    request.cookies.set(SENAL_ESTADO, "1");
    const salida = NextResponse.next({ request: { headers: new Headers(request.headers) } });
    prenderSenal(salida);
    return salida;
  }

  if (!sessionCookie) {
    const url = new URL("/ingresar", request.url);
    url.searchParams.set("volver", request.nextUrl.pathname);
    /*
     * Una acción de servidor con la sesión vencida (la cookie caducó con la
     * pantalla abierta). El 307 lo seguía el `fetch` de la acción hasta la
     * página de ingreso, Next no entendía el HTML y el panel mostraba «Esta
     * pantalla no cargó» al tocar el + del stock (recorrido de stock, 17/12).
     * Con `x-action-redirect` el cliente navega al ingreso, como un
     * `redirect()` dentro de la acción, y vuelve a la pantalla al entrar.
     */
    if (request.method === "POST" && request.headers.has("next-action")) {
      const salida = new NextResponse(null, {
        status: 200,
        headers: { "x-action-redirect": `${url.pathname}${url.search};replace`, "content-type": "text/plain" },
      });
      salida.cookies.delete(SENAL_ESTADO);
      return salida;
    }
    const salida = NextResponse.redirect(url);
    // Si quedó una señal prendida sin sesión detrás, se apaga acá: el sitio
    // público la usa para decidir si preguntar por el encabezado, y una señal
    // colgada es un pedido inútil en cada carga.
    salida.cookies.delete(SENAL_ESTADO);
    return salida;
  }

  // La ruta pedida, para que un layout de servidor pueda decidir con ella. Un
  // layout no la recibe: solo ve sus `params`, y `/admin/cortes/formato` y
  // `/admin/cobros` le llegan igual. El aserradero entra a lo primero y no a lo
  // segundo, y esa decisión se toma con la ruta en la mano.
  const guia = request.nextUrl.pathname.match(/^\/admin\/ayuda\/([^/]+)\/?$/);
  if (guia) {
    const fuera = await guiaAjena(request, decodeURIComponent(guia[1]));
    if (fuera) return fuera;
  }

  const cabeceras = new Headers(request.headers);
  cabeceras.set("x-ruta", request.nextUrl.pathname);

  const salida = NextResponse.next({ request: { headers: cabeceras } });

  // La señal que hace que el sitio público pregunte por el encabezado.
  //
  // La prende el login, pero acá se vuelve a prender por las sesiones que ya
  // estaban abiertas cuando esto se puso —para esas nunca hubo login que la
  // encendiera— y por si se perdió sola: la cookie de sesión dura más. Sin
  // esto, alguien con la sesión abierta veía "Ingresar" en el menú hasta
  // volver a entrar. Cuesta una cabecera; no es una decisión de acceso.
  if (!request.cookies.has(SENAL_ESTADO)) prenderSenal(salida);

  return salida;
}

const PROTEGIDAS = ["/admin", "/atencion", "/taller", "/mi-cuenta"];

function esProtegida(ruta: string): boolean {
  return PROTEGIDAS.some((p) => ruta === p || ruta.startsWith(`${p}/`));
}

function prenderSenal(salida: NextResponse) {
  salida.cookies.set(SENAL_ESTADO, "1", {
    httpOnly: false,
    sameSite: "lax",
    path: "/",
    maxAge: 60 * 60 * 24 * 60,
    secure: process.env.NODE_ENV === "production",
  });
}

/** La API de Go, como `lib/api/servidor.ts` (que no se importa acá: lee la petición con `next/headers`). */
const API_URL = process.env.API_URL ?? "http://127.0.0.1:8080";

/**
 * Con el stock oculto, /stock lleva al catálogo con un 307 de verdad. La
 * página lo hacía con `redirect()`, pero adentro del Suspense del sitio la
 * respuesta ya había salido con 200 y el esqueleto de carga: un enlace viejo
 * mostraba una página vacía hasta que el navegador saltaba. Si Go no
 * contesta, sigue de largo y decide la página.
 */
async function stockOculto(request: NextRequest): Promise<NextResponse> {
  try {
    const r = await fetch(new URL("/api/v1/contenido/ajustes", API_URL), {
      cache: "no-store",
      signal: AbortSignal.timeout(2000),
    });
    if (r.ok) {
      const ajustes = (await r.json()) as Record<string, string>;
      // Sin la clave cuenta como encendido, igual que lib/tienda.ts.
      if ("stock_visible" in ajustes && ajustes.stock_visible !== "si") {
        return NextResponse.redirect(new URL("/catalogo", request.url), 307);
      }
    }
  } catch {
    // Go no contestó: decide la página.
  }
  return NextResponse.next();
}

/**
 * El seguimiento público de un pedido, `/pedido/<número>?t=<token>`.
 *
 * Un enlace sin token o con el token mal escrito tiene que dar 404, igual que
 * un número que no existe (mes simulado, M2S1-202, M3S2-046): la página
 * decide adentro de un `<Suspense>`, con la respuesta ya empezada en 200, y
 * la diferencia entre 200 y 404 decía qué pedidos existen. La guía de Next
 * (`node_modules/next/dist/docs/01-app/02-guides/streaming.md`, «Status
 * codes») manda el 404 de una decisión del momento al Proxy.
 *
 * Le pregunta a Go lo mismo que la página, con la cookie (el dueño con
 * sesión entra sin token); si dice que no, reescribe a `/pedido/0`, el
 * número del build que no existe, que sale con su 404 y su «No encontramos
 * ese pedido». Si Go no contesta, deja pasar: la página tiene su propio
 * `notFound()`.
 */
async function seguimiento(request: NextRequest): Promise<NextResponse> {
  const numero = decodeURIComponent(request.nextUrl.pathname.slice("/pedido/".length).split("/")[0] ?? "");
  if (numero === "0") return NextResponse.next();
  const token = request.nextUrl.searchParams.get("t") ?? "";
  const url = new URL(`/api/v1/pedidos/${encodeURIComponent(numero.slice(0, 40))}/seguimiento`, API_URL);
  if (token) url.searchParams.set("t", token.slice(0, 64));
  const cabeceras: Record<string, string> = {};
  const cookie = request.headers.get("cookie");
  if (cookie) cabeceras.cookie = cookie;
  const agente = request.headers.get("user-agent");
  if (agente) cabeceras["user-agent"] = agente;
  const ip = request.headers.get("x-forwarded-for") ?? request.headers.get("x-real-ip");
  if (ip) cabeceras["x-forwarded-for"] = ip;
  try {
    const r = await fetch(url, { headers: cabeceras, cache: "no-store", signal: AbortSignal.timeout(4000) });
    if (r.status === 404 || r.status === 400) {
      return NextResponse.rewrite(new URL("/pedido/0", request.url));
    }
  } catch {
    // Go no contestó: decide la página.
  }
  return NextResponse.next();
}

/** El id del build que no existe: su hoja sale con 404 (app/(impresion)/preparando.tsx). */
const HOJA_QUE_NO_EXISTE = "00000000-0000-0000-0000-000000000000";

/**
 * El comprobante o el remito de otro cliente, o sin sesión, da un 404 de
 * verdad, como el PDF (recorrido M4-068): la hoja decide quién la ve adentro
 * de su `<Suspense>`, con la respuesta ya en 200. Le pregunta a Go lo mismo
 * que la hoja —el comprobante por su JSON, el remito por su PDF, que son los
 * que miran quién pide— y, si dice que no, reescribe al id del build, que
 * sale con su 404. Si Go no contesta, decide la hoja.
 */
async function hojaAjena(request: NextRequest, que: "comprobante" | "remito", id: string): Promise<NextResponse> {
  if (id === HOJA_QUE_NO_EXISTE) return NextResponse.next();
  const noEsta = () => NextResponse.rewrite(new URL(`/${que}/${HOJA_QUE_NO_EXISTE}`, request.url));
  const cookie = request.headers.get("cookie");
  if (!cookie) return noEsta();
  const ruta = que === "comprobante" ? `/api/v1/comprobantes/${id}` : `/api/v1/remitos/${id}/pdf`;
  try {
    const r = await fetch(new URL(ruta, API_URL), {
      method: que === "comprobante" ? "GET" : "HEAD",
      headers: { cookie },
      cache: "no-store",
      signal: AbortSignal.timeout(4000),
    });
    if ([400, 401, 403, 404].includes(r.status)) return noEsta();
  } catch {
    // Go no contestó: decide la hoja.
  }
  return NextResponse.next();
}

/**
 * La pregunta del manual que no existe o es de otro puesto da un 404 de verdad (mes 23): la
 * página decide adentro del `<Suspense>` del panel, con la respuesta ya en
 * 200, como el seguimiento de arriba. Reescribe a una dirección sin ruta,
 * que sale con su 404 (app/not-found.tsx). Sin rol (Go no contestó, o no
 * es del personal) decide la página.
 */
async function guiaAjena(request: NextRequest, slug: string): Promise<NextResponse | null> {
  if (preguntaVisible(slug, null)) return null;
  let rol: RolStaff | null = null;
  if (preguntaVisible(slug, "admin")) {
    try {
      const cabeceras: Record<string, string> = {};
      const cookie = request.headers.get("cookie");
      if (cookie) cabeceras.cookie = cookie;
      const r = await fetch(new URL("/api/v1/sesion", API_URL), {
        headers: cabeceras,
        cache: "no-store",
        signal: AbortSignal.timeout(4000),
      });
      if (!r.ok) return null;
      rol = ((await r.json()) as { rolStaff?: RolStaff | null }).rolStaff ?? null;
    } catch {
      return null;
    }
    if (rol === null || preguntaVisible(slug, rol)) return null;
  }
  return NextResponse.rewrite(new URL("/admin-ayuda-no-encontrada", request.url));
}

export const config = {
  matcher: [
    "/pedido/:path*",
    "/admin/:path*",
    "/atencion/:path*",
    "/taller/:path*",
    "/mi-cuenta/:path*",
    // Las páginas del sitio: todo menos la API, los archivos y lo de Next.
    "/((?!api/|_next/|subidas/|fichas/|og/|feeds/|.*\\.[a-zA-Z0-9]+$).*)",
  ],
};
