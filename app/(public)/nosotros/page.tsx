import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { ArrowRight, MapPin } from "lucide-react";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { migasJsonLd, metadatosDePagina } from "@/lib/seo";
import { ALCANCE_MOLDAVA } from "@/lib/empresa";
import { paginaNosotros } from "@/lib/dal/contenido";
import { VistaDeBloques } from "@/components/bloques/vista";
import { MarcasPartners } from "@/components/sitio/marcas-partners";
import { ResenasDelNegocio } from "@/components/home/resenas";
import { resenasDelNegocio, resumenDelNegocio } from "@/lib/google/resenas";
import type { Bloque } from "@/lib/bloques/bloques";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import galponBanda from "@/lib/sitio/galpon-banda.webp";
import { textos } from "@/lib/sitio/textos";
import { ConSaltos } from "@/components/sitio/con-saltos";
import { horarioParaLeer } from "@/lib/formato";

/**
 * Quiénes somos.
 *
 * **Se edita desde el panel** (17/12/2026, la clienta: «que pueda editar toda
 * la sección de nosotros, las fotos y todo»): el encabezado, el relato por
 * bloques con sus fotos y las marcas salen de Tienda y contenido › Nosotros.
 * Arrancó con el texto de mjbj.ar/quienes-somos. Sin números ni «Lo que
 * hacemos» (notas de la clienta, 17/12/2026). Las sucursales salen de su
 * propia tabla y Moldava tiene su bloque. Lo que no es de esa pantalla —el
 * bloque de Moldava, «Dónde estamos» y la metadata— se edita en Textos y fotos
 * del sitio › Nosotros.
 */

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    ...metadatosDePagina({
      titulo: tx.t("nosotros.metadata.titulo"),
      descripcion: tx.t("nosotros.metadata.descripcion.parrafo"),
      ruta: "/nosotros",
      foto: tx.t("nosotros.compartir.imagen"),
    }),
    keywords: ["maderera juan b justo historia", "moldava molduras", "empresa madera mar del plata", "maderera familiar mar del plata"],
  };
}

export default async function NosotrosPage() {
  const [pagina, sucursales, resenas, resumenResenas, tx] = await Promise.all([
    paginaNosotros(),
    listarSucursalesPublicas(),
    resenasDelNegocio(),
    resumenDelNegocio(),
    textos(),
  ]);
  const bloques = pagina.bloques as Bloque[];
  const fotoMoldava = tx.imagen("nosotros.moldava.imagen");

  return (
    <div className="min-h-screen bg-sitio-fondo">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: "Inicio", ruta: "/" },
          { nombre: tx.t("nosotros.metadata.titulo"), ruta: "/nosotros" },
        ])}
      />

      <EncabezadoPublico foto={pagina.fotoUrl ?? galponBanda} titulo={pagina.titulo} bajada={pagina.bajada || undefined} sinAnio />

      {bloques.length > 0 && (
        <section className="contenedor py-14 sm:py-16">
          <div className="mx-auto max-w-[720px]">
            <VistaDeBloques bloques={bloques} titulo="la maderera" />
          </div>
        </section>
      )}

      {/* Las reseñas, con el mayor protagonismo posible (notas de la clienta,
          17/12/2026): también acá, justo después de la historia. */}
      <ResenasDelNegocio resenas={resenas} resumen={resumenResenas} />

      <MarcasPartners marcas={pagina.partners} />

      <section className="contenedor py-16">
        <h2 className="text-[32px] font-bold tracking-[-0.03em]">{tx.t("nosotros.donde.titulo")}</h2>
        <div className="mt-7 grid gap-5 lg:grid-cols-2">
          {sucursales.map((s) => (
            <article key={s.slug} className="flex flex-col gap-5 rounded-2xl superficie p-5 sm:flex-row">
              {s.foto && (
                <Image
                  src={s.foto.ruta}
                  alt={s.nombre}
                  width={s.foto.ancho}
                  height={s.foto.alto}
                  className="h-40 w-full shrink-0 rounded-xl object-cover sm:h-auto sm:w-44"
                />
              )}
              <div className="flex min-w-0 flex-1 flex-col">
                <h3 className="text-[24px] font-bold tracking-[-0.02em]">{s.nombre}</h3>
                <p className="mt-1 text-base text-texto-2">{s.direccion}</p>
                {s.horario && <p className="text-base text-texto-2">{horarioParaLeer(s.horario)}</p>}
                {s.destacados && (
                  <ul className="mt-3 flex flex-wrap gap-1.5">
                    {s.destacados.split("\n").map((d) => (
                      <li key={d} className="rounded-full bg-naranja-claro px-3 py-1 text-sm font-medium text-acento-sobre-claro">
                        {d}
                      </li>
                    ))}
                  </ul>
                )}
                <div className="mt-auto flex flex-wrap gap-2 pt-4">
                  {s.mapUrl && (
                    <a
                      href={s.mapUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea px-4 font-semibold transition-colors hover:bg-sitio-alt"
                    >
                      <MapPin className="h-4 w-4" />
                      {tx.t("nosotros.donde.como-llegar")}
                    </a>
                  )}
                  {s.whatsapp && (
                    <BotonWhatsapp enlace={`https://wa.me/${s.whatsapp}`} className="px-4">
                      {tx.t("nosotros.donde.whatsapp")}
                    </BotonWhatsapp>
                  )}
                </div>
              </div>
            </article>
          ))}
        </div>
      </section>

      <section className="bg-oscuro-marca py-16 text-white">
        <div className="contenedor grid items-center gap-10 lg:grid-cols-[1.2fr_1fr]">
          <div>
            <span className="rounded-full bg-accion px-3 py-1 text-[12px] font-bold uppercase tracking-[0.08em]">
              {tx.t("nosotros.moldava.etiqueta")}
            </span>
            <h2 className="mt-4 text-[48px] font-extrabold leading-none tracking-[-0.035em]">{tx.t("nosotros.moldava.titulo")}</h2>
            <p className="mt-4 max-w-[520px] text-lg text-white/75">
              <ConSaltos texto={tx.con("nosotros.moldava.texto.parrafo", { alcance: ALCANCE_MOLDAVA })} />
            </p>
            <Link
              href={tx.t("nosotros.moldava.enlace")}
              className="mt-6 inline-flex h-12 items-center gap-2 rounded-[10px] bg-accion px-5 font-semibold transition-colors hover:bg-accion-hover"
            >
              {tx.t("nosotros.moldava.boton")}
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
          <div className="relative h-72 overflow-hidden rounded-2xl lg:h-80">
            <Image
              src={fotoMoldava}
              alt={tx.t("nosotros.moldava.alt")}
              fill
              placeholder={typeof fotoMoldava === "string" ? "empty" : "blur"}
              sizes="(min-width: 1024px) 40vw, 100vw"
              className="object-cover"
            />
          </div>
        </div>
      </section>

    </div>
  );
}
