/**
 * Los links con origen (casos de la cuarta tanda, 63): `?o=instagram` al final
 * de cualquier dirección del sitio. Quien entra por ahí queda anotado como
 * «vino de Instagram» (components/sitio/contar-visita.tsx), y las consultas,
 * presupuestos y compras que haga después lo llevan.
 *
 * Sirve en el navegador y en el servidor: no lee nada.
 */

/** Los de siempre, en el orden en que se ofrecen. */
export const ORIGENES = [
  { valor: "instagram", etiqueta: "Instagram" },
  { valor: "facebook", etiqueta: "Facebook" },
  { valor: "volante", etiqueta: "Volante" },
  { valor: "whatsapp", etiqueta: "WhatsApp" },
  { valor: "google", etiqueta: "Google" },
  { valor: "mercadolibre", etiqueta: "Mercado Libre" },
] as const;

/** A dónde puede llevar el link (o cualquier dirección del sitio que se pegue). */
export const DESTINOS = [
  { ruta: "/", etiqueta: "La portada" },
  { ruta: "/catalogo", etiqueta: "El catálogo" },
  { ruta: "/moldava", etiqueta: "Moldava" },
  { ruta: "/corte", etiqueta: "Corte a medida" },
  { ruta: "/profesionales", etiqueta: "Profesionales" },
  { ruta: "/contacto", etiqueta: "Contacto" },
] as const;

/** Cómo se lee un origen en el panel. «directo» es lo que llegó sin link. */
export function etiquetaDeOrigen(origen: string | null | undefined): string {
  if (!origen || origen === "directo") return "Sin link";
  const conocido = ORIGENES.find((o) => o.valor === origen);
  if (conocido) return conocido.etiqueta;
  const texto = origen.replace(/-/g, " ");
  return texto.charAt(0).toUpperCase() + texto.slice(1);
}

/** Un origen escrito a mano («Radio Brisas») como se guarda: «radio-brisas». */
export function origenDesdeTexto(texto: string): string {
  return texto
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 30)
    .replace(/-+$/, "");
}

/**
 * El link con su origen. Acepta una ruta («/catalogo») o una dirección
 * completa del propio sitio; conserva lo que ya traía (`?cat=placas`) y
 * reemplaza un `o` anterior.
 */
export function linkConOrigen(sitio: string, destino: string, origen: string): string {
  const base = sitio.replace(/\/$/, "");
  let url: URL;
  try {
    url = new URL(destino.trim() || "/", `${base}/`);
  } catch {
    url = new URL("/", `${base}/`);
  }
  // Solo del propio sitio: un link con origen a otro dominio no se cuenta.
  if (url.origin !== new URL(base).origin) url = new URL(url.pathname + url.search, `${base}/`);
  url.searchParams.set("o", origen);
  return url.toString();
}
