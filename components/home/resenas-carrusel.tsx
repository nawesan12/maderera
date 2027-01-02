"use client";

import { useCallback, useEffect, useId, useRef, useState, useSyncExternalStore } from "react";
import { ArrowLeft, ArrowRight, ExternalLink, PenLine, Star } from "lucide-react";
import { deLaSucursal, haceCuanto, promedioEnTexto, type ClaveDePestana, type Pestana } from "@/lib/sitio/resenas";

/**
 * La parte que se mueve del bloque de reseñas: las pestañas por sucursal, el
 * carrusel, el «Leer más» y el «hace cuánto». Lo demás —qué reseñas y en qué
 * orden— lo arma el servidor (components/home/resenas.tsx).
 */

export interface ResenaParaMostrar {
  id: string;
  autor: string;
  estrellas: number;
  texto: string;
  /** «marzo de 2026»: lo que va en el HTML hasta que el navegador dice «hace 2 meses». */
  fechaFija: string;
  fechaIso: string;
  fotoUrl: string | null;
  sucursal: string | null;
  nombreSucursal: string | null;
  deGoogle: boolean;
}

/** Los textos fijos del bloque, editables en el panel; llegan del servidor. */
export interface TextosDeResenas {
  /** La pestaña de todas las sucursales juntas. */
  todas: string;
  dejar: string;
  verEnGoogle: string;
  leerMas: string;
  leerMenos: string;
}

/** Desde cuántas letras el texto se corta con «Leer más». */
const LARGO_CORTO = 220;

export function CarruselDeResenas({
  titulo,
  textos,
  pestanas,
  inicial,
  resenas,
}: {
  titulo: string;
  textos: TextosDeResenas;
  pestanas: Pestana[];
  inicial: ClaveDePestana;
  resenas: ResenaParaMostrar[];
}) {
  const [activa, setActiva] = useState<ClaveDePestana>(inicial);
  const pestana = pestanas.find((p) => p.clave === activa) ?? pestanas[0]!;
  const visibles = activa === "todas" ? resenas : resenas.filter((r) => r.sucursal === activa);
  const pista = useRef<HTMLUListElement>(null);
  const [bordes, setBordes] = useState({ inicio: true, fin: false });
  const idPanel = useId();

  const medir = useCallback(() => {
    const el = pista.current;
    if (!el) return;
    setBordes({
      inicio: el.scrollLeft <= 4,
      fin: el.scrollLeft + el.clientWidth >= el.scrollWidth - 4,
    });
  }, []);

  useEffect(() => {
    pista.current?.scrollTo({ left: 0 });
    medir();
  }, [activa, medir]);

  useEffect(() => {
    window.addEventListener("resize", medir);
    return () => window.removeEventListener("resize", medir);
  }, [medir]);

  function mover(direccion: 1 | -1) {
    const el = pista.current;
    if (!el) return;
    const tarjeta = el.querySelector("li");
    const paso = tarjeta ? tarjeta.getBoundingClientRect().width + 20 : el.clientWidth * 0.8;
    const reducido = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollBy({ left: direccion * paso, behavior: reducido ? "auto" : "smooth" });
  }

  // En «todas» con dos locales, un enlace por local para dejar la reseña.
  const otrosLugares =
    activa === "todas" && !pestana.dejarResena
      ? pestanas.filter((p) => p.clave !== "todas" && p.dejarResena)
      : [];

  return (
    <div className="contenedor grid gap-10 lg:grid-cols-[minmax(300px,380px)_minmax(0,1fr)] lg:gap-14">
      <div className="min-w-0">
        <h2 id="resenas-titulo" className="text-[30px] font-bold leading-tight tracking-[-0.03em] sm:text-[34px]">
          {titulo}
        </h2>

        <div className="mt-6 flex items-end gap-4" aria-live="polite">
          <span className="text-[76px] font-extrabold leading-[0.8] tracking-[-0.05em] [font-variant-numeric:tabular-nums] sm:text-[92px]">
            {promedioEnTexto(pestana.promedio)}
          </span>
          <span className="pb-1">
            <Estrellas valor={pestana.promedio} tamano="h-6 w-6" />
            <span className="mt-1.5 block text-[15px] text-texto-2">
              {pestana.cuantas} {pestana.cuantas === 1 ? "reseña" : "reseñas"}
              {activa !== "todas" && ` ${deLaSucursal(pestana.clave, pestana.nombre)}`}
            </span>
          </span>
        </div>

        {/* Las pestañas como marcador: cada local con su promedio, uno
            debajo del otro. En fila, tres fichas no entraban en la columna
            y quedaban en dos renglones. */}
        {pestanas.length > 1 && (
          <div
            role="tablist"
            aria-label="Reseñas por sucursal"
            aria-orientation="vertical"
            className="mt-8 divide-y divide-linea-suave overflow-hidden rounded-2xl superficie"
          >
            {pestanas.map((p) => {
              const elegida = p.clave === activa;
              return (
                <button
                  key={p.clave}
                  type="button"
                  role="tab"
                  aria-selected={elegida}
                  aria-controls={idPanel}
                  onClick={() => setActiva(p.clave)}
                  className={`relative flex min-h-[52px] w-full items-center gap-3 px-4 text-left transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accion ${
                    elegida ? "bg-naranja-tenue" : "hover:bg-hundida"
                  }`}
                >
                  <span
                    aria-hidden
                    className={`absolute inset-y-2 left-0 w-1 rounded-r-full ${elegida ? "bg-accion" : "bg-transparent"}`}
                  />
                  <span className={`min-w-0 flex-1 truncate text-[16px] ${elegida ? "font-bold" : "font-medium"}`}>
                    {p.nombre === "Todas" ? textos.todas : p.nombre}
                  </span>
                  <span className="flex items-center gap-1.5 text-[15px] font-semibold [font-variant-numeric:tabular-nums]">
                    <Star className="h-4 w-4 fill-brand-orange text-brand-orange" aria-hidden />
                    {promedioEnTexto(p.promedio)}
                  </span>
                  <span className="w-12 text-right text-[14px] text-texto-3 [font-variant-numeric:tabular-nums]">
                    {p.cuantas}
                    <span className="sr-only"> {p.cuantas === 1 ? "reseña" : "reseñas"}</span>
                  </span>
                </button>
              );
            })}
          </div>
        )}

        {pestana.dejarResena || pestana.verEnGoogle ? (
          <div className="mt-7 flex flex-wrap items-center gap-x-5 gap-y-3">
            {pestana.dejarResena && (
              <a
                href={pestana.dejarResena}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex h-12 items-center gap-2 rounded-[10px] bg-accion px-5 font-semibold text-white transition-colors hover:bg-accion-hover"
              >
                <PenLine className="h-4 w-4" aria-hidden />
                {textos.dejar}
              </a>
            )}
            {pestana.verEnGoogle && (
              <a
                href={pestana.verEnGoogle}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 font-semibold text-acento-texto hover:underline"
              >
                {textos.verEnGoogle}
                <ExternalLink className="h-4 w-4" aria-hidden />
              </a>
            )}
          </div>
        ) : (
          otrosLugares.length > 0 && (
            // En «toda la maderera» con dos fichas en Google: cuál reseñar
            // lo elige quien escribe.
            <div className="mt-7">
              <p className="text-[15px] font-medium text-texto-2">{textos.dejar}</p>
              <div className="mt-2.5 flex flex-wrap gap-2">
                {otrosLugares.map((p) => (
                  <a
                    key={p.clave}
                    href={p.dejarResena!}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex h-11 items-center gap-2 rounded-[10px] bg-card px-4 font-semibold shadow-[inset_0_0_0_1px_var(--linea)] transition-colors hover:bg-hundida"
                  >
                    <PenLine className="h-4 w-4 text-acento-texto" aria-hidden />
                    {p.nombre}
                  </a>
                ))}
              </div>
            </div>
          )
        )}
      </div>

      <div className="min-w-0">
        <div className="mb-4 hidden justify-end gap-2 lg:flex">
          <BotonFlecha etiqueta="Reseñas anteriores" deshabilitado={bordes.inicio} onClick={() => mover(-1)}>
            <ArrowLeft className="h-5 w-5" />
          </BotonFlecha>
          <BotonFlecha etiqueta="Más reseñas" deshabilitado={bordes.fin} onClick={() => mover(1)}>
            <ArrowRight className="h-5 w-5" />
          </BotonFlecha>
        </div>

        {/* En el teléfono la pista llega al borde de la pantalla (los -mx
            compensan el relleno del contenedor) y la tarjeta siguiente
            asoma: eso dice que se desliza sin escribirlo. */}
        <ul
          id={idPanel}
          ref={pista}
          onScroll={medir}
          role={pestanas.length > 1 ? "tabpanel" : undefined}
          aria-label="Reseñas"
          className="-mx-[24px] flex snap-x snap-mandatory scroll-px-[24px] gap-5 overflow-x-auto px-[24px] pb-3 [scrollbar-width:none] lg:mx-0 lg:scroll-px-0 lg:px-0 [&::-webkit-scrollbar]:hidden"
        >
          {visibles.map((r) => (
            <Tarjeta key={r.id} resena={r} mostrarSucursal={activa === "todas"} textos={textos} />
          ))}
        </ul>
      </div>
    </div>
  );
}

function Tarjeta({
  resena,
  mostrarSucursal,
  textos,
}: {
  resena: ResenaParaMostrar;
  mostrarSucursal: boolean;
  textos: TextosDeResenas;
}) {
  const [abierta, setAbierta] = useState(false);
  const larga = resena.texto.length > LARGO_CORTO;

  return (
    <li className="flex w-[84%] shrink-0 snap-start flex-col rounded-[20px] superficie p-6 sm:w-[340px] lg:w-[min(360px,42%)]">
      <div className="flex items-center justify-between gap-3">
        <span aria-label={`${resena.estrellas} de 5 estrellas`} role="img">
          <Estrellas valor={resena.estrellas} tamano="h-[18px] w-[18px]" />
        </span>
        {mostrarSucursal && resena.nombreSucursal && (
          <span className="truncate rounded-full bg-naranja-claro px-2.5 py-0.5 text-[12.5px] font-semibold text-acento-sobre-claro">
            {resena.nombreSucursal}
          </span>
        )}
      </div>

      <blockquote className="mt-4 flex-1">
        <p
          className={`text-[16px] leading-[1.6] text-foreground/90 ${larga && !abierta ? "line-clamp-6" : ""}`}
        >
          {resena.texto}
        </p>
        {larga && (
          <button
            type="button"
            aria-expanded={abierta}
            onClick={() => setAbierta((v) => !v)}
            className="mt-2 text-[15px] font-semibold text-acento-texto hover:underline"
          >
            {abierta ? textos.leerMenos : textos.leerMas}
          </button>
        )}
      </blockquote>

      <footer className="mt-6 flex items-center gap-3 border-t border-linea-suave pt-5">
        <Avatar nombre={resena.autor} foto={resena.fotoUrl} />
        <span className="min-w-0">
          <cite className="block truncate text-[15px] font-semibold not-italic">{resena.autor}</cite>
          <span className="block text-[13.5px] text-texto-3">
            <Cuando iso={resena.fechaIso} fija={resena.fechaFija} />
            {resena.deGoogle && " · en Google"}
          </span>
        </span>
      </footer>
    </li>
  );
}

/** La hora no avisa cuando cambia: alcanza con leerla al pintar. */
const sinSuscripcion = () => () => {};

/**
 * «hace 2 meses». La página sale del CDN y se prerenderiza sin hora, así que
 * el HTML trae el mes y el navegador lo cambia al hidratar: el mismo texto en
 * el servidor y en la primera pintura, y nunca un «hace 3 días» de hace un mes.
 */
function Cuando({ iso, fija }: { iso: string; fija: string }) {
  // En el servidor y al hidratar, el mes; después, el «hace cuánto».
  const texto = useSyncExternalStore(
    sinSuscripcion,
    () => haceCuanto(new Date(iso)),
    () => fija,
  );
  return (
    <time dateTime={iso} title={fija}>
      {texto}
    </time>
  );
}

/** La foto que da Google, o la inicial si no hay o no carga. */
function Avatar({ nombre, foto }: { nombre: string; foto: string | null }) {
  const [fallo, setFallo] = useState(false);
  const inicial = nombre.trim().charAt(0).toUpperCase() || "?";
  if (foto && !fallo) {
    return (
      // Una foto de Google de 40 px: next/image la pasaría por el servidor
      // sin ganar nada, y su dominio no está en remotePatterns.
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={foto}
        alt=""
        width={40}
        height={40}
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => setFallo(true)}
        className="h-10 w-10 shrink-0 rounded-full object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden
      className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-naranja-claro text-[16px] font-bold text-acento-sobre-claro"
    >
      {inicial}
    </span>
  );
}

/** Cinco estrellas con la parte llena según el valor (4,6 llena casi cinco). */
function Estrellas({ valor, tamano }: { valor: number; tamano: string }) {
  return (
    <span className="flex items-center gap-0.5" aria-hidden>
      {Array.from({ length: 5 }, (_, i) => {
        const lleno = Math.max(0, Math.min(1, valor - i));
        return (
          <span key={i} className={`relative inline-block ${tamano}`}>
            <Star className={`absolute inset-0 ${tamano} text-linea`} fill="currentColor" strokeWidth={0} />
            <span className="absolute inset-0 overflow-hidden" style={{ width: `${lleno * 100}%` }}>
              <Star className={`${tamano} text-brand-orange`} fill="currentColor" strokeWidth={0} />
            </span>
          </span>
        );
      })}
    </span>
  );
}

function BotonFlecha({
  etiqueta,
  deshabilitado,
  onClick,
  children,
}: {
  etiqueta: string;
  deshabilitado: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={etiqueta}
      disabled={deshabilitado}
      onClick={onClick}
      className="flex h-11 w-11 items-center justify-center rounded-full bg-card shadow-[inset_0_0_0_1px_var(--linea)] transition-colors hover:bg-hundida disabled:opacity-35"
    >
      {children}
    </button>
  );
}
