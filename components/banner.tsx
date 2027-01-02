import type { ReactNode } from "react";
import { preload } from "react-dom";
import Image, { getImageProps } from "next/image";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { BannerPublicado } from "@/lib/dal/banners";
import { esEnlaceExterno, partes, posicionDe } from "@/lib/banner-texto";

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
 *
 * **Responde a su ancho, no al de la pantalla** (consultas de contenedor). En
 * el sitio da lo mismo —el carrusel ocupa la pantalla entera—, pero así la
 * vista previa del panel puede dibujarlo «como en el celular» dentro de una
 * computadora: es este mismo componente en un marco de 375 px, no una copia
 * que se desactualiza. `@min-[40rem]` y `@min-[64rem]` son el `sm` y el `lg`.
 */
export function Banner({
  banner,
  alto = false,
  prioridad = false,
  diferida = false,
  deBordeABorde = false,
  vistaPrevia = false,
  conTexto,
  editar,
}: {
  banner: BannerPublicado;
  /** El tamaño del carrusel de la portada. */
  alto?: boolean;
  /** Sin esquinas redondeadas: ocupa el ancho entero, como el hero. */
  deBordeABorde?: boolean;
  /** Solo para el primero del carrusel: es imagen visible al cargar. */
  prioridad?: boolean;
  /**
   * Sin la foto todavía (2/1/2027): las diapositivas que no se ven al
   * cargar la bajaban igual —en la pista horizontal `loading="lazy"` no
   * frena nada— y con red floja le sacaban ancho de banda a la primera. El
   * carrusel la pide cuando la próxima está por verse.
   */
  diferida?: boolean;
  /** En el editor del panel: se ve igual, pero tocarlo no lleva a ningún lado. */
  vistaPrevia?: boolean;
  /**
   * Fuerza el modo, en vez de deducirlo del título: en el editor del
   * carrusel, borrar el título para escribir otro no lo vuelve imagen sola.
   */
  conTexto?: boolean;
  /**
   * El editor del carrusel escribe sobre el banner (9/12/2026): cada texto se
   * dibuja con lo que devuelve esta función, en el mismo lugar y con la misma
   * letra que en el sitio. Los vacíos aparecen solo mientras se escribe.
   */
  editar?: (campo: CampoDelBanner) => ReactNode;
}) {
  const soloImagen = conTexto === undefined ? !banner.titulo && !!banner.imagenUrl : !conTexto;
  // Dónde va el texto (8/12/2026). Solo en el carrusel: la franja del
  // catálogo tiene el alto de su texto y no hay a dónde correrlo.
  const [horizontal, vertical] = partes(alto ? posicionDe(banner.posicionTexto) : "izquierda-medio");
  // A todo el ancho la imagen ocupa la pantalla entera: con el tope de 1200 px
  // de la tarjeta, en un monitor de 1920 salía blanda.
  const ancho = deBordeABorde ? "100vw" : "(max-width: 1024px) 100vw, 1200px";
  // **En el carrusel la foto va tal cual** (8/12/2026, la clienta: «no tiene
  // que haber sombra ni nada»): sin velo, sin grano y sin el zoom al pasar el
  // mouse, que le comía los bordes a una pieza diseñada. Si el banner tiene
  // texto, lleva solo la penumbra de `VELO` del lado del texto (9/12/2026);
  // la imagen sola sigue tal cual.
  const fotoLimpia = deBordeABorde && !!banner.imagenUrl;
  const zoom = fotoLimpia
    ? "object-cover"
    : "object-cover transition-transform duration-700 group-hover/banner:scale-[1.03]";

  const contenido = (
    <>
      {banner.imagenUrl ? (
        <>
          {diferida ? (
            // El lugar de la foto, del color del fondo, hasta que se pida.
            <span aria-hidden className="absolute inset-0 bg-[#2c2621]" />
          ) : banner.imagenMovilUrl && !vistaPrevia ? (
            <FotoPorPantalla
              movil={banner.imagenMovilUrl}
              escritorio={banner.imagenUrl}
              ancho={ancho}
              className={zoom}
              prioridad={prioridad}
            />
          ) : (
            <>
              {/* En el panel, las dos con consultas de contenedor: la vista
                  previa dibuja «como en el celular» dentro de una
                  computadora, y un `<picture>` mira la pantalla. */}
              {banner.imagenMovilUrl && (
                <Image
                  src={banner.imagenMovilUrl}
                  alt=""
                  fill
                  sizes="100vw"
                  className={`${zoom} @min-[40rem]:hidden`}
                />
              )}
              <Image
                src={banner.imagenUrl}
                alt=""
                fill
                sizes={ancho}
                className={`${zoom} ${banner.imagenMovilUrl ? "hidden @min-[40rem]:block" : ""}`}
                preload={prioridad}
              />
            </>
          )}
          {/* De izquierda a derecha: la columna del texto queda legible y la
              foto se ve del otro lado. En vertical el degradado va de abajo,
              que es donde el texto cae en un teléfono. Sin texto no hay nada
              que hacer legible, y el velo solo apagaría la pieza. */}
          {!soloImagen && fotoLimpia && (
            <span aria-hidden className={`absolute inset-0 ${VELO_MOVIL[vertical]} ${VELO[horizontal]}`} />
          )}
          {!soloImagen && !fotoLimpia && (
            <span
              aria-hidden
              className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.55)_55%,rgb(28_25_22_/_0.25)_100%)] @min-[40rem]:bg-[linear-gradient(to_right,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.7)_45%,rgb(28_25_22_/_0.15)_100%)]"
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
        data-bloque-texto={editar ? "" : undefined}
        className={`relative flex h-full flex-col gap-3 ${editar ? "group/texto" : ""} ${COLUMNA[horizontal]} ${
          alto
            // A toda la altura: el alto lo pone el carrusel, y el texto va
            // arriba, al medio o abajo según lo que eligieron en el panel.
            // Abajo deja lugar a los controles, y la columna arranca y
            // termina donde arranca y termina el resto del sitio
            // (`contenedor`): a la derecha, el texto cierra con el encabezado.
            //
            // En el teléfono vale lo mismo: la columna ocupa casi todo el
            // ancho, así que el lado elegido se lee como la alineación.
            ? `${FILA[vertical]} min-h-[300px] py-8 pb-16 @min-[40rem]:min-h-[340px] @min-[40rem]:py-10 @min-[40rem]:pb-16 @min-[64rem]:min-h-[380px] ${
                deBordeABorde ? "contenedor" : "px-7 @min-[40rem]:px-20"
              }`
            : "justify-end px-6 py-6 @min-[40rem]:px-8"
        }`}
      >
        <Recuadro activo={fotoLimpia} alineacion={COLUMNA[horizontal]}>
        {(banner.etiqueta || editar) && (
          <span
            className={`items-center rounded-full bg-white/15 px-3 py-1 text-[12px] font-semibold uppercase tracking-[0.09em] text-white backdrop-blur-sm ${
              banner.etiqueta ? "inline-flex" : "hidden group-focus-within/texto:inline-flex"
            }`}
          >
            {editar ? editar("etiqueta") : banner.etiqueta}
          </span>
        )}

        <span className="max-w-[560px]">
          <span
            // Una palabra larguísima (una dirección, «PROMOOOO») no se sale
            // del banner en el teléfono: se corta (casos del contenido, 13).
            className={`block font-bold leading-[1.08] tracking-[-0.02em] text-white [overflow-wrap:anywhere] ${
              alto ? "text-[28px] @min-[40rem]:text-[38px] @min-[64rem]:text-[44px]" : "text-[20px] @min-[40rem]:text-[23px]"
            }`}
          >
            {editar ? editar("titulo") : banner.titulo}
          </span>

          {(banner.bajada || editar) && (
            <span
              className={`mt-2 leading-snug [overflow-wrap:anywhere] ${fotoLimpia ? "font-medium text-white" : "text-white/85"} ${
                alto ? "text-[15.5px] @min-[40rem]:text-[17px]" : "text-[14.5px]"
              } ${banner.bajada ? "block" : "hidden group-focus-within/texto:block"}`}
            >
              {editar ? editar("bajada") : banner.bajada}
            </span>
          )}
        </span>

        {banner.enlace && (
          <span
            className={`mt-1 inline-flex shrink-0 items-center gap-2 rounded-[10px] bg-white font-semibold [text-shadow:none] text-[#2c2621] transition-transform group-hover/banner:translate-x-0.5 ${
              alto ? "h-12 px-6 text-[15.5px]" : "h-10 px-5 text-[14.5px]"
            }`}
          >
            {editar ? editar("textoEnlace") : banner.textoEnlace || "Ver más"}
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
  const clases = `@container group/banner relative block overflow-hidden bg-[#2c2621] isolate ${
    deBordeABorde ? "" : "rounded-[16px]"
  }`;

  // La imagen sola no tiene texto que la nombre: lo que dice va en la bajada
  // (el panel la pide como «Qué dice la imagen»). Sin eso, el lector de
  // pantalla diría solo «enlace», o nada.
  const nombre = soloImagen ? banner.textoEnlace || banner.bajada || "Ver la promoción" : undefined;

  if (!banner.enlace || vistaPrevia) {
    // Sin enlace, la imagen sola se nombra como imagen, si dice algo.
    const dice = soloImagen ? banner.bajada || undefined : undefined;
    return (
      <div className={clases} role={dice ? "img" : undefined} aria-label={dice}>
        {contenido}
      </div>
    );
  }

  // Una dirección de afuera (la promo de un banco) se abre en otra pestaña:
  // quien la toca no pierde la tienda. `Link` es para las del sitio.
  if (esEnlaceExterno(banner.enlace)) {
    return (
      <a href={banner.enlace} target="_blank" rel="noopener noreferrer" className={clases} aria-label={nombre}>
        {contenido}
      </a>
    );
  }

  return (
    <Link href={banner.enlace} className={clases} aria-label={nombre}>
      {contenido}
    </Link>
  );
}

/** Desde dónde el banner es de computadora: el `@min-[40rem]` del diseño. */
const ESCRITORIO = "(min-width: 40rem)";

/**
 * La foto del celular y la de la computadora en un `<picture>` (2/1/2027).
 *
 * Eran dos `<Image>` y una se escondía con CSS: en la primera diapositiva
 * las dos iban con prioridad y el teléfono bajaba también la de 1920. Con
 * `<picture>` el navegador elige una sola, y la precarga de cada una lleva
 * su `media`, así que tampoco se adelanta la que no va.
 */
function FotoPorPantalla({
  movil,
  escritorio,
  ancho,
  className,
  prioridad,
}: {
  movil: string;
  escritorio: string;
  ancho: string;
  className: string;
  prioridad: boolean;
}) {
  const {
    props: { srcSet: srcSetEscritorio, src: srcEscritorio },
  } = getImageProps({ src: escritorio, alt: "", fill: true, sizes: ancho });
  const { props } = getImageProps({
    src: movil,
    alt: "",
    fill: true,
    sizes: "100vw",
    loading: prioridad ? "eager" : "lazy",
    fetchPriority: prioridad ? "high" : undefined,
  });
  if (prioridad) {
    preload(props.src, { as: "image", imageSrcSet: props.srcSet, imageSizes: "100vw", media: `not all and ${ESCRITORIO}`, fetchPriority: "high" });
    preload(srcEscritorio, { as: "image", imageSrcSet: srcSetEscritorio, imageSizes: ancho, media: ESCRITORIO, fetchPriority: "high" });
  }
  return (
    <picture>
      <source media={ESCRITORIO} srcSet={srcSetEscritorio} sizes={ancho} />
      {/* eslint-disable-next-line jsx-a11y/alt-text -- las props salen de getImageProps, con alt="" */}
      <img {...props} className={className} />
    </picture>
  );
}

/** Los textos del banner que el editor del carrusel escribe encima. */
export type CampoDelBanner = "etiqueta" | "titulo" | "bajada" | "textoEnlace";

/** El lado elegido: dónde se apoya la columna y cómo se alinean sus renglones. */
const COLUMNA = {
  izquierda: "items-start text-left",
  centro: "items-center text-center",
  derecha: "items-end text-right",
} as const;

/** La altura elegida, en la columna que ocupa todo el alto del banner. */
const FILA = {
  arriba: "justify-start",
  medio: "justify-center",
  abajo: "justify-end",
} as const;

/**
 * El velo del texto sobre una foto limpia (9/12/2026).
 *
 * La sombra gruesa en las letras, sola, dejaba el blanco sucio y borroso
 * sobre una foto con detalle («queda horrible»). Tampoco puede ser un bloque
 * negro (8/12: «que no tape el fondo»). Lo que usan las buenas tiendas es
 * esto: una penumbra que nace del lado del texto y se va a nada antes de la
 * mitad, así las letras quedan nítidas y la foto se ve entera del otro lado.
 * En el teléfono el texto ocupa todo el ancho, así que va de arriba o de abajo.
 */
const VELO = {
  izquierda:
    "@min-[40rem]:bg-[linear-gradient(to_right,rgb(20_17_14/0.72)_0%,rgb(20_17_14/0.45)_32%,rgb(20_17_14/0)_62%)]",
  derecha:
    "@min-[40rem]:bg-[linear-gradient(to_left,rgb(20_17_14/0.72)_0%,rgb(20_17_14/0.45)_32%,rgb(20_17_14/0)_62%)]",
  centro:
    "@min-[40rem]:bg-[radial-gradient(ellipse_55%_70%_at_50%_50%,rgb(20_17_14/0.6)_0%,rgb(20_17_14/0.3)_55%,rgb(20_17_14/0)_100%)]",
} as const;

const VELO_MOVIL = {
  arriba: "bg-[linear-gradient(to_bottom,rgb(20_17_14/0.75)_0%,rgb(20_17_14/0.4)_40%,rgb(20_17_14/0)_70%)]",
  medio: "bg-[radial-gradient(ellipse_90%_55%_at_50%_50%,rgb(20_17_14/0.6)_0%,rgb(20_17_14/0)_100%)]",
  abajo: "bg-[linear-gradient(to_top,rgb(20_17_14/0.78)_0%,rgb(20_17_14/0.42)_40%,rgb(20_17_14/0)_70%)]",
} as const;

/**
 * El texto sobre una foto limpia: directo sobre la foto, con el velo de
 * `VELO` detrás y apenas una sombra fina en las letras para despegarlas.
 * Sin foto limpia no agrega nada (`contents`).
 */
function Recuadro({
  activo,
  alineacion,
  children,
}: {
  activo: boolean;
  /** La de la columna: el recuadro se apoya del mismo lado. */
  alineacion: string;
  children: React.ReactNode;
}) {
  return (
    <span
      className={
        activo
          ? `flex max-w-[600px] flex-col gap-3 ${alineacion} [text-shadow:0_1px_2px_rgb(0_0_0/0.35)]`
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
