"use client";

import Image from "next/image";
import { useCallback, useEffect, useRef, useState, useTransition } from "react";
import {
  ArrowDown,
  ArrowUp,
  Bold,
  Check,
  CircleAlert,
  Copy,
  Eye,
  GripVertical,
  Heading2,
  Images,
  ImagePlus,
  Italic,
  Link2,
  Loader2,
  Minus,
  MousePointerClick,
  PenLine,
  Pilcrow,
  Plus,
  Quote,
  Trash2,
  Clapperboard as Youtube,
  Image as IconoImagen,
} from "lucide-react";
import {
  bloqueVacio,
  enlaceSeguro,
  estaVacio,
  idDeYoutube,
  nuevoId,
  type Bloque,
  type FotoDisponible,
  type TipoDeBloque,
} from "@/lib/bloques/bloques";
import { VistaDeBloques } from "./vista";

/**
 * Un editor por bloques, al estilo de Notion o Medium pero acotado: títulos,
 * párrafos con negrita, cursiva y enlaces, fotos, galerías, citas, botones,
 * separadores y videos de YouTube.
 *
 * Genérico: no sabe de eventos. Quien lo usa le da las fotos disponibles,
 * cómo guardar y, si quiere, cómo subir una foto en el momento. Guarda solo
 * como borrador un rato después de cada cambio (nada se pierde si se cierra
 * la pestaña) y «Publicar» es lo único que cambia lo que ve el sitio.
 *
 * Los bloques se reordenan arrastrando la manija o con Alt + ↑/↓ desde
 * cualquier campo del bloque; se duplican y se borran desde su barra.
 */

export interface ResultadoDeGuardar {
  error?: string;
  sinPublicar?: boolean;
}

const TIPOS: { tipo: TipoDeBloque; nombre: string; icono: React.ComponentType<{ className?: string }> }[] = [
  { tipo: "parrafo", nombre: "Párrafo", icono: Pilcrow },
  { tipo: "titulo", nombre: "Título", icono: Heading2 },
  { tipo: "foto", nombre: "Foto", icono: IconoImagen },
  { tipo: "galeria", nombre: "Galería", icono: Images },
  { tipo: "cita", nombre: "Destacado", icono: Quote },
  { tipo: "boton", nombre: "Botón", icono: MousePointerClick },
  { tipo: "video", nombre: "Video", icono: Youtube },
  { tipo: "separador", nombre: "Separador", icono: Minus },
];

const ESPERA_AUTOGUARDADO = 1500;

export function EditorDeBloques({
  inicial,
  fotos,
  guardar,
  subirFoto,
  sinPublicarInicial,
  titulo,
  arriba = 0,
}: {
  inicial: Bloque[];
  fotos: FotoDisponible[];
  guardar: (bloques: Bloque[], publicar: boolean) => Promise<ResultadoDeGuardar>;
  /** Sube una foto y la devuelve lista para usar (o el error). */
  subirFoto?: (archivo: File) => Promise<{ error?: string; foto?: FotoDisponible }>;
  sinPublicarInicial: boolean;
  /** De qué es el texto, para la vista previa. */
  titulo: string;
  /** Cuánto ocupa la barra fija de la pantalla que lo contiene (px): la del editor se pega debajo. */
  arriba?: number;
}) {
  const [bloques, setBloques] = useState<Bloque[]>(inicial);
  const [modo, setModo] = useState<"escribir" | "ver">("escribir");
  const [estado, setEstado] = useState<"guardado" | "pendiente" | "guardando" | "error">("guardado");
  const [error, setError] = useState<string | null>(null);
  const [sinPublicar, setSinPublicar] = useState(sinPublicarInicial);
  const [publicando, startPublicar] = useTransition();
  const [aviso, setAviso] = useState<string | null>(null);
  const [fotosExtra, setFotosExtra] = useState<FotoDisponible[]>([]);
  const ultimoGuardado = useRef(JSON.stringify(inicial));
  const enCurso = useRef<Promise<unknown> | null>(null);
  const [arrastrado, setArrastrado] = useState<string | null>(null);
  const [destino, setDestino] = useState<string | null>(null);
  // A qué bloque llevar el foco después del próximo render (al agregar,
  // mover o borrar): sin esto el foco se pierde y el teclado queda a la deriva.
  const enfocar = useRef<string | null>(null);
  const setEnfocar = (id: string | null) => {
    enfocar.current = id;
  };

  const todasLasFotos = [...fotos, ...fotosExtra.filter((f) => !fotos.some((g) => g.url === f.url))];

  const guardarAhora = useCallback(
    async (lista: Bloque[]) => {
      const json = JSON.stringify(lista);
      if (json === ultimoGuardado.current) {
        setEstado("guardado");
        return true;
      }
      setEstado("guardando");
      const p = guardar(lista, false);
      enCurso.current = p;
      const r = await p.catch(() => ({ error: "No se pudo guardar. Revisá la conexión." }) as ResultadoDeGuardar);
      if (r.error) {
        setEstado("error");
        setError(r.error);
        return false;
      }
      ultimoGuardado.current = json;
      setError(null);
      setEstado("guardado");
      if (r.sinPublicar !== undefined) setSinPublicar(r.sinPublicar);
      return true;
    },
    [guardar],
  );

  // El borrador se guarda solo, un rato después del último cambio.
  useEffect(() => {
    if (JSON.stringify(bloques) === ultimoGuardado.current) return;
    setEstado("pendiente");
    const t = setTimeout(() => void guardarAhora(bloques), ESPERA_AUTOGUARDADO);
    return () => clearTimeout(t);
  }, [bloques, guardarAhora]);

  // Si se cierra la pestaña con algo sin guardar, el navegador pregunta.
  useEffect(() => {
    function antes(e: BeforeUnloadEvent) {
      if (JSON.stringify(bloques) !== ultimoGuardado.current) e.preventDefault();
    }
    window.addEventListener("beforeunload", antes);
    return () => window.removeEventListener("beforeunload", antes);
  }, [bloques]);

  useEffect(() => {
    const id = enfocar.current;
    if (!id) return;
    enfocar.current = null;
    document.querySelector<HTMLElement>(`[data-bloque="${id}"] :is(textarea, input, button[data-elegir])`)?.focus();
  });

  function cambiar(id: string, parcial: Partial<Bloque>) {
    setBloques((l) => l.map((b) => (b.id === id ? { ...b, ...parcial } : b)));
  }

  function agregar(tipo: TipoDeBloque, despuesDe?: string) {
    const nuevo = bloqueVacio(tipo);
    setBloques((l) => {
      if (!despuesDe) return [...l, nuevo];
      const i = l.findIndex((b) => b.id === despuesDe);
      return [...l.slice(0, i + 1), nuevo, ...l.slice(i + 1)];
    });
    setEnfocar(nuevo.id);
  }

  function mover(id: string, paso: number) {
    setBloques((l) => {
      const i = l.findIndex((b) => b.id === id);
      const j = i + paso;
      if (i < 0 || j < 0 || j >= l.length) return l;
      const copia = [...l];
      [copia[i], copia[j]] = [copia[j], copia[i]];
      return copia;
    });
    setAviso(paso < 0 ? "Bloque movido hacia arriba." : "Bloque movido hacia abajo.");
  }

  function soltarSobre(idDestino: string) {
    if (!arrastrado || arrastrado === idDestino) return;
    setBloques((l) => {
      const desde = l.findIndex((b) => b.id === arrastrado);
      const hasta = l.findIndex((b) => b.id === idDestino);
      if (desde < 0 || hasta < 0) return l;
      const copia = [...l];
      const [b] = copia.splice(desde, 1);
      copia.splice(hasta, 0, b);
      return copia;
    });
    setAviso("Bloque movido.");
  }

  function duplicar(id: string) {
    const i = bloques.findIndex((b) => b.id === id);
    if (i < 0) return;
    const copia: Bloque = { ...structuredClone(bloques[i]), id: nuevoId() };
    setBloques([...bloques.slice(0, i + 1), copia, ...bloques.slice(i + 1)]);
    setEnfocar(copia.id);
    setAviso("Bloque duplicado.");
  }

  function borrar(id: string) {
    const i = bloques.findIndex((b) => b.id === id);
    const vecino = bloques[i + 1] ?? bloques[i - 1];
    setBloques(bloques.filter((b) => b.id !== id));
    if (vecino) setEnfocar(vecino.id);
    setAviso("Bloque borrado.");
  }

  function publicar() {
    startPublicar(async () => {
      if (enCurso.current) await enCurso.current.catch(() => null);
      setEstado("guardando");
      const r = await guardar(bloques, true).catch(
        () => ({ error: "No se pudo publicar. Revisá la conexión." }) as ResultadoDeGuardar,
      );
      if (r.error) {
        setEstado("error");
        setError(r.error);
        return;
      }
      ultimoGuardado.current = JSON.stringify(bloques);
      setEstado("guardado");
      setError(null);
      setSinPublicar(false);
      setAviso("Publicado: ya se ve en el sitio.");
    });
  }

  const vacios = bloques.filter(estaVacio).length;

  return (
    <div className="space-y-4">
      {/* La barra queda a mano mientras se escribe un texto largo. */}
      <div style={{ top: arriba }} className="sticky z-20 -mx-1 flex flex-wrap items-center gap-2 rounded-xl bg-background/90 px-1 py-2 backdrop-blur supports-[backdrop-filter]:bg-background/75">
        <div role="tablist" aria-label="Modo" className="inline-flex rounded-lg bg-muted p-1">
          {(
            [
              ["escribir", "Escribir", PenLine],
              ["ver", "Vista previa", Eye],
            ] as const
          ).map(([m, nombre, Icono]) => (
            <button
              key={m}
              type="button"
              role="tab"
              aria-selected={modo === m}
              onClick={() => setModo(m)}
              className={`inline-flex h-9 items-center gap-1.5 rounded-md px-3 text-sm font-medium transition-colors ${
                modo === m ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <Icono className="h-4 w-4" aria-hidden />
              {nombre}
            </button>
          ))}
        </div>

        <EstadoDeGuardado estado={estado} error={error} reintentar={() => void guardarAhora(bloques)} />

        <button
          type="button"
          onClick={publicar}
          disabled={publicando || (!sinPublicar && estado === "guardado")}
          className="boton-accion ml-auto inline-flex h-10 items-center gap-2 rounded-lg px-4 text-base font-semibold disabled:opacity-50"
        >
          {publicando ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> : <Check className="h-4 w-4" aria-hidden />}
          {/* Sin nada escrito no hay nada publicado: decía «Publicado» con la
              crónica vacía (panel sin objeciones, 17/12/2026). */}
          {!sinPublicar && estado === "guardado" && bloques.length > 0 ? "Publicado" : "Publicar"}
        </button>
      </div>

      <p className="sr-only" aria-live="polite">
        {aviso}
      </p>

      {modo === "ver" ? (
        <div className="rounded-2xl bg-sitio-alt px-4 py-10 sm:px-10">
          {bloques.some((b) => !estaVacio(b)) ? (
            <VistaDeBloques bloques={bloques} fotos={todasLasFotos} titulo={titulo} />
          ) : (
            <p className="py-10 text-center text-muted-foreground">Todavía no hay nada escrito.</p>
          )}
        </div>
      ) : (
        <>
          {bloques.length === 0 ? (
            <div className="rounded-2xl border-2 border-dashed px-6 py-10 text-center">
              <p className="text-lg font-medium">Contá cómo fue</p>
              <p className="mx-auto mt-1 max-w-md text-muted-foreground">
                Empezá con un párrafo, sumá fotos de la galería y una frase destacada.
              </p>
              <div className="mx-auto mt-6 max-w-xl">
                <Paleta alElegir={(t) => agregar(t)} />
              </div>
            </div>
          ) : (
            <ol className="space-y-3">
              {bloques.map((b, i) => (
                <li
                  key={b.id}
                  data-bloque={b.id}
                  onDragOver={(e) => {
                    if (!arrastrado) return;
                    e.preventDefault();
                    setDestino(b.id);
                  }}
                  onDragLeave={() => setDestino((d) => (d === b.id ? null : d))}
                  onDrop={(e) => {
                    e.preventDefault();
                    soltarSobre(b.id);
                    setArrastrado(null);
                    setDestino(null);
                  }}
                  onKeyDown={(e) => {
                    if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
                      e.preventDefault();
                      mover(b.id, e.key === "ArrowUp" ? -1 : 1);
                      setEnfocar(b.id);
                    }
                  }}
                  className={`group/bloque relative rounded-xl border bg-card transition-shadow ${
                    arrastrado === b.id ? "opacity-40" : ""
                  } ${destino === b.id && arrastrado !== b.id ? "ring-2 ring-brand-orange" : ""}`}
                >
                  <BarraDelBloque
                    b={b}
                    posicion={i}
                    total={bloques.length}
                    alArrastrar={(v) => setArrastrado(v ? b.id : null)}
                    mover={(p) => mover(b.id, p)}
                    duplicar={() => duplicar(b.id)}
                    borrar={() => borrar(b.id)}
                  />
                  <div className="px-4 pb-4 sm:px-5">
                    <CamposDelBloque
                      b={b}
                      cambiar={(p) => cambiar(b.id, p)}
                      fotos={todasLasFotos}
                      subirFoto={
                        subirFoto
                          ? async (archivo) => {
                              const r = await subirFoto(archivo);
                              if (r.foto) setFotosExtra((l) => [...l, r.foto!]);
                              return r;
                            }
                          : undefined
                      }
                    />
                  </div>
                  <AgregarEntre alElegir={(t) => agregar(t, b.id)} />
                </li>
              ))}
            </ol>
          )}

          {bloques.length > 0 && (
            <div className="rounded-xl border border-dashed p-3">
              <p className="mb-2 px-1 text-sm font-medium text-muted-foreground">Agregar al final</p>
              <Paleta alElegir={(t) => agregar(t)} />
            </div>
          )}
          {vacios > 0 && (
            <p className="text-sm text-muted-foreground">
              {vacios === 1 ? "Un bloque vacío no se publica." : `${vacios} bloques vacíos no se publican.`}
            </p>
          )}
        </>
      )}
    </div>
  );
}

function EstadoDeGuardado({
  estado,
  error,
  reintentar,
}: {
  estado: "guardado" | "pendiente" | "guardando" | "error";
  error: string | null;
  reintentar: () => void;
}) {
  if (estado === "error") {
    return (
      <p role="alert" className="flex min-w-0 flex-1 items-center gap-1.5 text-sm text-destructive">
        <CircleAlert className="h-4 w-4 shrink-0" aria-hidden />
        <span className="min-w-0">{error}</span>
        <button type="button" onClick={reintentar} className="shrink-0 font-medium underline underline-offset-2">
          Reintentar
        </button>
      </p>
    );
  }
  return (
    <p className="flex items-center gap-1.5 text-sm text-muted-foreground" aria-live="polite">
      {estado === "guardando" ? (
        <>
          <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden /> Guardando borrador…
        </>
      ) : estado === "pendiente" ? (
        "Cambios sin guardar"
      ) : (
        <>
          <Check className="h-3.5 w-3.5" aria-hidden /> Borrador guardado
        </>
      )}
    </p>
  );
}

function Paleta({ alElegir }: { alElegir: (t: TipoDeBloque) => void }) {
  return (
    <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
      {TIPOS.map(({ tipo, nombre, icono: Icono }) => (
        <button
          key={tipo}
          type="button"
          onClick={() => alElegir(tipo)}
          className="flex h-11 items-center gap-2 rounded-lg px-3 text-left text-sm font-medium transition-colors hover:bg-muted focus-visible:bg-muted"
        >
          <Icono className="h-4 w-4 text-brand-orange" aria-hidden />
          {nombre}
        </button>
      ))}
    </div>
  );
}

/** El «+» entre bloques: aparece al pasar por el bloque o con el teclado. */
function AgregarEntre({ alElegir }: { alElegir: (t: TipoDeBloque) => void }) {
  const [abierto, setAbierto] = useState(false);
  return (
    <div className="relative">
      {abierto ? (
        <div className="border-t bg-muted/30 p-2">
          <div className="mb-1 flex items-center justify-between px-1">
            <span className="text-sm font-medium text-muted-foreground">Agregar abajo</span>
            <button type="button" onClick={() => setAbierto(false)} className="text-sm text-muted-foreground underline">
              Cancelar
            </button>
          </div>
          <Paleta
            alElegir={(t) => {
              setAbierto(false);
              alElegir(t);
            }}
          />
        </div>
      ) : (
        <button
          type="button"
          onClick={() => setAbierto(true)}
          aria-label="Agregar un bloque abajo"
          className="absolute -bottom-4 left-1/2 z-10 grid h-8 w-8 -translate-x-1/2 place-items-center rounded-full border bg-card text-muted-foreground opacity-0 shadow-sm transition-opacity hover:text-brand-orange focus-visible:opacity-100 group-hover/bloque:opacity-100 group-focus-within/bloque:opacity-100 [@media(hover:none)]:opacity-100"
        >
          <Plus className="h-4 w-4" />
        </button>
      )}
    </div>
  );
}

function BarraDelBloque({
  b,
  posicion,
  total,
  alArrastrar,
  mover,
  duplicar,
  borrar,
}: {
  b: Bloque;
  posicion: number;
  total: number;
  alArrastrar: (v: boolean) => void;
  mover: (paso: number) => void;
  duplicar: () => void;
  borrar: () => void;
}) {
  const tipo = TIPOS.find((t) => t.tipo === b.tipo)!;
  const Icono = tipo.icono;
  const boton =
    "grid h-9 w-9 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-30";
  return (
    <div className="flex items-center gap-1 px-2 pt-2">
      <span
        draggable
        onDragStart={(e) => {
          e.dataTransfer.effectAllowed = "move";
          e.dataTransfer.setData("text/plain", b.id);
          const li = (e.currentTarget as HTMLElement).closest("li");
          if (li) e.dataTransfer.setDragImage(li, 24, 24);
          alArrastrar(true);
        }}
        onDragEnd={() => alArrastrar(false)}
        className="grid h-9 w-7 cursor-grab place-items-center rounded-md text-muted-foreground hover:bg-muted active:cursor-grabbing"
        title="Arrastrá para mover (o Alt + ↑/↓)"
        aria-hidden
      >
        <GripVertical className="h-4 w-4" />
      </span>
      <span className="flex items-center gap-1.5 text-sm font-medium text-muted-foreground">
        <Icono className="h-4 w-4 text-brand-orange" aria-hidden />
        {tipo.nombre}
        <span className="sr-only">, bloque {posicion + 1} de {total}</span>
      </span>
      <div className="ml-auto flex items-center">
        <button type="button" className={boton} onClick={() => mover(-1)} disabled={posicion === 0} aria-label="Subir el bloque">
          <ArrowUp className="h-4 w-4" />
        </button>
        <button type="button" className={boton} onClick={() => mover(1)} disabled={posicion === total - 1} aria-label="Bajar el bloque">
          <ArrowDown className="h-4 w-4" />
        </button>
        <button type="button" className={boton} onClick={duplicar} aria-label="Duplicar el bloque">
          <Copy className="h-4 w-4" />
        </button>
        <button type="button" className={`${boton} hover:text-destructive`} onClick={borrar} aria-label="Borrar el bloque">
          <Trash2 className="h-4 w-4" />
        </button>
      </div>
    </div>
  );
}

const campo =
  "w-full rounded-lg border-0 bg-muted/60 px-3 py-2.5 text-base shadow-[inset_0_1px_2px_rgb(0_0_0/0.06)] outline-none transition-colors placeholder:text-muted-foreground/70 focus:bg-muted focus:ring-2 focus:ring-brand-orange/50";

function CamposDelBloque({
  b,
  cambiar,
  fotos,
  subirFoto,
}: {
  b: Bloque;
  cambiar: (p: Partial<Bloque>) => void;
  fotos: FotoDisponible[];
  subirFoto?: (archivo: File) => Promise<{ error?: string; foto?: FotoDisponible }>;
}) {
  switch (b.tipo) {
    case "titulo":
      return (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <div role="radiogroup" aria-label="Tamaño del título" className="inline-flex shrink-0 rounded-lg bg-muted p-1">
            {([2, 3] as const).map((n) => (
              <button
                key={n}
                type="button"
                role="radio"
                aria-checked={(b.nivel ?? 2) === n}
                onClick={() => cambiar({ nivel: n })}
                className={`h-8 rounded-md px-3 text-sm font-medium ${(b.nivel ?? 2) === n ? "bg-card shadow-sm" : "text-muted-foreground"}`}
              >
                {n === 2 ? "Grande" : "Chico"}
              </button>
            ))}
          </div>
          <input
            value={b.texto ?? ""}
            onChange={(e) => cambiar({ texto: e.target.value })}
            maxLength={140}
            placeholder="Un título"
            aria-label="Título"
            className={`${campo} font-semibold ${(b.nivel ?? 2) === 2 ? "text-xl" : "text-lg"}`}
          />
        </div>
      );
    case "parrafo":
      return <CampoParrafo valor={b.texto ?? ""} alCambiar={(texto) => cambiar({ texto })} />;
    case "cita":
      return (
        <div className="space-y-2">
          <AreaQueCrece
            valor={b.texto ?? ""}
            alCambiar={(texto) => cambiar({ texto })}
            maxLength={400}
            placeholder="Una frase que se lea grande"
            etiqueta="Frase destacada"
            className={`${campo} text-xl font-semibold text-acento-sobre-claro`}
          />
          <input
            value={b.autor ?? ""}
            onChange={(e) => cambiar({ autor: e.target.value })}
            maxLength={80}
            placeholder="Quién lo dijo (opcional)"
            aria-label="Quién lo dijo"
            className={campo}
          />
        </div>
      );
    case "boton": {
      const enlace = b.enlace?.trim() ?? "";
      const malo = enlace !== "" && !enlaceSeguro(enlace);
      return (
        <div className="grid gap-2 sm:grid-cols-[1fr_1.4fr]">
          <input
            value={b.texto ?? ""}
            onChange={(e) => cambiar({ texto: e.target.value })}
            maxLength={40}
            placeholder="Lo que dice el botón"
            aria-label="Texto del botón"
            className={`${campo} font-semibold`}
          />
          <div>
            <input
              value={b.enlace ?? ""}
              onChange={(e) => cambiar({ enlace: e.target.value })}
              placeholder="/catalogo o https://…"
              aria-label="A dónde lleva"
              aria-invalid={malo}
              inputMode="url"
              className={`${campo} ${malo ? "ring-2 ring-destructive/60" : ""}`}
            />
            {malo && (
              <p className="mt-1 text-sm text-destructive">Usá una dirección del sitio («/catalogo») o una completa («https://…»).</p>
            )}
          </div>
        </div>
      );
    }
    case "video": {
      const valor = b.youtube ?? "";
      const id = idDeYoutube(valor);
      return (
        <div className="space-y-2">
          <input
            value={valor}
            onChange={(e) => cambiar({ youtube: e.target.value })}
            placeholder="Pegá el enlace de YouTube"
            aria-label="Enlace del video de YouTube"
            aria-invalid={valor !== "" && !id}
            inputMode="url"
            className={campo}
          />
          {valor !== "" && !id && <p className="text-sm text-destructive">Ese enlace no es de un video de YouTube.</p>}
          {id && (
            <div className="relative aspect-video w-full max-w-sm overflow-hidden rounded-lg bg-black">
              {/* La miniatura de YouTube: no se carga el reproductor en el panel. */}
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={`https://i.ytimg.com/vi/${id}/hqdefault.jpg`} alt="" className="h-full w-full object-cover" />
              <Youtube className="absolute left-1/2 top-1/2 h-12 w-12 -translate-x-1/2 -translate-y-1/2 text-white drop-shadow" aria-hidden />
            </div>
          )}
        </div>
      );
    }
    case "separador":
      return (
        <div className="flex justify-center gap-3 py-2 text-brand-orange" aria-hidden>
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
          <span className="h-1.5 w-1.5 rounded-full bg-current" />
        </div>
      );
    case "foto":
      return <CampoFoto b={b} cambiar={cambiar} fotos={fotos} subirFoto={subirFoto} />;
    case "galeria":
      return <CampoGaleria b={b} cambiar={cambiar} fotos={fotos} subirFoto={subirFoto} />;
  }
}

/** Un textarea que crece con lo que se escribe: un párrafo no tiene scroll propio. */
function AreaQueCrece({
  valor,
  alCambiar,
  etiqueta,
  className,
  placeholder,
  maxLength,
  areaRef,
  onKeyDown,
  marcas = false,
}: {
  valor: string;
  alCambiar: (v: string) => void;
  etiqueta: string;
  className: string;
  placeholder?: string;
  maxLength?: number;
  areaRef?: React.RefObject<HTMLTextAreaElement | null>;
  onKeyDown?: React.KeyboardEventHandler<HTMLTextAreaElement>;
  /** Las marcas de formato apenas visibles y la negrita en negrita. */
  marcas?: boolean;
}) {
  const propia = useRef<HTMLTextAreaElement>(null);
  const ref = areaRef ?? propia;
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  }, [valor, ref]);
  const area = (
    <textarea
      ref={ref}
      value={valor}
      onChange={(e) => alCambiar(e.target.value)}
      onKeyDown={onKeyDown}
      rows={2}
      maxLength={maxLength}
      placeholder={placeholder}
      aria-label={etiqueta}
      className={`${className} resize-none overflow-hidden leading-relaxed ${
        marcas ? "relative !bg-transparent text-transparent caret-foreground selection:bg-brand-orange/25 selection:text-transparent" : ""
      }`}
    />
  );
  if (!marcas) return area;
  /*
   * «¿Qué son esos asteriscos?» (objeciones de la dueña, 21/12): el párrafo
   * guarda «**negrita**», y en el campo se veían los asteriscos como texto.
   * Debajo del campo, que queda transparente, va una copia con las marcas
   * apenas visibles y lo marcado en negrita. La negrita es una sombra del
   * mismo color y no `font-bold`: el ancho de cada letra no cambia y la
   * copia queda letra por letra debajo de lo que se escribe.
   */
  return (
    <div className="relative">
      <div
        aria-hidden
        className={`${className} pointer-events-none absolute inset-0 overflow-hidden whitespace-pre-wrap break-words leading-relaxed`}
      >
        {conMarcasSuaves(valor)}
        {"\u200b"}
      </div>
      {area}
    </div>
  );
}

/** «**hola** y [esto](/catalogo)» con las marcas tenues: lo que ve quien escribe. */
function conMarcasSuaves(texto: string): React.ReactNode[] {
  const marca = "text-muted-foreground/45";
  const negrita = { textShadow: "0.35px 0 0 currentColor, -0.35px 0 0 currentColor" };
  const partes: React.ReactNode[] = [];
  const patron = /\*\*([^*\n]+)\*\*|_([^_\n]+)_|\[([^\]\n]+)\]\(([^)\s]+)\)/g;
  let desde = 0;
  let m: RegExpExecArray | null;
  while ((m = patron.exec(texto))) {
    if (m.index > desde) partes.push(texto.slice(desde, m.index));
    const k = m.index;
    if (m[1] !== undefined) {
      partes.push(
        <span key={k}>
          <span className={marca}>**</span>
          <span style={negrita}>{m[1]}</span>
          <span className={marca}>**</span>
        </span>,
      );
    } else if (m[2] !== undefined) {
      partes.push(
        <span key={k}>
          <span className={marca}>_</span>
          {m[2]}
          <span className={marca}>_</span>
        </span>,
      );
    } else {
      partes.push(
        <span key={k}>
          <span className={marca}>[</span>
          <span className="text-acento-texto underline underline-offset-2">{m[3]}</span>
          <span className={marca}>]({m[4]})</span>
        </span>,
      );
    }
    desde = patron.lastIndex;
  }
  if (desde < texto.length) partes.push(texto.slice(desde));
  return partes;
}

/**
 * El párrafo: negrita (Ctrl/⌘ + B), cursiva (Ctrl/⌘ + I) y enlace (Ctrl/⌘ +
 * K) envuelven lo seleccionado con su marca. Se ve la marca mientras se
 * escribe y el resultado en la vista previa.
 */
function CampoParrafo({ valor, alCambiar }: { valor: string; alCambiar: (v: string) => void }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const [pidiendoEnlace, setPidiendoEnlace] = useState<{ desde: number; hasta: number } | null>(null);
  const [enlace, setEnlace] = useState("");

  function envolver(antes: string, despues: string) {
    const el = ref.current;
    if (!el) return;
    const { selectionStart: a, selectionEnd: z } = el;
    const elegido = valor.slice(a, z) || "texto";
    const nuevo = valor.slice(0, a) + antes + elegido + despues + valor.slice(z);
    alCambiar(nuevo);
    requestAnimationFrame(() => {
      el.focus();
      el.setSelectionRange(a + antes.length, a + antes.length + elegido.length);
    });
  }

  function pedirEnlace() {
    const el = ref.current;
    if (!el) return;
    setPidiendoEnlace({ desde: el.selectionStart, hasta: el.selectionEnd });
    setEnlace("");
  }

  function ponerEnlace() {
    if (!pidiendoEnlace) return;
    const seguro = enlaceSeguro(enlace);
    if (!seguro) return;
    const { desde, hasta } = pidiendoEnlace;
    const texto = valor.slice(desde, hasta) || "este enlace";
    alCambiar(`${valor.slice(0, desde)}[${texto}](${seguro})${valor.slice(hasta)}`);
    setPidiendoEnlace(null);
    requestAnimationFrame(() => ref.current?.focus());
  }

  const boton =
    "grid h-9 w-9 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground";
  const enlaceMalo = enlace.trim() !== "" && !enlaceSeguro(enlace);

  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-0.5" role="toolbar" aria-label="Formato del párrafo">
        <button type="button" className={boton} onClick={() => envolver("**", "**")} aria-label="Negrita (Ctrl + B)" title="Negrita (Ctrl + B)">
          <Bold className="h-4 w-4" />
        </button>
        <button type="button" className={boton} onClick={() => envolver("_", "_")} aria-label="Cursiva (Ctrl + I)" title="Cursiva (Ctrl + I)">
          <Italic className="h-4 w-4" />
        </button>
        <button type="button" className={boton} onClick={pedirEnlace} aria-label="Enlace (Ctrl + K)" title="Enlace (Ctrl + K)">
          <Link2 className="h-4 w-4" />
        </button>
      </div>
      <AreaQueCrece
        areaRef={ref}
        valor={valor}
        alCambiar={alCambiar}
        maxLength={4000}
        placeholder="Escribí acá. **negrita**, _cursiva_ y [enlaces](/catalogo)."
        etiqueta="Párrafo"
        marcas
        className={`${campo} text-[1.0625rem]`}
        onKeyDown={(e) => {
          if (!(e.ctrlKey || e.metaKey)) return;
          const k = e.key.toLowerCase();
          if (k === "b") {
            e.preventDefault();
            envolver("**", "**");
          } else if (k === "i") {
            e.preventDefault();
            envolver("_", "_");
          } else if (k === "k") {
            e.preventDefault();
            pedirEnlace();
          }
        }}
      />
      {pidiendoEnlace && (
        <div className="flex flex-wrap items-start gap-2 rounded-lg bg-muted/50 p-2">
          <div className="min-w-0 flex-1">
            <input
              autoFocus
              value={enlace}
              onChange={(e) => setEnlace(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  ponerEnlace();
                } else if (e.key === "Escape") {
                  setPidiendoEnlace(null);
                  ref.current?.focus();
                }
              }}
              placeholder="/catalogo o https://…"
              aria-label="Dirección del enlace"
              aria-invalid={enlaceMalo}
              inputMode="url"
              className={campo}
            />
            {enlaceMalo && <p className="mt-1 text-sm text-destructive">Usá una dirección del sitio o una completa.</p>}
          </div>
          <button
            type="button"
            onClick={ponerEnlace}
            disabled={!enlaceSeguro(enlace)}
            className="boton-accion h-11 rounded-lg px-4 font-semibold disabled:opacity-50"
          >
            Poner
          </button>
          <button type="button" onClick={() => setPidiendoEnlace(null)} className="h-11 px-2 text-sm text-muted-foreground underline">
            Cancelar
          </button>
        </div>
      )}
    </div>
  );
}

function SubirEnElMomento({
  subirFoto,
  alSubir,
  varias,
}: {
  subirFoto: (archivo: File) => Promise<{ error?: string; foto?: FotoDisponible }>;
  alSubir: (fotos: FotoDisponible[]) => void;
  varias?: boolean;
}) {
  const [subiendo, setSubiendo] = useState<{ hechas: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);
  return (
    <div>
      <label className="inline-flex h-10 cursor-pointer items-center gap-2 rounded-lg border px-3 text-sm font-medium transition-colors hover:bg-muted focus-within:ring-2 focus-within:ring-brand-orange/50">
        {subiendo ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> : <ImagePlus className="h-4 w-4" aria-hidden />}
        {subiendo ? `Subiendo ${subiendo.hechas + 1} de ${subiendo.total}…` : varias ? "Subir fotos" : "Subir una foto"}
        <input
          type="file"
          accept="image/*,.heic,.heif"
          multiple={varias}
          className="sr-only"
          disabled={subiendo !== null}
          onChange={async (e) => {
            const lista = Array.from(e.target.files ?? []);
            e.target.value = "";
            if (lista.length === 0) return;
            setError(null);
            const nuevas: FotoDisponible[] = [];
            for (const [i, archivo] of lista.entries()) {
              setSubiendo({ hechas: i, total: lista.length });
              const r = await subirFoto(archivo);
              if (r.error) setError(`${archivo.name}: ${r.error}`);
              if (r.foto) nuevas.push(r.foto);
            }
            setSubiendo(null);
            if (nuevas.length) alSubir(nuevas);
          }}
        />
      </label>
      {error && (
        <p role="alert" className="mt-1 text-sm text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

function CampoFoto({
  b,
  cambiar,
  fotos,
  subirFoto,
}: {
  b: Bloque;
  cambiar: (p: Partial<Bloque>) => void;
  fotos: FotoDisponible[];
  subirFoto?: (archivo: File) => Promise<{ error?: string; foto?: FotoDisponible }>;
}) {
  const [eligiendo, setEligiendo] = useState(!b.url);
  if (eligiendo || !b.url) {
    return (
      <div className="space-y-3">
        {fotos.length > 0 ? (
          <>
            <p className="text-sm text-muted-foreground">Elegí una foto de la galería</p>
            <ul className="grid grid-cols-3 gap-1.5 sm:grid-cols-6">
              {fotos.map((f, i) => (
                <li key={f.url}>
                  <button
                    type="button"
                    data-elegir={i === 0 ? "" : undefined}
                    onClick={() => {
                      cambiar({ url: f.url });
                      setEligiendo(false);
                    }}
                    aria-label={`Usar ${f.alt ?? `la foto ${i + 1}`}`}
                    aria-pressed={b.url === f.url}
                    className={`relative block aspect-square w-full overflow-hidden rounded-md bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-orange ${b.url === f.url ? "ring-2 ring-brand-orange" : ""}`}
                  >
                    <Image src={f.url} alt="" fill sizes="96px" className="object-cover" />
                  </button>
                </li>
              ))}
            </ul>
          </>
        ) : (
          <p className="text-sm text-muted-foreground">La galería está vacía.</p>
        )}
        {subirFoto && (
          <SubirEnElMomento
            subirFoto={subirFoto}
            alSubir={([f]) => {
              cambiar({ url: f.url });
              setEligiendo(false);
            }}
          />
        )}
      </div>
    );
  }
  return (
    <div className="grid gap-3 sm:grid-cols-[12rem_1fr]">
      <div className="relative aspect-[3/2] overflow-hidden rounded-lg bg-muted">
        <Image src={b.url} alt="" fill sizes="200px" className="object-cover" />
      </div>
      <div className="space-y-2">
        <input
          value={b.epigrafe ?? ""}
          onChange={(e) => cambiar({ epigrafe: e.target.value })}
          maxLength={300}
          placeholder="Epígrafe (opcional)"
          aria-label="Epígrafe"
          className={campo}
        />
        <div className="flex flex-wrap items-center gap-2">
          <div role="radiogroup" aria-label="Ancho de la foto" className="inline-flex rounded-lg bg-muted p-1">
            {(
              [
                ["texto", "Ancho del texto"],
                ["completo", "Todo el ancho"],
              ] as const
            ).map(([v, nombre]) => (
              <button
                key={v}
                type="button"
                role="radio"
                aria-checked={(b.ancho ?? "texto") === v}
                onClick={() => cambiar({ ancho: v })}
                className={`h-8 rounded-md px-3 text-sm font-medium ${(b.ancho ?? "texto") === v ? "bg-card shadow-sm" : "text-muted-foreground"}`}
              >
                {nombre}
              </button>
            ))}
          </div>
          <button type="button" onClick={() => setEligiendo(true)} className="h-10 px-2 text-sm font-medium underline underline-offset-2">
            Cambiar foto
          </button>
        </div>
      </div>
    </div>
  );
}

function CampoGaleria({
  b,
  cambiar,
  fotos,
  subirFoto,
}: {
  b: Bloque;
  cambiar: (p: Partial<Bloque>) => void;
  fotos: FotoDisponible[];
  subirFoto?: (archivo: File) => Promise<{ error?: string; foto?: FotoDisponible }>;
}) {
  const elegidas = b.fotos ?? [];
  const todas = fotos.length > 0 && fotos.every((f) => elegidas.includes(f.url));
  function alternar(url: string) {
    cambiar({ fotos: elegidas.includes(url) ? elegidas.filter((u) => u !== url) : [...elegidas, url] });
  }
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <p className="mr-auto text-sm text-muted-foreground">
          {elegidas.length === 0
            ? "Tocá las fotos que van en el mosaico, en el orden en que las querés."
            : `${elegidas.length} ${elegidas.length === 1 ? "foto elegida" : "fotos elegidas"}`}
        </p>
        {fotos.length > 0 && (
          <button
            type="button"
            onClick={() => cambiar({ fotos: todas ? [] : fotos.map((f) => f.url) })}
            className="h-10 rounded-lg px-3 text-sm font-medium transition-colors hover:bg-muted"
          >
            {todas ? "Sacar todas" : "Elegir todas"}
          </button>
        )}
      </div>
      {fotos.length > 0 ? (
        <ul className="grid grid-cols-3 gap-1.5 sm:grid-cols-6">
          {fotos.map((f, i) => {
            const n = elegidas.indexOf(f.url);
            return (
              <li key={f.url}>
                <button
                  type="button"
                  data-elegir={i === 0 ? "" : undefined}
                  onClick={() => alternar(f.url)}
                  aria-pressed={n >= 0}
                  aria-label={`${f.alt ?? `Foto ${i + 1}`}${n >= 0 ? `, elegida en el lugar ${n + 1}` : ""}`}
                  className={`relative block aspect-square w-full overflow-hidden rounded-md bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-orange ${n >= 0 ? "ring-2 ring-brand-orange" : "opacity-70 hover:opacity-100"}`}
                >
                  <Image src={f.url} alt="" fill sizes="96px" className="object-cover" />
                  {n >= 0 && (
                    <span className="absolute right-1 top-1 grid h-6 min-w-6 place-items-center rounded-full bg-brand-orange px-1 text-xs font-bold text-white">
                      {n + 1}
                    </span>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">La galería está vacía.</p>
      )}
      {subirFoto && (
        <SubirEnElMomento
          varias
          subirFoto={subirFoto}
          alSubir={(nuevas) => cambiar({ fotos: [...elegidas, ...nuevas.map((f) => f.url)] })}
        />
      )}
    </div>
  );
}
