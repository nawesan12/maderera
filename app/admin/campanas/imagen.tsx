"use client";

import { useId, useRef, useState, useTransition } from "react";
import { ImagePlus, Loader2, X } from "lucide-react";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { subirImagenDeCampana } from "./actions";

/**
 * La foto de la campaña (panel sin objeciones, 17/12/2026): antes era un
 * campo para pegar «https://… o /subidas/…», que la dueña no tiene de dónde
 * sacar. Ahora se elige del teléfono o la compu, se sube en el momento y la
 * dirección queda en el campo oculto `imagenUrl`, que es lo que el formulario
 * le manda a Go; `alCambiar` avisa para rehacer la vista previa.
 */
export function ImagenDeCampana({ inicial, alCambiar }: { inicial: string; alCambiar: () => void }) {
  const id = useId();
  const [url, setUrl] = useState(inicial);
  const [error, setError] = useState<string | null>(null);
  const [subiendo, empezar] = useTransition();
  const oculto = useRef<HTMLInputElement>(null);

  function poner(nueva: string) {
    setUrl(nueva);
    // El campo oculto cambia antes de avisar: la vista previa lee el formulario.
    if (oculto.current) oculto.current.value = nueva;
    alCambiar();
  }

  return (
    <div className="md:col-span-2">
      <p className="block text-base font-medium" id={`${id}-etiqueta`}>
        Imagen <span className="font-normal text-muted-foreground">(opcional)</span>
      </p>
      <input ref={oculto} type="hidden" name="imagenUrl" defaultValue={inicial} />
      <div className="mt-1 flex flex-wrap items-center gap-3">
        {url && (
          // La foto ya subida, chica, para saber cuál es.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={url} alt="" className="h-[72px] w-full max-w-[220px] rounded-lg border object-cover" />
        )}
        <label
          htmlFor={`${id}-archivo`}
          className="inline-flex h-11 cursor-pointer items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
        >
          {subiendo ? <Loader2 className="h-4 w-4 animate-spin" /> : <ImagePlus className="h-4 w-4" />}
          {url ? "Cambiar la foto" : "Elegir una foto"}
        </label>
        <input
          id={`${id}-archivo`}
          type="file"
          accept="image/*"
          aria-labelledby={`${id}-etiqueta`}
          className="sr-only"
          // Sin `name`: el archivo no va con el formulario, va la dirección.
          onChange={(e) => {
            e.stopPropagation();
            const archivo = e.target.files?.[0];
            e.target.value = "";
            if (!archivo) return;
            setError(null);
            empezar(async () => {
              try {
                const datos = new FormData();
                datos.append("imagen", await prepararImagen(archivo));
                const r = await subirImagenDeCampana(datos);
                if (r.url) poner(r.url);
                else setError(r.error ?? "No se pudo subir la foto.");
              } catch {
                setError("No se pudo leer esa foto.");
              }
            });
          }}
        />
        {url && !subiendo && (
          <button
            type="button"
            onClick={() => poner("")}
            className="inline-flex h-11 items-center gap-1.5 px-2 text-base text-muted-foreground underline-offset-2 hover:underline"
          >
            <X className="h-4 w-4" />
            Sacarla
          </button>
        )}
      </div>
      {error && (
        <p role="alert" className="mt-1.5 text-base text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
