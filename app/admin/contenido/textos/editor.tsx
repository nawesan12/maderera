"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { ChevronDown, ExternalLink, History, PanelsTopLeft, PencilLine, Search, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { PAGINAS_EDITABLES } from "@/lib/sitio/editables";
import { dondeDeLaSeccion, dondeDelCampo, paginasAgrupadas } from "@/lib/sitio/editables/guia";
import { rutaDeImagen, tipoDe, type CampoEditable, type PaginaEditable, type SeccionEditable } from "@/lib/sitio/editables/tipos";
import { edicionDe, rutaDelSitio } from "@/lib/sitio/editar";
import { Campo, type QuienYCuando } from "./campo";
import { NO_ESTA_ACA, VistaPrevia, type Dispositivo, type Hallazgo, type Zona } from "./vista-previa";

/** Para buscar sin tildes ni mayúsculas: «tapacanto» encuentra «Tapacantos». */
function plano(v: string) {
  return v.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();
}

interface Ubicacion {
  pagina: PaginaEditable;
  seccion: SeccionEditable;
  campo: CampoEditable;
}

/** Cada campo con su página y su sección. */
const UBICACION: ReadonlyMap<string, Ubicacion> = new Map(
  PAGINAS_EDITABLES.flatMap((pagina) =>
    pagina.secciones.flatMap((seccion) => seccion.campos.map((campo) => [campo.clave, { pagina, seccion, campo }] as const)),
  ),
);

/** Lo que el sitio muestra de cada campo si nadie lo cambió. */
const DE_SIEMPRE: Record<string, string> = Object.fromEntries(
  [...UBICACION.values()].map(({ campo: c }) => [c.clave, typeof c.porDefecto === "string" ? c.porDefecto : rutaDeImagen(c.porDefecto)]),
);

/** Las páginas que salen en todas: un texto suyo se busca después que los de la página elegida. */
const EN_TODAS = new Set(["menu", "pie", "avisos", "negocio"]);

const GRUPOS = paginasAgrupadas(PAGINAS_EDITABLES);

/**
 * Lo que muestra u oculta un interruptor, para resaltarlo en la vista previa:
 * «portada.beneficios.obra.mostrar» es «portada.beneficios.obra»; el de una
 * sección entera, su primer texto.
 */
function relacionado(clave: string): string {
  if (tipoDe(clave) !== "interruptor") return clave;
  const base = clave.slice(0, -".mostrar".length);
  if (UBICACION.has(base)) return base;
  const u = UBICACION.get(clave);
  return u?.seccion.campos.find((c) => c.clave !== clave && tipoDe(c.clave) === "texto")?.clave ?? clave;
}


/**
 * Los textos, fotos y enlaces del sitio, con la página de verdad al lado
 * (22/12/2026). A la izquierda, los campos de la página elegida; a la
 * derecha, la vista previa: al tocar un campo se resalta dónde está, lo que
 * se escribe aparece antes de guardar, y tocar algo en la página lleva a su
 * campo. En el celular, las dos cosas se alternan.
 */
export function EditorDeTextos({
  guardados: inicial,
  historial,
  paginaInicial,
  parteInicial,
  rutaInicial,
  rutasDeMuestra,
}: {
  guardados: Record<string, string>;
  /** Quién cambió cada campo y cuándo, de la bitácora. */
  historial: Record<string, QuienYCuando>;
  /** La página que se abre (`?seccion=portada`), desde «Editar esta página». */
  paginaInicial?: string;
  /** La sección de esa página a la que se baja (`&parte=pagos`). */
  parteInicial?: string;
  /** La dirección exacta desde donde se llegó (`&ver=/sucursales/casa-central`). */
  rutaInicial?: string;
  /** Una dirección de verdad para las páginas que no tienen una sola (la ficha de un producto). */
  rutasDeMuestra: Record<string, string>;
}) {
  const [guardados, setGuardados] = useState(inicial);
  const [cambiosDeAhora, setCambiosDeAhora] = useState<Record<string, QuienYCuando>>({});
  const [pagina, setPaginaElegida] = useState(
    PAGINAS_EDITABLES.some((p) => p.id === paginaInicial) ? paginaInicial! : (PAGINAS_EDITABLES[0]?.id ?? ""),
  );
  const [modo, setModo] = useState<"pagina" | "cambios">("pagina");
  const [busqueda, setBusqueda] = useState("");
  const [enfocado, setEnfocado] = useState<string | null>(null);
  const [borradores, setBorradores] = useState<Record<string, string>>({});
  const [fotos, setFotos] = useState<Record<string, string>>({});
  const [version, setVersion] = useState(0);
  const [vista, setVista] = useState<"campos" | "previa">("campos");
  const telefono = useSyncExternalStore(suscribirAlAncho, esTelefono, () => false);
  const [eleccion, setDispositivo] = useState<Dispositivo | null>(null);
  // En el teléfono, la vista previa arranca como celular.
  const dispositivo: Dispositivo = eleccion ?? (telefono ? "celular" : "compu");
  const [hallazgo, setHallazgo] = useState<Hallazgo | null>(null);
  const [otraCosa, setOtraCosa] = useState(false);
  const [indiceAbierto, setIndiceAbierto] = useState(false);
  // Nunca de otro origen (lib/sitio/editar.ts: rutaDelSitio).
  const [ver] = useState(() => rutaDelSitio(rutaInicial));
  const pendiente = useRef<string | null>(null);

  const actual = PAGINAS_EDITABLES.find((p) => p.id === pagina) ?? PAGINAS_EDITABLES[0]!;

  // La página elegida queda en la dirección: al recargar, o al volver desde
  // el sitio, se abre la misma.
  const setPagina = (id: string) => {
    setPaginaElegida(id);
    setModo("pagina");
    setBusqueda("");
    setEnfocado(null);
    const url = new URL(window.location.href);
    url.searchParams.set("seccion", id);
    url.searchParams.delete("parte");
    url.searchParams.delete("ver");
    window.history.replaceState(window.history.state, "", url);
  };

  // Al llegar con una sección pedida, se baja hasta ella.
  useEffect(() => {
    if (!paginaInicial || !parteInicial) return;
    const espera = setTimeout(() => {
      document.getElementById(`seccion-${paginaInicial}-${parteInicial}`)?.scrollIntoView({ block: "start" });
    }, 150);
    return () => clearTimeout(espera);
  }, [paginaInicial, parteInicial]);

  const cambiados = (id: string) =>
    PAGINAS_EDITABLES.find((p) => p.id === id)
      ?.secciones.flatMap((s) => s.campos)
      .filter((c) => c.clave in guardados).length ?? 0;
  const totalCambiados = Object.keys(guardados).filter((k) => UBICACION.has(k)).length;

  // Con algo escrito en el buscador, se busca en todo el sitio: lo que dice
  // ahora, lo que decía siempre, el nombre del campo y dónde está.
  const resultados = useMemo(() => {
    const q = plano(busqueda.trim());
    if (q.length < 2) return null;
    return [...UBICACION.values()].filter(({ pagina: p, seccion: s, campo: c }) => {
      const original = typeof c.porDefecto === "string" ? c.porDefecto : "";
      const valor = guardados[c.clave] ?? original;
      return [p.titulo, s.titulo, c.etiqueta, valor, original, dondeDeLaSeccion(p, s) ?? "", dondeDelCampo(c) ?? ""].some((v) =>
        plano(v).includes(q),
      );
    });
  }, [busqueda, guardados]);

  // «Lo que cambiaste»: todo lo que no está como siempre, lo último arriba.
  const quienYCuando = useCallback((k: string) => cambiosDeAhora[k] ?? historial[k], [cambiosDeAhora, historial]);
  const cambios = useMemo(
    () =>
      Object.keys(guardados)
        .flatMap((k) => {
          const u = UBICACION.get(k);
          return u ? [u] : [];
        })
        .sort((a, b) => (quienYCuando(b.campo.clave)?.cuando ?? "").localeCompare(quienYCuando(a.campo.clave)?.cuando ?? "")),
    [guardados, quienYCuando],
  );

  const alGuardar = (clave: string, valor: string | null) => {
    setGuardados((g) => {
      const n = { ...g };
      if (valor === null) delete n[clave];
      else n[clave] = valor;
      return n;
    });
    setCambiosDeAhora((c) => ({ ...c, [clave]: { quien: "vos", cuando: new Date().toISOString() } }));
  };
  const alEscribir = useCallback((clave: string, b: string | null) => {
    setBorradores((prev) => {
      if (b === null) {
        if (!(clave in prev)) return prev;
        const n = { ...prev };
        delete n[clave];
        return n;
      }
      return { ...prev, [clave]: b };
    });
  }, []);
  const alFoto = useCallback((clave: string, url: string | null) => {
    setFotos((prev) => {
      const n = { ...prev };
      if (url === null) delete n[clave];
      else n[clave] = url;
      return n;
    });
  }, []);
  const alEnfocar = useCallback((clave: string) => {
    setEnfocado(clave);
    setOtraCosa(false);
  }, []);
  const recargar = useCallback(() => setVersion((v) => v + 1), []);

  // Lo que se ve en el sitio hoy, para encontrarlo en la vista previa.
  const valores = useMemo(() => ({ ...DE_SIEMPRE, ...guardados }), [guardados]);

  // Qué página muestra la vista previa: la del campo elegido, o la de la
  // página abierta; la exacta de donde se vino, mientras sea la misma.
  const ubicado = enfocado ? UBICACION.get(enfocado) : undefined;
  const paginaDeLaVista = ubicado?.pagina ?? actual;
  const rutaDe = (p: PaginaEditable, s?: SeccionEditable) => {
    if (ver && edicionDe(ver).seccion === p.id && (!s?.ruta || s.ruta === p.ruta)) return ver;
    return rutasDeMuestra[`${p.id}.${s?.id}`] ?? s?.ruta ?? rutasDeMuestra[p.id] ?? p.ruta;
  };
  // Sin un campo elegido, la sección con la que se llegó (`parte`): llegar a
  // «Pagar un pedido» mostraba la confirmación de la compra (29/12).
  const seccionPedida =
    !ubicado && parteInicial && actual.id === paginaInicial ? actual.secciones.find((s) => s.id === parteInicial) : undefined;
  const rutaDeLaVista = rutaDe(paginaDeLaVista, ubicado?.seccion ?? seccionPedida);

  const prioridad = useCallback(
    (k: string, zona: Zona) => {
      const u = UBICACION.get(k);
      if (!u) return 9;
      const id = u.pagina.id;
      // Lo tocado en el pie es del pie aunque el menú diga lo mismo.
      let base = id === pagina ? 0 : EN_TODAS.has(id) ? 1 : 2;
      if (zona === "pie" && id === "pie") base = -1;
      if (zona === "menu" && (id === "menu" || id === "avisos")) base = -1;
      // El menú y el pie no salen en el cuerpo: «Techos» en una tarjeta es
      // el nombre de la categoría, no el del menú.
      if (zona === "cuerpo" && (id === "menu" || id === "pie")) return NO_ESTA_ACA;
      return base + (tipoDe(k) === "enlace" ? 0.5 : 0);
    },
    [pagina],
  );

  /** Lleva al campo (y a su página, si es de otra), lo enfoca y lo muestra. */
  const irAlCampo = useCallback(
    (clave: string) => {
      setVista("campos");
      setOtraCosa(false);
      const visible = document.getElementById(`bloque-${clave}`);
      if (!visible) {
        const u = UBICACION.get(clave);
        if (!u) return;
        pendiente.current = clave;
        setPaginaElegida(u.pagina.id);
        setModo("pagina");
        setBusqueda("");
      }
      setEnfocado(clave);
      if (visible) enfocarBloque(visible);
    },
    [],
  );
  useEffect(() => {
    const k = pendiente.current;
    if (!k) return;
    const el = document.getElementById(`bloque-${k}`);
    if (el) {
      pendiente.current = null;
      enfocarBloque(el);
    }
  });

  const campo = (c: CampoEditable) => (
    <Campo
      key={c.clave}
      campo={c}
      donde={dondeDelCampo(c)}
      guardado={guardados[c.clave]}
      alGuardar={alGuardar}
      alEscribir={alEscribir}
      alEnfocar={alEnfocar}
      alFoto={alFoto}
      alCambiarLaPagina={recargar}
      activo={enfocado === c.clave}
      historial={quienYCuando(c.clave)}
      alVerDonde={() => {
        setEnfocado(c.clave);
        setVista("previa");
      }}
    />
  );

  const otras = edicionDe(rutaDeLaVista).otras;

  return (
    <div className="space-y-4">
      <h1 className="text-[28px] font-bold tracking-[-0.02em]">Textos y fotos del sitio</h1>

      {/* La barra: qué página, buscar en todo, y lo que ya se cambió. */}
      <div className="flex flex-wrap items-center gap-2">
        <Popover open={indiceAbierto} onOpenChange={setIndiceAbierto}>
          <PopoverTrigger
            className="flex min-h-14 min-w-0 flex-[1_1_260px] items-center justify-between gap-3 rounded-xl bg-card px-4 py-2 text-left shadow-[var(--sombra-hoja)] transition-colors hover:bg-muted lg:flex-none lg:min-w-[300px]"
            aria-label={`Página: ${actual.titulo}. Cambiar de página`}
          >
            <span className="min-w-0">
              <span className="block text-sm text-muted-foreground">Página</span>
              <span className="block truncate text-lg font-bold leading-tight">{actual.titulo}</span>
            </span>
            <ChevronDown className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
          </PopoverTrigger>
          <PopoverContent align="start" className="max-h-[min(70vh,640px)] w-[min(24rem,calc(100vw-2rem))] overflow-y-auto p-2">
            <nav aria-label="Páginas del sitio">
              {GRUPOS.map((g) => (
                <section key={g.titulo} className="pb-2">
                  <h2 className="px-3 pb-1 pt-2 text-sm font-semibold text-muted-foreground">{g.titulo}</h2>
                  <ul>
                    {g.paginas.map((p) => {
                      const n = cambiados(p.id);
                      const activa = modo === "pagina" && p.id === actual.id;
                      return (
                        <li key={p.id}>
                          <button
                            type="button"
                            onClick={() => {
                              setPagina(p.id);
                              setIndiceAbierto(false);
                            }}
                            aria-current={activa ? "page" : undefined}
                            className={`flex min-h-12 w-full items-center justify-between gap-3 rounded-lg px-3 text-left text-base font-medium transition-colors ${
                              activa ? "bg-naranja-claro text-acento-sobre-claro" : "hover:bg-muted"
                            }`}
                          >
                            {p.titulo}
                            {n > 0 && (
                              <span className="tabular shrink-0 rounded-full bg-hundida px-2 py-0.5 text-sm text-muted-foreground">
                                {n} {n === 1 ? "cambio" : "cambios"}
                              </span>
                            )}
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              ))}
            </nav>
          </PopoverContent>
        </Popover>

        <div className="relative min-w-0 flex-[1_1_240px]">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden />
          <Input
            value={busqueda}
            onChange={(e) => setBusqueda(e.target.value)}
            placeholder="Buscar lo que dice el sitio"
            className="h-14 rounded-xl pl-11 pr-11 text-base"
            aria-label="Buscar un texto en todo el sitio"
          />
          {busqueda && (
            <button
              type="button"
              onClick={() => setBusqueda("")}
              aria-label="Borrar la búsqueda"
              className="absolute right-1.5 top-1/2 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <X className="h-5 w-5" aria-hidden />
            </button>
          )}
        </div>

        <button
          type="button"
          onClick={() => {
            setBusqueda("");
            setModo(modo === "cambios" ? "pagina" : "cambios");
            setEnfocado(null);
          }}
          aria-pressed={modo === "cambios"}
          className={`inline-flex min-h-14 flex-[1_1_auto] items-center justify-center gap-2 rounded-xl px-4 text-base font-semibold transition-colors sm:flex-none ${
            modo === "cambios" ? "bg-oscuro-marca text-white" : "bg-card shadow-[var(--sombra-hoja)] hover:bg-muted"
          }`}
        >
          <History className="h-5 w-5" aria-hidden />
          Lo que cambiaste
          <span className={`tabular rounded-full px-2 py-0.5 text-sm ${modo === "cambios" ? "bg-white/15" : "bg-hundida"}`}>{totalCambiados}</span>
        </button>
      </div>

      {/* En el teléfono: los campos o la página, uno por vez. */}
      <div role="tablist" aria-label="Qué mostrar" className="sticky top-[64px] z-20 grid grid-cols-2 gap-1 rounded-xl bg-hundida p-1 lg:hidden">
        {(
          [
            ["campos", "Campos", PencilLine],
            ["previa", "Vista previa", PanelsTopLeft],
          ] as const
        ).map(([v, nombre, Icono]) => (
          <button
            key={v}
            type="button"
            role="tab"
            aria-selected={vista === v}
            onClick={() => setVista(v)}
            className={`inline-flex h-12 items-center justify-center gap-2 rounded-lg text-base font-semibold transition-colors ${
              vista === v ? "bg-card text-foreground shadow-sm" : "text-muted-foreground"
            }`}
          >
            <Icono className="h-5 w-5" aria-hidden />
            {nombre}
          </button>
        ))}
      </div>

      <div className="grid gap-6 lg:grid-cols-[minmax(360px,440px)_minmax(0,1fr)]">
        <div className={`min-w-0 space-y-5 ${vista === "previa" ? "hidden lg:block" : ""}`}>
          {resultados ? (
            <section className="space-y-3" aria-live="polite" aria-label="Resultados de la búsqueda">
              <p className="text-base text-muted-foreground">
                {resultados.length === 0
                  ? "No hay ningún texto con eso. Probá con otra palabra de las que se ven en el sitio."
                  : `${resultados.length} ${resultados.length === 1 ? "lugar" : "lugares"} con «${busqueda.trim()}»`}
              </p>
              {resultados.slice(0, 60).map(({ pagina: p, seccion: s, campo: c }) => (
                <div key={c.clave} className="tarjeta px-5 py-3">
                  <p className="pt-1 text-sm font-semibold text-muted-foreground">
                    {p.titulo} › {s.titulo}
                  </p>
                  {campo(c)}
                </div>
              ))}
              {resultados.length > 60 && <p className="text-base text-muted-foreground">Hay más: escribí una palabra más para achicar la lista.</p>}
            </section>
          ) : modo === "cambios" ? (
            <section className="space-y-3" aria-label="Lo que cambiaste">
              {cambios.length === 0 ? (
                <div className="tarjeta p-6 text-center">
                  <p className="text-lg font-semibold">Todo está como siempre</p>
                  <p className="mt-1 text-base text-muted-foreground">Lo que cambies va a aparecer acá, para volverlo atrás si hace falta.</p>
                </div>
              ) : (
                cambios.map(({ pagina: p, seccion: s, campo: c }) => (
                  <div key={c.clave} className="tarjeta px-5 py-3">
                    <p className="pt-1 text-sm font-semibold text-muted-foreground">
                      {p.titulo} › {s.titulo}
                    </p>
                    {campo(c)}
                  </div>
                ))
              )}
            </section>
          ) : (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-2xl font-bold">{actual.titulo}</h2>
                <a
                  href={rutaDe(actual)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex min-h-11 items-center gap-2 rounded-lg px-3 text-base font-semibold text-acento-texto hover:bg-muted"
                >
                  Abrir en otra pestaña
                  <ExternalLink className="h-4 w-4" aria-hidden />
                </a>
              </div>
              {/* Lo que se ve primero, lo de Google al final (objeciones de la
                  dueña, 21/12). */}
              {[...actual.secciones]
                .sort((a, b) => Number(a.id === "buscadores") - Number(b.id === "buscadores"))
                .map((s) => {
                  const donde = dondeDeLaSeccion(actual, s);
                  return (
                    <section
                      key={s.id}
                      className="tarjeta scroll-mt-28 px-5 pb-3 pt-5"
                      aria-labelledby={`titulo-${actual.id}-${s.id}`}
                      id={`seccion-${actual.id}-${s.id}`}
                    >
                      <h3 className="text-lg font-bold leading-tight" id={`titulo-${actual.id}-${s.id}`}>
                        {s.titulo}
                      </h3>
                      {donde && <p className="mt-1 text-base text-muted-foreground">{donde}</p>}
                      <div className="mt-2">{s.campos.map(campo)}</div>
                    </section>
                  );
                })}
            </>
          )}
        </div>

        <aside
          aria-label="Vista previa"
          className={`min-w-0 lg:sticky lg:top-[76px] lg:block lg:h-[calc(100dvh-96px)] ${
            vista === "previa" ? "h-[calc(100dvh-200px)] min-h-[420px]" : "hidden"
          }`}
        >
          <div className="flex h-full flex-col gap-2">
            {(otraCosa || (enfocado && hallazgo && hallazgo !== "visto")) && (
              <div role="status" className="tarjeta-atencion flex flex-wrap items-center gap-x-3 gap-y-1 px-3.5 py-2.5 text-base">
                {otraCosa ? (
                  <>
                    <span className="font-medium">Eso no se cambia desde acá.</span>
                    {otras.map((o) => (
                      <a key={o.href} href={o.href} className="font-semibold text-acento-texto underline-offset-4 hover:underline">
                        {o.nombre}
                      </a>
                    ))}
                  </>
                ) : hallazgo === "escondido" ? (
                  <span>Está en un menú o una ventanita que ahora está cerrada.</span>
                ) : (
                  <span>Esto no se ve en esta pantalla: sale en otro momento (un aviso, un paso de la compra, Google).</span>
                )}
              </div>
            )}
            <div className="min-h-0 flex-1">
              <VistaPrevia
                ruta={rutaDeLaVista}
                valores={valores}
                borradores={borradores}
                fotos={fotos}
                enfocado={enfocado ? relacionado(enfocado) : null}
                version={version}
                dispositivo={dispositivo}
                setDispositivo={setDispositivo}
                prioridad={prioridad}
                alElegir={irAlCampo}
                alTocarOtraCosa={() => {
                  setOtraCosa(true);
                  setEnfocado(null);
                }}
                alHallar={setHallazgo}
              />
            </div>
          </div>
        </aside>
      </div>
    </div>
  );
}

const ANCHO_DE_TELEFONO = "(max-width: 1023px)";
function suscribirAlAncho(avisar: () => void) {
  const m = window.matchMedia(ANCHO_DE_TELEFONO);
  m.addEventListener("change", avisar);
  return () => m.removeEventListener("change", avisar);
}
function esTelefono() {
  return window.matchMedia(ANCHO_DE_TELEFONO).matches;
}

/** Baja hasta el campo y pone el cursor en lo primero que se puede usar. */
function enfocarBloque(el: HTMLElement) {
  el.scrollIntoView({ block: "center", behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  // Lo que se edita primero; un botón solo si se ve (el «Ver dónde está» del
  // teléfono está escondido en la compu).
  const destino =
    el.querySelector<HTMLElement>("input:not([type=file]):not([aria-hidden=true]), textarea, [role=switch]") ??
    [...el.querySelectorAll<HTMLElement>("button")].find((b) => b.offsetParent !== null);
  destino?.focus({ preventScroll: true });
}
