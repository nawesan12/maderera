import Image from "next/image";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { BannerPublicado } from "@/lib/dal/banners";

/**
 * Un aviso de promoción.
 *
 * **Dos tamaños, un solo diseño.** `alto` es el del carrusel de la portada:
 * ocupa lo que ocupa una promoción en una tienda, con la tipografía a escala.
 * `compacto` es la franja del catálogo, donde el protagonista tiene que seguir
 * siendo la grilla de productos.
 *
 * **El fondo sin foto no es un rectángulo naranja.** Es un degradado de marca
 * con la textura de grano que ya usa el resto del sitio: el equipo va a cargar
 * la mayoría de los avisos sin imagen —desde el celular, apurados— y ese caso
 * tiene que verse bien, no “aceptable”.
 *
 * **Con foto, el velo va en degradado y no parejo.** Un velo uniforme apaga la
 * foto entera; el degradado oscurece donde está el texto y deja la imagen
 * respirar del otro lado, que es como se ve una promoción de tienda de verdad.
 *
 * **Sin título es la imagen sola**, sin velo ni texto: la pieza que diseñó
 * afuera la clienta, con el texto ya adentro (8/12/2026). Si trae una versión
 * para el celular, el teléfono muestra esa y la computadora la otra.
 */
export function Banner({
  banner,
  alto = false,
  prioridad = false,
  deBordeABorde = false,
}: {
  banner: BannerPublicado;
  /** El tamaño del carrusel de la portada. */
  alto?: boolean;
  /** Sin esquinas redondeadas: ocupa el ancho entero, como el hero. */
  deBordeABorde?: boolean;
  /** Solo para el primero del carrusel: es imagen visible al cargar. */
  prioridad?: boolean;
}) {
  const soloImagen = !banner.titulo && !!banner.imagenUrl;
  // A todo el ancho la imagen ocupa la pantalla entera: con el tope de 1200 px
  // de la tarjeta, en un monitor de 1920 salía blanda.
  const ancho = deBordeABorde ? "100vw" : "(max-width: 1024px) 100vw, 1200px";
  // **En el carrusel la foto va tal cual** (8/12/2026, la clienta: «no tiene
  // que haber sombra ni nada»): sin velo, sin grano y sin el zoom al pasar el
  // mouse, que le comía los bordes a una pieza diseñada. Si el banner tiene
  // texto, va directo sobre la foto, con sombra solo en las letras.
  const fotoLimpia = deBordeABorde && !!banner.imagenUrl;
  const zoom = fotoLimpia
    ? "object-cover"
    : "object-cover transition-transform duration-700 group-hover/banner:scale-[1.03]";

  const contenido = (
    <>
      {banner.imagenUrl ? (
        <>
          {banner.imagenMovilUrl && (
            <Image
              src={banner.imagenMovilUrl}
              alt=""
              fill
              sizes="100vw"
              className={`${zoom} sm:hidden`}
              priority={prioridad}
            />
          )}
          <Image
            src={banner.imagenUrl}
            alt=""
            fill
            sizes={ancho}
            className={`${zoom} ${banner.imagenMovilUrl ? "hidden sm:block" : ""}`}
            priority={prioridad}
          />
          {/* De izquierda a derecha: la columna del texto queda legible y la
              foto se ve del otro lado. En vertical el degradado va de abajo,
              que es donde el texto cae en un teléfono. Sin texto no hay nada
              que hacer legible, y el velo solo apagaría la pieza. */}
          {!soloImagen && !fotoLimpia && (
            <span
              aria-hidden
              className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.55)_55%,rgb(28_25_22_/_0.25)_100%)] sm:bg-[linear-gradient(to_right,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.7)_45%,rgb(28_25_22_/_0.15)_100%)]"
            />
          )}
        </>
      ) : (
        <>
          <span
            aria-hidden
            className="absolute inset-0 bg-[linear-gradient(115deg,oklch(0.42_0.07_58)_0%,oklch(0.52_0.13_45)_45%,oklch(0.68_0.19_48)_100%)]"
          />
          {/* La misma trama diagonal de marca que usan las secciones. */}
          <span aria-hidden className="stripe-pattern absolute inset-0 opacity-70" />
        </>
      )}

      {/* El grano va arriba de todo: es lo que saca el aspecto de bloque de
          color plano, que es lo que hace que un banner parezca sin terminar.
          Sobre la pieza de la clienta no: la ensuciaría. */}
      {!soloImagen && !fotoLimpia && <span aria-hidden className="grain-overlay absolute inset-0" />}

      {!soloImagen && (
      <span
        className={`relative flex h-full flex-col items-start gap-3 ${
          alto
            // Centrado y a toda la altura: el alto lo pone el carrusel, y
            // pegado abajo el texto quedaba flotando con medio banner vacío.
            //
            // A todo el ancho el texto arranca donde arranca el resto del
            // sitio (`contenedor`), y abajo deja lugar a los controles.
            ? `justify-center min-h-[300px] py-8 pb-16 sm:min-h-[340px] sm:py-10 sm:pb-16 lg:min-h-[380px] ${
                deBordeABorde ? "contenedor" : "px-7 sm:px-20"
              }`
            : "justify-end px-6 py-6 sm:px-8"
        }`}
      >
        <Recuadro activo={fotoLimpia}>
        {banner.etiqueta && (
          <span className="inline-flex items-center rounded-full bg-white/15 px-3 py-1 text-[12px] font-semibold uppercase tracking-[0.09em] text-white backdrop-blur-sm">
            {banner.etiqueta}
          </span>
        )}

        <span className="max-w-[560px]">
          <span
            className={`block font-bold leading-[1.08] tracking-[-0.02em] text-white ${
              alto ? "text-[28px] sm:text-[38px] lg:text-[44px]" : "text-[20px] sm:text-[23px]"
            }`}
          >
            {banner.titulo}
          </span>

          {banner.bajada && (
            <span
              className={`mt-2 block leading-snug ${fotoLimpia ? "font-medium text-white" : "text-white/85"} ${
                alto ? "text-[15.5px] sm:text-[17px]" : "text-[14.5px]"
              }`}
            >
              {banner.bajada}
            </span>
          )}
        </span>

        {banner.enlace && (
          <span
            className={`mt-1 inline-flex shrink-0 items-center gap-2 rounded-[10px] bg-white font-semibold [text-shadow:none] text-[#2c2621] transition-transform group-hover/banner:translate-x-0.5 ${
              alto ? "h-12 px-6 text-[15.5px]" : "h-10 px-5 text-[14.5px]"
            }`}
          >
            {banner.textoEnlace || "Ver más"}
            <ArrowRight className="h-4 w-4" />
          </span>
        )}
        </Recuadro>
      </span>
      )}
    </>
  );

  /*
   * En el carrusel de la portada va a sangre y sin esquinas redondeadas.
   *
   * El banner nació como tarjeta —así se usa en el catálogo, metido en el
   * contenedor y con margen a los lados— y al entrar al carrusel se llevó el
   * redondeo puesto: el hero ocupa el ancho entero con las esquinas rectas y,
   * al avanzar la diapositiva, aparecían dos esquinas redondas sobre el borde
   * de la pantalla. Es lo mismo que se ve al costado en `slider-promos`.
   */
  const clases = `group/banner relative block overflow-hidden bg-[#2c2621] isolate ${
    deBordeABorde ? "" : "rounded-[16px]"
  }`;

  if (!banner.enlace) return <div className={clases}>{contenido}</div>;

  return (
    <Link
      href={banner.enlace}
      className={clases}
      // La imagen sola no tiene texto que nombre el enlace: el lector de
      // pantalla diría solo «enlace».
      aria-label={soloImagen ? banner.textoEnlace || banner.bajada || "Ver la promoción" : undefined}
    >
      {contenido}
    </Link>
  );
}

/**
 * El texto sobre una foto limpia: directo sobre la foto, sin bloque detrás
 * (la clienta, 8/12/2026: «el texto no tiene que ser un bloque negro que
 * tape el fondo»). Lo que lo hace legible es una sombra suave en las letras,
 * que no oscurece la foto. Sin foto limpia no agrega nada (`contents`).
 */
function Recuadro({ activo, children }: { activo: boolean; children: React.ReactNode }) {
  return (
    <span
      className={
        activo
          ? "flex max-w-[600px] flex-col items-start gap-3 [text-shadow:0_1px_3px_rgb(0_0_0/0.75),0_2px_22px_rgb(0_0_0/0.7)]"
          : "contents"
      }
    >
      {children}
    </span>
  );
}

/*
 * Acá vivía `FranjaDeAviso`: la línea de texto que iba sobre el encabezado de
 * todas las páginas.
 *
 * **Se fue porque nadie la miraba.** Una línea arriba de todo se lee como
 * parte del marco del navegador, sobre todo en el teléfono, y la promoción que
 * el equipo cargaba pasaba inadvertida. La clienta pidió cambiarla por un
 * cartel, y eso es `components/aviso-modal.tsx`: el mismo banner de ubicación
 * «franja», ahora como diálogo que se abre una vez por visita.
 *
 * El valor `franja` sigue siendo el de la base y el del panel; lo que cambió es
 * cómo se muestra.
 */
