"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { GripVertical, ImagePlus, Loader2, Plus, Type } from "lucide-react";
import { Banner } from "@/components/banner";
import { claseDeFamilia } from "@/components/admin/etiqueta-estado";
import { cn } from "@/lib/utils";
import { ESTADOS, estadoDe, mover, nombreDe, vigencia, type Diapositiva } from "./diapositiva";
import { Lienzo } from "./lienzo";

interface Arrastre {
  id: string;
  desde: number;
  hacia: number;
  /** Dónde está el puntero, en la página. */
  x: number;
  y: number;
  /** Dónde se agarró la tarjeta, respecto de su esquina. */
  dx: number;
  dy: number;
  ancho: number;
  alto: number;
  /** El centro de cada lugar de la tira al empezar, en la página. */
  centros: { x: number; y: number }[];
  /** Cuánto estaba corrida la tira al empezar: si se corre, los lugares también. */
  corrida: number;
}

/** Cuánto se mueve el mouse antes de que un clic pase a ser un arrastre. */
const UMBRAL = 6;

/**
 * Las diapositivas en el orden en que salen, como una tira de miniaturas.
 *
 * Cada una es el banner de verdad, achicado, con su número, su estado y sus
 * fechas: se reconocen sin abrirlas. Se ordenan arrastrando —con el mouse
 * desde cualquier parte de la tarjeta, con el dedo desde la manija— o con las
 * flechas del teclado sobre la manija. Es la misma idea que las
 * subcategorías (app/admin/productos/rubros), en una grilla en vez de una
 * lista: los lugares no se mueven, así que el destino es el lugar más cercano
 * al puntero.
 *
 * Al final va la tarjeta para sumar una: con texto, o con una imagen (que
 * también se puede soltar encima).
 */
export function Tira({
  diapositivas,
  elegida,
  alElegir,
  alOrdenar,
  vistas,
  hoy,
  alAgregarTexto,
  alAgregarImagen,
  creando,
}: {
  diapositivas: Diapositiva[];
  elegida: string | null;
  alElegir: (id: string) => void;
  /** El orden nuevo; `id` es la que se movió, para decirlo en voz alta. */
  alOrdenar: (ids: string[], id: string) => void;
  /** Las imágenes recién elegidas, antes de subirlas (blob:). */
  vistas: Record<string, { imagen?: string; movil?: string }>;
  hoy: string;
  alAgregarTexto: () => void;
  alAgregarImagen: (f: File) => void;
  creando: boolean;
}) {
  const [arrastre, setArrastreEstado] = useState<Arrastre | null>(null);
  const arrastreRef = useRef<Arrastre | null>(null);
  const posible = useRef<{ id: string; x: number; y: number } | null>(null);
  /** Recién se soltó: el clic que sigue no elige otra tarjeta. */
  const soloArrastre = useRef(false);
  const celdas = useRef(new Map<string, HTMLLIElement>());
  const pista = useRef<HTMLOListElement>(null);
  const manijas = useRef(new Map<string, HTMLButtonElement>());
  /** La manija que se movió con el teclado: el foco la sigue al nuevo lugar. */
  const enfocar = useRef<string | null>(null);
  const [aviso, setAviso] = useState("");
  const ayuda = useId();
  const ids = diapositivas.map((d) => d.id);
  const total = ids.length;

  function setArrastre(a: Arrastre | null) {
    arrastreRef.current = a;
    setArrastreEstado(a);
  }

  // Lo último que llegó, para los oyentes de la ventana (que se ponen una vez).
  const ultimo = useRef({ ids, diapositivas, total, alOrdenar });
  useEffect(() => {
    ultimo.current = { ids, diapositivas, total, alOrdenar };
  });

  // La elegida, a la vista dentro de la tira (al recorrer desde la vista
  // previa). Solo de costado: la página no se mueve.
  useEffect(() => {
    const ol = pista.current;
    const li = elegida ? celdas.current.get(elegida) : null;
    if (!ol || !li) return;
    const izquierda = li.offsetLeft - 8;
    const derecha = li.offsetLeft + li.offsetWidth + 8;
    if (izquierda < ol.scrollLeft) ol.scrollTo({ left: izquierda, behavior: "smooth" });
    else if (derecha > ol.scrollLeft + ol.clientWidth) ol.scrollTo({ left: derecha - ol.clientWidth, behavior: "smooth" });
  }, [elegida, diapositivas.length]);

  // Después de mover con el teclado, el foco sigue a la manija que se movió.
  useEffect(() => {
    if (!enfocar.current) return;
    manijas.current.get(enfocar.current)?.focus();
    enfocar.current = null;
  }, [diapositivas]);

  function anunciarYOrdenar(nuevo: string[], id: string, hacia: number) {
    const { diapositivas: lista, ids: actuales, total: cuantas, alOrdenar: ordenar } = ultimo.current;
    const d = lista.find((x) => x.id === id);
    setAviso(`${d ? nombreDe(d, actuales.indexOf(id)) : "Diapositiva"}: ${hacia + 1} de ${cuantas}.`);
    ordenar(nuevo, id);
  }

  function empezar(id: string, x: number, y: number) {
    const { ids: actuales } = ultimo.current;
    if (actuales.length < 2) return;
    const tarjeta = celdas.current.get(id);
    if (!tarjeta) return;
    const caja = tarjeta.getBoundingClientRect();
    const centros = actuales.map((otro) => {
      const r = celdas.current.get(otro)?.getBoundingClientRect();
      return r ? { x: r.left + r.width / 2 + window.scrollX, y: r.top + r.height / 2 + window.scrollY } : { x: 0, y: 0 };
    });
    const desde = actuales.indexOf(id);
    setArrastre({
      id,
      desde,
      hacia: desde,
      x,
      y,
      dx: x - (caja.left + window.scrollX),
      dy: y - (caja.top + window.scrollY),
      ancho: caja.width,
      alto: caja.height,
      centros,
      corrida: pista.current?.scrollLeft ?? 0,
    });
  }

  /*
   * Los oyentes van en la ventana y no en la grilla: la tarjeta que se lleva
   * puede soltarse afuera, y el puntero no tiene que quedar «enganchado».
   */
  useEffect(() => {
    function alMover(e: globalThis.PointerEvent) {
      const p = posible.current;
      const a = arrastreRef.current;
      if (!a && p) {
        if (Math.hypot(e.pageX - p.x, e.pageY - p.y) > UMBRAL) {
          posible.current = null;
          empezar(p.id, e.pageX, e.pageY);
        }
        return;
      }
      if (!a) return;
      e.preventDefault();
      // Cerca del borde de la ventana, la página acompaña; cerca de la punta
      // de la tira, la tira.
      if (e.clientY < 80) window.scrollBy(0, -12);
      else if (e.clientY > window.innerHeight - 80) window.scrollBy(0, 12);
      const ol = pista.current;
      if (ol) {
        const r = ol.getBoundingClientRect();
        if (e.clientX < r.left + 56) ol.scrollLeft -= 14;
        else if (e.clientX > r.right - 56) ol.scrollLeft += 14;
      }
      // El centro de la tarjeta que se lleva, contra el centro de cada lugar.
      const cx = e.pageX - a.dx + a.ancho / 2 + ((ol?.scrollLeft ?? 0) - a.corrida);
      const cy = e.pageY - a.dy + a.alto / 2;
      let hacia = a.desde;
      let mejor = Number.POSITIVE_INFINITY;
      a.centros.forEach((c, i) => {
        const dist = Math.hypot(c.x - cx, c.y - cy);
        if (dist < mejor) {
          mejor = dist;
          hacia = i;
        }
      });
      setArrastre({ ...a, x: e.pageX, y: e.pageY, hacia });
    }
    function alSoltar() {
      posible.current = null;
      const a = arrastreRef.current;
      if (!a) return;
      setArrastre(null);
      // El clic que sigue al soltar no tiene que elegir otra tarjeta.
      soloArrastre.current = true;
      setTimeout(() => (soloArrastre.current = false), 0);
      if (a.desde !== a.hacia) anunciarYOrdenar(mover(ultimo.current.ids, a.desde, a.hacia), a.id, a.hacia);
    }
    function alCancelar() {
      posible.current = null;
      setArrastre(null);
    }
    window.addEventListener("pointermove", alMover, { passive: false });
    window.addEventListener("pointerup", alSoltar);
    window.addEventListener("pointercancel", alCancelar);
    return () => {
      window.removeEventListener("pointermove", alMover);
      window.removeEventListener("pointerup", alSoltar);
      window.removeEventListener("pointercancel", alCancelar);
    };
    // Se ponen una vez: leen lo último de `ultimo` y de las referencias.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function teclado(e: KeyboardEvent<HTMLButtonElement>, id: string) {
    const desde = ids.indexOf(id);
    const hacia = {
      ArrowLeft: desde - 1,
      ArrowUp: desde - 1,
      ArrowRight: desde + 1,
      ArrowDown: desde + 1,
      Home: 0,
      End: total - 1,
    }[e.key];
    if (hacia === undefined) return;
    e.preventDefault();
    if (hacia < 0 || hacia >= total || hacia === desde) return;
    enfocar.current = id;
    anunciarYOrdenar(mover(ids, desde, hacia), id, hacia);
  }

  // Mientras se arrastra, la grilla ya muestra el orden que va a quedar.
  const enPantalla = arrastre ? mover(diapositivas, arrastre.desde, arrastre.hacia) : diapositivas;
  const llevada = arrastre ? diapositivas[arrastre.desde] : null;

  return (
    <section aria-labelledby="titulo-tira" className="space-y-3">
      <h2 id="titulo-tira" className="sr-only">
        Diapositivas, en el orden en que salen
      </h2>
      <p id={ayuda} className="sr-only">
        Arrastrá la manija, o usá las flechas, para cambiar el orden.
      </p>
      <p aria-live="assertive" className="sr-only">
        {aviso}
      </p>

      {/* Una sola fila, como una tira de película: con muchas se corre de
          costado y la vista previa sigue a la vista. */}
      <ol
        ref={pista}
        className={cn(
          "relative -mx-1.5 flex gap-3 overflow-x-auto overscroll-x-contain p-1.5 pb-3 [scrollbar-width:thin] sm:gap-4",
          arrastre && "cursor-grabbing select-none",
        )}
      >
        {enPantalla.map((d) => {
          const i = ids.indexOf(d.id);
          const lugar = enPantalla.indexOf(d);
          const estado = estadoDe(d, hoy);
          const esLlevada = arrastre?.id === d.id;
          return (
            <li
              key={d.id}
              ref={(el) => {
                if (el) celdas.current.set(d.id, el);
                else celdas.current.delete(d.id);
              }}
              className="relative w-[148px] shrink-0 sm:w-[172px]"
            >
              {/* El lugar donde va a caer. La tarjeta sigue montada debajo,
                  invisible: es la que tiene el puntero. */}
              {esLlevada && (
                <div className="absolute inset-0 rounded-xl border-2 border-dashed border-accion/60 bg-accion/5" />
              )}
              <div className={cn("h-full", esLlevada && "invisible")}>
                <Tarjeta
                  d={d}
                  numero={lugar + 1}
                  estado={estado}
                  elegida={d.id === elegida}
                  vista={vistas[d.id]}
                  alElegir={() => {
                    if (!soloArrastre.current) alElegir(d.id);
                  }}
                  alApretar={(e) => {
                    // El mouse arrastra desde cualquier parte; el dedo, solo
                    // desde la manija (si no, no se podría bajar la página).
                    if (e.pointerType !== "mouse" || e.button !== 0 || total < 2) return;
                    posible.current = { id: d.id, x: e.pageX, y: e.pageY };
                  }}
                  manija={
                    total > 1 ? (
                      <button
                        type="button"
                        ref={(b) => {
                          if (b) manijas.current.set(d.id, b);
                          else manijas.current.delete(d.id);
                        }}
                        aria-label={`Mover «${nombreDe(d, i)}», ${lugar + 1} de ${total}`}
                        aria-describedby={ayuda}
                        onPointerDown={(e) => {
                          if (e.button !== 0) return;
                          e.preventDefault();
                          empezar(d.id, e.pageX, e.pageY);
                        }}
                        onKeyDown={(e) => teclado(e, d.id)}
                        className="absolute top-2 right-2 z-10 flex h-9 w-9 cursor-grab touch-none items-center justify-center rounded-lg bg-black/45 text-white backdrop-blur-sm transition-colors hover:bg-black/65 focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-accion active:cursor-grabbing"
                      >
                        <GripVertical className="h-5 w-5" aria-hidden />
                      </button>
                    ) : null
                  }
                />
              </div>
            </li>
          );
        })}

        <li className="w-[148px] shrink-0 sm:w-[172px]">
          <Agregar alTexto={alAgregarTexto} alImagen={alAgregarImagen} creando={creando} />
        </li>
      </ol>

      {/* La que se lleva, siguiendo al puntero. */}
      {arrastre && llevada && (
        <div
          aria-hidden
          className="pointer-events-none fixed z-50 rotate-[1.5deg] scale-[1.04] opacity-95 shadow-[0_24px_40px_-16px_rgb(0_0_0/0.45)]"
          style={{
            left: arrastre.x - arrastre.dx - window.scrollX,
            top: arrastre.y - arrastre.dy - window.scrollY,
            width: arrastre.ancho,
          }}
        >
          <Tarjeta
            d={llevada}
            numero={arrastre.hacia + 1}
            estado={estadoDe(llevada, hoy)}
            elegida={llevada.id === elegida}
            vista={vistas[llevada.id]}
          />
        </div>
      )}
    </section>
  );
}

function Tarjeta({
  d,
  numero,
  estado,
  elegida,
  vista,
  alElegir,
  alApretar,
  manija,
}: {
  d: Diapositiva;
  numero: number;
  estado: ReturnType<typeof estadoDe>;
  elegida: boolean;
  vista?: { imagen?: string; movil?: string };
  alElegir?: () => void;
  alApretar?: (e: PointerEvent<HTMLButtonElement>) => void;
  manija?: React.ReactNode;
}) {
  const conTexto = d.modo === "texto";
  const imagen = vista?.imagen ?? d.imagenUrl;
  return (
    <div
      className={cn(
        // Contorno y no `ring`: la sombra de `.tarjeta` le gana al anillo.
        "tarjeta relative h-full overflow-hidden rounded-xl",
        elegida && "outline-3 outline-offset-2 outline-accion",
      )}
    >
      <button
        type="button"
        onClick={alElegir}
        onPointerDown={alApretar}
        aria-pressed={elegida}
        aria-label={`${numero}. ${nombreDe(d, numero - 1)}. ${ESTADOS[estado].texto}, ${vigencia(d).toLowerCase()}`}
        className="block w-full text-left focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-accion"
      >
        <span className="relative block">
          {imagen || conTexto ? (
            <Lienzo pantalla="computadora" soloMirar>
              <Banner
                banner={{
                  id: d.id,
                  etiqueta: conTexto ? d.etiqueta : "",
                  titulo: conTexto ? d.titulo : "",
                  bajada: d.bajada,
                  enlace: d.enlace || null,
                  textoEnlace: conTexto ? d.textoEnlace : "",
                  imagenUrl: imagen,
                  imagenMovilUrl: null,
                  posicionTexto: d.posicionTexto,
                  actualizado: new Date(0),
                }}
                alto
                deBordeABorde
                vistaPrevia
                conTexto={conTexto}
              />
            </Lienzo>
          ) : (
            <span className="flex aspect-[12/5] items-center justify-center bg-hundida text-muted-foreground">
              <ImagePlus className="h-6 w-6" aria-hidden />
            </span>
          )}
          <span
            aria-hidden
            className="tabular absolute top-2 left-2 flex h-7 min-w-7 items-center justify-center rounded-lg bg-black/55 px-1.5 text-sm font-bold text-white backdrop-blur-sm"
          >
            {numero}
          </span>
        </span>
        <span className="block space-y-1 px-3 pt-2.5 pb-3">
          <span className="block truncate text-[15px] font-semibold">{nombreDe(d, numero - 1)}</span>
          <span className="flex min-w-0 items-center gap-1.5 text-sm text-muted-foreground">
            <span
              aria-hidden
              className={`${claseDeFamilia(ESTADOS[estado].clave)} h-2 w-2 shrink-0 rounded-full bg-[var(--estado-acento)]`}
            />
            <span className="shrink-0 font-medium text-foreground/80">{ESTADOS[estado].texto}</span>
            {(d.desde || d.hasta) && <span className="truncate">· {vigencia(d)}</span>}
          </span>
        </span>
      </button>
      {manija}
    </div>
  );
}

/** La última tarjeta: sumar una diapositiva, con texto o con una imagen. */
function Agregar({
  alTexto,
  alImagen,
  creando,
}: {
  alTexto: () => void;
  alImagen: (f: File) => void;
  creando: boolean;
}) {
  const [encima, setEncima] = useState(false);
  return (
    <div
      onDragOver={(e) => {
        if (Array.from(e.dataTransfer.types).includes("Files")) {
          e.preventDefault();
          setEncima(true);
        }
      }}
      onDragLeave={() => setEncima(false)}
      onDrop={(e) => {
        e.preventDefault();
        setEncima(false);
        const f = Array.from(e.dataTransfer.files).find((x) => x.type.startsWith("image/") || /\.(heic|heif)$/i.test(x.name));
        if (f) alImagen(f);
      }}
      className={cn(
        "flex h-full min-h-[132px] flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed p-2.5 transition-colors",
        encima ? "border-accion bg-accion/10" : "border-linea",
      )}
    >
      {creando ? (
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" aria-label="Creando la diapositiva" />
      ) : (
        <>
          <span className="flex items-center gap-1.5 text-[15px] font-semibold">
            <Plus className="h-4 w-4 text-accion" aria-hidden />
            Nueva
          </span>
          <div className="grid w-full gap-1.5">
            <button
              type="button"
              onClick={alTexto}
              className="inline-flex h-10 items-center justify-center gap-2 rounded-lg bg-hundida px-2 text-[15px] font-medium transition-colors hover:bg-muted focus-visible:outline-3 focus-visible:outline-accion"
            >
              <Type className="h-4 w-4" aria-hidden />
              Con texto
            </button>
            <label className="inline-flex h-10 cursor-pointer items-center justify-center gap-2 rounded-lg bg-hundida px-2 text-[15px] font-medium transition-colors focus-within:outline-3 focus-within:outline-accion hover:bg-muted">
              <ImagePlus className="h-4 w-4" aria-hidden />
              Con imagen
              <input
                type="file"
                accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif"
                className="sr-only"
                onChange={(e) => {
                  const f = e.currentTarget.files?.[0];
                  e.currentTarget.value = "";
                  if (f) alImagen(f);
                }}
              />
            </label>
          </div>
        </>
      )}
    </div>
  );
}
