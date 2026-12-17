"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { BannerPublicado } from "@/lib/dal/banners";
import { esEnlaceExterno } from "@/lib/banner-texto";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { deSiempre, type TextosResueltos } from "@/lib/sitio/editables/avisos";

/** Dónde se recuerda que esta persona ya lo vio. */
const CLAVE = "mjbj-aviso-visto";

/**
 * Cuánto espera antes de aparecer.
 *
 * Un diálogo que salta con la página a medio pintar se cierra por reflejo,
 * antes de leerlo. Un segundo alcanza para que la portada esté armada y la
 * persona esté mirando.
 */
const ESPERA_MS = 1000;

/**
 * El aviso de promoción, como diálogo.
 *
 * **Antes era una franja de una línea sobre el encabezado** y la clienta pidió
 * cambiarla: una línea de texto arriba de todo se lee como parte del marco de
 * la página y nadie la mira, sobre todo en el teléfono, donde compite con la
 * barra del navegador. Una promoción que nadie ve no es una promoción.
 *
 * Tres decisiones que lo hacen soportable:
 *
 * 1. **Una vez por visita, no por página.** La marca va en `sessionStorage`,
 *    así que quien recorre diez fichas del catálogo lo ve una sola vez. Al
 *    volver otro día, vuelve a verlo: una promoción de quince días tiene que
 *    poder alcanzar a quien entró el primer día.
 * 2. **La clave incluye qué aviso es.** Si el equipo carga otra promoción, o
 *    edita la que está, la clave cambia y el diálogo vuelve a aparecer. Con una
 *    marca fija de «ya lo vio», la promoción nueva no la vería nadie.
 * 3. **Se cierra con Escape, con la X y haciendo clic afuera**, que es lo que
 *    hace el diálogo de base. Nada de esperar cinco segundos para habilitar el
 *    cierre.
 */
export function AvisoModal({
  banner,
  clave,
  textos,
}: {
  banner: BannerPublicado;
  /** Identifica esta versión de este aviso. Cambia, y vuelve a mostrarse. */
  clave: string;
  /** «Ver» y «Ahora no», editables desde el panel. */
  textos?: TextosResueltos;
}) {
  const [abierto, setAbierto] = useState(false);

  useEffect(() => {
    // `sessionStorage` no existe en el render del servidor y puede fallar en
    // navegación privada de algunos navegadores: si no se puede leer, se
    // muestra igual. El costo de mostrarlo de más es mucho menor que el de no
    // mostrarlo nunca.
    let visto: string | null = null;
    try {
      visto = window.sessionStorage.getItem(CLAVE);
    } catch {
      visto = null;
    }

    if (visto === clave) return;

    const t = window.setTimeout(() => setAbierto(true), ESPERA_MS);
    return () => window.clearTimeout(t);
  }, [clave]);

  function cerrar(abriendo: boolean) {
    setAbierto(abriendo);

    if (!abriendo) {
      try {
        window.sessionStorage.setItem(CLAVE, clave);
      } catch {
        // Sin almacenamiento se vuelve a ver en la próxima página. No es
        // motivo para romper nada.
      }
    }
  }

  return (
    <Dialog open={abierto} onOpenChange={cerrar}>
      <DialogContent className="overflow-hidden p-0 sm:max-w-lg">
        <PiezaDelAviso banner={banner} textos={textos} alSeguir={() => cerrar(false)} />
      </DialogContent>
    </Dialog>
  );
}

/**
 * Lo que va adentro del diálogo. Aparte para que la vista previa del panel
 * dibuje esto mismo (`vistaPrevia`), sin el diálogo alrededor: los títulos y
 * los botones de cierre del diálogo no existen fuera de uno.
 */
export function PiezaDelAviso({
  banner,
  vistaPrevia = false,
  textos,
  alSeguir,
}: {
  banner: Pick<BannerPublicado, "etiqueta" | "titulo" | "bajada" | "enlace" | "textoEnlace" | "imagenUrl">;
  vistaPrevia?: boolean;
  /** Al tocar el enlace: el aviso se cierra y queda visto. */
  alSeguir?: () => void;
  /** Sin ellos (la vista previa del panel), los de siempre. */
  textos?: TextosResueltos;
}) {
  const t = (clave: string) => textos?.[clave] ?? deSiempre(clave);
  const soloImagen = !!banner.imagenUrl && !banner.titulo;
  const Titulo = vistaPrevia ? "p" : DialogTitle;
  const Descripcion = vistaPrevia ? "p" : DialogDescription;
  // Una dirección de afuera se abre en otra pestaña, como en el banner.
  const externo = esEnlaceExterno(banner.enlace);
  /*
   * El enlace del aviso, con la forma que se le pase, y que al tocarlo lo
   * cierra. Antes un <Button> iba adentro del enlace (un botón adentro de un
   * enlace: HTML inválido, dos paradas de Tab y dos anillos de foco) y Base
   * UI avisaba que su cierre esperaba un <button>. Es un enlace común, que un
   * lector de pantalla anuncia como enlace. En la vista previa del panel no
   * lleva a ningún lado.
   */
  const aDonde = (clase: string, contenido: React.ReactNode) =>
    vistaPrevia ? (
      <span className={clase}>{contenido}</span>
    ) : externo ? (
      <a href={banner.enlace!} target="_blank" rel="noopener noreferrer" className={clase} onClick={alSeguir}>
        {contenido}
      </a>
    ) : (
      <Link href={banner.enlace!} className={clase} onClick={alSeguir}>
        {contenido}
      </Link>
    );

  return (
    <>
      {/* Sin título es la pieza gráfica sola: va entera, con su proporción,
          en vez de recortada a 16:9. Con enlace, toda la imagen lleva ahí. */}
      {banner.imagenUrl && soloImagen ? (
        (() => {
          const imagen = (
            <Image
              src={banner.imagenUrl}
              alt=""
              width={1024}
              height={1024}
              sizes="(max-width: 640px) 100vw, 512px"
              className="h-auto w-full"
            />
          );
          return banner.enlace ? aDonde("block cursor-pointer", imagen) : imagen;
        })()
      ) : banner.imagenUrl ? (
        <div className="relative aspect-[16/9] w-full">
          <Image
            src={banner.imagenUrl}
            alt=""
            fill
            sizes="(max-width: 640px) 100vw, 512px"
            className="object-cover"
          />
        </div>
      ) : null}

      <div className="flex flex-col gap-3 p-6">
        {banner.etiqueta && (
          <span className="w-fit rounded-full bg-naranja-claro px-2.5 py-1 text-[11.5px] font-bold uppercase tracking-[0.06em] text-acento-sobre-claro">
            {banner.etiqueta}
          </span>
        )}

        {/* El diálogo necesita un título aunque la imagen no lo traiga. */}
        {/* Fuera del diálogo, la vista previa pone a mano lo que el título y
            la descripción del diálogo traen de base. */}
        <Titulo
          className={`${vistaPrevia ? "font-heading font-semibold leading-tight tracking-[-0.02em] " : ""}${
            banner.titulo ? "text-[22px]" : "sr-only"
          }`}
        >
          {banner.titulo || banner.etiqueta || "Aviso de Maderera Juan B. Justo"}
        </Titulo>

        {/* Con la imagen sola, la bajada es lo que dice la imagen: para el
            lector de pantalla, no para repetirlo debajo. */}
        {banner.bajada && (
          <Descripcion
            className={`${vistaPrevia ? "text-texto-2 " : ""}${soloImagen ? "sr-only" : "text-base leading-relaxed"}`}
          >
            {banner.bajada}
          </Descripcion>
        )}

        <div className="mt-1 flex flex-wrap gap-2.5">
          {banner.enlace &&
            aDonde(
              buttonVariants({
                className: "h-11 rounded-[10px] bg-accion px-5 font-semibold text-white hover:bg-accion-hover",
              }),
              <>
                {banner.textoEnlace || t("avisos.aviso.ver")}
                <ArrowRight className="h-4 w-4" />
              </>,
            )}
          {vistaPrevia ? (
            <Button variant="ghost" tabIndex={-1} className="h-11 rounded-[10px] px-4">
              {t("avisos.aviso.ahora-no")}
            </Button>
          ) : (
            <DialogClose
              render={
                <Button variant="ghost" className="h-11 rounded-[10px] px-4">
                  {t("avisos.aviso.ahora-no")}
                </Button>
              }
            />
          )}
        </div>
      </div>
    </>
  );
}
