"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Loader2, Monitor, MousePointerClick, RotateCw, Smartphone } from "lucide-react";
import { tipoDe } from "@/lib/sitio/editables/tipos";
import { buscarRenglon, esLaFoto, indexar, mismaDireccion, ponerTexto, renglonesDe } from "@/lib/sitio/vista-previa";

export type Dispositivo = "compu" | "celular";
export type Hallazgo = "visto" | "escondido" | "no-esta";
/** La prioridad de un campo que no puede estar donde se tocó. */
export const NO_ESTA_ACA = 100;

/** Dónde se tocó: el menú, el pie o el cuerpo de la página. */
export type Zona = "menu" | "pie" | "cuerpo";

const ANCHO: Record<Dispositivo, number> = { compu: 1280, celular: 390 };

/**
 * Lo único que se le mete a la página del iframe: sin el botón «Editar esta
 * página». El resaltado va en una capa del panel encima del iframe, no en la
 * página: marcar elementos del sitio antes de que React termine de
 * hidratarlos daba errores de hidratación.
 */
const ESTILO = `[data-editar-esta-pagina]{display:none!important}`;

interface Caja {
  x: number;
  y: number;
  ancho: number;
  alto: number;
}

function cajaDe(el: Element, margen: number): Caja | null {
  // Un texto se marca por lo que ocupa la letra, no la caja entera: un
  // título de bloque ocupa todo el ancho aunque diga una palabra.
  let r = el.getBoundingClientRect();
  if (el.tagName !== "IMG" && el.tagName !== "INPUT" && el.tagName !== "TEXTAREA" && el.tagName !== "A") {
    const rango = el.ownerDocument.createRange();
    rango.selectNodeContents(el);
    const t = rango.getBoundingClientRect();
    if (t.width > 0 && t.height > 0) r = t;
  }
  if (r.width === 0 || r.height === 0) return null;
  return { x: r.left - margen, y: r.top - margen, ancho: r.width + margen * 2, alto: r.height + margen * 2 };
}

interface Props {
  ruta: string;
  /** Lo que el sitio muestra hoy de cada campo (el guardado o el de siempre). */
  valores: Record<string, string>;
  /** Lo que se está escribiendo y todavía no se guardó. */
  borradores: Record<string, string>;
  /** Fotos elegidas que todavía se están subiendo (blob:). */
  fotos: Record<string, string>;
  /** El campo a resaltar (para un interruptor, lo que muestra u oculta). */
  enfocado: string | null;
  /** Sube para volver a cargar la página (después de guardar una foto o un interruptor). */
  version: number;
  dispositivo: Dispositivo;
  setDispositivo: (d: Dispositivo) => void;
  /** Menor es mejor: entre varios campos con el mismo texto, cuál se elige. */
  prioridad: (clave: string, zona: Zona) => number;
  alElegir: (clave: string) => void;
  alTocarOtraCosa: () => void;
  alHallar?: (h: Hallazgo | null) => void;
}

/**
 * La página del sitio al lado de los campos. Es la de verdad, del mismo
 * origen, en un iframe: se ve igual que la ve un cliente, con lo guardado
 * más lo que se está escribiendo. Tocar algo elige el campo que lo cambia;
 * los enlaces no navegan (la vista previa sigue a la página elegida).
 */
export function VistaPrevia({
  ruta,
  valores,
  borradores,
  fotos,
  enfocado,
  version,
  dispositivo,
  setDispositivo,
  prioridad,
  alElegir,
  alTocarOtraCosa,
  alHallar,
}: Props) {
  const marco = useRef<HTMLIFrameElement>(null);
  const caja = useRef<HTMLDivElement>(null);
  const [medida, setMedida] = useState({ ancho: 0, alto: 0 });
  const [cargando, setCargando] = useState(true);
  const [mapa, setMapa] = useState(0);
  const [cajas, setCajas] = useState<{ foco: Caja[]; encima: Caja | null }>({ foco: [], encima: null });
  const focoEls = useRef<Element[]>([]);
  const encimaEl = useRef<Element | null>(null);

  // Lo que hay en la página, por campo y por elemento.
  const porClave = useRef(new Map<string, Element[][]>());
  const porElemento = useRef(new WeakMap<Element, string[]>());
  const mostrado = useRef(new Map<string, string>());
  const scroll = useRef<{ ruta: string; y: number } | null>(null);
  /** La página que ya se preparó: el `load` puede llegar antes de que React escuche, o dos veces. */
  const atendido = useRef<Document | null>(null);

  // Lo último de cada prop, para los manejadores del iframe.
  const ultimo = useRef({ valores, borradores, fotos, prioridad, alElegir, alTocarOtraCosa });
  useLayoutEffect(() => {
    ultimo.current = { valores, borradores, fotos, prioridad, alElegir, alTocarOtraCosa };
  });

  useEffect(() => {
    const el = caja.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setMedida({ ancho: e!.contentRect.width, alto: e!.contentRect.height }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const doc = () => {
    try {
      return marco.current?.contentDocument ?? null;
    } catch {
      return null;
    }
  };

  /** Pone en la página lo que se está escribiendo, renglón por renglón. */
  const aplicar = useCallback((k: string, texto: string) => {
    const antes = mostrado.current.get(k) ?? ultimo.current.valores[k];
    if (antes === texto) return;
    const lineas = porClave.current.get(k);
    const tipo = tipoDe(k);
    if (!lineas || (tipo !== "texto" && tipo !== "parrafo")) return;
    const nuevas = tipo === "parrafo" ? renglonesDe(k, texto) : [texto];
    lineas.forEach((els, i) => els.forEach((el) => ponerTexto(el, nuevas[i] ?? "")));
    mostrado.current.set(k, texto);
  }, []);

  /** Encuentra cada campo en la página y marca lo que se puede tocar. */
  const mapear = useCallback(() => {
    const d = doc();
    if (!d?.body) return;
    const { valores: v, borradores: b, fotos: f } = ultimo.current;
    const indice = indexar(d);
    const imgs = [...d.querySelectorAll("img")];
    const anclas = [...d.querySelectorAll("a[href]")];
    const origen = d.location.origin;
    const nuevoPorClave = new Map<string, Element[][]>();
    const nuevoPorElemento = new WeakMap<Element, string[]>();
    const sumar = (el: Element, k: string) => {
      const l = nuevoPorElemento.get(el);
      if (l) l.push(k);
      else nuevoPorElemento.set(el, [k]);
    };
    for (const k of Object.keys(v)) {
      const tipo = tipoDe(k);
      // Lo que la página muestra de este campo: si ya se aplicó un
      // borrador, ese; si no, lo guardado.
      const visto = mostrado.current.get(k) ?? v[k]!;
      if (tipo === "texto" || tipo === "parrafo") {
        const lineas = renglonesDe(k, visto).map((r) => buscarRenglon(indice, r));
        if (lineas.some((l) => l.length > 0)) {
          nuevoPorClave.set(k, lineas);
          lineas.flat().forEach((el) => sumar(el, k));
        }
      } else if (tipo === "imagen") {
        // La elegida que se está subiendo (blob:) o la guardada, la que esté.
        const posibles = [f[k], visto].filter((x): x is string => !!x);
        const encontradas = imgs.filter((i) =>
          posibles.some((valor) => esLaFoto(i.getAttribute("src") ?? "", valor) || esLaFoto(i.currentSrc, valor)),
        );
        if (encontradas.length) {
          nuevoPorClave.set(k, [encontradas]);
          encontradas.forEach((el) => sumar(el, k));
        }
      } else if (tipo === "enlace") {
        const encontradas = anclas.filter((a) => mismaDireccion(a.getAttribute("href") ?? "", visto, origen));
        if (encontradas.length) {
          nuevoPorClave.set(k, [encontradas]);
          encontradas.forEach((el) => sumar(el, k));
        }
      }
    }
    porClave.current = nuevoPorClave;
    porElemento.current = nuevoPorElemento;
    // Lo que se escribió antes de que la página terminara de cargar.
    for (const [k, texto] of Object.entries(b)) aplicar(k, texto);
    setMapa((n) => n + 1);
  }, [aplicar]);

  /** Las cajas del resaltado, en coordenadas del iframe. */
  const medir = useCallback(() => {
    setCajas({
      foco: focoEls.current.flatMap((e) => cajaDe(e, 4) ?? []),
      encima: encimaEl.current ? cajaDe(encimaEl.current, 3) : null,
    });
  }, []);

  /** Lo editable bajo el puntero (o el toque): el elemento y sus campos. */
  const editableEn = (inicio: Element | null): { el: Element; claves: string[] } | null => {
    // Fuera del <main>: el pie, o el menú y lo que flota (el desplegable de
    // productos, los avisos). Adentro hay <header> de secciones que no son el menú.
    const zona: Zona = !inicio || inicio.closest("main") ? "cuerpo" : inicio.closest("footer") ? "pie" : "menu";
    const p = ultimo.current.prioridad;
    let el = inicio;
    for (let i = 0; el && i < 6; i++, el = el.parentElement) {
      const ks = porElemento.current.get(el);
      // Un enlace sin texto editable (el de una tarjeta): vale su dirección.
      // Lo que no puede estar en esta zona (el «Techos» del menú en la
      // tarjeta de una categoría) no cuenta.
      const claves = (ks?.filter((k) => (tipoDe(k) !== "enlace" || el!.tagName === "A") && p(k, zona) < NO_ESTA_ACA) ?? []).sort(
        (a, b) => p(a, zona) - p(b, zona),
      );
      if (claves.length) return { el, claves };
    }
    return null;
  };

  // Cada carga de la página (la primera, al cambiar de ruta o al recargar).
  const alCargar = () => {
    const d = doc();
    const w = marco.current?.contentWindow;
    if (!d || !w || d.location.href === "about:blank" || atendido.current === d) return;
    atendido.current = d;
    mostrado.current = new Map();
    focoEls.current = [];
    encimaEl.current = null;
    const estilo = d.createElement("style");
    estilo.textContent = ESTILO;
    d.head?.appendChild(estilo);
    // Tocar elige; nada navega ni se manda.
    const tocar = (e: MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const hallado = editableEn(e.target as Element | null);
      if (hallado) {
        ultimo.current.alElegir(hallado.claves[0]!);
        return;
      }
      ultimo.current.alTocarOtraCosa();
    };
    const frenar = (e: Event) => {
      e.preventDefault();
      e.stopPropagation();
    };
    d.addEventListener("click", tocar, true);
    d.addEventListener("auxclick", frenar, true);
    d.addEventListener("submit", frenar, true);
    let cuadro = 0;
    const remedir = () => {
      cancelAnimationFrame(cuadro);
      cuadro = requestAnimationFrame(medir);
    };
    w.addEventListener(
      "scroll",
      () => {
        scroll.current = { ruta: d.location.pathname + d.location.search, y: w.scrollY };
        remedir();
      },
      { passive: true },
    );
    w.addEventListener("resize", remedir);
    // Lo que se puede tocar se marca al pasar por encima.
    d.addEventListener("mousemove", (e) => {
      const el = editableEn(e.target as Element)?.el ?? null;
      if (el !== encimaEl.current) {
        encimaEl.current = el;
        d.documentElement.style.cursor = el ? "pointer" : "";
        remedir();
      }
    });
    d.addEventListener("mouseleave", () => {
      encimaEl.current = null;
      remedir();
    });
    // La página termina de llegar por partes (el encabezado, el menú): se
    // vuelve a mapear cuando deja de cambiar.
    let espera: ReturnType<typeof setTimeout> | undefined;
    const obs = new MutationObserver(() => {
      clearTimeout(espera);
      espera = setTimeout(mapear, 350);
    });
    obs.observe(d.body, { childList: true, subtree: true });
    mapear();
    if (scroll.current && scroll.current.ruta === d.location.pathname + d.location.search) w.scrollTo(0, scroll.current.y);
    setCargando(false);
  };

  // Si la página terminó de cargar antes de que el panel se hidratara, el
  // `onLoad` no llega: se la atiende igual.
  useEffect(() => {
    if (doc()?.readyState === "complete") alCargar();
  });

  // Recargar sin perder dónde estaba.
  const [versionVista, setVersionVista] = useState(version);
  if (versionVista !== version) {
    setVersionVista(version);
    setCargando(true);
  }
  useEffect(() => {
    if (version === 0) return;
    try {
      marco.current?.contentWindow?.location.reload();
    } catch {
      /* el iframe todavía no cargó */
    }
  }, [version]);

  // Lo que se escribe, a la página.
  useEffect(() => {
    const k = new Set([...Object.keys(borradores), ...mostrado.current.keys()]);
    for (const c of k) aplicar(c, borradores[c] ?? valores[c] ?? "");
  }, [borradores, valores, aplicar]);

  // Las fotos elegidas, antes de terminar de subir.
  useEffect(() => {
    for (const [k, url] of Object.entries(fotos)) {
      for (const el of porClave.current.get(k)?.flat() ?? []) {
        el.removeAttribute("srcset");
        el.setAttribute("src", url);
      }
    }
  }, [fotos, mapa]);

  // El campo elegido: se resalta y se lleva a la vista.
  useEffect(() => {
    const d = doc();
    const w = marco.current?.contentWindow;
    if (!d || !w || cargando) return;
    focoEls.current = [];
    if (!enfocado) {
      medir();
      alHallar?.(null);
      return;
    }
    let els = porClave.current.get(enfocado)?.flat() ?? [];
    if (tipoDe(enfocado) === "enlace" && els.length > 1) {
      // Varios enlaces van al mismo lugar: el de este botón es el que tiene
      // su texto (`portada.respaldo.enlace` ↔ `portada.respaldo.boton`).
      const base = enfocado.slice(0, -".enlace".length) + ".";
      const propios = [...porClave.current.entries()]
        .filter(([k]) => k !== enfocado && k.startsWith(base))
        .flatMap(([, l]) => l.flat());
      const suyos = els.filter((a) => propios.some((p) => a === p || a.contains(p)));
      if (suyos.length) els = suyos;
    }
    // Lo de una página se busca en su cuerpo, no en el menú que dice lo mismo.
    if (!/^(menu|pie|avisos|negocio)\./.test(enfocado)) {
      const adentro = els.filter((e) => e.closest("main"));
      if (adentro.length) els = adentro;
      // Ni en la miga de pan («Inicio › Moldava»).
      const fueraDeNav = els.filter((e) => !e.closest("nav"));
      if (fueraDeNav.length) els = fueraDeNav;
    }
    focoEls.current = els;
    medir();
    if (els.length === 0) {
      alHallar?.("no-esta");
      return;
    }
    const visible = els.find((e) => {
      const r = e.getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    });
    if (!visible) {
      alHallar?.("escondido");
      return;
    }
    alHallar?.("visto");
    const r = visible.getBoundingClientRect();
    // A mano y no con scrollIntoView, que también movía la pantalla del panel.
    if (r.top < 60 || r.bottom > w.innerHeight - 20) {
      const reducir = w.matchMedia("(prefers-reduced-motion: reduce)").matches;
      w.scrollTo({ top: Math.max(0, w.scrollY + r.top - w.innerHeight / 2 + r.height / 2), behavior: reducir ? "auto" : "smooth" });
    }
  }, [enfocado, mapa, cargando, alHallar, medir]);

  const ancho = ANCHO[dispositivo];
  const escala = medida.ancho > 0 ? Math.min(1, (medida.ancho - (dispositivo === "celular" ? 24 : 0)) / ancho) : 1;
  const alto = medida.alto > 0 ? medida.alto / escala - (dispositivo === "celular" ? 24 / escala : 0) : 800;

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          {cargando ? (
            <>
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden /> Cargando la página…
            </>
          ) : (
            <>
              <MousePointerClick className="h-4 w-4" aria-hidden /> Tocá un texto o una foto para cambiarlo
            </>
          )}
        </p>
        <div className="flex items-center gap-1">
          <div role="radiogroup" aria-label="Ver como" className="flex rounded-[10px] bg-hundida p-1">
            {(
              [
                ["compu", "Compu", Monitor],
                ["celular", "Celular", Smartphone],
              ] as const
            ).map(([d, nombre, Icono]) => (
              <button
                key={d}
                type="button"
                role="radio"
                aria-checked={dispositivo === d}
                onClick={() => setDispositivo(d)}
                className={`inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-semibold transition-colors ${
                  dispositivo === d ? "bg-card text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Icono className="h-4 w-4" aria-hidden />
                {nombre}
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => {
              setCargando(true);
              try {
                marco.current?.contentWindow?.location.reload();
              } catch {
                /* nada */
              }
            }}
            aria-label="Volver a cargar la vista previa"
            title="Volver a cargar"
            className="flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <RotateCw className="h-4 w-4" aria-hidden />
          </button>
        </div>
      </div>
      <div
        ref={caja}
        className={`relative min-h-0 flex-1 overflow-hidden rounded-xl ${dispositivo === "celular" ? "tarjeta-hundida flex justify-center pt-3" : "tarjeta"}`}
      >
        <iframe
          ref={marco}
          src={ruta}
          title="Vista previa del sitio"
          onLoad={alCargar}
          style={{
            width: ancho,
            height: alto,
            transform: `scale(${escala})`,
            transformOrigin: "top left",
            ...(dispositivo === "celular" ? { position: "absolute", left: `calc(50% - ${(ancho * escala) / 2}px)`, top: 12 } : {}),
          }}
          className={`block border-0 bg-white ${dispositivo === "celular" ? "rounded-[22px] shadow-[0_0_0_6px_var(--oscuro-marca)]" : ""}`}
        />
        {/* El resaltado, encima del iframe y con su misma escala. */}
        <div
          aria-hidden
          className="pointer-events-none absolute overflow-hidden"
          style={{
            width: ancho,
            height: alto,
            transform: `scale(${escala})`,
            transformOrigin: "top left",
            left: dispositivo === "celular" ? `calc(50% - ${(ancho * escala) / 2}px)` : 0,
            top: dispositivo === "celular" ? 12 : 0,
          }}
        >
          {cajas.encima && !cajas.foco.some((c) => c.x === cajas.encima!.x && c.y === cajas.encima!.y) && (
            <div
              className="absolute rounded-[4px] border-2 border-dashed border-marca-naranja bg-marca-naranja/5"
              style={{ left: cajas.encima.x, top: cajas.encima.y, width: cajas.encima.ancho, height: cajas.encima.alto }}
            />
          )}
          {cajas.foco.map((c, i) => (
            <div
              key={i}
              className={`absolute rounded-[6px] border-[3px] border-marca-naranja motion-safe:animate-[pulse_1s_ease-in-out_2] ${
                cajas.foco.length === 1 ? "shadow-[0_0_0_4000px_rgb(0_0_0/0.14)]" : ""
              }`}
              style={{ left: c.x, top: c.y, width: c.ancho, height: c.alto }}
            />
          ))}
        </div>
        {cargando && <div className="pointer-events-none absolute inset-0 bg-background/40" aria-hidden />}
      </div>
    </div>
  );
}
