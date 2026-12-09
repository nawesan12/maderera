"use client";

import Image from "next/image";
import { useState } from "react";
import { Expand } from "lucide-react";
import { Lightbox, type FotoGrande } from "./lightbox";

/**
 * Fotos en mosaico que abren la vista grande.
 *
 * El ritmo lo dan las proporciones: cada cinco fotos, la primera ocupa dos
 * columnas y dos filas. Con pocas fotos se arma distinto para que no quede un
 * hueco (una sola va entera; dos, lado a lado). Las fotos de más abajo se
 * cargan cuando se acercan a la pantalla (`loading="lazy"` de next/image).
 */
export function Mosaico({
  fotos,
  titulo,
  maximo,
}: {
  fotos: FotoGrande[];
  /** Para el lector de pantalla: «Fotos de …». */
  titulo: string;
  /** Muestra hasta tantas y una tarjeta «+N» que abre el resto. */
  maximo?: number;
}) {
  const [abierta, setAbierta] = useState<number | null>(null);
  if (fotos.length === 0) return null;

  const visibles = maximo && fotos.length > maximo ? fotos.slice(0, maximo) : fotos;
  const resto = fotos.length - visibles.length;
  const n = visibles.length;

  const grilla =
    n === 1
      ? "grid-cols-1"
      : n === 2
        ? "grid-cols-2"
        : n === 3
          ? "grid-cols-2 sm:grid-cols-3"
          : "grid-cols-2 sm:grid-cols-4";

  // De cuatro en adelante: cada cinco fotos, la primera va grande (dos por
  // dos), una vez a la izquierda y otra a la derecha. Solo en los grupos
  // completos, y las últimas se estiran a lo ancho lo justo para que la
  // grilla cierre sin huecos (en la computadora, de a cuatro; en el
  // teléfono, de a dos).
  const grupos = Math.floor(n / 5);
  const esGrande = (i: number) => i % 5 === 0 && Math.floor(i / 5) < grupos;
  const chicas = visibles.map((_, i) => i).filter((i) => !esGrande(i));
  const faltanEnCompu = (4 - ((n + 3 * grupos) % 4)) % 4;
  const anchasEnCompu = new Set(chicas.slice(chicas.length - faltanEnCompu));
  const anchaEnTelefono = (n + grupos) % 2 === 1 ? chicas[chicas.length - 1] : -1;

  function clase(i: number) {
    if (n === 1) return "aspect-[16/10]";
    if (n === 2) return "aspect-[4/5] sm:aspect-[4/3]";
    if (n === 3) return i === 0 ? "col-span-2 aspect-[16/10] sm:col-span-1 sm:aspect-[3/4]" : "aspect-square sm:aspect-[3/4]";
    if (esGrande(i)) {
      const derecha = Math.floor(i / 5) % 2 === 1 ? "sm:col-start-3" : "";
      return `col-span-2 aspect-[4/3] sm:row-span-2 sm:aspect-square ${derecha}`;
    }
    const telefono = i === anchaEnTelefono ? "col-span-2 aspect-[2/1]" : "aspect-square";
    const compu = anchasEnCompu.has(i) ? "sm:col-span-2 sm:aspect-[2/1]" : "sm:col-span-1 sm:aspect-square";
    return `${telefono} ${compu}`;
  }

  return (
    <>
      <ul className={`grid grid-flow-row-dense gap-1.5 sm:gap-2 ${grilla}`} aria-label={titulo}>
        {visibles.map((foto, i) => {
          const ultimaConResto = resto > 0 && i === n - 1;
          return (
            <li key={`${foto.url}-${i}`} className={`relative ${clase(i)}`}>
              <button
                type="button"
                onClick={() => setAbierta(i)}
                className="group absolute inset-0 overflow-hidden rounded-lg bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-orange"
                aria-label={
                  ultimaConResto
                    ? `Ver las ${fotos.length} fotos`
                    : `Ver más grande${foto.alt ? `: ${foto.alt}` : ` la foto ${i + 1}`}`
                }
              >
                <Image
                  src={foto.url}
                  alt=""
                  fill
                  sizes={n === 1 ? "(max-width: 768px) 100vw, 768px" : "(max-width: 640px) 50vw, 25vw"}
                  className="object-cover transition-transform duration-500 group-hover:scale-[1.03] motion-reduce:transition-none"
                />
                {ultimaConResto ? (
                  <span className="absolute inset-0 grid place-items-center bg-black/55 text-2xl font-semibold text-white">
                    +{resto + 1}
                  </span>
                ) : (
                  <span className="absolute bottom-2 right-2 grid h-8 w-8 place-items-center rounded-full bg-black/45 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100">
                    <Expand className="h-4 w-4" aria-hidden />
                  </span>
                )}
              </button>
            </li>
          );
        })}
      </ul>
      {abierta !== null && <Lightbox fotos={fotos} inicial={abierta} alCerrar={() => setAbierta(null)} />}
    </>
  );
}

/** Una foto sola que abre la vista grande (el bloque «foto»). */
export function FotoAmpliable({
  foto,
  sizes,
  className,
}: {
  foto: FotoGrande;
  sizes: string;
  className?: string;
}) {
  const [abierta, setAbierta] = useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setAbierta(true)}
        className={`group relative block w-full overflow-hidden bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-orange ${className ?? ""}`}
        aria-label={`Ver más grande${foto.alt ? `: ${foto.alt}` : ""}`}
      >
        <Image src={foto.url} alt={foto.alt ?? ""} fill sizes={sizes} className="object-cover" />
      </button>
      {abierta && <Lightbox fotos={[foto]} inicial={0} alCerrar={() => setAbierta(false)} />}
    </>
  );
}
