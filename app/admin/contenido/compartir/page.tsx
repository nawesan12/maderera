import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, ArrowRight, ExternalLink, MapPin, Phone, Clock } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { notFound } from "next/navigation";
import { degradar } from "@/lib/degradar";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { paginaDeProductosPublica } from "@/lib/dal/catalog";
import { urlSitio } from "@/lib/seo";
import { generateMetadata as metaPortada } from "@/app/(public)/page";
import { generateMetadata as metaCatalogo } from "@/app/(public)/catalogo/page";
import { generateMetadata as metaFicha } from "@/app/(public)/catalogo/[slug]/page";
import { generateMetadata as metaMoldava } from "@/app/(public)/moldava/page";
import { generateMetadata as metaCorte } from "@/app/(public)/corte/page";
import { generateMetadata as metaSucursales } from "@/app/(public)/sucursales/page";
import { generateMetadata as metaContacto } from "@/app/(public)/contacto/page";
import { generateMetadata as metaNosotros } from "@/app/(public)/nosotros/page";
import { generateMetadata as metaProfesionales } from "@/app/(public)/profesionales/page";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cómo se ve al compartir" };

interface Vista {
  nombre: string;
  ruta: string;
  titulo: string;
  descripcion: string;
  imagen: string | null;
  /** Dónde se cambia: la página y la sección de Textos y fotos del sitio. */
  editar: string;
  nota?: string;
}

/** Lo que dicen los metadatos de una página: lo mismo que leen Google y WhatsApp. */
function leer(md: Metadata, nombre: string, ruta: string, editar: string, nota?: string): Vista {
  const og = md.openGraph;
  const primera = Array.isArray(og?.images) ? og.images[0] : og?.images;
  const imagen = !primera ? null : typeof primera === "string" ? primera : primera instanceof URL ? primera.toString() : String(primera.url);
  const titulo = typeof og?.title === "string" ? og.title : typeof md.title === "string" ? md.title : nombre;
  return { nombre, ruta, titulo, descripcion: md.description ?? "", imagen, editar, nota };
}

/**
 * Cómo se ve al compartir (casos de la cuarta tanda, 61): cada página
 * principal como la muestran WhatsApp y Google —la foto, el título y la
 * descripción—, armada con los mismos metadatos que lee quien comparte. Cada
 * una lleva a donde se cambia, y abajo lo que Google lee del negocio
 * (dirección, teléfono y horario), que sale de Teléfonos y horarios.
 */
export default async function CompartirPage() {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/contenido/textos", usuario.staffRole)) notFound();

  const sinParams = { searchParams: Promise.resolve({}) };
  const [primera, sucursales] = await Promise.all([
    degradar("un producto de ejemplo", () => paginaDeProductosPublica({}, 1), null),
    degradar("las sucursales", listarSucursalesPublicas, []),
  ]);
  const producto = primera?.productos.find((p) => p.image) ?? primera?.productos[0] ?? null;
  const textos = (seccion: string, parte: string) => `/admin/contenido/textos?seccion=${seccion}&parte=${parte}`;

  const vistas = (
    await Promise.all([
      degradar("la portada", async () => leer(await metaPortada(), "Portada", "/", textos("portada", "buscadores")), null),
      degradar("el catálogo", async () => leer(await metaCatalogo(sinParams as never), "Catálogo", "/catalogo", textos("catalogo", "seo")), null),
      producto
        ? degradar("la ficha", async () =>
            leer(
              await metaFicha({ params: Promise.resolve({ slug: producto.slug }) }),
              `Un producto: ${producto.name}`,
              `/catalogo/${producto.slug}`,
              textos("ficha", "seo"),
              "Cada producto sale con su foto, su nombre y su precio.",
            ), null)
        : null,
      degradar("Moldava", async () => leer(await metaMoldava(), "Moldava", "/moldava", textos("moldava", "buscadores")), null),
      degradar("el corte", async () => leer(await metaCorte(), "Corte a medida", "/corte", textos("corte", "pagina")), null),
      degradar("las sucursales", async () => leer(await metaSucursales(), "Sucursales", "/sucursales", textos("sucursales", "listado")), null),
      degradar("contacto", async () => leer(await metaContacto(), "Contacto", "/contacto", textos("contacto", "buscadores")), null),
      degradar("nosotros", async () => leer(await metaNosotros(), "Nosotros", "/nosotros", textos("nosotros", "buscadores")), null),
      degradar("profesionales", async () => leer(await metaProfesionales(), "Profesionales", "/profesionales", textos("profesionales", "buscadores")), null),
    ])
  ).filter((v): v is Vista => v !== null);

  const dominio = new URL(urlSitio()).host;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Volver a Tienda y contenido
      </Link>

      <EncabezadoPanel titulo="Cómo se ve al compartir" resumen="En WhatsApp y en Google">
        <Link
          href={textos("negocio", "buscadores")}
          className="inline-flex h-11 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          Cambiar la foto de todo el sitio
        </Link>
      </EncabezadoPanel>

      <ul className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {vistas.map((v) => (
          <li key={v.ruta} className="tarjeta flex min-w-0 flex-col gap-4 p-4 sm:p-5" data-vista={v.ruta}>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-lg font-semibold">{v.nombre}</h2>
              <a
                href={v.ruta}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-11 items-center gap-1.5 text-base font-medium text-acento-texto hover:underline"
              >
                Ver la página
                <ExternalLink className="h-4 w-4" aria-hidden />
                <span className="sr-only">(se abre en otra pestaña)</span>
              </a>
            </div>

            {/* Como la arma WhatsApp: la foto a lo ancho, el título y la descripción. */}
            <figure className="overflow-hidden rounded-xl bg-[#d9fdd3] p-1.5 text-[#111b21] dark:bg-[#005c4b] dark:text-[#e9edef]">
              <div className="overflow-hidden rounded-lg bg-black/5 dark:bg-black/20">
                {v.imagen && (
                  // eslint-disable-next-line @next/next/no-img-element -- la tarjeta tal cual la pide WhatsApp
                  <img src={v.imagen} alt="" loading="lazy" className="aspect-[1200/630] w-full bg-white object-cover" />
                )}
                <div className="space-y-0.5 px-3 py-2">
                  <p className="line-clamp-2 text-[15px] font-semibold leading-snug">{v.titulo}</p>
                  <p className="line-clamp-2 text-sm opacity-80">{v.descripcion}</p>
                  <p className="text-sm opacity-75">{dominio}</p>
                </div>
              </div>
              <figcaption className="px-2 pb-0.5 pt-1.5 text-sm opacity-80">Así llega por WhatsApp</figcaption>
            </figure>

            {/* Como la muestra Google. */}
            <figure className="rounded-xl border border-linea bg-card p-3">
              <p className="truncate text-sm text-muted-foreground">
                {dominio}
                {v.ruta === "/" ? "" : ` › ${v.ruta.replace(/^\//, "").split("/").join(" › ")}`}
              </p>
              <p className="line-clamp-1 text-lg leading-snug text-[#1a0dab] dark:text-[#99c3ff]">{v.titulo}</p>
              <p className="line-clamp-2 text-sm text-texto-2">{v.descripcion}</p>
              <figcaption className="sr-only">Así aparece en Google</figcaption>
            </figure>

            {v.nota && <p className="text-base text-muted-foreground">{v.nota}</p>}

            <Link
              href={v.editar}
              className="mt-auto inline-flex min-h-11 items-center justify-between gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-muted"
            >
              {v.ruta.startsWith("/catalogo/") ? "Cambiar cómo se arma el título" : "Cambiar el título, la descripción y la foto"}
              <ArrowRight className="h-5 w-5 shrink-0" aria-hidden />
            </Link>
          </li>
        ))}
      </ul>

      <section className="tarjeta p-5" aria-labelledby="para-google">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="para-google" className="text-lg font-semibold">
            Lo que lee Google del negocio
          </h2>
          <Link href="/admin/contenido/contacto" className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-acento-texto hover:underline">
            Cambiar en Teléfonos y horarios
            <ArrowRight className="h-5 w-5" aria-hidden />
          </Link>
        </div>
        <ul className="mt-3 grid gap-4 sm:grid-cols-2">
          {sucursales.map((s) => (
            <li key={s.slug} className="space-y-1.5 text-base">
              <p className="font-semibold">{s.nombre}</p>
              <p className="flex items-start gap-2 text-texto-2">
                <MapPin className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
                {s.direccion}
              </p>
              {s.telefono && (
                <p className="flex items-start gap-2 text-texto-2">
                  <Phone className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
                  {s.telefono}
                </p>
              )}
              {s.horario && (
                <p className="flex items-start gap-2 text-texto-2">
                  <Clock className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
                  {s.horario}
                </p>
              )}
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
