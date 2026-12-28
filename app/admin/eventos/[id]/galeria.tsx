"use client";

import Image from "next/image";
import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { ArrowLeft, ArrowRight, GripVertical, ImagePlus, Loader2, Star, Trash2, Upload } from "lucide-react";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { Confirmar } from "@/components/admin/confirmar";
import { borrarFoto, describirFoto, ordenarFotos, subirFotoDeEvento } from "./actions";

export interface FotoDeLaGaleria {
  id: string;
  url: string;
  alt: string | null;
}

/**
 * La galería de un evento en el panel.
 *
 * Se sueltan muchas fotos de una (o se eligen varias) y suben de a una, con
 * el progreso a la vista: cada foto pasa antes por `prepararImagen`, que la
 * achica y la pasa a WebP (una foto de teléfono de 8 MB o en HEIC se
 * rechazaba). Se reordenan arrastrando o con el teclado (las flechas de cada
 * foto, o Alt + ←/→); la primera es la portada. Cada una lleva una
 * descripción opcional, que lee el lector de pantalla y se ve en la vista
 * grande.
 */
export function GaleriaDelEvento({ eventId, fotos: delServidor }: { eventId: string; fotos: FotoDeLaGaleria[] }) {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const [fotos, setFotos] = useState(delServidor);
  const [visto, setVisto] = useState(delServidor);
  if (visto !== delServidor) {
    setVisto(delServidor);
    setFotos(delServidor);
  }
  const [subiendo, setSubiendo] = useState<{ hechas: number; total: number; nombre: string } | null>(null);
  const [ocupado, startTransition] = useTransition();
  const [soltando, setSoltando] = useState(false);
  const [arrastrada, setArrastrada] = useState<string | null>(null);
  const [aBorrar, setABorrar] = useState<FotoDeLaGaleria | null>(null);
  const [aviso, setAviso] = useState("");
  // A qué bloque llevar el foco después del próximo render (al agregar,
  // mover o borrar): sin esto el foco se pierde y el teclado queda a la deriva.
  const enfocar = useRef<string | null>(null);
  const setEnfocar = (id: string | null) => {
    enfocar.current = id;
  };

  useEffect(() => {
    const id = enfocar.current;
    if (!id) return;
    enfocar.current = null;
    document.querySelector<HTMLElement>(`[data-foto="${id}"] [data-mover]`)?.focus();
  });

  /** Envuelve una acción del servidor: una pestaña de antes de un despliegue se recarga. */
  async function llamar<T>(fn: () => Promise<T>): Promise<T | null> {
    try {
      return await fn();
    } catch (e) {
      if (esVersionVieja(e)) {
        toast.message("Hay una versión nueva del panel. Recargando…");
        recargarUnaVez();
        return null;
      }
      throw e;
    }
  }

  async function subir(archivos: FileList | File[]) {
    // Las HEIC del iPhone a veces llegan sin tipo: se las reconoce por el nombre.
    const lista = Array.from(archivos).filter((a) => a.type.startsWith("image/") || /\.(heic|heif)$/i.test(a.name));
    if (lista.length === 0) {
      toast.error("Soltá fotos, no otro tipo de archivo.");
      return;
    }
    let hechas = 0;
    const errores: string[] = [];
    for (const [i, original] of lista.entries()) {
      setSubiendo({ hechas: i, total: lista.length, nombre: original.name });
      let r: Awaited<ReturnType<typeof subirFotoDeEvento>> | null;
      try {
        const archivo = await prepararImagen(original);
        const datos = new FormData();
        datos.set("archivo", archivo);
        datos.set("eventId", eventId);
        r = await llamar(() => subirFotoDeEvento(datos));
        if (r === null) return;
      } catch {
        r = { error: "No se pudo subir. Probá de nuevo." };
      }
      if (r.foto) {
        hechas++;
        const nueva = r.foto;
        setFotos((l) => [...l, nueva]);
      } else {
        errores.push(`${original.name}: ${r.error}`);
      }
    }
    setSubiendo(null);
    if (input.current) input.current.value = "";
    if (hechas > 0) toast.success(hechas === 1 ? "Foto subida." : `${hechas} fotos subidas.`);
    for (const e of errores.slice(0, 3)) toast.error(e);
    if (errores.length > 3) toast.error(`Y ${errores.length - 3} más no se pudieron subir.`);
    router.refresh();
  }

  function guardarOrden(nuevo: FotoDeLaGaleria[], mensaje: string) {
    const anterior = fotos;
    setFotos(nuevo);
    setAviso(mensaje);
    startTransition(async () => {
      const r = await llamar(() => ordenarFotos(eventId, nuevo.map((f) => f.id)));
      if (r?.error) {
        toast.error(r.error);
        setFotos(anterior);
        router.refresh();
      }
    });
  }

  function mover(id: string, paso: number) {
    const i = fotos.findIndex((f) => f.id === id);
    const j = i + paso;
    if (i < 0 || j < 0 || j >= fotos.length) return;
    const nuevo = [...fotos];
    [nuevo[i], nuevo[j]] = [nuevo[j], nuevo[i]];
    guardarOrden(nuevo, j === 0 ? "Ahora es la portada." : `Foto movida al lugar ${j + 1}.`);
    setEnfocar(id);
  }

  function hacerPortada(id: string) {
    const f = fotos.find((x) => x.id === id);
    if (!f) return;
    guardarOrden([f, ...fotos.filter((x) => x.id !== id)], "Ahora es la portada.");
    toast.success("Ahora es la portada.");
  }

  function soltarSobre(destino: string) {
    if (!arrastrada || arrastrada === destino) return;
    const desde = fotos.findIndex((f) => f.id === arrastrada);
    const hasta = fotos.findIndex((f) => f.id === destino);
    const nuevo = [...fotos];
    const [f] = nuevo.splice(desde, 1);
    nuevo.splice(hasta, 0, f);
    guardarOrden(nuevo, hasta === 0 ? "Ahora es la portada." : `Foto movida al lugar ${hasta + 1}.`);
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="titulo-fotos" className="text-xl font-semibold">
          Fotos
        </h2>
        <p className="text-base text-muted-foreground">
          {fotos.length === 0 ? "Todavía ninguna" : fotos.length === 1 ? "1 foto" : `${fotos.length} fotos`}        </p>
      </div>
      <p className="sr-only" aria-live="polite">
        {aviso}
      </p>

      {fotos.length > 0 && (
        <ol className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {fotos.map((foto, i) => (
            <li
              key={foto.id}
              data-foto={foto.id}
              onDragOver={(e) => {
                if (arrastrada) e.preventDefault();
              }}
              onDrop={(e) => {
                if (!arrastrada) return;
                e.preventDefault();
                e.stopPropagation();
                soltarSobre(foto.id);
                setArrastrada(null);
              }}
              className={`group relative flex flex-col overflow-hidden rounded-xl bg-card shadow-sm ring-1 ring-black/5 transition-opacity dark:ring-white/10 ${
                arrastrada === foto.id ? "opacity-40" : ""
              }`}
            >
              <div
                draggable
                onDragStart={(e) => {
                  e.dataTransfer.effectAllowed = "move";
                  e.dataTransfer.setData("text/plain", foto.id);
                  setArrastrada(foto.id);
                }}
                onDragEnd={() => setArrastrada(null)}
                className="relative aspect-[4/3] cursor-grab bg-muted active:cursor-grabbing"
              >
                <Image src={foto.url} alt={foto.alt ?? ""} fill sizes="(max-width: 640px) 50vw, 260px" className="object-cover" />
                <span className="absolute left-2 top-2 grid h-7 w-7 place-items-center rounded-full bg-black/45 text-white" aria-hidden>
                  <GripVertical className="h-4 w-4" />
                </span>
                {i === 0 ? (
                  <span className="absolute right-2 top-2 inline-flex items-center gap-1 rounded-full bg-accion px-2.5 py-1 text-sm font-semibold text-white shadow">
                    <Star className="h-3.5 w-3.5" fill="currentColor" aria-hidden />
                    Portada
                  </span>
                ) : (
                  <span className="absolute right-2 top-2 rounded-full bg-black/45 px-2 py-0.5 text-sm font-medium tabular text-white">
                    {i + 1}
                  </span>
                )}
              </div>

              <Descripcion foto={foto} llamar={llamar} />

              <div
                className="flex items-center gap-0.5 border-t px-1.5 py-1"
                onKeyDown={(e) => {
                  if (e.altKey && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
                    e.preventDefault();
                    mover(foto.id, e.key === "ArrowLeft" ? -1 : 1);
                  }
                }}
              >
                <button
                  type="button"
                  data-mover
                  onClick={() => mover(foto.id, -1)}
                  disabled={i === 0 || ocupado}
                  className="grid h-9 w-9 place-items-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                  aria-label={`Mover la foto ${i + 1} antes`}
                >
                  <ArrowLeft className="h-4 w-4" />
                </button>
                <button
                  type="button"
                  onClick={() => mover(foto.id, 1)}
                  disabled={i === fotos.length - 1 || ocupado}
                  className="grid h-9 w-9 place-items-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-30"
                  aria-label={`Mover la foto ${i + 1} después`}
                >
                  <ArrowRight className="h-4 w-4" />
                </button>
                {i !== 0 && (
                  <button
                    type="button"
                    onClick={() => hacerPortada(foto.id)}
                    disabled={ocupado}
                    className="inline-flex h-9 items-center gap-1 rounded-md px-2 text-sm font-medium hover:bg-muted"
                  >
                    <Star className="h-4 w-4" aria-hidden />
                    Portada
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setABorrar(foto)}
                  className="ml-auto grid h-9 w-9 place-items-center rounded-md text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                  aria-label={`Borrar la foto ${i + 1}`}
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            </li>
          ))}
        </ol>
      )}

      <label
        onDragOver={(e) => {
          if (arrastrada) return;
          e.preventDefault();
          setSoltando(true);
        }}
        onDragLeave={() => setSoltando(false)}
        onDrop={(e) => {
          if (arrastrada) return;
          e.preventDefault();
          setSoltando(false);
          if (!subiendo) void subir(e.dataTransfer.files);
        }}
        className={`flex cursor-pointer flex-col items-center gap-2 rounded-2xl border-2 border-dashed px-6 text-center transition-colors focus-within:ring-2 focus-within:ring-brand-orange/50 ${
          fotos.length === 0 ? "py-14" : "py-8"
        } ${soltando ? "border-brand-orange bg-brand-orange/5" : "hover:border-brand-orange/50 hover:bg-muted/40"}`}
      >
        {subiendo ? (
          <>
            <Loader2 className="h-7 w-7 animate-spin text-acento-texto" aria-hidden />
            <span className="text-base font-medium" aria-live="polite">
              Subiendo {subiendo.hechas + 1} de {subiendo.total}…
            </span>
            <span className="h-1.5 w-full max-w-xs overflow-hidden rounded-full bg-muted" aria-hidden>
              <span
                className="block h-full rounded-full bg-brand-orange transition-[width] duration-300"
                style={{ width: `${(subiendo.hechas / subiendo.total) * 100}%` }}
              />
            </span>
            <span className="max-w-xs truncate text-sm text-muted-foreground">{subiendo.nombre}</span>
          </>
        ) : (
          <>
            {fotos.length === 0 ? (
              <ImagePlus className="h-9 w-9 text-muted-foreground" aria-hidden />
            ) : (
              <Upload className="h-6 w-6 text-muted-foreground" aria-hidden />
            )}
            <span className="text-lg font-medium">
              {fotos.length === 0 ? "Soltá acá las fotos del evento" : "Sumar más fotos"}
            </span>
            <span className="text-sm text-muted-foreground">o tocá para elegirlas · todas juntas, también del teléfono</span>
          </>
        )}
        <input
          ref={input}
          type="file"
          accept="image/*,.heic,.heif"
          multiple
          className="sr-only"
          disabled={subiendo !== null}
          onChange={(e) => e.target.files && void subir(e.target.files)}
        />
      </label>

      <Confirmar
        abierto={aBorrar !== null}
        alCerrar={() => setABorrar(null)}
        titulo="¿Borrar esta foto?"
        detalle="Sale de la galería y del sitio, también de la crónica si estaba en ella."
        confirmar="Borrar la foto"
        peligro
        alConfirmar={() => {
          const foto = aBorrar;
          setABorrar(null);
          if (!foto) return;
          const anterior = fotos;
          setFotos((l) => l.filter((f) => f.id !== foto.id));
          startTransition(async () => {
            const r = await llamar(() => borrarFoto(foto.id));
            if (r?.error) {
              toast.error(r.error);
              setFotos(anterior);
            } else if (r) toast.success("Foto borrada.");
            router.refresh();
          });
        }}
      />
    </div>
  );
}


/** La descripción de una foto: se guarda al salir del campo o con Enter. */
function Descripcion({
  foto,
  llamar,
}: {
  foto: FotoDeLaGaleria;
  llamar: <T>(fn: () => Promise<T>) => Promise<T | null>;
}) {
  const [valor, setValor] = useState(foto.alt ?? "");
  const [guardado, setGuardado] = useState(foto.alt ?? "");
  const [guardando, setGuardando] = useState(false);

  async function guardar() {
    const limpio = valor.trim();
    if (limpio === guardado) return;
    setGuardando(true);
    const r = await llamar(() => describirFoto(foto.id, limpio));
    setGuardando(false);
    if (r?.error) toast.error(r.error);
    else if (r) setGuardado(limpio);
  }

  return (
    <div className="relative px-2 pt-2">
      <input
        value={valor}
        onChange={(e) => setValor(e.target.value)}
        onBlur={() => void guardar()}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            (e.target as HTMLInputElement).blur();
          }
        }}
        maxLength={200}
        placeholder="Qué se ve (opcional)"
        aria-label="Descripción de la foto"
        className="h-9 w-full rounded-md bg-transparent px-2 text-sm outline-none transition-colors placeholder:text-muted-foreground/70 hover:bg-muted/60 focus:bg-muted focus:ring-2 focus:ring-brand-orange/40"
      />
      {guardando && <Loader2 className="absolute right-4 top-4 h-3.5 w-3.5 animate-spin text-muted-foreground" aria-label="Guardando" />}
    </div>
  );
}
