import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight, ChevronDown, MessageCircle } from "lucide-react";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { Parrafos } from "@/components/sitio/parrafos";
import { metadatosDePagina } from "@/lib/seo";
import { textos } from "@/lib/sitio/textos";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { preguntasFrecuentes } from "@/lib/dal/agente-meta";
import { preguntasJsonLd } from "@/lib/meta/informacion";

/**
 * Las preguntas frecuentes, con los datos de hoy (1/1/2027).
 *
 * La pidió el agente de IA de Meta que contesta el WhatsApp de la maderera:
 * aprende del sitio, y lo que más le preguntan —horarios, medios de pago,
 * envíos, si se vende media placa, cuánto sale el corte— estaba repartido en
 * seis páginas o solo en el asistente. Acá está junto y en texto, que es lo
 * que lee un robot, y con el marcado `FAQPage`.
 *
 * Las respuestas salen del sistema (`lib/dal/agente-meta.ts`): el horario de
 * las sucursales, las zonas de envío, las promociones y las tarifas del corte
 * son los que están cargados, no un texto que alguien tenga que acordarse de
 * cambiar. Cada pregunta se edita y se apaga en Textos y fotos del sitio.
 */

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return metadatosDePagina({
    titulo: tx.t("informacion.metadata.titulo"),
    descripcion: tx.t("informacion.metadata.descripcion.parrafo"),
    ruta: "/preguntas-frecuentes",
    foto: tx.t("informacion.compartir.imagen"),
  });
}

export default async function PreguntasFrecuentesPage() {
  const [tx, { grupos }] = await Promise.all([textos(), preguntasFrecuentes()]);
  const whatsapp = await enlaceWhatsapp(tx.t("informacion.cierre.mensaje.parrafo"));

  return (
    <div className="min-h-screen">
      <DatosEstructurados datos={preguntasJsonLd(grupos)} />
      <EncabezadoPublico
        titulo={tx.t("informacion.encabezado.titulo")}
        bajada={tx.t("informacion.encabezado.bajada.parrafo")}
        ruta="/preguntas-frecuentes"
      />

      <div className="contenedor py-10 sm:py-14">
        <div className="mx-auto max-w-5xl">
        {/* Los temas, para saltar: en el teléfono se desliza de costado
            dentro de la barra, sin mover la página. */}
        <nav aria-label="Temas" className="-mx-4 mb-10 overflow-x-auto px-4 sm:mx-0 sm:px-0">
          <ul className="flex gap-2 sm:flex-wrap">
            {grupos.map((g) => (
              <li key={g.id} className="shrink-0">
                <a
                  href={`#${g.id}`}
                  className="inline-flex min-h-11 items-center rounded-full bg-chip px-4 text-base font-semibold text-texto-2 transition-colors hover:bg-muted hover:text-foreground"
                >
                  {g.titulo}
                </a>
              </li>
            ))}
          </ul>
        </nav>

        <div className="space-y-12">
          {grupos.map((g) => (
            <section key={g.id} id={g.id} aria-labelledby={`t-${g.id}`} className="scroll-mt-28 lg:grid lg:grid-cols-[15rem_1fr] lg:gap-10">
              <h2 id={`t-${g.id}`} className="mb-4 text-2xl font-bold tracking-[-0.025em] lg:sticky lg:top-28 lg:mb-0 lg:self-start">
                {g.titulo}
              </h2>
              <div className="divide-y divide-linea rounded-2xl superficie">
                {g.preguntas.map((p) => (
                  <details key={p.id} id={p.id} className="group scroll-mt-28 px-5 py-4 sm:px-6">
                    <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-4 text-lg font-semibold [&::-webkit-details-marker]:hidden">
                      {p.pregunta}
                      <ChevronDown className="h-5 w-5 shrink-0 text-texto-3 transition-transform group-open:rotate-180" aria-hidden="true" />
                    </summary>
                    <div className="mt-2 space-y-3 pb-1">
                      <Parrafos className="text-base leading-relaxed text-texto-2" texto={p.respuesta} />
                      {p.boton && (
                        <Link
                          href={p.boton.href}
                          className="inline-flex min-h-11 items-center gap-1.5 font-semibold text-acento-texto underline-offset-4 hover:underline"
                        >
                          {p.boton.texto}
                          <ArrowRight className="h-4 w-4" aria-hidden="true" />
                        </Link>
                      )}
                    </div>
                  </details>
                ))}
              </div>
            </section>
          ))}
        </div>

        <section className="mt-14 flex flex-col items-start gap-4 rounded-2xl bg-chip p-7 sm:flex-row sm:items-center sm:justify-between">
          <h2 className="text-xl font-bold">{tx.t("informacion.cierre.titulo")}</h2>
          <a
            href={whatsapp}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-12 items-center gap-2 rounded-[10px] bg-accion px-5 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
          >
            <MessageCircle className="h-5 w-5" aria-hidden="true" />
            {tx.t("informacion.cierre.whatsapp")}
          </a>
        </section>
        </div>
      </div>
    </div>
  );
}
