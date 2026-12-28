"use client";

import { useCallback, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { toast } from "sonner";
import {
  ArrowDown,
  ArrowUp,
  ExternalLink,
  GripVertical,
  ImagePlus,
  Loader2,
  Pencil,
  Plus,
  Trash2,
  X,
} from "lucide-react";
import { EditorDeBloques } from "@/components/bloques/editor";
import { Confirmar } from "@/components/admin/confirmar";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import type { Bloque, FotoDisponible } from "@/lib/bloques/bloques";
import { prepararImagen } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import {
  borrarFotoDeNosotros,
  borrarPartner,
  guardarEncabezado,
  guardarPartner,
  guardarRelato,
  ordenarPartners,
  subirFotoDeNosotros,
} from "./actions";

export interface Marca {
  id: string;
  nombre: string;
  logoUrl: string | null;
  enlace: string | null;
  activa: boolean;
}

export interface FotoSubida {
  id: string;
  url: string;
  alt: string;
}

/** Una llamada al servidor que sobrevive a un despliegue en el medio. */
async function conVersion<T>(fn: () => Promise<T>, siFalla: T): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (esVersionVieja(e)) {
      toast.message("Hay una versión nueva del panel. Recargando…");
      recargarUnaVez();
    }
    return siFalla;
  }
}

/**
 * «Nosotros» entera, editable (17/12/2026: la clienta pidió editar «toda la
 * sección, las fotos y todo»). Tres partes, cada una con su manera de
 * guardar:
 *
 * - **Encabezado**: tres campos y una foto. Se guardan al tocar Guardar y
 *   salen en ese momento.
 * - **El texto de la página**: el editor de bloques de las crónicas. Guarda
 *   el borrador solo y recién «Publicar» lo pasa al sitio.
 * - **Marcas**: cada cambio se guarda al hacerlo (prender, ordenar, borrar).
 */
export function EditorDeNosotros({
  titulo,
  bajada,
  fotoUrl,
  borrador,
  sinPublicar,
  fotos,
  marcas,
}: {
  titulo: string;
  bajada: string;
  fotoUrl: string | null;
  borrador: Bloque[];
  sinPublicar: boolean;
  fotos: FotoSubida[];
  marcas: Marca[];
}) {
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-[28px] font-bold tracking-[-0.02em]">Nosotros y marcas</h1>
          <p className="text-base text-muted-foreground">La página «Quiénes somos» del sitio.</p>
        </div>
        <Link
          href="/nosotros"
          target="_blank"
          className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-border px-4 font-semibold transition-colors hover:bg-muted"
        >
          Ver la página
          <ExternalLink className="h-4 w-4" aria-hidden />
        </Link>
      </div>
      <Encabezado titulo={titulo} bajada={bajada} fotoUrl={fotoUrl} />
      <Relato borrador={borrador} sinPublicar={sinPublicar} fotos={fotos} titulo={titulo} />
      <Marcas inicial={marcas} />
    </div>
  );
}

// --- el encabezado ---

function Encabezado({ titulo, bajada, fotoUrl }: { titulo: string; bajada: string; fotoUrl: string | null }) {
  const router = useRouter();
  const [t, setT] = useState(titulo);
  const [b, setB] = useState(bajada);
  const [foto, setFoto] = useState<File | null>(null);
  const [vista, setVista] = useState<string | null>(fotoUrl);
  const [quitar, setQuitar] = useState(false);
  const [error, setError] = useState<{ campo?: string; texto: string } | null>(null);
  const [guardando, startGuardar] = useTransition();
  const [arrastrando, setArrastrando] = useState(false);
  const entrada = useRef<HTMLInputElement>(null);
  const cambiado = t !== titulo || b !== bajada || foto !== null || quitar;


  async function elegir(archivo: File | undefined) {
    if (!archivo) return;
    if (!archivo.type.startsWith("image/")) {
      setError({ campo: "foto", texto: "Eso no es una foto." });
      return;
    }
    try {
      const lista = await prepararImagen(archivo);
      setFoto(lista);
      setVista(URL.createObjectURL(lista));
      setQuitar(false);
      setError(null);
    } catch {
      setError({ campo: "foto", texto: "No se pudo leer esa foto." });
    }
  }

  function guardar() {
    startGuardar(async () => {
      const datos = new FormData();
      datos.set("titulo", t);
      datos.set("bajada", b);
      if (foto) datos.set("foto", foto);
      if (quitar) datos.set("quitarFoto", "on");
      const r = await conVersion(() => guardarEncabezado(datos), { error: "No se pudo guardar. Revisá la conexión." });
      if (r.error) {
        setError({ campo: r.campo, texto: r.error });
        return;
      }
      setError(null);
      setFoto(null);
      setQuitar(false);
      toast.success("Encabezado guardado. Ya se ve en el sitio.");
      router.refresh();
    });
  }

  return (
    <section className="tarjeta space-y-4 p-5" aria-labelledby="encabezado-titulo">
      <h2 id="encabezado-titulo" className="text-base font-semibold">
        Encabezado
      </h2>
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <div
          className={`relative flex aspect-[16/7] items-center justify-center overflow-hidden rounded-xl bg-muted ${
            arrastrando ? "ring-2 ring-accion" : ""
          }`}
          onDragOver={(e) => {
            e.preventDefault();
            setArrastrando(true);
          }}
          onDragLeave={() => setArrastrando(false)}
          onDrop={(e) => {
            e.preventDefault();
            setArrastrando(false);
            void elegir(e.dataTransfer.files[0]);
          }}
        >
          {vista && !quitar ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={vista} alt="" className="absolute inset-0 h-full w-full object-cover" />
          ) : (
            // Decía «tocá Cambiar» con un botón que dice «Elegir foto», y
            // «arrastrá» en el teléfono; el botón le pisaba el texto
            // (objeciones de la dueña, 21/12).
            <span className="-mt-10 px-6 text-center text-sm text-muted-foreground">
              Sin foto: va la del galpón.
              <span className="pointer-coarse:hidden"> Arrastrá una acá.</span>
            </span>
          )}
          <span className="absolute inset-x-0 bottom-0 flex flex-wrap gap-2 bg-gradient-to-t from-black/60 to-transparent p-3">
            <Button type="button" size="sm" variant="secondary" onClick={() => entrada.current?.click()}>
              <ImagePlus className="h-4 w-4" aria-hidden />
              {vista && !quitar ? "Cambiar" : "Elegir foto"}
            </Button>
            {vista && !quitar && (
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => {
                  setQuitar(true);
                  setFoto(null);
                }}
              >
                <X className="h-4 w-4" aria-hidden />
                Sacar
              </Button>
            )}
          </span>
          <input
            ref={entrada}
            type="file"
            accept="image/*"
            className="sr-only"
            aria-label="Foto del encabezado"
            onChange={(e) => {
              void elegir(e.target.files?.[0]);
              e.target.value = "";
            }}
          />
        </div>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="nosotros-titulo">Título</Label>
            <Input
              id="nosotros-titulo"
              value={t}
              maxLength={80}
              onChange={(e) => setT(e.target.value)}
              aria-invalid={error?.campo === "titulo" || undefined}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="nosotros-bajada">Bajada</Label>
            <Textarea
              id="nosotros-bajada"
              value={b}
              maxLength={240}
              rows={3}
              onChange={(e) => setB(e.target.value)}
              aria-invalid={error?.campo === "bajada" || undefined}
            />
            <p className="text-right text-xs tabular text-muted-foreground">{b.length}/240</p>
          </div>
          {error && (
            <p role="alert" className="text-sm font-medium text-destructive">
              {error.texto}
            </p>
          )}
          <div className="flex items-center gap-3">
            <Button type="button" onClick={guardar} disabled={!cambiado || guardando}>
              {guardando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden />}
              Guardar
            </Button>
            <span className="text-sm text-muted-foreground" aria-live="polite">
              {cambiado ? "Sin guardar" : "Guardado"}
            </span>
          </div>
        </div>
      </div>
    </section>
  );
}

// --- el texto de la página ---

function Relato({
  borrador,
  sinPublicar,
  fotos: inicial,
  titulo,
}: {
  borrador: Bloque[];
  sinPublicar: boolean;
  fotos: FotoSubida[];
  titulo: string;
}) {
  const router = useRouter();
  const [fotos, setFotos] = useState(inicial);
  const disponibles: FotoDisponible[] = fotos.map((f) => ({ url: f.url, alt: f.alt || null }));

  const guardar = useCallback(
    async (bloques: Bloque[], publicar: boolean) => {
      const r = await conVersion(() => guardarRelato(bloques, publicar), {
        error: "No se pudo guardar. Revisá la conexión.",
      });
      if (publicar && !r.error) {
        toast.success("Publicado. Ya se ve en el sitio.");
        router.refresh();
      }
      return r;
    },
    [router],
  );

  const subirFoto = useCallback(async (original: File) => {
    try {
      const archivo = await prepararImagen(original);
      const datos = new FormData();
      datos.set("archivo", archivo);
      const r = await conVersion(() => subirFotoDeNosotros(datos), { error: "No se pudo subir. Probá de nuevo." });
      if (!r.foto) return { error: r.error };
      const nueva = r.foto;
      setFotos((previas) => [nueva, ...previas]);
      return { foto: { url: nueva.url, alt: nueva.alt || null } };
    } catch {
      return { error: "No se pudo leer esa foto: probá con otra, en JPG o PNG." };
    }
  }, []);

  // Con el diálogo de todo el panel, no con el `confirm` del navegador.
  const [fotoABorrar, setFotoABorrar] = useState<FotoSubida | null>(null);

  async function borrar(f: FotoSubida) {
    setFotoABorrar(null);
    const r = await conVersion(() => borrarFotoDeNosotros(f.id), { error: "No se pudo borrar. Probá de nuevo en un momento." });
    if (r.error) {
      toast.error(r.error);
      return;
    }
    setFotos((previas) => previas.filter((x) => x.id !== f.id));
    toast.success("Foto borrada.");
  }

  return (
    <section className="tarjeta space-y-4 p-5" aria-labelledby="relato-titulo">
      <Confirmar
        abierto={fotoABorrar !== null}
        alCerrar={() => setFotoABorrar(null)}
        titulo="¿Borrar esta foto?"
        detalle="Si está en el texto, deja de verse en el sitio."
        confirmar="Borrar la foto"
        irreversible
        alConfirmar={() => fotoABorrar && void borrar(fotoABorrar)}
      />
      <div>
        <h2 id="relato-titulo" className="text-base font-semibold">
          El texto de la página
        </h2>
        <p className="text-sm text-muted-foreground">
          Se guarda solo mientras escribís. En el sitio cambia recién cuando tocás Publicar.
        </p>
      </div>
      <EditorDeBloques
        inicial={borrador}
        fotos={disponibles}
        guardar={guardar}
        subirFoto={subirFoto}
        sinPublicarInicial={sinPublicar}
        titulo={titulo}
        // La barra de arriba del panel mide 60 px (app/admin/layout.tsx).
        arriba={60}
      />
      {fotos.length > 0 && (
        <div className="space-y-2 border-t border-border pt-4">
          <h3 className="text-sm font-semibold">Fotos subidas</h3>
          <ul className="grid grid-cols-3 gap-2 sm:grid-cols-5 lg:grid-cols-8">
            {fotos.map((f) => (
              <li key={f.id} className="group relative aspect-square overflow-hidden rounded-lg bg-muted">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={f.url} alt={f.alt} className="h-full w-full object-cover" />
                <button
                  type="button"
                  onClick={() => setFotoABorrar(f)}
                  className="absolute right-1 top-1 flex h-8 w-8 items-center justify-center rounded-full bg-black/60 text-white opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:focus-visible:opacity-100"
                  aria-label="Borrar la foto"
                >
                  <Trash2 className="h-4 w-4" aria-hidden />
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

// --- las marcas ---

function Marcas({ inicial }: { inicial: Marca[] }) {
  const [marcas, setMarcas] = useState(inicial);
  const [editando, setEditando] = useState<string | "nueva" | null>(null);
  const [arrastrada, setArrastrada] = useState<string | null>(null);
  const [anuncio, setAnuncio] = useState("");
  const lista = useRef<HTMLUListElement>(null);
  const router = useRouter();

  async function guardarOrden(nuevas: Marca[], previas: Marca[]) {
    const r = await conVersion(() => ordenarPartners(nuevas.map((m) => m.id)), { error: "No se pudo guardar el orden. Probá de nuevo en un momento." });
    if (r.error) {
      toast.error(r.error);
      setMarcas(previas);
      router.refresh();
    }
  }

  function mover(id: string, paso: number) {
    const i = marcas.findIndex((m) => m.id === id);
    const j = i + paso;
    if (i < 0 || j < 0 || j >= marcas.length) return;
    const previas = marcas;
    const nuevas = [...marcas];
    [nuevas[i], nuevas[j]] = [nuevas[j], nuevas[i]];
    setMarcas(nuevas);
    setAnuncio(`${nuevas[j].nombre}: ${j + 1} de ${nuevas.length}`);
    void guardarOrden(nuevas, previas);
  }

  // Arrastrar con el mouse o el dedo (eventos de puntero): la fila sigue al
  // puntero y al soltar se guarda el orden entero.
  function empezarArrastre(e: React.PointerEvent, id: string) {
    if (e.button !== 0) return;
    e.preventDefault();
    const previas = marcas;
    let actuales = marcas;
    setArrastrada(id);
    const mientras = (ev: PointerEvent) => {
      const filas = Array.from(lista.current?.querySelectorAll<HTMLElement>("[data-marca]") ?? []);
      const destino = filas.findIndex((f) => {
        const r = f.getBoundingClientRect();
        return ev.clientY < r.top + r.height / 2;
      });
      const desde = actuales.findIndex((m) => m.id === id);
      let hasta = destino === -1 ? actuales.length - 1 : destino;
      if (hasta > desde) hasta -= 1;
      if (hasta === desde || desde < 0) return;
      const nuevas = [...actuales];
      const [m] = nuevas.splice(desde, 1);
      nuevas.splice(hasta, 0, m);
      actuales = nuevas;
      setMarcas(nuevas);
    };
    const fin = () => {
      window.removeEventListener("pointermove", mientras);
      window.removeEventListener("pointerup", fin);
      window.removeEventListener("pointercancel", fin);
      setArrastrada(null);
      if (actuales.map((m) => m.id).join() !== previas.map((m) => m.id).join()) void guardarOrden(actuales, previas);
    };
    window.addEventListener("pointermove", mientras);
    window.addEventListener("pointerup", fin);
    window.addEventListener("pointercancel", fin);
  }

  async function cambiarActiva(m: Marca, activa: boolean) {
    setMarcas((xs) => xs.map((x) => (x.id === m.id ? { ...x, activa } : x)));
    const datos = new FormData();
    datos.set("id", m.id);
    datos.set("nombre", m.nombre);
    datos.set("enlace", m.enlace ?? "");
    if (activa) datos.set("activa", "on");
    const r = await conVersion(() => guardarPartner(datos), { error: "No se pudo guardar. Probá de nuevo en un momento." });
    if (r.error) {
      toast.error(r.error);
      setMarcas((xs) => xs.map((x) => (x.id === m.id ? { ...x, activa: !activa } : x)));
    }
  }

  const [marcaASacar, setMarcaASacar] = useState<Marca | null>(null);

  async function borrar(m: Marca) {
    setMarcaASacar(null);
    const previas = marcas;
    setMarcas((xs) => xs.filter((x) => x.id !== m.id));
    const r = await conVersion(() => borrarPartner(m.id), { error: "No se pudo borrar. Probá de nuevo en un momento." });
    if (r.error) {
      toast.error(r.error);
      setMarcas(previas);
      return;
    }
    toast.success(`${m.nombre}, fuera.`);
  }

  function guardada(m: Marca, nueva: boolean) {
    setMarcas((xs) => (nueva ? [...xs, m] : xs.map((x) => (x.id === m.id ? m : x))));
    setEditando(null);
    toast.success(nueva ? `${m.nombre}, agregada.` : "Marca guardada.");
  }

  return (
    <section className="tarjeta space-y-4 p-5" aria-labelledby="marcas-titulo">
      <Confirmar
        abierto={marcaASacar !== null}
        alCerrar={() => setMarcaASacar(null)}
        titulo={`¿Sacar ${marcaASacar?.nombre ?? ""} de las marcas?`}
        detalle="Deja de verse en el sitio."
        confirmar="Sacar"
        peligro
        alConfirmar={() => marcaASacar && void borrar(marcaASacar)}
      />
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="marcas-titulo" className="text-base font-semibold">
            Marcas con las que trabajamos
          </h2>
          <p className="text-sm text-muted-foreground">
            Van en la portada y en Nosotros.
            <span className="pointer-coarse:hidden"> Arrastrá para ordenarlas.</span>
          </p>
        </div>
        <Button type="button" onClick={() => setEditando("nueva")} disabled={editando === "nueva"}>
          <Plus className="h-4 w-4" aria-hidden />
          Agregar marca
        </Button>
      </div>
      <p className="sr-only" aria-live="polite">
        {anuncio}
      </p>
      {editando === "nueva" && <FormMarca alGuardar={(m) => guardada(m, true)} alCancelar={() => setEditando(null)} />}
      {marcas.length === 0 && editando !== "nueva" ? (
        <p className="rounded-xl bg-muted/50 p-6 text-center text-sm text-muted-foreground">
          Todavía no hay marcas. Tocá Agregar marca.
        </p>
      ) : (
        <ul ref={lista} className="divide-y divide-border rounded-xl border border-border">
          {marcas.map((m, i) =>
            editando === m.id ? (
              <li key={m.id} data-marca className="p-3">
                <FormMarca marca={m} alGuardar={(x) => guardada(x, false)} alCancelar={() => setEditando(null)} />
              </li>
            ) : (
              <li
                key={m.id}
                data-marca
                className={`flex items-center gap-3 p-3 ${arrastrada === m.id ? "bg-muted shadow-lg" : ""} ${
                  m.activa ? "" : "opacity-60"
                }`}
              >
                <button
                  type="button"
                  onPointerDown={(e) => empezarArrastre(e, m.id)}
                  onKeyDown={(e) => {
                    if (e.key === "ArrowUp") {
                      e.preventDefault();
                      mover(m.id, -1);
                    } else if (e.key === "ArrowDown") {
                      e.preventDefault();
                      mover(m.id, 1);
                    }
                  }}
                  className="flex h-11 w-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-muted-foreground hover:bg-muted active:cursor-grabbing"
                  aria-label={`Mover ${m.nombre} (flechas arriba y abajo)`}
                >
                  <GripVertical className="h-5 w-5" aria-hidden />
                </button>
                <span className="flex h-12 w-20 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-white p-1.5">
                  {m.logoUrl ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={m.logoUrl} alt="" className="max-h-full max-w-full object-contain" />
                  ) : (
                    <span className="text-center text-sm font-semibold leading-tight text-neutral-600">
                      Sin logo
                    </span>
                  )}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold">{m.nombre}</span>
                  <span className="block truncate text-sm text-muted-foreground">{m.enlace ?? "Sin enlace"}</span>
                </span>
                <span className="hidden gap-1 sm:flex">
                  <Button type="button" size="icon" variant="ghost" onClick={() => mover(m.id, -1)} disabled={i === 0} aria-label="Subir">
                    <ArrowUp className="h-4 w-4" aria-hidden />
                  </Button>
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    onClick={() => mover(m.id, 1)}
                    disabled={i === marcas.length - 1}
                    aria-label="Bajar"
                  >
                    <ArrowDown className="h-4 w-4" aria-hidden />
                  </Button>
                </span>
                <Switch
                  checked={m.activa}
                  onCheckedChange={(v) => void cambiarActiva(m, v)}
                  aria-label={m.activa ? `${m.nombre}: se ve en el sitio` : `${m.nombre}: oculta`}
                />
                <Button type="button" size="icon" variant="ghost" onClick={() => setEditando(m.id)} aria-label={`Editar ${m.nombre}`}>
                  <Pencil className="h-4 w-4" aria-hidden />
                </Button>
                <Button type="button" size="icon" variant="ghost" onClick={() => setMarcaASacar(m)} aria-label={`Sacar ${m.nombre}`}>
                  <Trash2 className="h-4 w-4" aria-hidden />
                </Button>
              </li>
            ),
          )}
        </ul>
      )}
    </section>
  );
}

function FormMarca({
  marca,
  alGuardar,
  alCancelar,
}: {
  marca?: Marca;
  alGuardar: (m: Marca) => void;
  alCancelar: () => void;
}) {
  const [nombre, setNombre] = useState(marca?.nombre ?? "");
  const [enlace, setEnlace] = useState(marca?.enlace ?? "");
  const [logo, setLogo] = useState<File | null>(null);
  const [vista, setVista] = useState<string | null>(marca?.logoUrl ?? null);
  const [quitar, setQuitar] = useState(false);
  const [error, setError] = useState<{ campo?: string; texto: string } | null>(null);
  const [guardando, startGuardar] = useTransition();
  const entrada = useRef<HTMLInputElement>(null);


  function guardar(e: React.FormEvent) {
    e.preventDefault();
    startGuardar(async () => {
      const datos = new FormData();
      if (marca) datos.set("id", marca.id);
      datos.set("nombre", nombre);
      datos.set("enlace", enlace);
      if (marca ? marca.activa : true) datos.set("activa", "on");
      if (logo) datos.set("logo", logo);
      if (quitar) datos.set("quitarLogo", "on");
      const r = await conVersion(() => guardarPartner(datos), { error: "No se pudo guardar. Revisá la conexión." });
      if (r.error || !r.id) {
        setError({ campo: r.campo, texto: r.error ?? "No se pudo guardar. Probá de nuevo en un momento." });
        return;
      }
      alGuardar({
        id: r.id,
        nombre: nombre.trim(),
        enlace: enlace.trim() || null,
        activa: marca ? marca.activa : true,
        logoUrl: quitar ? null : logo ? (vista ?? null) : (marca?.logoUrl ?? null),
      });
    });
  }

  return (
    <form onSubmit={guardar} className="grid gap-4 rounded-xl bg-muted/40 p-4 sm:grid-cols-[auto_1fr]">
      <div className="flex flex-col items-center gap-2">
        <button
          type="button"
          onClick={() => entrada.current?.click()}
          className="flex h-24 w-36 items-center justify-center overflow-hidden rounded-lg border-2 border-dashed border-border bg-white p-2 text-sm text-neutral-500 transition-colors hover:border-accion"
          aria-label="Elegir el logo"
        >
          {vista && !quitar ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={vista} alt="" className="max-h-full max-w-full object-contain" />
          ) : (
            <span className="flex flex-col items-center gap-1">
              <ImagePlus className="h-5 w-5" aria-hidden />
              Logo
            </span>
          )}
        </button>
        {vista && !quitar && (
          <button
            type="button"
            className="text-xs font-medium text-muted-foreground underline"
            onClick={() => {
              setQuitar(true);
              setLogo(null);
            }}
          >
            Sacar el logo
          </button>
        )}
        <input
          ref={entrada}
          type="file"
          accept="image/*"
          className="sr-only"
          aria-label="Logo de la marca"
          onChange={async (e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (!f) return;
            try {
              const lista = await prepararImagen(f);
              setLogo(lista);
              setVista(URL.createObjectURL(lista));
              setQuitar(false);
            } catch {
              setError({ campo: "logo", texto: "No se pudo leer esa imagen." });
            }
          }}
        />
      </div>
      <div className="space-y-3">
        <div className="space-y-1.5">
          <Label htmlFor={`marca-nombre-${marca?.id ?? "nueva"}`}>Nombre</Label>
          <Input
            id={`marca-nombre-${marca?.id ?? "nueva"}`}
            value={nombre}
            maxLength={80}
            onChange={(e) => setNombre(e.target.value)}
            autoFocus
            aria-invalid={error?.campo === "nombre" || undefined}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={`marca-enlace-${marca?.id ?? "nueva"}`}>Sitio de la marca (opcional)</Label>
          <Input
            id={`marca-enlace-${marca?.id ?? "nueva"}`}
            value={enlace}
            maxLength={300}
            placeholder="https://…"
            inputMode="url"
            onChange={(e) => setEnlace(e.target.value)}
            aria-invalid={error?.campo === "enlace" || undefined}
          />
        </div>
        {error && (
          <p role="alert" className="text-sm font-medium text-destructive">
            {error.texto}
          </p>
        )}
        <div className="flex gap-2">
          <Button type="submit" disabled={guardando || nombre.trim().length < 2}>
            {guardando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden />}
            {marca ? "Guardar" : "Agregar"}
          </Button>
          <Button type="button" variant="ghost" onClick={alCancelar}>
            Cancelar
          </Button>
        </div>
      </div>
    </form>
  );
}
