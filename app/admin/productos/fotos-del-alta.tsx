"use client";

import Image from "next/image";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { ChevronLeft, ChevronRight, ImagePlus, Loader2, Star, Trash2, Upload } from "lucide-react";
import { SacarFoto } from "@/components/admin/sacar-foto";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { borrarFotoPendiente, subirFotoPendiente } from "./imagenes-actions";

export interface FotoPendiente {
  /** El id de la foto pendiente en Go. */
  id: string;
  url: string;
  /** La variante a la que va (su id o su clave de pantalla), o null: el producto. */
  variante: string | null;
}

/**
 * Las fotos de un producto que todavía no se guardó (la clienta, 8/12/2026:
 * «la foto se tiene que poder cargar en el momento, también en el alta»).
 *
 * La galería de siempre necesita el producto guardado. Acá cada foto se sube
 * apenas se elige —achicada y en WebP, como la galería— y queda pendiente;
 * al guardar, Go la pasa al producto en la misma transacción, en este orden
 * (la primera es la principal) y atada a su variante si se eligió una.
 * Sacarla antes de guardar la borra; si el alta se abandona, la borra el
 * worker al día.
 */
export function FotosDelAlta({
  fotos,
  setFotos,
  variantes,
}: {
  fotos: FotoPendiente[];
  setFotos: (f: (prev: FotoPendiente[]) => FotoPendiente[]) => void;
  variantes: { clave: string; nombre: string }[];
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [subiendo, setSubiendo] = useState<{ hechas: number; total: number } | null>(null);
  const [arrastrando, setArrastrando] = useState(false);

  // Si se sale sin guardar (Cancelar, otra pantalla), las que quedaron se
  // borran: no hace falta esperar al worker. Después de guardar ya no son
  // pendientes y borrarlas no hace nada.
  const vivas = useRef<FotoPendiente[]>([]);
  useEffect(() => {
    vivas.current = fotos;
  }, [fotos]);
  useEffect(
    () => () => {
      for (const f of vivas.current) void borrarFotoPendiente(f.id).catch(() => {});
    },
    [],
  );

  async function subir(archivos: FileList | File[]) {
    const lista = Array.from(archivos).filter((a) => a.type.startsWith("image/") || /\.(heic|heif)$/i.test(a.name));
    if (lista.length === 0) {
      toast.error("Elegí imágenes, no otro tipo de archivo.");
      return;
    }
    let hechas = 0;
    setSubiendo({ hechas, total: lista.length });
    for (const original of lista) {
      const archivo = await prepararImagen(original);
      const datos = new FormData();
      datos.set("archivo", archivo);
      try {
        const r = await subirFotoPendiente(datos);
        if (r.error || !r.id || !r.url) toast.error(`${original.name}: ${r.error ?? "no se pudo subir."}`);
        else {
          const foto = { id: r.id, url: r.url, variante: null };
          setFotos((prev) => [...prev, foto]);
          hechas++;
          setSubiendo({ hechas, total: lista.length });
        }
      } catch (e) {
        // La pestaña es de antes de un despliegue: recargar en vez de romper.
        if (esVersionVieja(e)) {
          toast.message("Hay una versión nueva del panel. Recargando…");
          recargarUnaVez();
          return;
        }
        toast.error(`${original.name}: no se pudo subir. Probá de nuevo.`);
      }
    }
    setSubiendo(null);
    if (inputRef.current) inputRef.current.value = "";
  }

  function mover(i: number, hacia: -1 | 1) {
    setFotos((prev) => {
      const otra = i + hacia;
      if (otra < 0 || otra >= prev.length) return prev;
      const copia = [...prev];
      [copia[i], copia[otra]] = [copia[otra], copia[i]];
      return copia;
    });
  }

  function principal(id: string) {
    setFotos((prev) => [...prev.filter((f) => f.id === id), ...prev.filter((f) => f.id !== id)]);
  }

  function quitar(id: string) {
    setFotos((prev) => prev.filter((f) => f.id !== id));
    void borrarFotoPendiente(id).catch(() => {});
  }

  const conVariantes = variantes.length > 1;

  return (
    <div className="space-y-4">
      {fotos.length > 0 && (
        <ul className="grid grid-cols-1 gap-3 min-[440px]:grid-cols-2 sm:grid-cols-3 lg:grid-cols-4">
          {fotos.map((f, i) => (
            <li key={f.id} className="space-y-2">
              <div className="group relative aspect-[4/3] overflow-hidden rounded-xl bg-muted">
                <Image src={f.url} alt="" fill className="object-cover" sizes="(max-width: 640px) 50vw, 240px" />
                {i === 0 && (
                  <span className="absolute left-2 top-2 inline-flex items-center gap-1 rounded-full bg-accion px-2 py-0.5 text-sm font-medium text-white">
                    <Star className="h-3.5 w-3.5" fill="currentColor" />
                    Principal
                  </span>
                )}
                <div className="absolute inset-x-2 bottom-2 flex gap-1.5">
                  {i !== 0 && (
                    <button
                      type="button"
                      onClick={() => principal(f.id)}
                      className="flex h-11 flex-1 items-center justify-center gap-1 rounded-md bg-card/95 text-sm font-medium shadow-sm backdrop-blur hover:bg-card"
                    >
                      <Star className="h-4 w-4" />
                      Principal
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => quitar(f.id)}
                    aria-label="Sacar esta foto"
                    className="ml-auto flex h-11 items-center justify-center rounded-md bg-card/95 px-3 text-destructive shadow-sm backdrop-blur hover:bg-card"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
              {fotos.length > 1 && (
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={i === 0}
                    onClick={() => mover(i, -1)}
                    aria-label={`Mover la foto ${i + 1} antes`}
                    className="flex h-11 flex-1 items-center justify-center rounded-lg border border-linea transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronLeft className="h-5 w-5" />
                  </button>
                  <button
                    type="button"
                    disabled={i === fotos.length - 1}
                    onClick={() => mover(i, 1)}
                    aria-label={`Mover la foto ${i + 1} después`}
                    className="flex h-11 flex-1 items-center justify-center rounded-lg border border-linea transition-colors hover:bg-muted disabled:opacity-30"
                  >
                    <ChevronRight className="h-5 w-5" />
                  </button>
                </div>
              )}
              {conVariantes && (
                <select
                  aria-label={`A qué variante va la foto ${i + 1}`}
                  value={f.variante ?? ""}
                  onChange={(e) =>
                    setFotos((prev) => prev.map((x) => (x.id === f.id ? { ...x, variante: e.target.value || null } : x)))
                  }
                  className="h-10 w-full rounded-lg bg-hundida px-2 text-sm outline-none focus:ring-2 focus:ring-brand-orange"
                >
                  <option value="">Todo el producto</option>
                  {variantes.map((v) => (
                    <option key={v.clave} value={v.clave}>
                      {v.nombre}
                    </option>
                  ))}
                </select>
              )}
            </li>
          ))}
        </ul>
      )}

      <SacarFoto alSacar={(f) => void subir(f)} deshabilitado={subiendo !== null} />

      <label
        onDragOver={(e) => {
          e.preventDefault();
          setArrastrando(true);
        }}
        onDragLeave={() => setArrastrando(false)}
        onDrop={(e) => {
          e.preventDefault();
          setArrastrando(false);
          void subir(e.dataTransfer.files);
        }}
        className={`flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed px-6 py-8 text-center transition-colors ${
          arrastrando ? "border-brand-orange bg-brand-orange/5" : "hover:border-brand-orange/50 hover:bg-muted/40"
        }`}
      >
        {subiendo ? (
          <>
            <Loader2 className="h-6 w-6 animate-spin text-brand-orange" />
            <span className="text-base font-medium" aria-live="polite">
              Subiendo {Math.min(subiendo.hechas + 1, subiendo.total)} de {subiendo.total}…
            </span>
          </>
        ) : (
          <>
            {fotos.length === 0 ? (
              <ImagePlus className="h-7 w-7 text-muted-foreground" />
            ) : (
              <Upload className="h-6 w-6 text-muted-foreground" />
            )}
            <span className="text-base font-medium">
              {fotos.length === 0 ? (
                <>
                  <span className="pointer-coarse:hidden">Arrastrá las fotos o tocá para elegirlas</span>
                  <span className="hidden pointer-coarse:inline">Elegir de la galería</span>
                </>
              ) : (
                "Agregar más fotos"
              )}
            </span>
            <span className="text-sm text-muted-foreground">Se pueden elegir varias · las del teléfono se achican solas</span>
          </>
        )}
        <input
          ref={inputRef}
          type="file"
          accept="image/*,.heic,.heif"
          multiple
          className="sr-only"
          disabled={subiendo !== null}
          onChange={(e) => e.target.files && void subir(e.target.files)}
        />
      </label>
    </div>
  );
}
