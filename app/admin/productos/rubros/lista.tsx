"use client";

import { useId, useRef, useState, useTransition } from "react";
import Link from "next/link";
import { ArrowRight, FolderPlus, Loader2, Plus } from "lucide-react";
import { toast } from "sonner";
import { cn } from "@/lib/utils";
import {
  crearCategoria,
  crearSubcategoria,
  ordenarSubcategorias,
  renombrarCategoria,
} from "./actions";
import { DialogoBorrar, DialogoMover } from "./dialogos";
import { FilaDeSubcategoria } from "./fila";
import { NombreEditable } from "./nombre-editable";

export interface RubroListado {
  id: string;
  name: string;
  slug: string;
  active: boolean;
  /** Productos activos que ya la tienen asignada. */
  productos: number;
  inactivos: number;
  /** Productos de la categoría que la nombran como texto y están sueltos. */
  sueltos: number;
}

export interface CategoriaConRubros {
  id: string;
  slug: string;
  name: string;
  rubros: RubroListado[];
  /** Todos los de la categoría, también los ocultos. */
  productos: number;
  /** Los que no tienen subcategoría. */
  sinRubro: number;
}

/**
 * Las categorías con sus subcategorías a la vista, y todo lo que se les hace
 * en el lugar: crear, cambiar el nombre, ordenar arrastrando (o con las
 * flechas), pasar a otra categoría, prender y apagar, y borrar.
 *
 * Existen porque la subcategoría era texto libre escrito en cada producto: dos
 * productos del mismo rubro escritos distinto eran dos rubros para el sistema
 * y ninguno para quien busca. Ferretería sola son ~1000 SKUs, y sin este nivel
 * es una grilla donde no se encuentra un tarugo.
 *
 * Una subcategoría sin productos no aparece en el sitio, aunque esté prendida.
 */
export function ListaDeRubros({ categorias }: { categorias: CategoriaConRubros[] }) {
  const [moviendo, setMoviendo] = useState<{ rubro: RubroListado; desde: string } | null>(null);
  const [borrando, setBorrando] = useState<{ rubro: RubroListado; desde: string } | null>(null);

  return (
    <div className="grid gap-6 lg:grid-cols-[13.5rem_minmax(0,1fr)] lg:gap-8">
      {/* El índice, solo en pantallas anchas: en el teléfono las tarjetas ya
          se recorren con el dedo, y una fila más arriba empujaba la primera. */}
      <nav aria-label="Categorías" className="hidden lg:block">
        <ul className="sticky top-[84px] space-y-0.5">
          {categorias.map((c) => (
            <li key={c.id}>
              <a
                href={`#categoria-${c.slug}`}
                className="flex min-h-10 items-center justify-between gap-3 rounded-lg px-3 text-base text-texto-2 transition-colors hover:bg-hundida hover:text-foreground"
              >
                <span className="truncate">{c.name}</span>
                <span className="tabular text-sm text-muted-foreground">{c.rubros.length}</span>
              </a>
            </li>
          ))}
          <li className="pt-2">
            <a
              href="#categoria-nueva"
              className="flex min-h-10 items-center gap-2 rounded-lg px-3 text-base font-medium text-brand-orange-dark transition-colors hover:bg-hundida dark:text-acento-texto"
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              Nueva categoría
            </a>
          </li>
        </ul>
      </nav>

      <div className="min-w-0 space-y-6">
        {categorias.map((c) => (
          <TarjetaDeCategoria
            key={c.id}
            categoria={c}
            alMover={(rubro) => setMoviendo({ rubro, desde: c.id })}
            alBorrar={(rubro) => setBorrando({ rubro, desde: c.id })}
          />
        ))}
        <NuevaCategoria />
      </div>

      <DialogoMover
        rubro={moviendo?.rubro ?? null}
        desde={moviendo?.desde ?? ""}
        categorias={categorias}
        cerrar={() => setMoviendo(null)}
      />
      <DialogoBorrar
        rubro={borrando?.rubro ?? null}
        desde={borrando?.desde ?? ""}
        categorias={categorias}
        cerrar={() => setBorrando(null)}
      />
    </div>
  );
}

interface Arrastre {
  id: string;
  desde: number;
  hacia: number;
  dy: number;
  inicioY: number;
  /** Arriba y alto de cada fila al empezar, en coordenadas de la página. */
  tops: number[];
  altos: number[];
}

function mover<T>(lista: T[], desde: number, hacia: number): T[] {
  const copia = [...lista];
  const [x] = copia.splice(desde, 1);
  copia.splice(hacia, 0, x);
  return copia;
}

function TarjetaDeCategoria({
  categoria,
  alMover,
  alBorrar,
}: {
  categoria: CategoriaConRubros;
  alMover: (r: RubroListado) => void;
  alBorrar: (r: RubroListado) => void;
}) {
  const [editandoNombre, setEditandoNombre] = useState(false);
  const [arrastre, setArrastre] = useState<Arrastre | null>(null);
  const [aviso, setAviso] = useState("");
  // El orden que se acaba de dejar, mientras el servidor siga mandando el de
  // antes. Cuando llega el nuevo, `base` ya no coincide y manda el servidor.
  const [local, setLocal] = useState<{ base: string; ids: string[] } | null>(null);
  const [, empezar] = useTransition();
  const filas = useRef(new Map<string, HTMLLIElement>());
  const ayuda = useId();

  const porId = new Map(categoria.rubros.map((r) => [r.id, r]));
  const base = categoria.rubros.map((r) => r.id).join(",");
  const ids =
    local && local.base === base && local.ids.every((id) => porId.has(id)) ? local.ids : categoria.rubros.map((r) => r.id);
  const rubros = ids.map((id) => porId.get(id)!);
  const productos = categoria.productos;

  function guardarOrden(nuevo: string[]) {
    setLocal({ base, ids: nuevo });
    empezar(async () => {
      const r = await ordenarSubcategorias(categoria.id, nuevo);
      if (r.error) {
        setLocal(null);
        toast.error(r.error);
      }
    });
  }

  function correr(id: string, paso: -1 | 1) {
    const desde = ids.indexOf(id);
    const hacia = desde + paso;
    if (desde < 0 || hacia < 0 || hacia >= ids.length) return;
    guardarOrden(mover(ids, desde, hacia));
    setAviso(`${porId.get(id)?.name}: ${hacia + 1} de ${ids.length}.`);
  }

  /*
   * Arrastrar con el mouse o el dedo, con eventos de puntero y sin librería:
   * la fila sigue al puntero y las demás se corren para hacerle lugar. La
   * manija tiene `touch-action: none` para que el dedo arrastre la fila y no
   * la página. El orden se guarda al soltar, una vez.
   */
  function tomar(id: string, e: React.PointerEvent<HTMLButtonElement>) {
    if (e.button !== 0 || ids.length < 2) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    const tops: number[] = [];
    const altos: number[] = [];
    for (const x of ids) {
      const caja = filas.current.get(x)?.getBoundingClientRect();
      tops.push((caja?.top ?? 0) + window.scrollY);
      altos.push(caja?.height ?? 0);
    }
    const desde = ids.indexOf(id);
    setArrastre({ id, desde, hacia: desde, dy: 0, inicioY: e.pageY, tops, altos });
  }

  function arrastrar(e: React.PointerEvent) {
    if (!arrastre) return;
    // Cerca del borde de la ventana, la página acompaña: con cuarenta
    // subcategorías la de abajo no se lleva arriba sin esto.
    if (e.clientY < 90) window.scrollBy(0, -14);
    else if (e.clientY > window.innerHeight - 90) window.scrollBy(0, 14);
    const dy = e.pageY - arrastre.inicioY;
    const centro = arrastre.tops[arrastre.desde] + arrastre.altos[arrastre.desde] / 2 + dy;
    let hacia = 0;
    for (let i = 0; i < ids.length; i++) {
      if (i !== arrastre.desde && arrastre.tops[i] + arrastre.altos[i] / 2 < centro) hacia++;
    }
    setArrastre({ ...arrastre, dy, hacia });
  }

  function soltar() {
    if (!arrastre) return;
    const { desde, hacia, id } = arrastre;
    setArrastre(null);
    if (desde !== hacia) {
      guardarOrden(mover(ids, desde, hacia));
      setAviso(`${porId.get(id)?.name}: ${hacia + 1} de ${ids.length}.`);
    }
  }

  function desplazamiento(i: number): number {
    if (!arrastre) return 0;
    const { desde, hacia, dy, altos } = arrastre;
    if (i === desde) return dy;
    const alto = altos[desde];
    if (desde < hacia && i > desde && i <= hacia) return -alto;
    if (hacia < desde && i >= hacia && i < desde) return alto;
    return 0;
  }

  return (
    <section
      id={`categoria-${categoria.slug}`}
      aria-labelledby={`titulo-${categoria.id}`}
      className="tarjeta overflow-hidden"
    >
      <header className="tarjeta-cabecera flex flex-col px-4 py-2.5 sm:py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-x-4 sm:px-5">
        <h2 id={`titulo-${categoria.id}`} className="min-w-0 text-lg font-semibold sm:flex-1">
          <NombreEditable
            nombre={categoria.name}
            etiqueta={`Nombre de la categoría ${categoria.name}`}
            guardar={(n) => renombrarCategoria(categoria.id, n)}
            editando={editandoNombre}
            setEditando={setEditandoNombre}
            className="text-lg font-semibold"
          />
        </h2>
        <Link
          href={`/admin/productos?cat=${categoria.slug}`}
          className="group/ver inline-flex min-h-8 shrink-0 sm:min-h-10 flex-wrap items-center gap-x-1.5 self-start text-sm text-texto-2 transition-colors hover:text-foreground sm:self-auto"
        >
          <span className="tabular font-semibold text-foreground">{productos}</span>
          {productos === 1 ? "producto" : "productos"}
          {categoria.sinRubro > 0 && categoria.rubros.length > 0 && (
            <span className="text-muted-foreground">· {categoria.sinRubro} sin subcategoría</span>
          )}
          <ArrowRight className="h-3.5 w-3.5 transition-transform group-hover/ver:translate-x-0.5" aria-hidden="true" />
        </Link>
      </header>

      <p id={ayuda} className="sr-only">
        Arrastrá la manija, o usá las flechas arriba y abajo, para cambiar el orden.
      </p>
      <p aria-live="polite" className="sr-only">
        {aviso}
      </p>

      {rubros.length > 0 && (
        <ul
          className={cn("divide-y", arrastre && "select-none")}
          onPointerMove={arrastrar}
          onPointerUp={soltar}
          onPointerCancel={() => setArrastre(null)}
        >
          {rubros.map((r, i) => (
            <FilaDeSubcategoria
              key={r.id}
              ref={(el) => {
                if (el) filas.current.set(r.id, el);
                else filas.current.delete(r.id);
              }}
              rubro={r}
              categoriaSlug={categoria.slug}
              posicion={i}
              total={rubros.length}
              desplazamiento={desplazamiento(i)}
              arrastrando={arrastre?.id === r.id}
              hayArrastre={arrastre !== null}
              alTomar={(e) => tomar(r.id, e)}
              alCorrer={(paso) => correr(r.id, paso)}
              alMover={() => alMover(r)}
              alBorrar={() => alBorrar(r)}
              descripcionManija={ayuda}
            />
          ))}
        </ul>
      )}

      <NuevaSubcategoria categoriaId={categoria.id} categoria={categoria.name} primera={rubros.length === 0} />
    </section>
  );
}

/**
 * La fila de abajo de cada categoría: se escribe y Enter. El campo queda
 * abierto y vacío después de crear, para cargar varias seguidas.
 */
function NuevaSubcategoria({
  categoriaId,
  categoria,
  primera,
}: {
  categoriaId: string;
  categoria: string;
  primera: boolean;
}) {
  const [nombre, setNombre] = useState("");
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();
  const campo = useRef<HTMLInputElement>(null);
  const idCampo = useId();

  function crear() {
    const limpio = nombre.trim();
    if (!limpio) return;
    empezar(async () => {
      const r = await crearSubcategoria(categoriaId, limpio);
      if (r.error) {
        setError(r.error);
        return;
      }
      setNombre("");
      setError(undefined);
      toast.success(`«${r.nombre}» agregada a ${categoria}.`);
      campo.current?.focus();
    });
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        crear();
      }}
      className={cn("px-3 py-3 sm:px-4", !primera && "border-t border-linea-suave")}
    >
      <div className="flex items-center gap-2">
        <label htmlFor={idCampo} className="sr-only">
          Nueva subcategoría de {categoria}
        </label>
        <div className="relative min-w-0 flex-1">
          <Plus
            className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
            aria-hidden="true"
          />
          <input
            ref={campo}
            id={idCampo}
            value={nombre}
            onChange={(e) => {
              setNombre(e.target.value);
              setError(undefined);
            }}
            maxLength={80}
            // Un solo dato: Enter crea, no salta al botón (ver EnterAvanza).
            data-enter="enviar"
            placeholder={primera ? "Primera subcategoría" : "Nueva subcategoría"}
            aria-invalid={error ? true : undefined}
            className="h-11 w-full rounded-lg border bg-card pr-3 pl-9 text-base outline-none placeholder:text-muted-foreground focus:border-accion/60 focus:ring-3 focus:ring-accion/20"
          />
        </div>
        {nombre.trim() && (
          <button
            type="submit"
            disabled={enCurso}
            className="boton-accion inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg px-4 text-base font-medium disabled:opacity-60"
          >
            {enCurso && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
            Agregar
          </button>
        )}
      </div>
      {error && (
        <p role="alert" className="mt-1.5 text-sm text-saldo-debe">
          {error}
        </p>
      )}
    </form>
  );
}

function NuevaCategoria() {
  const [nombre, setNombre] = useState("");
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();

  return (
    <form
      id="categoria-nueva"
      onSubmit={(e) => {
        e.preventDefault();
        const limpio = nombre.trim();
        if (!limpio) return;
        empezar(async () => {
          const r = await crearCategoria(limpio);
          if (r.error) {
            setError(r.error);
            return;
          }
          setNombre("");
          setError(undefined);
          toast.success(`Categoría «${limpio}» agregada.`);
        });
      }}
      className="tarjeta-hundida flex flex-wrap items-center gap-3 rounded-2xl px-4 py-4 sm:px-5"
    >
      <span className="ficha-icono flex h-10 w-10 shrink-0 items-center justify-center rounded-xl" aria-hidden="true">
        <FolderPlus className="h-5 w-5" />
      </span>
      <label htmlFor="nombre-categoria-nueva" className="sr-only">
        Nombre de la categoría nueva
      </label>
      <input
        id="nombre-categoria-nueva"
        value={nombre}
        onChange={(e) => {
          setNombre(e.target.value);
          setError(undefined);
        }}
        maxLength={80}
        data-enter="enviar"
        placeholder="Nueva categoría"
        aria-invalid={error ? true : undefined}
        className="h-11 min-w-0 flex-1 rounded-lg border bg-card px-3 text-base outline-none focus:border-accion/60 focus:ring-3 focus:ring-accion/20"
      />
      <button
        type="submit"
        disabled={enCurso || !nombre.trim()}
        className="boton-accion inline-flex h-11 items-center gap-1.5 rounded-lg px-4 text-base font-medium disabled:opacity-50 max-sm:w-full max-sm:justify-center"
      >
        {enCurso && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
        Agregar categoría
      </button>
      {error && (
        <p role="alert" className="w-full text-sm text-saldo-debe">
          {error}
        </p>
      )}
    </form>
  );
}
