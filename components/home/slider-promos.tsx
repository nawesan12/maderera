"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Pause, Play } from "lucide-react";
import { Banner } from "@/components/banner";
import type { BannerPublicado } from "@/lib/dal/banners";

/** Cuánto dura cada promoción en pantalla. */
const DURACION = 7000;

/**
 * El carrusel de promociones de la portada.
 *
 * **Es scroll nativo con anclaje, no una animación hecha a mano.** El
 * navegador ya sabe desplazarse con el dedo, con la rueda y con el teclado; una
 * implementación con `transform` gana un efecto y pierde las tres cosas. Las
 * flechas y los puntos solo empujan ese mismo scroll.
 *
 * **Avanza solo, y se nota cuánto falta.** La barra de progreso de cada punto
 * no es adorno: un carrusel que cambia sin aviso hace que alguien pierda de
 * vista lo que estaba leyendo. Viéndolo venir, no molesta.
 *
 * **Se detiene cuando alguien está mirando**: si el puntero está encima, si
 * algo adentro tiene el foco, si la pestaña no está visible, o si la persona
 * pidió menos animación en su sistema. Un banner que cambia justo cuando
 * alguien iba a hacer clic es de lo más molesto que puede hacer una tienda. Y
 * hay un botón para pararlo del todo, que es lo que pide la pauta de
 * accesibilidad para cualquier cosa que se mueva sola.
 *
 * Con un solo aviso no dibuja controles: sería un carrusel de uno.
 *
 * **Es todo banners, sin hero fijo.** La clienta pidió que la portada abra con
 * un carrusel a todo el ancho y, el 8/12/2026, que no quede el texto de la
 * izquierda: cada diapositiva es un banner que se carga y se cambia desde
 * Contenido › Avisos y promociones, con texto o como imagen sola.
 *
 * **Todas miden lo mismo**: 4:5 en el teléfono y 12:5 en la computadora
 * (1080 × 1350 y 1920 × 800 son los tamaños que pide el panel). Con alturas
 * distintas la página salta cada vez que avanza.
 *
 * **Solo la primera foto baja al cargar** (2/1/2027: la portada pesaba 768 kB
 * con red floja). En la pista horizontal `loading="lazy"` no frena nada
 * —están todas a la altura de la pantalla—, así que las demás se piden recién
 * cuando la página terminó de cargar, y de a una: la que sigue a la que se
 * ve. Tocar o enfocar el carrusel las pide todas, porque alguien lo va a
 * recorrer. La barra de progreso es una animación CSS y no un reloj que
 * redibujaba veinte veces por segundo.
 */
export function SliderDePromos({ banners }: { banners: BannerPublicado[] }) {
  const pista = useRef<HTMLDivElement>(null);
  const [actual, setActual] = useState(0);
  const [enPausa, setEnPausa] = useState(false);
  const [detenidoAMano, setDetenidoAMano] = useState(false);
  // Hasta qué diapositiva pueden bajar su foto: al principio, la primera.
  const [hasta, setHasta] = useState(0);
  const pedirHasta = useCallback((i: number) => setHasta((h) => Math.max(h, i)), []);
  // Y siempre la próxima a la que se ve.
  const conFoto = Math.max(hasta, actual > 0 ? actual + 1 : 0);

  const slides = banners.map((banner, i) => ({
    clave: banner.id,
    // La imagen sola se nombra por lo que dice (su bajada).
    titulo: banner.titulo || banner.textoEnlace || banner.bajada || `Imagen ${i + 1}`,
    contenido: <Banner banner={banner} alto deBordeABorde prioridad={i === 0} diferida={i > conFoto} />,
  }));

  const varios = slides.length > 1;

  // Terminada la carga, la que sigue; después, siempre la próxima a la que
  // se ve (con la que viene de vuelta, la primera ya está).
  useEffect(() => {
    if (!varios) return;
    let espera: number | undefined;
    const despues = () => {
      espera = window.setTimeout(() => pedirHasta(1), 300);
    };
    if (document.readyState === "complete") despues();
    else window.addEventListener("load", despues, { once: true });
    return () => {
      window.removeEventListener("load", despues);
      window.clearTimeout(espera);
    };
  }, [varios, pedirHasta]);
  const pedirTodas = () => pedirHasta(slides.length - 1);

  const irA = useCallback((indice: number) => {
    const contenedor = pista.current;
    if (!contenedor) return;

    const hijo = contenedor.children[indice] as HTMLElement | undefined;
    if (hijo) {
      contenedor.scrollTo({ left: hijo.offsetLeft - contenedor.offsetLeft });
    }
  }, []);

  const mover = useCallback(
    (paso: number) => {
      setActual((previo) => {
        const siguiente = (previo + paso + slides.length) % slides.length;
        irA(siguiente);
        return siguiente;
      });
    },
    [slides.length, irA],
  );

  // Se detiene si la pestaña no está a la vista: sin esto vuelve al frente
  // seis promociones más adelante, sin que nadie haya visto ninguna.
  const [pestanaVisible, setPestanaVisible] = useState(true);
  useEffect(() => {
    const alCambiar = () => setPestanaVisible(!document.hidden);
    document.addEventListener("visibilitychange", alCambiar);
    return () => document.removeEventListener("visibilitychange", alCambiar);
  }, []);

  const corriendo =
    varios && !enPausa && !detenidoAMano && pestanaVisible;

  // La barra se llena con una animación CSS y, al terminar, pasa de
  // promoción (`onAnimationEnd`): barra y cambio no pueden desincronizarse.
  // En pausa la animación se congela donde está; con menos movimiento
  // pedido en el sistema no corre, y no avanza sola.

  /** Qué banner quedó a la vista después de un desplazamiento con el dedo. */
  function alDesplazar() {
    const contenedor = pista.current;
    if (!contenedor) return;

    const ancho = contenedor.clientWidth;
    if (ancho === 0) return;

    const visible = Math.round(contenedor.scrollLeft / ancho);
    if (visible !== actual) setActual(visible);
  }

  return (
    <section
      aria-roledescription="carrusel"
      aria-label="Novedades y promociones"
      className="relative"
      onMouseEnter={() => setEnPausa(true)}
      onMouseLeave={() => setEnPausa(false)}
      onFocusCapture={() => {
        setEnPausa(true);
        pedirTodas();
      }}
      onPointerDown={pedirTodas}
      onBlurCapture={() => setEnPausa(false)}
      onKeyDown={(e) => {
        if (!varios) return;
        if (e.key === "ArrowLeft") {
          e.preventDefault();
          mover(-1);
        }
        if (e.key === "ArrowRight") {
          e.preventDefault();
          mover(1);
        }
      }}
    >
      <div
        ref={pista}
        onScroll={alDesplazar}
        className="flex snap-x snap-mandatory overflow-x-auto scroll-smooth [-ms-overflow-style:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
      >
        {slides.map((slide, i) => (
          <div
            key={slide.clave}
            role="group"
            aria-roledescription="diapositiva"
            aria-label={`${i + 1} de ${slides.length}`}
            aria-hidden={varios && i !== actual}
            // Y fuera del teclado: escondida pero con sus enlaces alcanzables
            // con Tab, el foco caía en algo que no se ve. `actual` sigue al
            // desplazamiento, así que la que entra en pantalla se habilita.
            inert={varios && i !== actual}
            // La proporción la pone la diapositiva y el banner la llena
            // (`[&>*]:h-full`). El tope de alto es para los monitores anchos:
            // a 2560 px, 12:5 serían 1070 px y la portada sería solo esto.
            className="aspect-[4/5] w-full shrink-0 snap-start sm:aspect-[12/5] sm:max-h-[720px] [&>*]:h-full"
          >
            {slide.contenido}
          </div>
        ))}
      </div>

      {varios && (
        <>
          {/*
            Los controles van **adentro** de la diapositiva, apoyados abajo.
            Colgados debajo dejaban una franja blanca de unos 40 px entre la
            foto y la banda de beneficios, que no era parte de ningún bloque:
            se veía como un hueco.

            Sobre una foto el gris de la barra no se lee, así que acá van en
            blanco translúcido, igual que las flechas de los costados. El
            `backdrop-blur` es lo que los sostiene sobre una imagen clara.
          */}
          <div className="absolute inset-x-0 bottom-4 z-10 flex items-center justify-center gap-2">
            <div className="flex items-center gap-2 rounded-full bg-black/25 px-2 py-1.5 backdrop-blur-md">
              <Flecha lado="izquierda" onClick={() => mover(-1)} />
            {slides.map((slide, i) => (
              <button
                key={slide.clave}
                type="button"
                onClick={() => {
                  setActual(i);
                  irA(i);
                }}
                aria-label={`Ver "${slide.titulo}"`}
                aria-current={i === actual}
                className={`h-1.5 overflow-hidden rounded-full transition-all ${
                  i === actual
                    ? "w-10 bg-white/35"
                    : "w-1.5 bg-white/35 hover:bg-white/60"
                }`}
              >
                {i === actual && (
                  <span
                    // La `key` la vuelve a arrancar en cada diapositiva.
                    key={actual}
                    className={`block h-full w-full origin-left rounded-full bg-white ${
                      detenidoAMano ? "" : "motion-safe:animate-[avance-promo_linear_forwards]"
                    }`}
                    style={{
                      animationDuration: `${DURACION}ms`,
                      animationPlayState: corriendo ? "running" : "paused",
                    }}
                    onAnimationEnd={() => mover(1)}
                  />
                )}
              </button>
            ))}

            <button
              type="button"
              onClick={() => setDetenidoAMano((v) => !v)}
              aria-label={
                detenidoAMano ? "Reanudar las promociones" : "Detener las promociones"
              }
              className="ml-0.5 flex h-7 w-7 items-center justify-center rounded-full text-white/80 transition-colors hover:bg-white/20 hover:text-white"
            >
              {detenidoAMano ? (
                <Play className="h-3.5 w-3.5" />
              ) : (
                <Pause className="h-3.5 w-3.5" />
              )}
            </button>
            <Flecha lado="derecha" onClick={() => mover(1)} />
            </div>
          </div>
        </>
      )}
    </section>
  );
}

function Flecha({
  lado,
  onClick,
}: {
  lado: "izquierda" | "derecha";
  onClick: () => void;
}) {
  const Icono = lado === "izquierda" ? ChevronLeft : ChevronRight;

  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={lado === "izquierda" ? "Promoción anterior" : "Promoción siguiente"}
      /*
       * Van con las barritas y no contra el borde de la pantalla. Pegadas a los
       * costados, con el sitio a 1440 px la flecha izquierda quedaba encima del
       * texto del hero: el contenido llega hasta ahí. Juntas además se leen
       * como lo que son, los controles del carrusel.
       */
      className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-white/80 transition-colors hover:bg-white/20 hover:text-white"
    >
      <Icono className="h-[18px] w-[18px]" />
    </button>
  );
}
