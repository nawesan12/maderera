"use client";

import Image from "next/image";
import { useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { ChevronLeft, ChevronRight, ImagePlus, Loader2, Star, Trash2, Undo2, Upload } from "lucide-react";
import { SacarFoto } from "@/components/admin/sacar-foto";
import {
  eliminarImagen,
  fotoDeVariante,
  hacerPrincipal,
  moverImagen,
  recuperarImagen,
  subirImagen,
} from "@/app/admin/productos/imagenes-actions";
import { Confirmar } from "@/components/admin/confirmar";

export interface ImagenProducto {
  id: string;
  url: string;
  alt: string | null;
  /** La variante a la que va atada (la ficha pública pasa a esta foto al elegirla). */
  varianteId?: string | null;
}

/**
 * Galería de fotos del producto.
 *
 * Acepta arrastrar y soltar porque cargar veinte productos eligiendo archivo por
 * archivo en un diálogo es la parte que hace que nadie mantenga las fotos al
 * día. La primera imagen es la que se ve en el catálogo, y eso se dice en
 * pantalla en vez de dejarlo librado a que se descubra.
 */
export function GaleriaImagenes({
  productId,
  imagenes,
  variantes = [],
  sacadas = [],
}: {
  productId: string;
  imagenes: ImagenProducto[];
  /** Las variantes guardadas: con más de una, cada foto puede ir atada a una. */
  variantes?: { id: string; nombre: string }[];
  /** Las fotos sacadas en los últimos treinta días: se recuperan (casos, 40). */
  sacadas?: { id: string; url: string }[];
}) {
  const router = useRouter();
  const inputRef = useRef<HTMLInputElement>(null);
  const [subiendo, startSubida] = useTransition();
  const [arrastrando, setArrastrando] = useState(false);
  const [progreso, setProgreso] = useState<{ hechas: number; total: number } | null>(
    null,
  );
  const [aBorrar, setABorrar] = useState<ImagenProducto | null>(null);

  function subir(archivos: FileList | File[]) {
    // Las HEIC del iPhone a veces llegan sin tipo: se las reconoce por el nombre.
    const lista = Array.from(archivos).filter((a) => a.type.startsWith("image/") || /\.(heic|heif)$/i.test(a.name));
    if (lista.length === 0) {
      toast.error("Arrastrá imágenes, no otro tipo de archivo.");
      return;
    }

    startSubida(async () => {
      let hechas = 0;
      setProgreso({ hechas: 0, total: lista.length });

      for (const original of lista) {
        // Achicada y en un formato que Go acepta (las del iPhone son HEIC).
        const archivo = await prepararImagen(original);
        const datos = new FormData();
        datos.set("archivo", archivo);
        datos.set("productId", productId);

        let resultado: Awaited<ReturnType<typeof subirImagen>>;
        try {
          resultado = await subirImagen(datos);
        } catch (e) {
          // La pestaña es de antes de un despliegue: se recarga en vez de
          // romper la pantalla.
          if (esVersionVieja(e)) {
            toast.message("Hay una versión nueva del panel. Recargando…");
            recargarUnaVez();
            return;
          }
          resultado = { error: "No se pudo subir. Probá de nuevo." };
        }

        if (resultado.error) {
          toast.error(`${archivo.name}: ${resultado.error}`);
        } else {
          hechas++;
          setProgreso({ hechas, total: lista.length });
        }
      }

      setProgreso(null);
      if (hechas > 0) {
        toast.success(
          hechas === 1 ? "Foto subida." : `${hechas} fotos subidas.`,
        );
        router.refresh();
      }
      if (inputRef.current) inputRef.current.value = "";
    });
  }

  function accion(fn: () => Promise<{ error?: string }>, exito: string) {
    startSubida(async () => {
      const resultado = await fn();
      if (resultado.error) toast.error(resultado.error);
      else {
        toast.success(exito);
        router.refresh();
      }
    });
  }

  return (
    <div className="space-y-3">
      {imagenes.length > 0 && (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {imagenes.map((imagen, i) => (
            <li key={imagen.id} className="group">
              <div className="relative">
                <div className="relative aspect-[4/3] overflow-hidden rounded-lg bg-muted">
                  <Image
                    src={imagen.url}
                    alt={imagen.alt ?? ""}
                    fill
                    className="object-cover"
                    sizes="(max-width: 640px) 50vw, 200px"
                  />
                </div>

                {i === 0 && (
                  <span className="absolute left-2 top-2 inline-flex items-center gap-1 rounded-full bg-accion px-2 py-0.5 text-sm font-medium text-white">
                    <Star className="h-3.5 w-3.5" fill="currentColor" />
                    Principal
                  </span>
                )}

                {/* Los controles aparecen al pasar por encima, pero siguen siendo
                    alcanzables con el teclado; en el teléfono, que no tiene
                    «encima», están siempre. */}
                <div className="absolute inset-x-2 bottom-2 flex gap-1.5 opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100 pointer-coarse:opacity-100">
                  {i !== 0 && (
                    <button
                      type="button"
                      onClick={() =>
                        accion(
                          () => hacerPrincipal(imagen.id),
                          "Ahora es la foto principal.",
                        )
                      }
                      disabled={subiendo}
                      className="flex h-9 flex-1 items-center justify-center gap-1 rounded-md bg-card/95 text-sm font-medium shadow-sm backdrop-blur transition-colors hover:bg-card pointer-coarse:h-11"
                    >
                      <Star className="h-4 w-4" />
                      Principal
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => setABorrar(imagen)}
                    disabled={subiendo}
                    className="flex h-9 items-center justify-center rounded-md bg-card/95 px-3 text-destructive shadow-sm backdrop-blur transition-colors hover:bg-card pointer-coarse:h-11"
                    aria-label="Eliminar esta foto"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
              {/* El orden: la primera es la principal y la de la tarjeta. */}
              {imagenes.length > 1 && (
                <div className="mt-2 flex gap-2">
                  <button
                    type="button"
                    disabled={subiendo || i === 0}
                    onClick={() => accion(() => moverImagen(imagen.id, -1), "Foto movida.")}
                    aria-label={`Mover la foto ${i + 1} antes`}
                    className="flex h-11 flex-1 items-center justify-center rounded-lg border border-linea transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronLeft className="h-5 w-5" />
                  </button>
                  <button
                    type="button"
                    disabled={subiendo || i === imagenes.length - 1}
                    onClick={() => accion(() => moverImagen(imagen.id, 1), "Foto movida.")}
                    aria-label={`Mover la foto ${i + 1} después`}
                    className="flex h-11 flex-1 items-center justify-center rounded-lg border border-linea transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronRight className="h-5 w-5" />
                  </button>
                </div>
              )}
              {variantes.length > 1 && (
                <select
                  aria-label={`A qué variante va la foto ${i + 1}`}
                  value={imagen.varianteId ?? ""}
                  disabled={subiendo}
                  onChange={(e) =>
                    accion(
                      () => fotoDeVariante(imagen.id, e.target.value || null),
                      e.target.value ? "La foto quedó con su variante." : "La foto es de todo el producto.",
                    )
                  }
                  className="mt-2 h-10 w-full rounded-lg bg-hundida px-2 text-sm outline-none focus:ring-2 focus:ring-brand-orange"
                >
                  <option value="">Todo el producto</option>
                  {variantes.map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.nombre}
                    </option>
                  ))}
                </select>
              )}
            </li>
          ))}
        </ul>
      )}

      <Confirmar
        abierto={aBorrar !== null}
        alCerrar={() => setABorrar(null)}
        titulo="Sacar esta foto"
        detalle="Sale del producto y del sitio. Se puede recuperar durante treinta días."
        confirmar="Sacar la foto"
        alConfirmar={() => {
          const imagen = aBorrar;
          setABorrar(null);
          if (!imagen) return;
          startSubida(async () => {
            const r = await eliminarImagen(imagen.id);
            if (r.error) {
              toast.error(r.error);
              return;
            }
            toast.success("Foto sacada.", {
              action: { label: "Deshacer", onClick: () => accion(() => recuperarImagen(imagen.id), "Foto recuperada.") },
            });
            router.refresh();
          });
        }}
      />

      {sacadas.length > 0 && (
        <div className="space-y-2">
          <p className="text-base font-medium text-texto-2">Fotos sacadas</p>
          <ul className="flex flex-wrap gap-3">
            {sacadas.map((foto) => (
              <li key={foto.id} className="flex items-center gap-2 rounded-lg bg-hundida p-1.5 pr-2">
                <span className="relative h-11 w-14 overflow-hidden rounded-md bg-muted">
                  <Image src={foto.url} alt="" fill className="object-cover opacity-70" sizes="56px" />
                </span>
                <button
                  type="button"
                  disabled={subiendo}
                  onClick={() => accion(() => recuperarImagen(foto.id), "Foto recuperada.")}
                  className="inline-flex h-11 items-center gap-1.5 rounded-lg px-2 text-base font-medium text-acento-texto transition-colors hover:bg-muted disabled:opacity-50"
                >
                  <Undo2 className="h-5 w-5" aria-hidden="true" />
                  Recuperar
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}

      <SacarFoto alSacar={(f) => subir(f)} deshabilitado={subiendo} />

      <label
        onDragOver={(e) => {
          e.preventDefault();
          setArrastrando(true);
        }}
        onDragLeave={() => setArrastrando(false)}
        onDrop={(e) => {
          e.preventDefault();
          setArrastrando(false);
          subir(e.dataTransfer.files);
        }}
        className={`flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed px-6 py-8 text-center transition-colors ${
          arrastrando
            ? "border-brand-orange bg-brand-orange/5"
            : "hover:border-brand-orange/50 hover:bg-muted/40"
        }`}
      >
        {subiendo ? (
          <>
            <Loader2 className="h-6 w-6 animate-spin text-brand-orange" />
            <span className="text-base font-medium">
              {progreso
                ? `Subiendo ${progreso.hechas + 1} de ${progreso.total}…`
                : "Subiendo…"}
            </span>
          </>
        ) : (
          <>
            {imagenes.length === 0 ? (
              <ImagePlus className="h-7 w-7 text-muted-foreground" />
            ) : (
              <Upload className="h-6 w-6 text-muted-foreground" />
            )}
            <span className="text-base font-medium">
              {imagenes.length === 0
                ? "Arrastrá las fotos del producto acá"
                : "Agregar más fotos"}
            </span>
            <span className="text-sm text-muted-foreground">
              JPG, PNG o WebP · hasta 8 MB cada una · se pueden subir varias
              juntas
            </span>
          </>
        )}

        <input
          ref={inputRef}
          type="file"
          accept="image/*,.heic,.heif"
          multiple
          className="sr-only"
          onChange={(e) => e.target.files && subir(e.target.files)}
        />
      </label>

      {/* La foto marcada como principal es la que se ve en el catálogo. */}
    </div>
  );
}
