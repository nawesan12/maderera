import { tienda } from "@/lib/dal/contenido";
import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";
import {
  Clock,
  Mail,
  MapPin,
  Navigation,
  Phone,
} from "lucide-react";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { buttonVariants } from "@/components/ui/button";
import { telefonoParaMarcar, horarioParaLeer } from "@/lib/formato";
import { metadatosDePagina, sucursalJsonLd } from "@/lib/seo";
import { SUCURSALES } from "@/lib/sucursales";
import { sucursalDelSitio, sucursalesDelSitio } from "@/lib/sitio/sucursales";
import { textos } from "@/lib/sitio/textos";
import { partes } from "@/lib/sitio/editables/rellenar";
import { MapaDiferido } from "@/components/sitio/mapa-diferido";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { ResenasDelNegocio } from "@/components/home/resenas";
import { resenasDelNegocio, resumenDelNegocio } from "@/lib/google/resenas";

/**
 * La ficha de cada sucursal.
 *
 * **Una página por local, y no solo la lista**, porque cada local tiene su
 * Perfil de Empresa en Google, con su dirección, su horario y sus reseñas, y
 * ese perfil necesita una página propia a la que apuntar como «sitio web».
 * Con una sola página para los dos, Google no tiene cómo saber cuál de los
 * dos nodos del marcado es el de cada perfil, y quien busca «maderera
 * Diagonal Canosa» cae en una página que habla primero de Juan B. Justo.
 *
 * **Todo sale de `lib/sucursales.ts`** (con lo que la clienta editó en el
 * panel: `sucursalesDelSitio`), la misma fuente que usan el pie,
 * el marcado y la página de contacto: el nombre, la dirección y el teléfono
 * (lo que en SEO local se llama NAP) tienen que ser idénticos en todos lados,
 * y en el Perfil de Empresa también. Es lo que Google compara para confiar en
 * la ficha.
 *
 * Es una página fija: no lee la sesión, y lo que pide a la API (la tienda,
 * el WhatsApp, las reseñas) sale de la caché pública.
 */

// Los slugs no se editan: son la constante, aunque el resto de la ficha sí.
export function generateStaticParams() {
  return SUCURSALES.map((s) => ({ slug: s.slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const sucursal = await sucursalDelSitio(slug);
  if (!sucursal) return { title: (await textos()).t("no-encontrada.titulo"), robots: { index: false } };

  return metadatosDePagina({
    titulo: `${sucursal.nombre}: ${sucursal.direccion}`,
    descripcion: `Maderera Juan B. Justo ${sucursal.nombre}, ${sucursal.direccion}. Horario: ${sucursal.horario}. Teléfono ${sucursal.telefono}. ${renglones(sucursal.destacados).join(", ")}.`,
    ruta: `/sucursales/${slug}`,
    imagen: {
      url: `/og/sucursal/${slug}`,
      ancho: 1200,
      alto: 630,
      alt: `Maderera Juan B. Justo — ${sucursal.nombre}`,
    },
  });
}

/** "a\nb\nc" -> ["a", "b", "c"], sin renglones vacíos. */
function renglones(texto: string): string[] {
  return texto
    .split("\n")
    .map((linea) => linea.trim())
    .filter(Boolean);
}

export default async function SucursalPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const [laTienda, resenas, resumenResenas, sucursales, tx] = await Promise.all([
    tienda(),
    resenasDelNegocio(),
    resumenDelNegocio(),
    sucursalesDelSitio(),
    textos(),
  ]);
  const sucursal = sucursales.find((s) => s.slug === slug);
  if (!sucursal) notFound();

  const otras = sucursales.filter((s) => s.slug !== slug);
  const servicios = renglones(sucursal.servicios);
  const destacados = renglones(sucursal.destacados);
  const comoLlegar =
    sucursal.mapUrl ??
    `https://maps.google.com/?q=${encodeURIComponent(sucursal.direccion)}`;
  const mapaInsertado = `https://maps.google.com/maps?q=${encodeURIComponent(
    `Maderera Juan B. Justo, ${sucursal.direccion}`,
  )}&z=16&output=embed`;

  return (
    <div className="min-h-screen bg-sitio-alt">
      <DatosEstructurados
        datos={sucursalJsonLd({
          slug: sucursal.slug,
          name: sucursal.nombre,
          address: sucursal.direccion,
          phone: sucursal.telefono,
          email: sucursal.email,
          hours: sucursal.horario,
          whatsapp: sucursal.whatsapp,
          geo: sucursal.geo,
          mapa: sucursal.mapUrl,
          foto: sucursal.foto?.ruta ?? null,
          redes: [tx.t("negocio.facebook.enlace"), tx.t("negocio.instagram.enlace")],
          negocio: tx.t("negocio.nombre"),
        })}
      />

      <EncabezadoPublico
        titulo={tx.con("sucursales.ficha.titulo", { nombre: sucursal.nombre })}
        bajada={`${sucursal.direccion}. ${destacados.join(" · ")}.`}
        migas={[{ nombre: tx.t("sucursales.encabezado.titulo"), ruta: "/sucursales" }]}
        ruta={`/sucursales/${slug}`}
      />

      <div className="contenedor grid gap-8 py-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <section
          aria-labelledby="como-encontrarnos"
          className="tarjeta space-y-6 rounded-2xl border bg-card p-6 shadow-sm lg:p-8"
        >
          <h2 id="como-encontrarnos" className="text-2xl font-bold tracking-[-0.025em]">
            {tx.t("sucursales.ficha.encontrarnos")}
          </h2>

          {/* El NAP —nombre, dirección, teléfono— con el mismo texto que el
              marcado, el pie y el Perfil de Empresa. */}
          <address className="not-italic">
            <dl className="space-y-3.5 text-[16px]">
              <div>
                <dt className="sr-only">Dirección</dt>
                <dd className="flex items-start gap-3">
                  <MapPin className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" aria-hidden />
                  <span>{sucursal.direccion}</span>
                </dd>
              </div>
              <div>
                <dt className="sr-only">Horario</dt>
                <dd className="flex items-start gap-3">
                  <Clock className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" aria-hidden />
                  <span>{horarioParaLeer(sucursal.horario)}</span>
                </dd>
              </div>
              <div>
                <dt className="sr-only">Teléfono</dt>
                <dd className="flex items-start gap-3">
                  <Phone className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" aria-hidden />
                  <span>
                    <a
                      href={`tel:${telefonoParaMarcar(sucursal.telefono)}`}
                      className="tabular hover:text-acento-texto"
                    >
                      {sucursal.telefono}
                    </a>
                  </span>
                </dd>
              </div>
              {sucursal.email && (
                <div>
                  <dt className="sr-only">Correo</dt>
                  <dd className="flex items-start gap-3">
                    <Mail className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" aria-hidden />
                    <span>
                      <a href={`mailto:${sucursal.email}`} className="hover:text-acento-texto">
                        {sucursal.email}
                      </a>
                    </span>
                  </dd>
                </div>
              )}
            </dl>
          </address>

          <div className="flex flex-wrap gap-3">
            <a
              href={`tel:${telefonoParaMarcar(sucursal.telefono)}`}
              className={buttonVariants({
                className:
                  "h-11 rounded-[10px] bg-accion px-5 text-[15px] font-semibold text-white hover:bg-accion-hover",
              })}
            >
              <Phone className="mr-2 h-4 w-4" />
              {tx.t("sucursales.ficha.llamar")}
            </a>
            <a
              href={comoLlegar}
              target="_blank"
              rel="noopener noreferrer"
              className={buttonVariants({ variant: "outline", className: "h-11 rounded-[10px] px-5 text-[15px]" })}
            >
              <Navigation className="mr-2 h-4 w-4" />
              {tx.t("sucursales.como-llegar")}
            </a>
            <BotonWhatsapp enlace={`https://wa.me/${sucursal.whatsapp.replace(/\D/g, "")}`}>
              {tx.t("sucursales.ficha.whatsapp")}
            </BotonWhatsapp>
          </div>

          {sucursal.foto && (
            <figure>
              {/* A su tamaño real: es la foto que publicaba el sitio viejo, y
                  estirarla la deja borrosa. */}
              <Image
                src={sucursal.foto.ruta}
                alt={`Frente de la sucursal ${sucursal.nombre}, ${sucursal.direccion}`}
                width={sucursal.foto.ancho}
                height={sucursal.foto.alto}
                preload
                className="rounded-xl"
              />
            </figure>
          )}
        </section>

        <div className="space-y-8">
          <section
            aria-labelledby="servicios"
            className="rounded-2xl border bg-card p-6 shadow-sm lg:p-8"
          >
            <h2 id="servicios" className="text-2xl font-bold tracking-[-0.025em]">
              {tx.t("sucursales.ficha.servicios")}
            </h2>
            <ul className="mt-4 grid gap-2.5 text-[15.5px]">
              {servicios.map((servicio) => (
                <li key={servicio} className="flex items-start gap-2.5">
                  <span
                    aria-hidden
                    className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-brand-green"
                  />
                  {servicio}
                </li>
              ))}
            </ul>
            {laTienda.stockVisible && (
            <p className="mt-5 text-[15px] text-texto-2">
              {partes(tx.t("sucursales.ficha.antes")).map((p, i) =>
                typeof p === "string" ? (
                  p
                ) : p.marcador === "stock" ? (
                  <Link key={i} href="/stock" className="font-medium text-acento-texto hover:underline">
                    {tx.t("sucursales.ficha.stock")}
                  </Link>
                ) : p.marcador === "catalogo" ? (
                  <Link key={i} href="/catalogo" className="font-medium text-acento-texto hover:underline">
                    {/* Con la tienda apagada el catálogo no muestra precios (M3S1-075). */}
                    {laTienda.activa ? tx.t("sucursales.ficha.catalogo-precios") : tx.t("sucursales.ficha.catalogo")}
                  </Link>
                ) : (
                  `{${p.marcador}}`
                ),
              )}
            </p>
            )}
          </section>

          <div className="overflow-hidden rounded-2xl border bg-card shadow-sm">
            <MapaDiferido
              src={mapaInsertado}
              titulo={`Mapa de la sucursal ${sucursal.nombre}`}
              texto={tx.t("sucursales.ficha.ver-mapa")}
            />
          </div>

          {otras.length > 0 && (
            <p className="text-[15px] text-texto-2">
              {tx.t("sucursales.ficha.tambien")}{" "}
              {otras.map((o, i) => (
                <span key={o.slug}>
                  {i > 0 && " y "}
                  <Link
                    href={`/sucursales/${o.slug}`}
                    className="font-medium text-acento-texto hover:underline"
                  >
                    {o.nombre} ({o.direccion})
                  </Link>
                </span>
              ))}
              .
            </p>
          )}
        </div>
      </div>

      {/* Arranca en la pestaña de este local si tiene las suficientes. */}
      <ResenasDelNegocio
        resenas={resenas}
        resumen={resumenResenas}
        sucursal={sucursal.slug}
        fondo="fondo"
      />
    </div>
  );
}
