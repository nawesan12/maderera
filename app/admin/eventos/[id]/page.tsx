import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ExternalLink } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { EtiquetaEstado } from "@/components/admin/etiqueta-estado";
import { cronicaDe, eventoAdmin, fotosDe } from "@/lib/dal/admin/eventos";
import { fechaLarga, fechaHora } from "@/lib/formato";
import type { Bloque } from "@/lib/bloques/bloques";
import { GaleriaDelEvento } from "./galeria";
import { CronicaDelEvento } from "./cronica";

export const metadata: Metadata = { title: "Fotos y crónica del evento" };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Las fotos y la crónica de un evento (pedido de la clienta, 8/12/2026: «que
 * los eventos que ya pasaron se muestren igual, para que la gente vea la
 * experiencia que hubo»).
 *
 * Dos partes, en el orden en que se trabaja: primero se sueltan todas las
 * fotos, después se cuenta cómo fue usándolas. Sirve también para un evento
 * próximo (la portada es su foto en /eventos), pero la crónica solo se ve en
 * el sitio cuando el evento ya pasó.
 */
export default async function FotosYCronicaPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!UUID.test(id)) notFound();
  const evento = await eventoAdmin(id);
  if (!evento) notFound();
  const [fotos, cronica] = await Promise.all([fotosDe(id), cronicaDe(id)]);
  const enElSitio = evento.estado === "publicado" || evento.estado === "cerrado";

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/admin/eventos"
          className="inline-flex h-10 items-center gap-2 text-base text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="h-4 w-4" aria-hidden />
          Eventos
        </Link>
        <EncabezadoPanel titulo={evento.titulo} resumen={`${fechaLarga.format(evento.inicia)}${evento.lugar ? ` · ${evento.lugar}` : ""}`}>
          <EtiquetaEstado estado={evento.estado} />
          {enElSitio && (
            <Link
              href={`/eventos/${evento.slug}`}
              target="_blank"
              className="inline-flex h-10 items-center gap-2 rounded-lg border px-3 text-base font-medium transition-colors hover:bg-muted"
            >
              <ExternalLink className="h-4 w-4" aria-hidden />
              Ver en el sitio
            </Link>
          )}
        </EncabezadoPanel>
      </div>

      <section aria-labelledby="titulo-fotos" className="tarjeta p-4 sm:p-6">
        <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="titulo-fotos" className="text-xl font-semibold">
            Fotos
          </h2>
          <p className="tabular text-base text-muted-foreground">
            {fotos.length === 0 ? "Sin fotos" : fotos.length === 1 ? "1 foto" : `${fotos.length} fotos`}
          </p>
        </div>
        <GaleriaDelEvento eventId={id} fotos={fotos} />
      </section>

      <section aria-labelledby="titulo-cronica" className="tarjeta p-4 sm:p-6">
        <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="titulo-cronica" className="text-xl font-semibold">
            Cómo fue
          </h2>
          {cronica.actualizada && (
            <p className="text-base text-muted-foreground">Publicada el {fechaHora.format(cronica.actualizada)}</p>
          )}
        </div>
        {evento.proximo && (
          <p className="mb-3 rounded-lg bg-naranja-claro px-3 py-2 text-base text-acento-sobre-claro">
            Se ve en el sitio cuando el evento ya pasó.
          </p>
        )}
        <CronicaDelEvento
          eventId={id}
          titulo={evento.titulo}
          inicial={cronica.borrador as Bloque[]}
          fotos={fotos.map((f) => ({ url: f.url, alt: f.alt }))}
          sinPublicar={cronica.sinPublicar}
        />
      </section>
    </div>
  );
}
