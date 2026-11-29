"use client";

import Image from "next/image";
import Link from "next/link";
import { AnimatedCounter } from "@/components/animated-counter";
import galpon from "@/lib/sitio/galpon.webp";

/**
 * Portada.
 *
 * Los números que acompañan son los reales del negocio, así que se los pasa la
 * página en vez de tenerlos escritos acá: si mañana hay trescientos productos,
 * el hero lo dice solo.
 *
 * La foto dejó de ser el fondo de todo para ocupar una banda a la derecha. A
 * sangre completa había que taparla con un degradado para que el título se
 * leyera, y eso dejaba la foto oscurecida y el texto igual peleando contra lo
 * que hubiera detrás. Partida en dos, cada mitad hace una sola cosa.
 *
 * La foto es el galpón propio (Drive de la clienta, docs/fotos.md), no una de
 * banco, y recortada por debajo de las cajas «LP Mult-Plac» de un proveedor:
 * la primera foto del sitio no es una publicidad de nadie.
 */
export function Hero({
  sucursales,
  anios,
}: {
  sucursales: number;
  anios: number;
}) {
  // Sin «29+ productos» (hallazgo 47, 18/11/2026): mientras el catálogo no
  // esté completo, el número juega en contra —una maderera con veintinueve
  // productos parece un kiosco—. Vuelve cuando el número diga lo que hay.
  const contadores = [
    { target: anios, suffix: "+", label: "Años" },
    { target: sucursales, suffix: "", label: "Sucursales" },
  ];

  return (
    <section className="relative overflow-hidden bg-oscuro-marca text-white">
      <div
        className="absolute inset-0 bg-[repeating-linear-gradient(-45deg,rgb(236_125_56_/_0.05)_0_12px,transparent_12px_24px)]"
        aria-hidden="true"
      />

      {/* En el teléfono la foto va de fondo, atenuada: sin ella lo primero que
          se veía era texto sobre rayas. */}
      <div className="absolute inset-0 lg:left-auto lg:w-[46%]">
        <Image
          src={galpon}
          alt="El depósito de la maderera, con un tablero de eucalipto en primer plano"
          fill
          placeholder="blur"
          className="object-cover object-center"
          preload
          fetchPriority="high"
          // En el teléfono cubre todo el ancho: con 60vw un teléfono de 390 px
          // a 3× pedía la de 828 y la primera foto del sitio salía blanda.
          sizes="(min-width: 1024px) 46vw, 100vw"
        />
        {/* El degradado solo funde el borde contra el fondo del texto. Antes
            cubría el 38% del panel y se comía las cabezas de las tablas, que
            son lo que hay que ver. La foto es oscura de por sí y se funde con
            el fondo sin taparla más. Antes era una foto de Unsplash+ con la
            marca de agua encima: ninguna foto `premium_` vuelve a entrar
            (tests/fotos.test.ts). */}
        <div
          className="absolute inset-0 hidden bg-[linear-gradient(to_right,var(--color-oscuro-marca),rgb(38_35_31_/_0.45)_14%,transparent_34%)] lg:block"
          aria-hidden="true"
        />
        <div className="absolute inset-0 bg-oscuro-marca/80 lg:hidden" aria-hidden="true" />
      </div>

      <div className="contenedor relative pb-[76px] pt-[88px]">
        <div className="max-w-[560px]">
          {/*
            El título nombra lo que es y dónde: «maderera en Mar del Plata»
            es lo que se busca, y el lema solo no lo decía. La píldora y el
            lema son el mismo `<h1>`, con el aspecto de siempre.

            **El lema y la bajada aparecen sin animación de entrada.** Con el
            `fade-in` que tenían arrancaban invisibles y se pintaban recién
            cuando el procesador se desocupaba de cargar los scripts: en un
            teléfono medido con Lighthouse eso era a los 4,6 s, y es el número
            que Google usa como LCP. La píldora y los botones conservan la suya.
          */}
          <h1>
            <span className="inline-flex animate-in items-center gap-2.5 rounded-full border border-white/15 bg-white/10 px-3.5 py-1.5 text-[13.5px] font-normal tracking-normal text-white/85 duration-500 fade-in slide-in-from-left-5 motion-reduce:animate-none">
              <span
                className="h-[7px] w-[7px] rounded-full bg-brand-orange motion-safe:animate-pulse"
                aria-hidden="true"
              />
              Desde 1981 creando soluciones
            </span>{" "}
            {/* Los textos son los de la clienta (28/11/2026). Lo que se busca
                —«maderera en Mar del Plata»— sigue en el título para los
                buscadores y los lectores de pantalla, sin verse. */}
            <span className="sr-only">Maderera en Mar del Plata: </span>
            <span className="mt-[22px] block text-[40px] font-extrabold leading-[1.02] tracking-[-0.035em] text-balance sm:text-5xl lg:text-[60px]">
              Construí con propósito
              <br />
              <span className="text-brand-orange-light">y respaldo.</span>
            </span>
          </h1>

          <p className="mt-5 max-w-[440px] text-lg leading-relaxed text-white/75">
            Placas, maderas y ferretería para obra y carpintería. Cortes a
            medida y entrega en toda la ciudad.
          </p>

          <div className="mt-[30px] flex animate-in flex-wrap gap-3 duration-700 fade-in slide-in-from-bottom-8 fill-mode-backwards [animation-delay:300ms] motion-reduce:animate-none">
            <Link
              href="/catalogo"
              className="flex h-[52px] items-center rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
            >
              Ver el catálogo
            </Link>
            <Link
              href="/corte"
              className="flex h-[52px] items-center rounded-[10px] border border-white/25 px-6 text-base font-semibold text-white transition-colors hover:bg-white/10"
            >
              Pedir un corte a medida
            </Link>
          </div>

          <dl className="mt-11 flex animate-in gap-10 duration-700 fade-in slide-in-from-bottom-5 fill-mode-backwards [animation-delay:450ms] motion-reduce:animate-none">
            {contadores.map((c) => (
              <div key={c.label}>
                <dd className="tabular text-[34px] font-bold leading-none tracking-[-0.03em]">
                  <AnimatedCounter target={c.target} suffix={c.suffix} />
                </dd>
                <dt className="mt-1 text-[13px] uppercase tracking-[0.07em] text-white/60">
                  {c.label}
                </dt>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </section>
  );
}
