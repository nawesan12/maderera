import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import {
  enlaceSeguro,
  esExterno,
  idDeYoutube,
  partirMarcas,
  type Bloque,
  type FotoDisponible,
} from "@/lib/bloques/bloques";
import { FotoAmpliable, Mosaico } from "./mosaico";

/**
 * Un texto armado por bloques, como se lee en el sitio.
 *
 * Genérico: no sabe de eventos. Recibe los bloques y las fotos que puede
 * usar (para la descripción que lee el lector de pantalla). Nada llega como
 * HTML: el párrafo se arma con sus tres marcas como elementos de React, así
 * que un «<script>» escrito se ve como texto.
 *
 * La lectura manda: una columna de unos 65 caracteres, cuerpo de 18 px con
 * interlineado amplio, y las fotos «a todo el ancho» se escapan de la columna
 * para que respiren. El ritmo entre bloques lo dan los márgenes de cada tipo,
 * no un espacio parejo: un título se separa más de lo de arriba que de lo de
 * abajo.
 */
export function VistaDeBloques({
  bloques,
  fotos = [],
  titulo = "el texto",
}: {
  bloques: Bloque[];
  fotos?: FotoDisponible[];
  /** Para nombrar las galerías: «Fotos de {titulo}». */
  titulo?: string;
}) {
  const alt = new Map(fotos.map((f) => [f.url, f.alt]));
  return (
    <div className="lectura text-[1.0625rem] leading-[1.75] text-foreground/90 sm:text-lg">
      {bloques.map((b) => (
        <BloqueVisto key={b.id} b={b} alt={alt} titulo={titulo} />
      ))}
    </div>
  );
}

function BloqueVisto({
  b,
  alt,
  titulo,
}: {
  b: Bloque;
  alt: Map<string, string | null>;
  titulo: string;
}) {
  const columna = "mx-auto max-w-[40rem]";
  switch (b.tipo) {
    case "titulo":
      if (!b.texto?.trim()) return null;
      return b.nivel === 3 ? (
        <h3 className={`${columna} mt-10 text-xl font-semibold leading-snug tracking-tight text-foreground first:mt-0`}>
          {b.texto}
        </h3>
      ) : (
        <h2 className={`${columna} mt-14 text-2xl font-bold leading-tight tracking-tight text-foreground first:mt-0 sm:text-[1.75rem]`}>
          {b.texto}
        </h2>
      );
    case "parrafo":
      if (!b.texto?.trim()) return null;
      return (
        <p className={`${columna} mt-5 whitespace-pre-line first:mt-0`}>
          <Marcas texto={b.texto} />
        </p>
      );
    case "cita":
      if (!b.texto?.trim()) return null;
      return (
        <figure className={`${columna} my-12 border-l-4 border-brand-orange pl-6 sm:pl-8`}>
          <blockquote className="text-2xl font-semibold leading-snug tracking-tight text-acento-sobre-claro sm:text-[1.75rem]">
            {b.texto}
          </blockquote>
          {b.autor && <figcaption className="mt-3 text-base text-muted-foreground">— {b.autor}</figcaption>}
        </figure>
      );
    case "foto": {
      if (!b.url) return null;
      const foto = { url: b.url, alt: b.alt || alt.get(b.url) || null };
      const completo = b.ancho === "completo";
      return (
        <figure className={completo ? "my-12 -mx-4 sm:mx-0" : `${columna} my-10`}>
          <FotoAmpliable
            foto={foto}
            sizes={completo ? "(max-width: 1024px) 100vw, 1024px" : "(max-width: 768px) 100vw, 640px"}
            className={`${completo ? "aspect-[16/9] sm:rounded-xl" : "aspect-[3/2] rounded-lg"}`}
          />
          {b.epigrafe && (
            <figcaption className={`mt-3 text-sm leading-snug text-muted-foreground ${completo ? "mx-auto max-w-[40rem] px-4 sm:px-0" : ""}`}>
              {b.epigrafe}
            </figcaption>
          )}
        </figure>
      );
    }
    case "galeria": {
      const lista = (b.fotos ?? []).map((url) => ({ url, alt: alt.get(url) ?? null }));
      if (lista.length === 0) return null;
      return (
        <div className="my-12">
          <Mosaico fotos={lista} titulo={`Fotos de ${titulo}`} />
        </div>
      );
    }
    case "boton": {
      const enlace = enlaceSeguro(b.enlace);
      if (!enlace || !b.texto?.trim()) return null;
      const clase =
        "inline-flex min-h-12 items-center gap-2 rounded-full bg-brand-orange px-6 text-base font-semibold text-white shadow-sm transition-colors hover:bg-brand-orange-dark focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-orange";
      return (
        <p className={`${columna} my-10`}>
          {esExterno(enlace) ? (
            <a href={enlace} target="_blank" rel="noopener noreferrer" className={clase}>
              {b.texto}
              <ArrowUpRight className="h-4 w-4" aria-hidden />
              <span className="sr-only">(se abre en otra pestaña)</span>
            </a>
          ) : (
            <Link href={enlace} className={clase}>
              {b.texto}
            </Link>
          )}
        </p>
      );
    }
    case "separador":
      return (
        <div className={`${columna} my-12 flex justify-center gap-3 text-brand-orange`} role="separator" aria-hidden>
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
        </div>
      );
    case "video": {
      const id = idDeYoutube(b.youtube ?? "");
      if (!id) return null;
      return (
        <div className={`${columna} my-10`}>
          <div className="relative aspect-video overflow-hidden rounded-xl bg-black">
            <iframe
              src={`https://www.youtube-nocookie.com/embed/${id}?rel=0`}
              title="Video de YouTube"
              loading="lazy"
              allow="accelerometer; clipboard-write; encrypted-media; gyroscope; picture-in-picture; web-share"
              allowFullScreen
              referrerPolicy="strict-origin-when-cross-origin"
              className="absolute inset-0 h-full w-full"
            />
          </div>
        </div>
      );
    }
  }
}

/** Un párrafo con sus marcas: negrita, cursiva y enlaces. */
export function Marcas({ texto }: { texto: string }) {
  return (
    <>
      {partirMarcas(texto).map((t, i) => {
        let nodo: React.ReactNode = t.texto;
        if (t.cursiva) nodo = <em>{nodo}</em>;
        if (t.negrita) nodo = <strong className="font-semibold text-foreground">{nodo}</strong>;
        if (t.enlace) {
          const clase =
            "font-medium text-acento-sobre-claro underline decoration-brand-orange/40 underline-offset-4 transition-colors hover:decoration-brand-orange";
          nodo = esExterno(t.enlace) ? (
            <a href={t.enlace} target="_blank" rel="noopener noreferrer" className={clase}>
              {nodo}
            </a>
          ) : (
            <Link href={t.enlace} className={clase}>
              {nodo}
            </Link>
          );
        }
        return <span key={i}>{nodo}</span>;
      })}
    </>
  );
}
