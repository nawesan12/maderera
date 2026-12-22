"use client";

import { useEffect, useId, useState } from "react";
import { ImageOff, ImagePlus } from "lucide-react";
import { prepararImagen, problemaDeLaFoto } from "@/lib/imagenes/preparar";

/**
 * Elegir una imagen para un formulario del panel.
 *
 * El `<input type="file">` nativo decía «Choose File · No file chosen» en
 * inglés y, con su ancho fijo, corría la página 22 px de costado a 375
 * (mes simulado, M2S4-024). Queda escondido detrás de un botón propio, y al
 * lado se ve la imagen: la que se acaba de elegir o la que ya tenía.
 *
 * Si la que ya tenía no se encuentra (un banner con una foto que se borró del
 * disco daba 404, M2S1-133), en su lugar va el ícono de imagen rota: se ve
 * que falta sin abrir el sitio.
 */
export function ElegirImagen({
  nombre,
  etiqueta,
  actual,
  forma = "ancha",
  alElegir,
  invalido = false,
}: {
  nombre: string;
  etiqueta: string;
  /** La URL de la imagen que ya tiene, si tiene. */
  actual: string | null;
  /** «ancha» para un fondo de banner, «logo» para la marca de un banco. */
  forma?: "ancha" | "logo";
  /** Avisa la imagen recién elegida (una URL local) o que se sacó: para una vista previa. */
  alElegir?: (url: string | null) => void;
  /** Marca el botón cuando falta la imagen y es obligatoria. */
  invalido?: boolean;
}) {
  const id = useId();
  const [elegida, setElegida] = useState<{ url: string; nombre: string } | null>(null);
  const [rota, setRota] = useState(false);
  const [problema, setProblema] = useState<string | null>(null);

  useEffect(() => () => {
    if (elegida) URL.revokeObjectURL(elegida.url);
  }, [elegida]);

  const vista = elegida?.url ?? actual;
  const caja = forma === "logo" ? "h-12 w-28" : "h-[72px] w-full max-w-[220px]";

  return (
    <div>
      <p className="block text-base font-medium" id={`${id}-etiqueta`}>
        {etiqueta}
      </p>
      <div className="mt-1 flex min-w-0 flex-wrap items-center gap-3">
        {vista && (!rota || elegida) ? (
          // Una vista previa local (blob:) no pasa por el optimizador de Next.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={vista}
            alt=""
            onError={() => setRota(true)}
            // Si falló antes de hidratar, el onError ya pasó y nadie lo
            // escuchó: se veía el ícono roto del navegador (mes 23). Al
            // montarla se mira si terminó de cargar sin nada.
            ref={(img) => {
              if (img && !elegida && img.complete && img.naturalWidth === 0) setRota(true);
            }}
            className={`${caja} rounded-lg bg-muted ${forma === "logo" ? "object-contain" : "object-cover"}`}
          />
        ) : actual ? (
          <span
            className={`${caja} flex items-center justify-center gap-2 rounded-lg bg-muted text-sm text-destructive`}
          >
            <ImageOff className="h-5 w-5 shrink-0" aria-hidden />
            No se encuentra
          </span>
        ) : null}
        <label
          className={`inline-flex h-10 cursor-pointer items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted focus-within:ring-2 focus-within:ring-ring ${
            invalido ? "border-destructive text-destructive" : ""
          }`}
        >
          <ImagePlus className="h-4 w-4" aria-hidden />
          {vista ? "Cambiar" : "Elegir imagen"}
          <input
            type="file"
            name={nombre}
            aria-labelledby={`${id}-etiqueta`}
            aria-invalid={invalido || undefined}
            accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif"
            className="sr-only"
            onChange={async (e) => {
              const entrada = e.currentTarget;
              const original = entrada.files?.[0];
              const nueva = original ? { url: URL.createObjectURL(original), nombre: original.name } : null;
              setElegida(nueva);
              alElegir?.(nueva?.url ?? null);
              if (!original) return;
              // La que viaja con el formulario, achicada y en un formato que
              // Go acepta (lib/imagenes/preparar.ts): una foto del teléfono de
              // más de 8 MB se rechazaba.
              const lista = await prepararImagen(original);
              // La que no se pudo convertir no viaja: Go la rechazaba al
              // guardar todo el formulario, con un mensaje que no decía qué
              // hacer (casos del contenido, 3).
              const mal = problemaDeLaFoto(lista);
              setProblema(mal);
              if (mal) {
                entrada.value = "";
                setElegida(null);
                alElegir?.(null);
                return;
              }
              if (lista !== original && typeof DataTransfer !== "undefined") {
                const dt = new DataTransfer();
                dt.items.add(lista);
                entrada.files = dt.files;
                // La vista previa pasa a la preparada: una HEIC el navegador
                // no la dibuja, la WebP sí, y es la que se va a ver en el sitio.
                const preparada = { url: URL.createObjectURL(lista), nombre: original.name };
                setElegida(preparada);
                alElegir?.(preparada.url);
              }
            }}
          />
        </label>
        {elegida && (
          <span className="min-w-0 max-w-full truncate text-sm text-muted-foreground">
            {elegida.nombre}
          </span>
        )}
      </div>
      {problema && (
        <p role="alert" className="mt-2 text-base font-medium text-destructive">
          {problema}
        </p>
      )}
    </div>
  );
}
