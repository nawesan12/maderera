import type { Metadata } from "next";
import Link from "next/link";
import { MessageCircle } from "lucide-react";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { migasJsonLd, metadatosDePagina } from "@/lib/seo";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { HORARIO_CORTES } from "@/lib/sucursales";
import { textos, type Textos } from "@/lib/sitio/textos";
import { ConNegritas, Parrafos } from "@/components/sitio/parrafos";

/**
 * Cambios y devoluciones.
 *
 * El sitio no tenía **ninguna** página legal: ni términos, ni privacidad, ni
 * política de cambios. Para una tienda que cobra online eso es un hueco, y el
 * brief además contestó la pregunta con criterio propio.
 *
 * **El texto es deliberadamente honesto sobre lo que no está decidido.** El
 * cliente escribió: *"Aceptamos sugerencias! al momento chequeamos los tiempos
 * desde que retiraron la mercadería, depende de la mercadería hay que chequear
 * si hay por lo que quiere cambiar ya que las unidades de medidas son muy
 * distintas y el stock es variable cada día. Creo que deberían comunicarse al
 * WhatsApp directo en ese caso"*.
 *
 * Así que la página dice lo que la maderera de verdad hace —se mira caso por
 * caso y se resuelve por WhatsApp— en vez de inventar un plazo fijo de treinta
 * días que después nadie va a respetar. Prometer una política que el mostrador
 * no cumple es peor que no tener ninguna.
 *
 * Cada sección se edita (y se puede apagar) en el panel: Textos y fotos del
 * sitio › Cambios y devoluciones.
 */

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return metadatosDePagina({
    titulo: tx.t("cambios.metadata.titulo"),
    descripcion: tx.t("cambios.metadata.descripcion.parrafo"),
    ruta: "/cambios-y-devoluciones",
    foto: tx.t("cambios.compartir.imagen"),
  });
}

const TEXTO = "text-[15.5px] leading-relaxed text-texto-2";

export default async function CambiosPage() {
  const tx = await textos();
  const whatsapp = await enlaceWhatsapp(tx.t("cambios.cierre.mensaje.parrafo"));
  const noSeCambia = [tx.t("cambios.s2.item1.parrafo"), tx.t("cambios.s2.item2.parrafo")].filter((i) => i.trim());

  return (
    <div className="min-h-screen">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: "Inicio", ruta: "/" },
          { nombre: tx.t("cambios.encabezado.titulo"), ruta: "/cambios-y-devoluciones" },
        ])}
      />

      <EncabezadoPublico
        titulo={tx.t("cambios.encabezado.titulo")}
        bajada={tx.t("cambios.encabezado.bajada.parrafo")}
      />

      <div className="contenedor max-w-3xl space-y-8 py-12">
        <Seccion tx={tx} n={1} />

        {tx.muestra("cambios.s2.mostrar") && (
          <section className="space-y-3">
            <h2 className="text-xl font-bold">{tx.t("cambios.s2.titulo")}</h2>
            <ul className={`space-y-2 ${TEXTO}`}>
              {noSeCambia.map((item, i) => (
                <li key={i} className="flex gap-2.5">
                  <span aria-hidden className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-acento-texto" />
                  <span>
                    <ConNegritas texto={item} />
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}

        <Seccion tx={tx} n={3} />
        <Seccion tx={tx} n={4} />

        <section className="rounded-[14px] border border-linea bg-chip p-7 text-center">
          <h2 className="text-lg font-bold">{tx.t("cambios.cierre.titulo")}</h2>
          <Parrafos
            className="mx-auto mt-2 max-w-xl text-[15px] leading-relaxed text-texto-2"
            texto={tx.con("cambios.cierre.texto.parrafo", { horario: HORARIO_CORTES.toLowerCase() })}
          />
          <div className="mt-5 flex flex-wrap justify-center gap-3">
            <a
              href={whatsapp}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-11 items-center gap-2 rounded-[10px] bg-accion px-5 font-semibold text-white transition-colors hover:bg-accion-hover"
            >
              <MessageCircle className="h-4 w-4" />
              {tx.t("cambios.cierre.whatsapp")}
            </a>
            <Link
              href={tx.t("cambios.cierre.otras.enlace")}
              className="inline-flex h-11 items-center rounded-[10px] border border-linea bg-card px-5 font-semibold transition-colors hover:bg-muted"
            >
              {tx.t("cambios.cierre.otras")}
            </Link>
          </div>
        </section>
      </div>
    </div>
  );
}

/**
 * Una sección de texto: título y párrafos, o nada si está apagada. Las claves
 * van enteras (y no armadas con `n`) para que la prueba de lib/sitio/editables
 * las encuentre.
 */
function Seccion({ tx, n }: { tx: Textos; n: 1 | 3 | 4 }) {
  const claves = {
    1: { mostrar: tx.muestra("cambios.s1.mostrar"), titulo: tx.t("cambios.s1.titulo"), texto: tx.t("cambios.s1.texto.parrafo") },
    3: { mostrar: tx.muestra("cambios.s3.mostrar"), titulo: tx.t("cambios.s3.titulo"), texto: tx.t("cambios.s3.texto.parrafo") },
    4: { mostrar: tx.muestra("cambios.s4.mostrar"), titulo: tx.t("cambios.s4.titulo"), texto: tx.t("cambios.s4.texto.parrafo") },
  }[n];
  if (!claves.mostrar) return null;
  return (
    <section className="space-y-3">
      <h2 className="text-xl font-bold">{claves.titulo}</h2>
      <Parrafos className={TEXTO} texto={claves.texto} />
    </section>
  );
}
