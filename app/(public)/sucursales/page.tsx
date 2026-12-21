import { cierresParaAvisar, tienda } from "@/lib/dal/contenido";
import { diaDicho, horaDicha } from "@/lib/sitio/cierres";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import type { Metadata } from "next";
import Link from "next/link";
import { telefonoParaMarcar, horarioParaLeer } from "@/lib/formato";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { CalendarX2, Clock, MapPin, Navigation, Phone } from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { metadatosDePagina, migasJsonLd, sucursalJsonLd } from "@/lib/seo";
import { textos } from "@/lib/sitio/textos";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { ResenasDelNegocio } from "@/components/home/resenas";
import { resenasDelNegocio, resumenDelNegocio } from "@/lib/google/resenas";

/**
 * Las sucursales, contra la base.
 *
 * Antes era una página de cliente con las dos direcciones escritas a mano y
 * fotos de un aserradero ajeno sacadas de un banco de imágenes. El problema no
 * era el "use client": era que el teléfono del local vivía en tres lugares
 * —esta página, el carrito y el pie— y cambiarlo obligaba a publicar el sitio
 * de nuevo, con lo cual no se cambiaba.
 *
 * Ahora sale todo de `branches`, que es de donde también sale el marcado que
 * Google muestra al costado de la búsqueda. Una sola fuente: si el horario del
 * sábado cambia, cambia en los cuatro lugares a la vez.
 */

/**
 * La metadata también sale de `branches`.
 *
 * Estaba escrita a mano y ya se había desincronizado del cuerpo de la página:
 * decía "Canosa 61" cuando la dirección real es **Diagonal** Canosa 61, y
 * fijaba el horario del sábado en el texto. Google compara el texto de la
 * página con el marcado para decidir si le cree a la ficha del negocio, así
 * que dos direcciones distintas para el mismo local es exactamente lo que no
 * conviene publicar.
 */
export async function generateMetadata(): Promise<Metadata> {
  const [sucursales, tx] = await Promise.all([listarSucursalesPublicas(), textos()]);
  const detalle = sucursales
    .map((s) => `${s.nombre} en ${s.direccion}`)
    .join(" y ");

  return {
    ...metadatosDePagina({
      titulo: tx.t("sucursales.seo.titulo"),
      descripcion: sucursales.length
        ? tx.con("sucursales.seo.descripcion.parrafo", { detalle })
        : tx.t("sucursales.seo.descripcion.parrafo").replace(/:?\s*\{detalle\}\.?/, "."),
      ruta: "/sucursales",
      foto: tx.t("sucursales.compartir.imagen"),
    }),
    keywords: [
      "maderera mar del plata",
      "sucursales maderera",
      "madera mar del plata direccion",
      ...sucursales.map((s) => s.direccion.toLowerCase()),
    ],
  };
}

export default async function SucursalesPage() {
  const [sucursales, laTienda, resenas, resumenResenas, tx, cierres] = await Promise.all([
    listarSucursalesPublicas(),
    tienda(),
    resenasDelNegocio(),
    resumenDelNegocio(),
    textos(),
    // El horario especial: vacaciones y feriados cargados (00752).
    cierresParaAvisar().catch(() => []),
  ]);

  const marcado = [
    ...sucursales.map((s) =>
      sucursalJsonLd({
        slug: s.slug,
        name: s.nombre,
        address: s.direccion,
        phone: s.telefono,
        email: s.email,
        hours: s.horario,
        whatsapp: s.whatsapp,
        geo: s.geo,
        mapa: s.mapUrl,
        foto: s.foto?.ruta ?? null,
        redes: [tx.t("negocio.facebook.enlace"), tx.t("negocio.instagram.enlace")],
        negocio: tx.t("negocio.nombre"),
      }),
    ),
    migasJsonLd([
      { nombre: "Inicio", ruta: "/" },
      { nombre: "Sucursales", ruta: "/sucursales" },
    ]),
  ];

  return (
    <div className="min-h-screen">
      <DatosEstructurados datos={marcado} />

      <EncabezadoPublico
        foto={tx.imagen("sucursales.encabezado.imagen")}
        titulo={tx.t("sucursales.encabezado.titulo")}
        bajada={
          sucursales.length === 1
            ? tx.t("sucursales.encabezado.bajada-una")
            : tx.con("sucursales.encabezado.bajada", { cantidad: sucursales.length })
        }
      />

      {/* Una lista y no una tarjeta grande por local (hallazgo 35): lo que se
          viene a buscar es la dirección, el horario y cómo comunicarse, y
          con más sucursales la página no se vuelve un scroll de fotos. Las
          filas salen de `branches`: una sucursal activa nueva aparece sola. */}
      {/* Abajo, lugar para el botón flotante de WhatsApp: tapaba «Cómo llegar»
          de la última sucursal en el teléfono. */}
      <div className="contenedor space-y-10 pt-10 pb-24 md:py-14">
        <ul className="superficie divide-y divide-linea-suave overflow-hidden rounded-2xl">
          {sucursales.map((sucursal) => {
            const comoLlegar =
              sucursal.mapUrl ??
              `https://maps.google.com/?q=${encodeURIComponent(sucursal.direccion)}`;
            const boton = "h-11 w-full rounded-[10px] px-4 text-[15px] md:w-auto";
            // Si falta el teléfono o el WhatsApp, el que queda va a lo ancho.
            const unoSolo = !sucursal.telefono || !sucursal.whatsapp;

            return (
              <li
                key={sucursal.id}
                id={sucursal.slug}
                className="grid scroll-mt-24 gap-4 p-5 md:grid-cols-[minmax(0,1fr)_auto] md:items-center md:gap-8 md:px-7 md:py-6"
              >
                <div className="min-w-0 space-y-1.5">
                  <h2 className="text-xl font-bold tracking-[-0.01em]">
                    <Link href={`/sucursales/${sucursal.slug}`} className="hover:text-acento-texto">
                      {sucursal.nombre}
                    </Link>
                  </h2>
                  {sucursal.direccion && (
                    <p className="flex items-start gap-2 text-[15px] text-texto-2">
                      <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" aria-hidden="true" />
                      <span className="sr-only">Dirección: </span>
                      {sucursal.direccion}
                    </p>
                  )}
                  {sucursal.horario && (
                    <p className="flex items-start gap-2 text-[15px] text-texto-2">
                      <Clock className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" aria-hidden="true" />
                      <span className="sr-only">Horario: </span>
                      {/* «8:00‑12:00» no se parte en el guion. */}
                      {horarioParaLeer(sucursal.horario)}
                    </p>
                  )}
                  {cierres
                    .filter((c) => c.fase !== "pasado" && (!c.sucursal || c.sucursal === sucursal.slug))
                    .map((c) => (
                      <p key={c.id} className="flex items-start gap-2 text-[15px] font-semibold text-[var(--estado-tinta)] estado-espera">
                        <CalendarX2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                        {c.cierraA
                          ? rellenar(tx.t("avisos.cierre.sucursales-reducido"), {
                              dias: (c.desde === c.hasta ? diaDicho(c.desde) : `${diaDicho(c.desde)} al ${diaDicho(c.hasta)}`).replace(/^./, (l) => l.toUpperCase()),
                              hora: horaDicha(c.cierraA),
                            })
                          : rellenar(tx.t("avisos.cierre.sucursales"), { desde: diaDicho(c.desde), hasta: diaDicho(c.hasta) })}
                        {c.motivo ? ` (${c.motivo.replace(/^por (el |la )?/, "")})` : ""}
                      </p>
                    ))}
                </div>

                {/* Anclas con estilo de botón: un <button> adentro de un <a>
                    es HTML inválido, y acá lo que se hace es navegar. En el
                    teléfono, «Cómo llegar» —lo que más se busca ahí— arriba
                    y a lo ancho, y Llamar y WhatsApp abajo, de a dos: en tres
                    columnas quedaba «Có…». */}
                <div className="grid grid-cols-2 gap-2 md:flex md:flex-wrap md:justify-end">
                  {sucursal.telefono && (
                    <a
                      href={`tel:${telefonoParaMarcar(sucursal.telefono)}`}
                      aria-label={`Llamar a ${sucursal.nombre}`}
                      className={buttonVariants({
                        className: `${boton} bg-accion font-semibold text-white hover:bg-accion-hover ${unoSolo ? "col-span-2" : ""}`,
                      })}
                    >
                      <Phone className="h-4 w-4" aria-hidden="true" />
                      Llamar
                    </a>
                  )}
                  {sucursal.whatsapp && (
                    <BotonWhatsapp
                      enlace={`https://wa.me/${sucursal.whatsapp.replace(/\D/g, "")}`}
                      variante="secundario"
                      className={`w-full border-verde-whatsapp/40 px-4 md:w-auto ${unoSolo ? "col-span-2" : ""}`}
                      aria-label={`WhatsApp de ${sucursal.nombre}`}
                    >
                      WhatsApp
                    </BotonWhatsapp>
                  )}
                  <a
                    href={comoLlegar}
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-label={`Cómo llegar a ${sucursal.nombre}`}
                    className={buttonVariants({
                      variant: "outline",
                      className: `${boton} order-first col-span-2 md:order-none`,
                    })}
                  >
                    <Navigation className="h-4 w-4" aria-hidden="true" />
                    {tx.t("sucursales.como-llegar")}
                  </a>
                </div>
              </li>
            );
          })}
        </ul>

        {laTienda.stockVisible && (
        <p className="text-center text-base text-muted-foreground">
          {tx.t("sucursales.stock.pregunta")}{" "}
          <Link href="/stock" className="font-medium text-acento-texto hover:underline">
            {tx.t("sucursales.stock.enlace")}
          </Link>
          .
        </p>
        )}
      </div>

      {/* Las reseñas de cada local, con sus pestañas (notas del 17/12/2026). */}
      <ResenasDelNegocio resenas={resenas} resumen={resumenResenas} fondo="fondo" />
    </div>
  );
}
