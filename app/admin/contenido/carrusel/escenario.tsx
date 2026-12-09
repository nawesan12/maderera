"use client";

import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type DragEvent,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { ChevronLeft, ChevronRight, ImagePlus, Monitor, Move, Smartphone, Upload } from "lucide-react";
import { Banner, type CampoDelBanner } from "@/components/banner";
import { POSICIONES, nombreDePosicion, partes, type PosicionTexto } from "@/lib/banner-texto";
import { ESTADOS, LARGOS, nombreDe, type Diapositiva, type Estado, type Problemas } from "./diapositiva";
import { Lienzo, type Pantalla } from "./lienzo";
import { TextoEditable } from "./texto-editable";

/** Lo que dice cada texto vacío sobre la foto, y cómo lo nombra el lector de pantalla. */
const CAMPOS: Record<CampoDelBanner, { etiqueta: string; placeholder: string; largo: number }> = {
  etiqueta: { etiqueta: "Etiqueta", placeholder: "Etiqueta", largo: LARGOS.etiqueta },
  titulo: { etiqueta: "Título", placeholder: "Escribí el título", largo: LARGOS.titulo },
  bajada: { etiqueta: "Bajada", placeholder: "Una línea más, si hace falta", largo: LARGOS.bajada },
  textoEnlace: { etiqueta: "Texto del botón", placeholder: "Ver más", largo: LARGOS.textoEnlace },
};

interface Caja {
  x: number;
  y: number;
  w: number;
  h: number;
}

/**
 * La vista previa grande: la diapositiva elegida tal como sale en la portada,
 * y encima lo que se puede hacer con ella.
 *
 * - **Se escribe sobre la foto.** Título, bajada, etiqueta y botón son el
 *   texto del banner de verdad, editable en el lugar (`TextoEditable`).
 * - **El texto se lleva arrastrando** de la manija «Mover» a una de las nueve
 *   zonas; al soltar encaja en la más cercana. Con teclado, la manija se
 *   mueve con las flechas.
 * - **Una imagen se cambia soltándola encima**: en «Computadora», la de la
 *   computadora; en «Celular», la del celular.
 * - **Se recorre el carrusel** con las flechas y los puntos de abajo, que son
 *   los del sitio: así se ve cómo quedan una al lado de la otra.
 */
export function Escenario({
  diapositivas,
  indice,
  alElegir,
  d,
  imagen,
  imagenMovil,
  estado,
  pantalla,
  alCambiarPantalla,
  alCambiar,
  alSoltarImagen,
  problemas,
  idTitulo,
}: {
  diapositivas: Diapositiva[];
  indice: number;
  alElegir: (indice: number) => void;
  d: Diapositiva;
  /** La imagen que se ve: la recién elegida (blob:) o la guardada. */
  imagen: string | null;
  imagenMovil: string | null;
  estado: Estado;
  pantalla: Pantalla;
  alCambiarPantalla: (p: Pantalla) => void;
  alCambiar: (parche: Partial<Diapositiva>) => void;
  alSoltarImagen: (archivo: File, cual: Pantalla) => void;
  problemas: Problemas;
  /** El id del título sobre la foto: el editor lo enfoca al crear una diapositiva. */
  idTitulo: string;
}) {
  const marco = useRef<HTMLDivElement>(null);
  const [caja, setCaja] = useState<Caja | null>(null);
  const [arrastre, setArrastre] = useState<{ x: number; y: number; zona: PosicionTexto } | null>(null);
  const [soltando, setSoltando] = useState(false);
  const [aviso, setAviso] = useState("");
  const conTexto = d.modo === "texto";
  const total = diapositivas.length;

  /*
   * Dónde quedó el texto, en píxeles del marco ya escalado. Se mide en cada
   * dibujo: cambia con cada letra, con la posición y con el tamaño de la
   * pantalla. El bloque puede no tener caja propia (`display: contents` sin
   * foto), así que se junta la de sus partes.
   */
  const medir = useCallback(() => {
    const m = marco.current;
    const col = m?.querySelector<HTMLElement>("[data-bloque-texto]");
    if (!m || !col) {
      setCaja(null);
      return;
    }
    const base = m.getBoundingClientRect();
    const partesVisibles: DOMRect[] = [];
    const juntar = (el: Element) => {
      for (const hijo of Array.from(el.children)) {
        if (getComputedStyle(hijo).display === "contents") juntar(hijo);
        else {
          const r = hijo.getBoundingClientRect();
          if (r.width > 0 && r.height > 0) partesVisibles.push(r);
        }
      }
    };
    juntar(col);
    if (partesVisibles.length === 0 || base.width === 0) {
      setCaja(null);
      return;
    }
    const x = Math.min(...partesVisibles.map((r) => r.left)) - base.left;
    const y = Math.min(...partesVisibles.map((r) => r.top)) - base.top;
    const w = Math.max(...partesVisibles.map((r) => r.right)) - base.left - x;
    const h = Math.max(...partesVisibles.map((r) => r.bottom)) - base.top - y;
    const nueva = { x: Math.round(x), y: Math.round(y), w: Math.round(w), h: Math.round(h) };
    setCaja((c) => (c && c.x === nueva.x && c.y === nueva.y && c.w === nueva.w && c.h === nueva.h ? c : nueva));
  }, []);

  // En cada dibujo (cada letra, cada posición)…
  useLayoutEffect(medir);
  // …y cuando cambia el tamaño sin que cambie nada acá: el marco se escala
  // al medir el lugar que hay, y la letra del sitio llega después.
  useLayoutEffect(() => {
    const m = marco.current;
    if (!m) return;
    const observador = new ResizeObserver(() => medir());
    observador.observe(m);
    const col = m.querySelector("[data-bloque-texto]");
    if (col) for (const hijo of Array.from(col.querySelectorAll("*"))) observador.observe(hijo);
    void document.fonts?.ready.then(() => medir());
    return () => observador.disconnect();
  }, [medir, d.id, d.modo, pantalla]);

  const zonaEn = useCallback((x: number, y: number): PosicionTexto => {
    const m = marco.current;
    if (!m) return d.posicionTexto;
    const col = Math.min(2, Math.max(0, Math.floor((x / m.clientWidth) * 3)));
    const fila = Math.min(2, Math.max(0, Math.floor((y / m.clientHeight) * 3)));
    return POSICIONES[fila * 3 + col];
  }, [d.posicionTexto]);

  function tomar(e: PointerEvent<HTMLButtonElement>) {
    if (e.button !== 0) return;
    const m = marco.current;
    if (!m) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    const base = m.getBoundingClientRect();
    const x = e.clientX - base.left;
    const y = e.clientY - base.top;
    setArrastre({ x, y, zona: zonaEn(x, y) });
  }

  function arrastrar(e: PointerEvent<HTMLButtonElement>) {
    const m = marco.current;
    if (!arrastre || !m) return;
    const base = m.getBoundingClientRect();
    const x = Math.min(base.width, Math.max(0, e.clientX - base.left));
    const y = Math.min(base.height, Math.max(0, e.clientY - base.top));
    setArrastre({ x, y, zona: zonaEn(x, y) });
  }

  function soltar() {
    if (!arrastre) return;
    const { zona } = arrastre;
    setArrastre(null);
    if (zona !== d.posicionTexto) {
      alCambiar({ posicionTexto: zona });
      setAviso(`Texto: ${nombreDePosicion(zona)}.`);
    }
  }

  function moverConTeclado(e: KeyboardEvent<HTMLButtonElement>) {
    const i = POSICIONES.indexOf(d.posicionTexto);
    const fila = Math.floor(i / 3);
    const col = i % 3;
    const destino = {
      ArrowLeft: fila * 3 + Math.max(0, col - 1),
      ArrowRight: fila * 3 + Math.min(2, col + 1),
      ArrowUp: Math.max(0, fila - 1) * 3 + col,
      ArrowDown: Math.min(2, fila + 1) * 3 + col,
    }[e.key];
    if (destino === undefined) return;
    e.preventDefault();
    const zona = POSICIONES[destino];
    alCambiar({ posicionTexto: zona });
    setAviso(`Texto: ${nombreDePosicion(zona)}.`);
  }

  // Soltar una imagen encima. `dragenter`/`dragleave` saltan en cada hijo:
  // se cuenta cuántos hay adentro para saber cuándo se fue de verdad.
  const adentro = useRef(0);
  const conArchivo = (e: DragEvent) => Array.from(e.dataTransfer.types).includes("Files");
  const alEntrar = (e: DragEvent) => {
    if (!conArchivo(e)) return;
    e.preventDefault();
    adentro.current += 1;
    setSoltando(true);
  };
  const alSalir = () => {
    adentro.current = Math.max(0, adentro.current - 1);
    if (adentro.current === 0) setSoltando(false);
  };
  const alSoltar = (e: DragEvent) => {
    if (!conArchivo(e)) return;
    e.preventDefault();
    adentro.current = 0;
    setSoltando(false);
    const archivo = Array.from(e.dataTransfer.files).find((f) => f.type.startsWith("image/") || /\.(heic|heif)$/i.test(f.name));
    if (archivo) alSoltarImagen(archivo, pantalla);
  };

  const banner = {
    id: d.id,
    etiqueta: conTexto ? d.etiqueta : "",
    titulo: conTexto ? d.titulo : "",
    bajada: d.bajada,
    enlace: d.enlace.trim() || null,
    textoEnlace: conTexto ? d.textoEnlace : "",
    imagenUrl: imagen,
    imagenMovilUrl: imagenMovil,
    posicionTexto: d.posicionTexto,
    actualizado: new Date(0),
  };
  const sinImagen = !conTexto && !imagen;
  const [horizontal] = partes(d.posicionTexto);
  const nombreImagen = pantalla === "computadora" ? "la imagen de la computadora" : "la imagen del celular";

  return (
    <section aria-labelledby="titulo-vista-previa" className="min-w-0 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <h2 id="titulo-vista-previa" className="text-[19px] font-bold tracking-tight">
          Vista previa
        </h2>
        <div role="group" aria-label="Ver como en" className="tarjeta-hundida inline-flex gap-1 rounded-xl p-1">
          {(
            [
              ["computadora", "Computadora", Monitor],
              ["celular", "Celular", Smartphone],
            ] as const
          ).map(([valor, texto, Icono]) => (
            <button
              key={valor}
              type="button"
              aria-pressed={pantalla === valor}
              onClick={() => alCambiarPantalla(valor)}
              className={`inline-flex h-10 items-center gap-2 rounded-lg px-3 text-[15px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accion ${
                pantalla === valor ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <Icono className="h-4 w-4" aria-hidden />
              {texto}
            </button>
          ))}
        </div>
      </div>

      <div
        onDragEnter={alEntrar}
        onDragOver={(e) => conArchivo(e) && e.preventDefault()}
        onDragLeave={alSalir}
        onDrop={alSoltar}
        className={`relative rounded-2xl bg-muted/70 p-3 sm:p-5 ${pantalla === "celular" ? "py-5 sm:py-8" : ""}`}
      >
        <Lienzo
          ref={marco}
          alEscalar={medir}
          pantalla={pantalla}
          maximo={pantalla === "celular" ? 340 : undefined}
          className={`group/escenario shadow-[0_18px_40px_-24px_rgb(0_0_0/0.55)] ${pantalla === "celular" ? "rounded-[22px]" : "rounded-lg"}`}
          encima={
            <>
              {/* Lo que no sale hoy se dice arriba de la foto: es lo primero
                  que hay que saber de una diapositiva apagada. */}
              {estado !== "al_aire" && (
                <span
                  className={`pointer-events-none absolute top-3 left-3 z-10 rounded-full bg-black/60 px-3 py-1 text-[13px] font-semibold text-white backdrop-blur-sm`}
                >
                  {ESTADOS[estado].texto} · no sale en la portada
                </span>
              )}

              {sinImagen && <SinImagen nombre={nombreImagen} alElegir={(f) => alSoltarImagen(f, pantalla)} />}

              {/* El contorno del bloque de texto, al pasar por encima. */}
              {conTexto && caja && !arrastre && (
                <span
                  aria-hidden
                  className="pointer-events-none absolute rounded-md outline-2 outline-offset-4 outline-white/0 outline-dashed transition-[outline-color] group-hover/escenario:outline-white/60"
                  style={{ left: caja.x, top: caja.y, width: caja.w, height: caja.h }}
                />
              )}

              {conTexto && arrastre && <Zonas zona={arrastre.zona} />}
              {conTexto && arrastre && caja && (
                <span
                  aria-hidden
                  className="pointer-events-none absolute z-20 rounded-md border-2 border-dashed border-white bg-white/15 shadow-lg backdrop-blur-[1px]"
                  style={{
                    left: arrastre.x - caja.w / 2,
                    top: arrastre.y - Math.min(caja.h, 40) / 2,
                    width: caja.w,
                    height: caja.h,
                  }}
                />
              )}

              {conTexto && caja && (
                <button
                  type="button"
                  onPointerDown={tomar}
                  onPointerMove={arrastrar}
                  onPointerUp={soltar}
                  onPointerCancel={() => setArrastre(null)}
                  onKeyDown={moverConTeclado}
                  aria-label={`Mover el texto. Ahora: ${nombreDePosicion(d.posicionTexto)}. Arrastralo o usá las flechas.`}
                  className={`absolute z-30 inline-flex h-9 touch-none items-center gap-1.5 rounded-full bg-white px-3 text-[13px] font-semibold text-[#2c2621] shadow-[0_4px_14px_-4px_rgb(0_0_0/0.5)] transition-transform select-none focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accion ${
                    arrastre ? "cursor-grabbing scale-105" : "cursor-grab hover:scale-105"
                  }`}
                  style={{
                    left: horizontal === "derecha" ? caja.x + caja.w : horizontal === "centro" ? caja.x + caja.w / 2 : caja.x,
                    top: caja.y > 46 ? caja.y - 44 : caja.y + caja.h + 8,
                    transform: horizontal === "derecha" ? "translateX(-100%)" : horizontal === "centro" ? "translateX(-50%)" : undefined,
                  }}
                >
                  <Move className="h-4 w-4" aria-hidden />
                  Mover
                </button>
              )}

              {soltando && (
                <div className="pointer-events-none absolute inset-0 z-40 flex flex-col items-center justify-center gap-2 bg-[#2c2621]/70 text-white backdrop-blur-[2px]">
                  <Upload className="h-8 w-8" aria-hidden />
                  <span className="px-4 text-center text-base font-semibold">Soltala para cambiar {nombreImagen}</span>
                </div>
              )}
            </>
          }
        >
          <Banner
            banner={banner}
            alto
            deBordeABorde
            vistaPrevia
            conTexto={conTexto}
            editar={
              conTexto
                ? (campo) => (
                    <TextoEditable
                      id={campo === "titulo" ? idTitulo : undefined}
                      valor={d[campo]}
                      alCambiar={(v) => alCambiar({ [campo]: v })}
                      etiqueta={`${CAMPOS[campo].etiqueta}, sobre la vista previa`}
                      placeholder={CAMPOS[campo].placeholder}
                      largo={CAMPOS[campo].largo}
                      invalido={campo === "titulo" && !!problemas.titulo}
                    />
                  )
                : undefined
            }
          />
        </Lienzo>

        {/* Los controles del carrusel, como en el sitio: recorren las
            diapositivas y eligen la que se edita. */}
        {total > 1 && (
          <div className="mt-3 flex items-center justify-center">
            <div className="flex items-center gap-1 rounded-full bg-[#2c2621]/85 px-1.5 py-1 text-white shadow-sm">
              <button
                type="button"
                onClick={() => alElegir((indice - 1 + total) % total)}
                aria-label="Diapositiva anterior"
                className="flex h-9 w-9 items-center justify-center rounded-full text-white/85 transition-colors hover:bg-white/15 hover:text-white focus-visible:outline-2 focus-visible:outline-white"
              >
                <ChevronLeft className="h-5 w-5" aria-hidden />
              </button>
              <ol className="flex items-center gap-0.5">
                {diapositivas.map((x, i) => (
                  <li key={x.id}>
                    <button
                      type="button"
                      onClick={() => alElegir(i)}
                      aria-label={`Ver la ${i + 1}: ${nombreDe(x, i)}`}
                      aria-current={i === indice ? "true" : undefined}
                      className="flex h-9 min-w-6 items-center justify-center rounded-full px-1 focus-visible:outline-2 focus-visible:outline-white"
                    >
                      <span
                        className={`block h-1.5 rounded-full transition-all ${
                          i === indice ? "w-8 bg-white" : x.activo ? "w-1.5 bg-white/55" : "w-1.5 bg-white/20 ring-1 ring-white/50"
                        }`}
                      />
                    </button>
                  </li>
                ))}
              </ol>
              <span className="tabular px-1.5 text-[13px] font-semibold text-white/85" aria-hidden>
                {indice + 1}/{total}
              </span>
              <button
                type="button"
                onClick={() => alElegir((indice + 1) % total)}
                aria-label="Diapositiva siguiente"
                className="flex h-9 w-9 items-center justify-center rounded-full text-white/85 transition-colors hover:bg-white/15 hover:text-white focus-visible:outline-2 focus-visible:outline-white"
              >
                <ChevronRight className="h-5 w-5" aria-hidden />
              </button>
            </div>
          </div>
        )}
      </div>

      <p aria-live="polite" className="sr-only">
        {aviso}
      </p>
    </section>
  );
}

/** Las nueve zonas mientras se arrastra el texto: la elegida, encendida. */
function Zonas({ zona }: { zona: PosicionTexto }) {
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0 z-10 grid grid-cols-3 grid-rows-3 gap-1.5 p-1.5">
      {POSICIONES.map((p) => (
        <span
          key={p}
          className={`rounded-md border-2 border-dashed transition-colors ${
            p === zona ? "border-white bg-white/25" : "border-white/35 bg-black/10"
          }`}
        />
      ))}
    </div>
  );
}

/** «Solo imagen» sin imagen todavía: el lugar, listo para recibirla. */
function SinImagen({ nombre, alElegir }: { nombre: string; alElegir: (f: File) => void }) {
  return (
    <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-3 border-2 border-dashed border-foreground/20 bg-card p-4 text-center">
      <ImagePlus className="h-10 w-10 text-muted-foreground" strokeWidth={1.5} aria-hidden />
      <p className="text-base font-semibold">Falta la imagen</p>
      <label className="boton-accion inline-flex h-11 cursor-pointer items-center gap-2 rounded-lg px-4 text-base font-medium focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-accion">
        <Upload className="h-4 w-4" aria-hidden />
        Elegir {nombre.replace(/^la /, "")}
        <input
          type="file"
          accept="image/jpeg,image/png,image/webp,image/avif,image/heic,image/heif"
          className="sr-only"
          onChange={(e) => {
            const f = e.currentTarget.files?.[0];
            e.currentTarget.value = "";
            if (f) alElegir(f);
          }}
        />
      </label>
      <p className="hidden text-sm text-muted-foreground sm:block">o soltala acá</p>
    </div>
  );
}
