"use client";

import { forwardRef, useEffect, useRef, useState, type ReactNode } from "react";

/** Lo que mide una diapositiva en el sitio, en píxeles del sitio. */
export const MEDIDAS = {
  // 12:5 a 1440 en la computadora, 4:5 a 375 en el teléfono: lo que mide cada
  // diapositiva del carrusel (components/home/slider-promos.tsx).
  computadora: { ancho: 1440, alto: 600 },
  celular: { ancho: 375, alto: 469 },
} as const;

export type Pantalla = keyof typeof MEDIDAS;

/**
 * Dibuja `children` al tamaño real de la diapositiva y lo escala para que
 * entre en el ancho que hay (sin pasarse de `maximo`), como una captura: el
 * título ocupa lo mismo respecto de la foto y el recorte es el mismo que en
 * el sitio. Es lo que hace la vista previa de banners, con dos diferencias:
 * lo de adentro se puede tocar (el editor escribe encima) y `encima` va sin
 * escalar, para los controles del editor.
 *
 * `ref` es el marco ya escalado: el editor mide ahí dónde quedó el texto.
 */
export const Lienzo = forwardRef<
  HTMLDivElement,
  {
    pantalla: Pantalla;
    maximo?: number;
    /** Solo para mirar: fuera del teclado y del lector de pantalla. */
    soloMirar?: boolean;
    className?: string;
    encima?: ReactNode;
    /** Avisa cuando cambia la escala: lo de adentro cambió de tamaño en la pantalla. */
    alEscalar?: () => void;
    children: ReactNode;
  }
>(function Lienzo({ pantalla, maximo, soloMirar = false, className = "", encima, alEscalar, children }, ref) {
  const { ancho, alto } = MEDIDAS[pantalla];
  const afuera = useRef<HTMLDivElement>(null);
  const [disponible, setDisponible] = useState(0);

  useEffect(() => {
    const caja = afuera.current;
    if (!caja) return;
    const observador = new ResizeObserver(() => setDisponible(caja.clientWidth));
    observador.observe(caja);
    return () => observador.disconnect();
  }, []);

  const visible = Math.min(disponible, maximo ?? Number.POSITIVE_INFINITY);
  const escala = visible > 0 ? visible / ancho : 0;

  useEffect(() => {
    if (escala > 0) alEscalar?.();
  }, [escala, alEscalar]);

  return (
    <div ref={afuera} className="w-full">
      <div
        ref={ref}
        className={`relative mx-auto overflow-hidden ${className} ${escala === 0 ? "invisible" : ""}`}
        // Hasta medir, el lugar que va a ocupar: sin esto la página salta.
        style={escala ? { width: visible, height: alto * escala } : { aspectRatio: `${ancho} / ${alto}`, maxWidth: maximo }}
      >
        <div
          inert={soloMirar}
          aria-hidden={soloMirar || undefined}
          className="absolute left-0 top-0 origin-top-left [&>*]:h-full"
          style={{ width: ancho, height: alto, transform: `scale(${escala})` }}
        >
          {children}
        </div>
        {encima}
      </div>
    </div>
  );
});
