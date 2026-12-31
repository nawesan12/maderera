import type { Metadata } from "next";
import { enlaceWhatsapp, numeroWhatsapp } from "@/lib/whatsapp/enlace";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, CalendarDays, CalendarPlus, Images, MapPin, MessageCircle, Users } from "lucide-react";
import { getSession } from "@/lib/dal/session";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import {
  estadoProfesional,
  eventoPorSlug,
  eventoVisible,
  slugsDeEventosVisibles,
  type EventoConDetalle,
} from "@/lib/dal/profesionales";
import { Suspense } from "react";
import { CargandoDocumento } from "@/components/sitio/cargando";
import { degradar } from "@/lib/degradar";
import { cobrosEnVivo, pagoOnlineDisponible } from "@/lib/dal/pagos";
import { formatearMonto, hora, ZONA } from "@/lib/formato";
import { Anotarse } from "./anotarse";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { eventoJsonLd, metadatosDePagina, migasJsonLd } from "@/lib/seo";
import { VistaDeBloques } from "@/components/bloques/vista";
import { Mosaico } from "@/components/bloques/mosaico";
import { fotosDelTexto } from "@/lib/bloques/bloques";
import { textos, type Textos } from "@/lib/sitio/textos";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const [evento, tx] = await Promise.all([eventoPorSlug(slug), textos()]);

  if (!evento) return { title: "Evento no encontrado" };

  const titulo = { titulo: evento.titulo };
  return metadatosDePagina({
    titulo: evento.yaPaso ? tx.con("eventos.metadata.titulo-pasado", titulo) : evento.titulo,
    descripcion:
      evento.resumen ??
      (evento.yaPaso
        ? tx.con("eventos.metadata.descripcion-pasado.parrafo", titulo)
        : tx.con("eventos.metadata.descripcion-proximo.parrafo", titulo)),
    ruta: `/eventos/${slug}`,
    // La portada: la primera foto de la galería (o la imagen de antes).
    imagen: evento.imagenUrl ?? undefined,
    // Un evento que ya pasó se indexa desde el 8/12/2026: antes era una
    // inscripción vencida («ya no se puede ir») y quedaba fuera de las
    // búsquedas; ahora son sus fotos y su crónica, contenido propio que vale
    // encontrar.
  });
}

/**
 * Ficha de un evento.
 *
 * Lo que decide si alguien se anota está todo arriba: cuándo, dónde, cuánto y
 * cuántos lugares quedan. La descripción larga va después, para quien ya se
 * convenció y quiere el detalle. Un evento que ya pasó no ofrece anotarse:
 * cuenta cómo fue, con su crónica y sus fotos.
 */
export default async function EventoPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;

  // El 404 se decide acá, con la caché, antes de que salga el esqueleto: lo
  // que se resuelve detrás del `<Suspense>` ya no puede cambiar el código.
  if (!(await eventoVisible(slug))) notFound();

  return (
    <Suspense fallback={<CargandoDocumento />}>
      <FichaDelEvento slug={slug} />
    </Suspense>
  );
}

/**
 * Unos pocos eventos se arman en el build. Con Cache Components, leer el
 * parámetro de una ruta sin esta lista es un dato por pedido, y obligaría a
 * resolver el 404 detrás de un `<Suspense>`. Sin eventos, un slug que no
 * existe: da 404 en el build y la verificación se hace igual.
 */
export async function generateStaticParams() {
  const slugs = await degradar("los eventos del build", () => slugsDeEventosVisibles(6), []);
  return (slugs.length > 0 ? slugs : ["sin-eventos"]).map((slug) => ({ slug }));
}

async function FichaDelEvento({ slug }: { slug: string }) {
  // Los textos fijos de la ficha se editan en el panel (Textos y fotos del
  // sitio › Eventos); lo del evento, en su pantalla.
  const [evento, tx] = await Promise.all([eventoPorSlug(slug), textos()]);

  // Se pudo haber pasado a borrador entre la caché y esta consulta.
  if (!evento) notFound();

  if (evento.yaPaso) {
    return (
      <FichaDeUnEventoPasado
        tx={tx}
        evento={evento}
        whatsapp={await enlaceWhatsapp(tx.con("eventos.pasado.mensaje.parrafo", { titulo: evento.titulo }))}
      />
    );
  }

  const [sesion, cliente, profesional, whatsapp] = await Promise.all([
    getSession(),
    clienteDeLaSesion(),
    estadoProfesional(),
    numeroWhatsapp(),
  ]);

  const lugares = evento.cupo > 0 ? evento.cupo - evento.inscriptos : null;
  const agotado = lugares !== null && lugares <= 0;

  return (
    <div className="min-h-screen bg-sitio-alt">
      <DatosEstructurados
        datos={[
          eventoJsonLd(evento),
          migasJsonLd([
            { nombre: "Inicio", ruta: "/" },
            { nombre: tx.t("eventos.encabezado.titulo"), ruta: "/eventos" },
            { nombre: evento.titulo, ruta: `/eventos/${evento.slug}` },
          ]),
        ]}
      />
      <div className="mx-auto px-6 max-w-5xl py-8">
        <Link
          href="/eventos"
          className="inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="h-4 w-4" />
          {tx.t("eventos.ficha.volver")}
        </Link>

        <div className="mt-6 grid gap-8 lg:grid-cols-[1fr_22rem]">
          <div>
            {evento.imagenUrl && (
              <div className="relative mb-6 aspect-[16/9] overflow-hidden rounded-xl bg-muted">
                <Image
                  src={evento.imagenUrl}
                  alt={evento.titulo}
                  fill
                  sizes="(max-width: 1024px) 100vw, 60vw"
                  className="object-cover"
                  priority
                />
              </div>
            )}

            <h1 className="text-3xl font-bold tracking-tight">
              {evento.titulo}
            </h1>

            {evento.resumen && (
              <p className="mt-2 text-lg text-muted-foreground">
                {evento.resumen}
              </p>
            )}

            <dl className="mt-6 grid gap-4 sm:grid-cols-2">
              {/* Un solo renglón con el comienzo y el fin: «Hasta» en otro
                  bloque bajaba el formulario del pliegue (M3S3-048). */}
              <Dato icono={CalendarDays} etiqueta={tx.t("eventos.ficha.cuando")} valor={cuando(evento.inicia, evento.termina)} />
              {evento.lugar && (
                <Dato icono={MapPin} etiqueta={tx.t("eventos.ficha.donde")} valor={evento.lugar} />
              )}
              {lugares !== null && (
                <Dato
                  icono={Users}
                  etiqueta={tx.t("eventos.ficha.lugares")}
                  valor={
                    agotado
                      ? tx.t("eventos.ficha.agotado")
                      : tx.con("eventos.ficha.quedan", { lugares, cupo: evento.cupo })
                  }
                />
              )}
            </dl>

            {evento.descripcion && (
              <div className="mt-8 space-y-4 whitespace-pre-line leading-relaxed">
                {evento.descripcion}
              </div>
            )}
          </div>

          <aside className="lg:sticky lg:top-24 lg:self-start">
            <Anotarse
              textos={textosDeAnotarse(tx, evento.precio)}
              titulo={evento.titulo}
              whatsapp={whatsapp}
              eventId={evento.id}
              slug={evento.slug}
              precio={evento.precio}
              agotado={agotado}
              soloProfesionales={evento.soloProfesionales}
              esProfesional={profesional.eventosProfesionales}
              conSesion={Boolean(sesion)}
              yaAnotado={
                evento.miInscripcion !== null &&
                evento.miInscripcion.estado !== "cancelada"
              }
              estadoInscripcion={evento.miInscripcion?.estado ?? null}
              nombre={cliente?.nombre ?? sesion?.name}
              email={cliente?.email ?? sesion?.email}
              telefono={cliente?.telefono}
              enVivo={await cobrosEnVivo()}
              pagoOnline={evento.precio > 0 ? await pagoOnlineDisponible() : true}
            />
            {/* El .ics lo arma Go (/api/v1/contenido/eventos/{slug}/calendario):
                abre el calendario del teléfono o de la computadora con el
                nombre, el lugar, el horario y el enlace a esta ficha. Solo
                para uno publicado: el cerrado o el cancelado no se agendan. */}
            {evento.estado === "publicado" && (
              <a
                href={`/api/v1/contenido/eventos/${encodeURIComponent(evento.slug)}/calendario`}
                download={`${evento.slug}.ics`}
                className="mt-3 inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl border bg-card text-base font-medium transition-colors hover:bg-muted"
              >
                <CalendarPlus className="h-4 w-4" aria-hidden />
                {tx.t("eventos.ficha.calendario")}
              </a>
            )}
          </aside>
        </div>
      </div>
    </div>
  );
}

/*
 * El día de un evento siempre en hora de Buenos Aires. `fechaLarga` lee como
 * «un día» (en UTC) todo instante que cae justo a la medianoche UTC, y un
 * evento que termina a las 21 cae ahí: decía «del 14 al 15 de noviembre» para
 * una tarde.
 */
/** Lo que dice el recuadro para anotarse, resuelto para el cliente. */
function textosDeAnotarse(tx: Textos, precio: number) {
  return {
    titulo: tx.t("eventos.anotarse.titulo"),
    tituloPago: tx.con("eventos.anotarse.titulo-pago", { precio: formatearMonto(precio) }),
    detalle: tx.t("eventos.anotarse.detalle"),
    detallePago: tx.t("eventos.anotarse.detalle-pago"),
    nombre: tx.t("eventos.anotarse.nombre"),
    email: tx.t("eventos.anotarse.email"),
    telefono: tx.t("eventos.anotarse.telefono"),
    boton: tx.t("eventos.anotarse.boton"),
    botonPago: tx.t("eventos.anotarse.boton-pago"),
    enviando: tx.t("eventos.anotarse.enviando"),
    enviandoPago: tx.t("eventos.anotarse.enviando-pago"),
    prueba: tx.t("eventos.anotarse.prueba"),
    porWhatsapp: tx.t("eventos.anotarse.por-whatsapp"),
    anotado: tx.t("eventos.anotarse.anotado"),
    anotadoTexto: tx.t("eventos.anotarse.anotado-texto"),
    noVoy: tx.t("eventos.anotarse.no-voy"),
    noVoyConfirmar: tx.t("eventos.anotarse.no-voy-confirmar"),
    reservado: tx.t("eventos.anotarse.reservado"),
    reservadoTexto: tx.t("eventos.anotarse.reservado-texto"),
    profesionales: tx.t("eventos.anotarse.profesionales"),
    profesionalesTexto: tx.t("eventos.anotarse.profesionales-texto"),
    profesionalesBoton: tx.t("eventos.anotarse.profesionales-boton"),
    profesionalesEntrar: tx.t("eventos.anotarse.profesionales-entrar"),
    agotado: tx.t("eventos.anotarse.agotado"),
    agotadoTexto: tx.t("eventos.anotarse.agotado-texto"),
    agotadoBoton: tx.t("eventos.anotarse.agotado-boton"),
    agotadoMensaje: tx.t("eventos.anotarse.agotado-mensaje"),
    pagoMensaje: tx.t("eventos.anotarse.pago-mensaje"),
  };
}

const diaDelEvento = new Intl.DateTimeFormat("es-AR", { day: "numeric", month: "long", year: "numeric", timeZone: ZONA });

/** «Cuándo» en un renglón: el comienzo y, si lo hay, el fin. */
function cuando(inicia: Date, termina: Date | null): string {
  const dia = (f: Date) => diaDelEvento.format(f);
  if (!termina) return `${dia(inicia)} · ${hora.format(inicia)}`;
  return dia(termina) === dia(inicia)
    ? `${dia(inicia)} · ${hora.format(inicia)} a ${hora.format(termina)}`
    : `${dia(inicia)}, ${hora.format(inicia)} al ${dia(termina)}, ${hora.format(termina)}`;
}

/**
 * La ficha de un evento que ya pasó: no ofrece anotarse, cuenta cómo fue.
 *
 * Arriba la portada a todo el ancho con el título encima; después la crónica
 * en una columna de lectura (o la descripción de siempre, si no se escribió)
 * y, al final, la galería completa en mosaico, salvo que la crónica ya haya
 * puesto todas las fotos. Cada foto se abre grande y se recorre con flechas,
 * con el teclado o deslizando.
 */
function FichaDeUnEventoPasado({ tx, evento, whatsapp }: { tx: Textos; evento: EventoConDetalle; whatsapp: string }) {
  const portada = evento.fotos[0] ?? (evento.imagenUrl ? { url: evento.imagenUrl, alt: null } : null);
  const enLaCronica = new Set(fotosDelTexto(evento.cronica));
  const galeriaAlFinal = evento.fotos.length > 0 && evento.fotos.some((f) => !enLaCronica.has(f.url));

  return (
    <article className="min-h-screen bg-sitio-alt pb-16">
      <DatosEstructurados
        datos={[
          eventoJsonLd({ ...evento, yaPaso: true, fotos: evento.fotos }),
          migasJsonLd([
            { nombre: "Inicio", ruta: "/" },
            { nombre: tx.t("eventos.encabezado.titulo"), ruta: "/eventos" },
            { nombre: evento.titulo, ruta: `/eventos/${evento.slug}` },
          ]),
        ]}
      />

      <header className={portada ? "relative isolate overflow-hidden bg-brand-gray text-white" : "bg-card"}>
        {portada && (
          <>
            <Image src={portada.url} alt={portada.alt ?? ""} fill sizes="100vw" priority className="-z-10 object-cover" />
            <span className="absolute inset-0 -z-10 bg-gradient-to-t from-black/85 via-black/40 to-black/20" aria-hidden />
          </>
        )}
        <div
          className={`mx-auto max-w-5xl px-4 sm:px-6 ${
            portada ? "flex min-h-[26rem] flex-col py-6 sm:min-h-[34rem] sm:py-8" : "py-8"
          }`}
        >
          <Link
            href="/eventos"
            className={`inline-flex h-10 w-fit items-center gap-2 rounded-full text-sm transition-colors ${
              portada ? "bg-black/30 px-4 text-white/90 backdrop-blur-sm hover:bg-black/45" : "text-muted-foreground hover:text-foreground"
            }`}
          >
            <ArrowLeft className="h-4 w-4" aria-hidden />
            {tx.t("eventos.pasado.volver")}
          </Link>
          <div className={portada ? "mt-auto pt-24" : "mt-6"}>
            <p
              className={`inline-flex rounded-full px-3 py-1 text-sm font-semibold ${
                portada ? "bg-brand-orange text-white" : "bg-naranja-claro text-acento-sobre-claro"
              }`}
            >
              {tx.t("eventos.pasado.etiqueta")}
            </p>
            <h1 className="mt-3 max-w-3xl text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-5xl">{evento.titulo}</h1>
            <p
              className={`mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-base ${
                portada ? "text-white/85" : "text-muted-foreground"
              }`}
            >
              <span className="flex items-center gap-1.5">
                <CalendarDays className="h-4 w-4 shrink-0" aria-hidden />
                {cuando(evento.inicia, evento.termina)}
              </span>
              {evento.lugar && (
                <span className="flex items-center gap-1.5">
                  <MapPin className="h-4 w-4 shrink-0" aria-hidden />
                  {evento.lugar}
                </span>
              )}
              {galeriaAlFinal && (
                <a href="#fotos" className="flex items-center gap-1.5 underline-offset-4 hover:underline">
                  <Images className="h-4 w-4 shrink-0" aria-hidden />
                  {evento.fotos.length === 1 ? "1 foto" : `${evento.fotos.length} fotos`}
                </a>
              )}
            </p>
          </div>
        </div>
      </header>

      <div className="mx-auto max-w-5xl px-4 pt-10 sm:px-6 sm:pt-14">
        {evento.resumen && (
          <p className="mx-auto max-w-[40rem] text-xl leading-relaxed text-foreground/80 sm:text-2xl">{evento.resumen}</p>
        )}

        {evento.cronica.length > 0 ? (
          <div className={evento.resumen ? "mt-10" : ""}>
            <VistaDeBloques bloques={evento.cronica} fotos={evento.fotos} titulo={evento.titulo} />
          </div>
        ) : (
          evento.descripcion && (
            <div className="mx-auto mt-8 max-w-[40rem] whitespace-pre-line text-lg leading-relaxed text-foreground/90">
              {evento.descripcion}
            </div>
          )
        )}

        {galeriaAlFinal && (
          <section id="fotos" aria-labelledby="titulo-fotos" className="mt-16 scroll-mt-24">
            <div className="mb-4 flex items-baseline justify-between gap-2">
              <h2 id="titulo-fotos" className="text-2xl font-bold tracking-tight">
                {tx.t("eventos.pasado.fotos")}
              </h2>
              <p className="text-base text-muted-foreground">{evento.fotos.length}</p>
            </div>
            <Mosaico fotos={evento.fotos} titulo={`Fotos de ${evento.titulo}`} />
          </section>
        )}

        <aside className="mx-auto mt-16 flex max-w-[40rem] flex-col items-start gap-4 rounded-2xl bg-card p-6 shadow-sm ring-1 ring-black/5 sm:flex-row sm:items-center dark:ring-white/10">
          <div className="flex-1">
            <p className="text-lg font-semibold">{tx.t("eventos.pasado.perdiste.titulo")}</p>
            <p className="text-muted-foreground">{tx.t("eventos.pasado.perdiste.texto")}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Link href="/eventos" className="boton-accion inline-flex h-11 items-center rounded-full px-5 text-base font-semibold">
              {tx.t("eventos.pasado.proximas")}
            </Link>
            <a
              href={whatsapp}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-11 items-center gap-2 rounded-full border px-5 text-base font-medium transition-colors hover:bg-muted"
            >
              <MessageCircle className="h-4 w-4" aria-hidden />
              {tx.t("eventos.pasado.escribinos")}
            </a>
          </div>
        </aside>
      </div>
    </article>
  );
}

function Dato({
  icono: Icono,
  etiqueta,
  valor,
}: {
  icono: React.ComponentType<{ className?: string }>;
  etiqueta: string;
  valor: string;
}) {
  return (
    <div className="flex items-start gap-3">
      <Icono className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" />
      <div>
        <dt className="text-sm text-muted-foreground">{etiqueta}</dt>
        <dd className="font-medium">{valor}</dd>
      </div>
    </div>
  );
}
