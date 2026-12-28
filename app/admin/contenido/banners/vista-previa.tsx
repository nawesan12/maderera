"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { ImagePlus, Monitor, Smartphone } from "lucide-react";
import { Banner } from "@/components/banner";
import { PiezaDelAviso } from "@/components/aviso-modal";
import type { BannerPublicado } from "@/lib/dal/banners";
import { POSICIONES, nombreDePosicion, type PosicionTexto } from "@/lib/banner-texto";

type Pantalla = "computadora" | "celular";

/**
 * Cuánto mide cada lugar de verdad, en píxeles del sitio.
 *
 * La vista previa no achica el banner con CSS: lo dibuja a su tamaño real y
 * después escala el dibujo entero, como una captura. Así lo que se ve es lo
 * que sale —el título ocupa lo mismo respecto de la foto, el recorte es el
 * mismo— y no una versión «parecida» armada para el panel.
 *
 * - Portada: 12:5 a 1440 en la computadora, 4:5 a 375 en el teléfono (lo que
 *   mide cada diapositiva del carrusel).
 * - Catálogo: la columna de los productos a 1440 (el `contenedor` menos
 *   los filtros de 248 y el espacio entre los dos); el alto lo pone el texto.
 * - Aviso: el diálogo (512 de ancho, o el teléfono menos sus márgenes).
 */
const MEDIDAS: Record<string, Record<Pantalla, { ancho: number; alto?: number; maximo?: number }>> = {
  portada: {
    computadora: { ancho: 1440, alto: 600 },
    celular: { ancho: 375, alto: 469, maximo: 300 },
  },
  catalogo: {
    computadora: { ancho: 1118 },
    celular: { ancho: 327, maximo: 300 },
  },
  franja: {
    computadora: { ancho: 512, maximo: 380 },
    celular: { ancho: 343, maximo: 290 },
  },
};

/**
 * El banner como va a salir, mientras se edita.
 *
 * Es el mismo `Banner` del sitio (y la misma pieza del aviso), no una copia:
 * si el sitio cambia, la vista previa cambia con él. En la portada, tocar una
 * zona del banner lleva el texto ahí; es lo mismo que la grilla de al lado,
 * que es la que se usa con teclado.
 */
export function VistaPrevia({
  banner,
  ubicacion,
  sinImagen,
  posicion,
  alCambiarPosicion,
}: {
  banner: BannerPublicado;
  ubicacion: string;
  /** «Solo imagen» y todavía sin imagen: no hay nada que mostrar. */
  sinImagen: boolean;
  /** Solo si el texto se puede correr (la portada, con texto). */
  posicion?: PosicionTexto;
  alCambiarPosicion?: (p: PosicionTexto) => void;
}) {
  const [pantalla, setPantalla] = useState<Pantalla>("computadora");
  const medida = (MEDIDAS[ubicacion] ?? MEDIDAS.portada)[pantalla];

  const dibujo = sinImagen ? (
    <SinImagen alto={medida.alto} grande={medida.ancho > 600} />
  ) : ubicacion === "franja" ? (
    <div className="overflow-hidden rounded-2xl bg-background shadow-2xl ring-1 ring-black/10">
      <PiezaDelAviso banner={banner} vistaPrevia />
    </div>
  ) : ubicacion === "catalogo" ? (
    <Banner banner={banner} vistaPrevia />
  ) : (
    <Banner banner={banner} alto deBordeABorde vistaPrevia />
  );

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-[19px] font-bold tracking-tight">Vista previa</h2>
        <div role="group" aria-label="Ver como en" className="tarjeta-hundida inline-flex gap-1 rounded-xl p-1">
          {(
            [
              ["computadora", "Computadora", Monitor],
              ["celular", "Celular", Smartphone],
            ] as const
          ).map(([valor, texto, Icono]) => (
            <button
              key={valor}
              type="button"
              aria-pressed={pantalla === valor}
              onClick={() => setPantalla(valor)}
              className={`inline-flex h-9 items-center gap-2 rounded-lg px-3 text-[15px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accion ${
                pantalla === valor
                  ? "bg-card text-foreground shadow-sm"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <Icono className="h-4 w-4" aria-hidden />
              {texto}
            </button>
          ))}
        </div>
      </div>

      {/* El escenario: el aviso va sobre el sitio oscurecido, como se abre. */}
      <div
        className={`overflow-hidden rounded-2xl p-3 sm:p-5 ${
          ubicacion === "franja" ? "bg-oscuro-marca/80" : "bg-muted/70"
        }`}
      >
        <Escalado
          key={`${ubicacion}-${pantalla}`}
          {...medida}
          redondeo={ubicacion === "portada" && pantalla === "celular" ? "rounded-[20px]" : "rounded-lg"}
          encima={
            posicion && alCambiarPosicion && !sinImagen ? (
              <Zonas posicion={posicion} alCambiar={alCambiarPosicion} />
            ) : null
          }
        >
          {dibujo}
        </Escalado>
      </div>
    </div>
  );
}

/**
 * Dibuja `children` a `ancho` píxeles y lo escala para que entre en el lugar
 * que hay (sin pasarse de `maximo`). Con `alto` el marco tiene ese alto; sin
 * él, el que termine teniendo el contenido.
 *
 * Lo de adentro es solo para mirar: `inert` lo saca del teclado y del lector
 * de pantalla, que ya tienen el formulario con lo mismo.
 */
function Escalado({
  ancho,
  alto,
  maximo,
  redondeo,
  encima,
  children,
}: {
  ancho: number;
  alto?: number;
  maximo?: number;
  redondeo: string;
  encima?: ReactNode;
  children: ReactNode;
}) {
  const afuera = useRef<HTMLDivElement>(null);
  const adentro = useRef<HTMLDivElement>(null);
  const [disponible, setDisponible] = useState(0);
  const [altoMedido, setAltoMedido] = useState(0);

  useEffect(() => {
    const caja = afuera.current;
    const dibujo = adentro.current;
    if (!caja || !dibujo) return;
    const observador = new ResizeObserver(() => {
      setDisponible(caja.clientWidth);
      setAltoMedido(dibujo.offsetHeight);
    });
    observador.observe(caja);
    observador.observe(dibujo);
    return () => observador.disconnect();
  }, []);

  const visible = Math.min(disponible, maximo ?? Number.POSITIVE_INFINITY);
  const escala = visible > 0 ? visible / ancho : 0;
  const altoFinal = (alto ?? altoMedido) * escala;

  return (
    <div ref={afuera} className="w-full">
      <div
        className={`relative mx-auto overflow-hidden ${redondeo} ${escala === 0 ? "invisible" : ""}`}
        // Hasta medir, el lugar que va a ocupar: sin esto la página salta.
        style={escala ? { width: visible, height: altoFinal } : { aspectRatio: alto ? `${ancho} / ${alto}` : undefined }}
      >
        <div
          ref={adentro}
          inert
          aria-hidden
          className="absolute left-0 top-0 origin-top-left [&>*]:h-full"
          style={{ width: ancho, height: alto, transform: `scale(${escala})` }}
        >
          {children}
        </div>
        {encima}
      </div>
    </div>
  );
}

/**
 * Las nueve zonas del banner, para tocar. Van arriba del dibujo y sin
 * escalar. Son para el mouse y el dedo: el teclado usa la grilla del
 * formulario, que dice lo mismo.
 */
function Zonas({
  posicion,
  alCambiar,
}: {
  posicion: PosicionTexto;
  alCambiar: (p: PosicionTexto) => void;
}) {
  return (
    <div aria-hidden className="absolute inset-0 grid grid-cols-3 grid-rows-3">
      {POSICIONES.map((p) => (
        <button
          key={p}
          type="button"
          tabIndex={-1}
          title={nombreDePosicion(p)}
          onClick={() => alCambiar(p)}
          className={`m-1 rounded-md transition-colors ${
            p === posicion
              ? "cursor-default"
              : "cursor-pointer hover:bg-white/10 hover:outline-2 hover:outline-dashed hover:-outline-offset-2 hover:outline-white/70"
          }`}
        />
      ))}
    </div>
  );
}

/** «Solo imagen» sin imagen todavía: el lugar, con lo que falta. */
function SinImagen({ alto, grande }: { alto?: number; grande: boolean }) {
  // Se dibuja a tamaño real y después se achica: a 1440 la letra tiene que
  // ser enorme para leerse en la vista previa.
  return (
    <div
      className={`flex flex-col items-center justify-center bg-card text-muted-foreground ${
        grande ? "gap-8 border-[8px]" : "gap-4 border-[3px]"
      } border-dashed border-foreground/15`}
      style={{ minHeight: alto ?? 220 }}
    >
      <ImagePlus className={grande ? "h-40 w-40" : "h-16 w-16"} strokeWidth={1.25} aria-hidden />
      <span className={`font-semibold ${grande ? "text-[72px]" : "text-[28px]"}`}>Falta la imagen</span>
    </div>
  );
}
