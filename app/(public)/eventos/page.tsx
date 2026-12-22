import type { Metadata } from "next";
import { Suspense } from "react";
import { metadatosDePagina } from "@/lib/seo";
import Link from "next/link";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import Image from "next/image";
import { CalendarDays, Images, MapPin, MessageCircle, Users } from "lucide-react";
import { eventosPasados, eventosProximos, type EventoPasado, type EventoPublico } from "@/lib/dal/profesionales";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { degradar } from "@/lib/degradar";
import { formatearMonto, hora, ZONA } from "@/lib/formato";

/*
 * Las fechas de los eventos, siempre en hora de Buenos Aires: `fechaLarga` y
 * `mesYAnioAR` leen como «un día» (en UTC) un instante que cae justo a la
 * medianoche UTC, y un evento de las 21 cae ahí (salía al día siguiente).
 */
const fechaLarga = new Intl.DateTimeFormat("es-AR", { day: "numeric", month: "long", year: "numeric", timeZone: ZONA });
const mesYAnioAR = new Intl.DateTimeFormat("es-AR", { month: "long", year: "numeric", timeZone: ZONA });
import { SelectorDeVista, VistaDeEventos } from "@/components/eventos/vista-de-eventos";
import { textos, type Textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { CALENDARIO } from "@/lib/sitio/editables/varios";
import { ConSaltos } from "@/components/sitio/con-saltos";

// Los textos fijos se editan en el panel (Textos y fotos del sitio › Eventos);
// los eventos, en su propia pantalla.
export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return metadatosDePagina({
    titulo: tx.t("eventos.metadata.titulo"),
    descripcion: tx.t("eventos.metadata.descripcion.parrafo"),
    ruta: "/eventos",
    foto: tx.t("eventos.compartir.imagen"),
  });
}

/**
 * Agenda de capacitaciones (cláusula 1.7) y, abajo, «Así fueron»: los que ya
 * pasaron, con sus fotos (pedido de la clienta, 8/12/2026: «para que la
 * gente vea la experiencia que hubo»).
 *
 * El cupo restante va a la vista de entrada: es el dato que hace que alguien
 * se anote hoy en vez de dejarlo para después. Sin próximos, la página no
 * queda vacía: los que ya pasaron pasan a ser lo principal y arriba se dice
 * que pronto hay más.
 *
 * «Lista» y «Calendario» conviven (`?vista=calendario`). La lista se arma en
 * el servidor y es también lo que se ve mientras carga el calendario.
 */
export default async function EventosPage() {
  const [proximos, todosLosPasados, tx] = await Promise.all([
    eventosProximos(),
    degradar("los eventos que ya pasaron", () => eventosPasados(), []),
    textos(),
  ]);
  // «Así fueron» es para mostrar la experiencia: un evento pasado sin una
  // sola foto no la muestra, así que espera hasta que le carguen alguna
  // (9/12/2026). Su ficha sigue abriendo por la dirección.
  const pasados = todosLosPasados.filter((e) => e.fotos > 0 || e.imagenUrl);
  const whatsapp = proximos.length === 0 ? await enlaceWhatsapp(tx.t("eventos.vacio.mensaje.parrafo")) : null;

  const lista = (
    <div className="space-y-16">
      {proximos.length > 0 ? (
        <section aria-labelledby="titulo-proximos">
          <h2 id="titulo-proximos" className="sr-only">
            Próximos
          </h2>
          <ul className="grid gap-5 md:grid-cols-2 lg:grid-cols-3">
            {proximos.map((evento, i) => (
              <li key={evento.id}>
                <TarjetaProximo tx={tx} evento={evento} arriba={i < 3} />
              </li>
            ))}
          </ul>
        </section>
      ) : (
        <SinProximos tx={tx} whatsapp={whatsapp} hayPasados={pasados.length > 0} />
      )}

      {pasados.length > 0 && <AsiFueron titulo={tx.t("eventos.asi-fueron")} pasados={pasados} principal={proximos.length === 0} />}
    </div>
  );

  const paraCalendario = [
    ...proximos.map((e) => ({ slug: e.slug, titulo: e.titulo, inicia: e.inicia.toISOString(), lugar: e.lugar, imagenUrl: e.imagenUrl, pasado: false })),
    ...pasados.map((e) => ({ slug: e.slug, titulo: e.titulo, inicia: e.inicia.toISOString(), lugar: e.lugar, imagenUrl: e.imagenUrl, pasado: true })),
  ];

  const textosDelCalendario = resolver(tx.t, CALENDARIO);

  return (
    <div className="min-h-screen bg-sitio-alt">
      <EncabezadoPublico ruta="/eventos" titulo={tx.t("eventos.encabezado.titulo")} bajada={tx.t("eventos.encabezado.bajada.parrafo")} />

      <div className="contenedor py-8 sm:py-10">
        <Suspense
          fallback={
            <>
              <SelectorDeVista calendario={false} textos={textosDelCalendario} />
              <div className="mt-8">{lista}</div>
            </>
          }
        >
          <VistaDeEventos lista={lista} eventos={paraCalendario} textos={textosDelCalendario} />
        </Suspense>
      </div>
    </div>
  );
}

/** `arriba`: de la primera fila; su foto es lo primero que se ve y no se difiere. */
function TarjetaProximo({ tx, evento, arriba = false }: { tx: Textos; evento: EventoPublico; arriba?: boolean }) {
  const lugares = evento.cupo > 0 ? evento.cupo - evento.inscriptos : null;
  const agotado = lugares !== null && lugares <= 0;
  return (
    <Link
      href={`/eventos/${evento.slug}`}
      className="flex h-full flex-col overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-md"
    >
      {evento.imagenUrl && (
        <div className="relative aspect-[16/9] bg-muted">
          <Image src={evento.imagenUrl} alt="" fill preload={arriba} sizes="(max-width: 768px) 100vw, 33vw" className="object-cover" />
        </div>
      )}

      <div className="flex flex-1 flex-col p-5">
        <p className="flex items-center gap-2 text-sm font-medium text-acento-sobre-claro">
          <CalendarDays className="h-4 w-4" aria-hidden />
          {fechaLarga.format(evento.inicia)} · {hora.format(evento.inicia)}
        </p>

        <h3 className="mt-2 text-lg font-semibold leading-snug">{evento.titulo}</h3>

        {evento.resumen && <p className="mt-1 flex-1 text-sm text-muted-foreground">{evento.resumen}</p>}

        {evento.lugar && (
          <p className="mt-3 flex items-center gap-2 text-sm text-muted-foreground">
            <MapPin className="h-4 w-4 shrink-0" aria-hidden />
            {evento.lugar}
          </p>
        )}

        <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 border-t pt-3 text-sm">
          <span className="font-medium">{evento.precio > 0 ? formatearMonto(evento.precio) : tx.t("eventos.tarjeta.sin-cargo")}</span>

          {lugares !== null && (
            <span
              className={`flex items-center gap-1.5 ${
                agotado ? "text-muted-foreground" : lugares <= 5 ? "text-acento-sobre-claro" : "text-muted-foreground"
              }`}
            >
              <Users className="h-4 w-4" aria-hidden />
              {agotado ? tx.t("eventos.tarjeta.sin-lugares") : lugares === 1
                  ? tx.t("eventos.tarjeta.un-lugar")
                  : tx.con("eventos.tarjeta.lugares", { n: lugares })}
            </span>
          )}

          {evento.soloProfesionales && (
            <span className="rounded-full bg-naranja-claro px-2 py-0.5 text-acento-sobre-claro">{tx.t("eventos.tarjeta.profesionales")}</span>
          )}
        </div>
      </div>
    </Link>
  );
}

function SinProximos({ tx, whatsapp, hayPasados }: { tx: Textos; whatsapp: string | null; hayPasados: boolean }) {
  return (
    <div className="flex flex-col items-start gap-4 rounded-2xl bg-card px-5 py-6 shadow-sm ring-1 ring-black/5 sm:flex-row sm:items-center sm:px-7 dark:ring-white/10">
      <span className="grid h-12 w-12 shrink-0 place-items-center rounded-full bg-naranja-claro text-acento-sobre-claro" aria-hidden>
        <CalendarDays className="h-6 w-6" />
      </span>
      <div className="flex-1">
        <h2 className="text-lg font-semibold">{tx.t("eventos.vacio.titulo")}</h2>
        <p className="text-muted-foreground">
          <ConSaltos texto={hayPasados ? tx.t("eventos.vacio.con-pasados") : tx.t("eventos.vacio.sin-pasados")} />
        </p>
      </div>
      {whatsapp && (
        <a
          href={whatsapp}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-11 items-center gap-2 rounded-full border px-5 text-base font-medium transition-colors hover:bg-muted"
        >
          <MessageCircle className="h-4 w-4" aria-hidden />
          {tx.t("eventos.vacio.boton")}
        </a>
      )}
    </div>
  );
}

/**
 * Los que ya pasaron: la foto manda. El más reciente va grande; los demás,
 * en una grilla pareja. Cada uno dice cuándo fue y cuántas fotos tiene.
 */
function AsiFueron({ titulo, pasados, principal }: { titulo: string; pasados: EventoPasado[]; principal: boolean }) {
  const [primero, ...resto] = pasados;
  return (
    <section aria-labelledby="titulo-asi-fueron">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-2">
        {principal ? (
          <h2 id="titulo-asi-fueron" className="text-3xl font-bold tracking-tight sm:text-4xl">
            {titulo}
          </h2>
        ) : (
          <h2 id="titulo-asi-fueron" className="text-2xl font-bold tracking-tight sm:text-3xl">
            {titulo}
          </h2>
        )}
        <p className="text-base text-muted-foreground">
          {pasados.length === 1 ? "1 jornada" : `${pasados.length} jornadas`}
        </p>
      </div>
      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <li className="sm:col-span-2 lg:col-span-3">
          <TarjetaPasado evento={primero} grande />
        </li>
        {resto.map((e) => (
          <li key={e.id}>
            <TarjetaPasado evento={e} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function TarjetaPasado({ evento, grande }: { evento: EventoPasado; grande?: boolean }) {
  return (
    <Link
      href={`/eventos/${evento.slug}`}
      className={`group relative block overflow-hidden rounded-2xl bg-brand-wood shadow-sm ${
        grande ? "aspect-[4/5] sm:aspect-[21/9]" : "aspect-[4/5] sm:aspect-[4/3]"
      }`}
    >
      {evento.imagenUrl ? (
        <Image
          src={evento.imagenUrl}
          alt=""
          fill
          sizes={grande ? "(max-width: 640px) 100vw, 1400px" : "(max-width: 640px) 100vw, (max-width: 1024px) 50vw, 33vw"}
          className="object-cover transition-transform duration-700 group-hover:scale-[1.03] motion-reduce:transition-none"
          priority={grande}
        />
      ) : (
        <CalendarDays className="absolute left-1/2 top-1/3 h-14 w-14 -translate-x-1/2 text-white/25" aria-hidden />
      )}
      <span className="absolute inset-0 bg-gradient-to-t from-black/80 via-black/25 to-transparent" aria-hidden />
      {evento.fotos > 0 && (
        <span className="absolute left-3 top-3 inline-flex items-center gap-1.5 rounded-full bg-black/50 px-3 py-1 text-sm font-medium text-white backdrop-blur-sm">
          <Images className="h-4 w-4" aria-hidden />
          {evento.fotos === 1 ? "1 foto" : `${evento.fotos} fotos`}
        </span>
      )}
      <span className={`absolute inset-x-0 bottom-0 block text-white ${grande ? "p-5 sm:p-8" : "p-5"}`}>
        <span className="block text-sm font-medium uppercase tracking-wide text-white/80 first-letter:uppercase">
          {mesYAnioAR.format(evento.inicia)}
        </span>
        <span
          className={`mt-1 block font-bold leading-tight tracking-tight ${grande ? "text-2xl sm:text-4xl" : "text-xl"}`}
        >
          {evento.titulo}
        </span>
        {grande && evento.resumen && (
          <span className="mt-2 hidden max-w-2xl text-base text-white/85 sm:block">{evento.resumen}</span>
        )}
      </span>
    </Link>
  );
}
