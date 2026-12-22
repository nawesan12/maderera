"use client";

import { useEffect, useMemo, useRef, useState, useTransition } from "react";
import { toast } from "sonner";
import { Check, ExternalLink, ImagePlus, Loader2, RotateCcw, Search, Undo2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { PAGINAS_EDITABLES } from "@/lib/sitio/editables";
import { rutaDeImagen, tipoDe, type CampoEditable } from "@/lib/sitio/editables/tipos";
import { avisoDeLargo } from "@/lib/sitio/editables/largo";
import { prepararImagen, problemaDeLaFoto } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";
import { guardarTextoDelSitio, subirImagenDelSitio } from "./actions";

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

/** Para buscar sin tildes ni mayúsculas: «tapacanto» encuentra «Tapacantos». */
function plano(v: string) {
  return v.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();
}

/**
 * Los textos, fotos y enlaces del sitio, por página. A la izquierda las
 * páginas; a la derecha sus secciones, cada una con sus campos. Cada campo se
 * guarda solo al salir de él (o con Enter en los cortos) y dice si está como
 * siempre o cambiado, con «Volver al original».
 */
export function EditorDeTextos({
  guardados: inicial,
  paginaInicial,
  parteInicial,
}: {
  guardados: Record<string, string>;
  /** La página que se abre (`?seccion=portada`), desde «Editar esta página». */
  paginaInicial?: string;
  /** La sección de esa página a la que se baja (`&parte=pagos`). */
  parteInicial?: string;
}) {
  const [guardados, setGuardados] = useState(inicial);
  const [pagina, setPaginaElegida] = useState(
    PAGINAS_EDITABLES.some((p) => p.id === paginaInicial) ? paginaInicial! : (PAGINAS_EDITABLES[0]?.id ?? ""),
  );
  // La página elegida queda en la dirección: al recargar, o al volver desde
  // el sitio, se abre la misma.
  const setPagina = (id: string) => {
    setPaginaElegida(id);
    const url = new URL(window.location.href);
    url.searchParams.set("seccion", id);
    url.searchParams.delete("parte");
    window.history.replaceState(window.history.state, "", url);
  };
  // Al llegar con una página (o una sección) pedida, se la lleva a la vista:
  // en el teléfono las páginas son una fila que se desliza y la elegida
  // podía quedar fuera.
  useEffect(() => {
    if (!paginaInicial) return;
    // Después de que Next deja la vista arriba al terminar de navegar.
    const espera = setTimeout(() => {
      document.querySelector(`[data-pagina="${CSS.escape(paginaInicial)}"]`)?.scrollIntoView({ block: "nearest", inline: "center" });
      if (parteInicial) {
        document.getElementById(`seccion-${paginaInicial}-${parteInicial}`)?.scrollIntoView({ block: "start" });
      }
    }, 150);
    return () => clearTimeout(espera);
  }, [paginaInicial, parteInicial]);
  const [busqueda, setBusqueda] = useState("");

  const cambiados = (id: string) =>
    PAGINAS_EDITABLES.find((p) => p.id === id)
      ?.secciones.flatMap((s) => s.campos)
      .filter((c) => c.clave in guardados).length ?? 0;

  // Con algo escrito en el buscador, se buscan todos los campos de todas las
  // páginas, por su nombre, su sección o lo que dicen.
  const resultados = useMemo(() => {
    const q = plano(busqueda.trim());
    if (q.length < 2) return null;
    return PAGINAS_EDITABLES.flatMap((p) =>
      p.secciones.flatMap((s) =>
        s.campos
          .filter((c) => {
            // Lo que dice ahora y lo que decía siempre: un texto cambiado
            // también se encuentra buscando el original.
            const original = typeof c.porDefecto === "string" ? c.porDefecto : "";
            const valor = guardados[c.clave] ?? original;
            return [p.titulo, s.titulo, c.etiqueta, valor, original].some((v) => plano(v).includes(q));
          })
          .map((c) => ({ pagina: p, seccion: s, campo: c })),
      ),
    );
  }, [busqueda, guardados]);

  const actual = PAGINAS_EDITABLES.find((p) => p.id === pagina) ?? PAGINAS_EDITABLES[0];
  const alGuardar = (clave: string, valor: string | null) =>
    setGuardados((g) => {
      const n = { ...g };
      if (valor === null) delete n[clave];
      else n[clave] = valor;
      return n;
    });

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-[28px] font-bold tracking-[-0.02em]">Textos y fotos del sitio</h1>
        <p className="text-base text-muted-foreground">
          Todo lo que dice y muestra el sitio. Cada cambio se guarda solo y sale enseguida.
        </p>
      </div>

      <div className="relative">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden />
        <Input
          value={busqueda}
          onChange={(e) => setBusqueda(e.target.value)}
          placeholder="Buscar un texto del sitio"
          className="h-12 pl-10 text-base"
          aria-label="Buscar un texto en todo el sitio"
        />
      </div>

      {resultados ? (
        <section className="space-y-3" aria-live="polite">
          <p className="text-sm text-muted-foreground">
            {resultados.length === 0 ? "No hay nada con eso." : `${resultados.length} ${resultados.length === 1 ? "resultado" : "resultados"}`}
          </p>
          {resultados.map(({ pagina: p, seccion: s, campo: c }) => (
            <div key={c.clave} className="tarjeta p-4">
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                <p className="text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground">
                  {p.titulo} › {s.titulo}
                </p>
                <VerEnElSitio ruta={s.ruta ?? p.ruta} chico />
              </div>
              <Campo campo={c} guardado={guardados[c.clave]} alGuardar={alGuardar} />
            </div>
          ))}
        </section>
      ) : (
        <div className="grid gap-5 lg:grid-cols-[220px_minmax(0,1fr)]">
          {/* Las páginas: en la computadora, una columna; en el teléfono, una
              fila que se desliza. */}
          <nav aria-label="Páginas del sitio" className="-mx-4 overflow-x-auto px-4 lg:mx-0 lg:overflow-visible lg:px-0">
            <ul className="flex gap-2 lg:sticky lg:top-[76px] lg:flex-col lg:gap-1">
              {PAGINAS_EDITABLES.map((p) => {
                const n = cambiados(p.id);
                const activa = p.id === actual?.id;
                return (
                  <li key={p.id} className="shrink-0">
                    <button
                      type="button"
                      data-pagina={p.id}
                      onClick={() => setPagina(p.id)}
                      aria-current={activa ? "page" : undefined}
                      className={`flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2.5 text-left text-[15px] font-medium transition-colors ${
                        activa ? "bg-naranja-claro text-acento-sobre-claro" : "hover:bg-muted"
                      }`}
                    >
                      {p.titulo}
                      {n > 0 && (
                        <span className="tabular rounded-full bg-background px-2 py-0.5 text-xs text-muted-foreground" title="Cambiados">
                          {n}
                        </span>
                      )}
                    </button>
                  </li>
                );
              })}
            </ul>
          </nav>

          {actual && (
            <div className="min-w-0 space-y-5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-xl font-bold">{actual.titulo}</h2>
                <VerEnElSitio ruta={actual.ruta} />
              </div>
              {/* Lo que se ve primero, lo de Google al final: al abrir «Portada»
                  lo primero eran el título y la descripción para Google
                  («¿y esto qué es?», objeciones de la dueña, 21/12). */}
              {[...actual.secciones]
                .sort((a, b) => Number(a.id === "buscadores") - Number(b.id === "buscadores"))
                .map((s) => (
                <section
                  key={s.id}
                  className="tarjeta scroll-mt-24 space-y-4 p-5"
                  aria-labelledby={`titulo-${actual.id}-${s.id}`}
                  id={`seccion-${actual.id}-${s.id}`}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h3 className="text-base font-semibold" id={`titulo-${actual.id}-${s.id}`}>
                      {s.titulo}
                    </h3>
                    <VerEnElSitio ruta={s.ruta ?? actual.ruta} chico />
                  </div>
                  {s.campos.map((c) => (
                    <Campo key={c.clave} campo={c} guardado={guardados[c.clave]} alGuardar={alGuardar} />
                  ))}
                </section>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/** «Ver en el sitio»: abre la página pública en otra pestaña, para mirar el cambio. */
function VerEnElSitio({ ruta, chico = false }: { ruta: string; chico?: boolean }) {
  return (
    <a
      href={ruta}
      target="_blank"
      rel="noopener noreferrer"
      className={
        chico
          ? "inline-flex h-9 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-acento-texto transition-colors hover:bg-muted"
          : "inline-flex h-10 items-center gap-2 rounded-[10px] border border-border px-3.5 text-sm font-semibold transition-colors hover:bg-muted"
      }
    >
      Ver en el sitio
      <ExternalLink className={chico ? "h-3.5 w-3.5" : "h-4 w-4"} aria-hidden />
      <span className="sr-only">(se abre en otra pestaña)</span>
    </a>
  );
}

function Campo({
  campo,
  guardado,
  alGuardar,
}: {
  campo: CampoEditable;
  guardado: string | undefined;
  alGuardar: (clave: string, valor: string | null) => void;
}) {
  const tipo = tipoDe(campo.clave);
  const original = typeof campo.porDefecto === "string" ? campo.porDefecto : rutaDeImagen(campo.porDefecto);
  const valor = guardado ?? original;
  const [borrador, setBorrador] = useState(valor);
  const [error, setError] = useState<string | null>(null);
  const [estado, setEstado] = useState<"quieto" | "guardando" | "listo">("quieto");
  const [, startGuardar] = useTransition();
  const entrada = useRef<HTMLInputElement>(null);
  const id = `campo-${campo.clave}`;
  const cambiado = guardado !== undefined;
  /*
   * Lo que decía antes del último guardado, para «Deshacer» (casos del
   * contenido, 7; 22/12/2026). «Volver al original» vuelve al de siempre;
   * esto vuelve al de recién, que puede ser otro texto de ella. Las fotos no
   * lo tienen: la anterior se borra del disco al cambiarla.
   */
  const [anterior, setAnterior] = useState<string | null>(null);
  const largo = tipo === "texto" || tipo === "parrafo" ? avisoDeLargo(original, borrador, tipo) : null;

  function guardar(nuevo: string, deshaciendo = false) {
    // Igual al original es volver al original: no se guarda una copia.
    const aGuardar = nuevo.trim() === original.trim() ? "" : nuevo;
    if ((aGuardar === "" && !cambiado) || aGuardar === guardado) return;
    const antes = valor;
    setEstado("guardando");
    startGuardar(async () => {
      const r = await conVersion(() => guardarTextoDelSitio(campo.clave, aGuardar), { error: "No se pudo guardar. Revisá la conexión." });
      if (r.error) {
        setError(r.error);
        setEstado("quieto");
        return;
      }
      setError(null);
      alGuardar(campo.clave, aGuardar === "" ? null : aGuardar.trim());
      if (aGuardar === "") setBorrador(original);
      setAnterior(deshaciendo || tipo === "imagen" ? null : antes);
      setEstado("listo");
      setTimeout(() => setEstado("quieto"), 1800);
    });
  }

  async function subir(archivo: File | undefined) {
    if (!archivo) return;
    setEstado("guardando");
    try {
      const lista = await prepararImagen(archivo);
      const mal = problemaDeLaFoto(lista);
      if (mal) {
        setError(mal);
        setEstado("quieto");
        return;
      }
      const datos = new FormData();
      datos.set("clave", campo.clave);
      datos.set("imagen", lista);
      const r = await conVersion(() => subirImagenDelSitio(datos), { error: "No se pudo subir. Revisá la conexión." });
      if (r.error || !r.url) {
        setError(r.error ?? "No se pudo subir.");
        setEstado("quieto");
        return;
      }
      setError(null);
      alGuardar(campo.clave, r.url);
      setBorrador(r.url);
      setEstado("listo");
      setTimeout(() => setEstado("quieto"), 1800);
    } catch {
      setError("No se pudo leer esa foto.");
      setEstado("quieto");
    }
  }

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <label htmlFor={id} className="text-sm font-semibold">
          {campo.etiqueta}
        </label>
        <span className="flex items-center gap-2 text-sm text-muted-foreground" aria-live="polite">
          {estado === "guardando" && (
            <>
              <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden /> Guardando…
            </>
          )}
          {estado === "listo" && (
            <>
              <Check className="h-3.5 w-3.5 text-emerald-600" aria-hidden /> Guardado
            </>
          )}
          {estado === "quieto" && cambiado && (
            <span className="rounded-full bg-naranja-claro px-2 py-0.5 font-semibold text-acento-sobre-claro">Cambiado</span>
          )}
          {anterior !== null && estado !== "guardando" && (
            <button
              type="button"
              onClick={() => {
                setBorrador(anterior);
                guardar(anterior, true);
              }}
              className="inline-flex min-h-9 items-center gap-1 rounded-lg px-2 text-sm font-semibold text-foreground hover:bg-muted"
            >
              <Undo2 className="h-3.5 w-3.5" aria-hidden />
              Deshacer
            </button>
          )}
          {cambiado && (
            <button
              type="button"
              onClick={() => guardar("")}
              className="inline-flex min-h-9 items-center gap-1 rounded-lg px-2 text-sm font-medium underline-offset-2 hover:bg-muted hover:text-foreground"
            >
              <RotateCcw className="h-3.5 w-3.5" aria-hidden />
              Volver al original
            </button>
          )}
        </span>
      </div>

      {tipo === "interruptor" ? (
        <div className="flex items-center gap-3">
          <Switch
            id={id}
            checked={valor !== "no"}
            onCheckedChange={(v) => {
              const nuevo = v ? "si" : "no";
              setBorrador(nuevo);
              guardar(nuevo);
            }}
          />
          <span className="text-sm text-muted-foreground">{valor !== "no" ? "Se muestra" : "Oculto"}</span>
        </div>
      ) : tipo === "imagen" ? (
        <div className="flex flex-wrap items-center gap-4">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={valor} alt="" className="h-28 w-48 rounded-lg bg-muted object-cover" />
          <Button type="button" variant="outline" onClick={() => entrada.current?.click()} disabled={estado === "guardando"}>
            <ImagePlus className="h-4 w-4" aria-hidden />
            Cambiar la foto
          </Button>
          <input
            ref={entrada}
            id={id}
            type="file"
            accept="image/*"
            className="sr-only"
            onChange={(e) => {
              void subir(e.target.files?.[0]);
              e.target.value = "";
            }}
          />
        </div>
      ) : tipo === "parrafo" || original.includes("\n") ? (
        <Textarea
          id={id}
          value={borrador}
          rows={Math.min(8, Math.max(2, Math.ceil(borrador.length / 70) + borrador.split("\n").length - 1))}
          onChange={(e) => setBorrador(e.target.value)}
          onBlur={() => guardar(borrador)}
          aria-invalid={error ? true : undefined}
          className="text-base"
        />
      ) : (
        <Input
          id={id}
          value={borrador}
          onChange={(e) => setBorrador(e.target.value)}
          onBlur={() => guardar(borrador)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              guardar(borrador);
            }
          }}
          inputMode={tipo === "enlace" ? "url" : undefined}
          placeholder={tipo === "enlace" ? "/catalogo o https://…" : undefined}
          aria-invalid={error ? true : undefined}
          className="h-11 text-base"
        />
      )}
      {campo.ayuda && !error && <p className="text-sm text-muted-foreground">{campo.ayuda}</p>}
      {largo && !error && <p className="text-sm font-medium text-acento-texto">{largo}</p>}
      {error && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
