"use client";

import { Fragment, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { ArrowDownToLine, ChevronDown, Copy, Layers, Plus, Sparkles, Trash2, X } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { admiteDecimales } from "@/lib/unidades";
import {
  ATRIBUTOS,
  combinaciones,
  etiquetaDeAtributos,
  nombreDeAtributo,
  normalizarAtributos,
  numeroDelCampo,
  numeroDeEtiqueta,
  metrosDeEtiqueta,
  valorDeAtributo,
  type Atributo,
  type ValoresDeVariante,
} from "@/lib/catalogo/atributos";
import { CampoNumero } from "./campo-numero";
import type { SucursalDeFicha, VarianteForm } from "./formulario";

export interface Atributos {
  material: string[];
  color: string[];
  terminacion: string[];
  calidad: string[];
}

/** Lo que tiene cargado una variante, para armar su etiqueta. */
export function valoresDeForm(v: VarianteForm): ValoresDeVariante {
  const n = (x: number | null) => (x === null || Number.isNaN(x) ? null : x);
  return {
    largoMm: n(v.largoMm),
    anchoMm: n(v.anchoMm),
    espesorMm: n(v.espesorMm),
    material: v.material,
    color: v.color,
    terminacion: v.terminacion,
    calidad: v.calidad,
    libre: v.valorLibre,
  };
}

/**
 * Cómo se muestra la variante si nadie escribió otra cosa: con los atributos
 * del producto («2600 x 1830 mm · 18 mm · Blanco»), o, sin atributos, con las
 * medidas y el color, como antes.
 */
export function etiquetaSugerida(v: VarianteForm, atributos: readonly string[] = []): string {
  if (atributos.length > 0) return etiquetaDeAtributos(atributos, valoresDeForm(v));
  const plano = [v.largoMm, v.anchoMm].filter((n) => n && n > 0).join(" x ");
  const partes = [plano, v.espesorMm ? `${numeroDeEtiqueta(v.espesorMm)} mm` : "", v.color.trim()].filter(Boolean);
  if (plano && partes.length > 1) return `${plano} — ${partes.slice(1).join(" ")}`;
  return partes.join(" ");
}

/** Qué atributos ofrece la ficha, con lo que se explica al lado de cada uno. */
const OPCIONES: { atributo: Atributo; detalle: string }[] = [
  { atributo: "medida", detalle: "largo × ancho" },
  { atributo: "largo", detalle: "tira o pieza" },
  { atributo: "ancho", detalle: "" },
  { atributo: "espesor", detalle: "" },
  { atributo: "color", detalle: "o acabado" },
  { atributo: "material", detalle: "" },
  { atributo: "terminacion", detalle: "" },
  { atributo: "calidad", detalle: "" },
  { atributo: "libre", detalle: "" },
];

/** En qué se escribe cada columna: la medida en mm, el largo suelto en metros. */
const UNIDAD_DE_COLUMNA: Partial<Record<Atributo, string>> = { medida: "mm", largo: "m", ancho: "mm", espesor: "mm" };

/** Por unidad de venta, con qué atributos arranca un producto nuevo. */
export function atributosPorUnidad(unidad: string): Atributo[] {
  switch (unidad) {
    case "placa":
      return ["medida", "espesor", "color"];
    case "metro_cuadrado":
      return ["espesor", "color"];
    case "metro_lineal":
    case "tabla":
      return ["largo", "ancho", "espesor"];
    case "litro":
    case "kg":
      return ["libre"];
    default:
      return [];
  }
}

/** El teléfono arma tarjetas en vez de la grilla (panel en el celular, 18/11). */
function useAngosto(): boolean {
  return useSyncExternalStore(
    (avisar) => {
      const m = window.matchMedia("(max-width: 767px)");
      m.addEventListener("change", avisar);
      return () => m.removeEventListener("change", avisar);
    },
    () => window.matchMedia("(max-width: 767px)").matches,
    () => false,
  );
}

/**
 * Las variantes de un producto (la clienta, 8/12/2026: «las placas y la
 * mayoría de los productos tienen variantes: medida, espesor, color, de
 * todo»).
 *
 * Tres pasos en una sola pestaña: qué atributos usa el producto, qué valores
 * tiene cada uno (y se generan todas las combinaciones de una vez: dos
 * medidas por dos espesores por dos colores son ocho), y la grilla para
 * completar código, precio y stock de cada una, sacando las que no existen.
 *
 * La grilla es para cargar mucho: Enter y las flechas bajan y suben por la
 * misma columna, como en una planilla, y «Igualar» copia el primer valor de
 * una columna a todas. En el teléfono cada variante es una tarjeta.
 */
export function EditorDeVariantes({
  variantes,
  setVariantes,
  elegidos,
  setElegidos,
  libre,
  setLibre,
  unidad,
  nombreUnidad,
  nombreProducto,
  sugerencias,
  sucursales,
  campoConError,
  cambiaPrecios = true,
}: {
  variantes: VarianteForm[];
  setVariantes: (f: (prev: VarianteForm[]) => VarianteForm[]) => void;
  /** Los atributos que usa el producto, en el orden de siempre. */
  elegidos: Atributo[];
  setElegidos: (a: Atributo[]) => void;
  /** El nombre del atributo libre («Presentación»). */
  libre: string;
  setLibre: (s: string) => void;
  unidad: string;
  nombreUnidad: string;
  nombreProducto: string;
  /** Lo ya cargado en material, color, terminación y calidad. */
  sugerencias: Atributos;
  /** Las sucursales activas de la base: una columna de stock por cada una. */
  sucursales: SucursalDeFicha[];
  /** «variantes.2.sku»: la celda que el servidor rechazó. */
  campoConError?: string;
  /** Sin Precios, el de una variante que ya existe se ve y no se toca. */
  cambiaPrecios?: boolean;
}) {
  const [abiertas, setAbiertas] = useState<Set<string>>(() => new Set());
  const [aQuitar, setAQuitar] = useState<number | null>(null);
  const angosto = useAngosto();
  const decimales = admiteDecimales(unidad);
  // Con una sola variante vacía (un alta), el generador arranca abierto.
  const soloLaVacia = variantes.length === 1 && !variantes[0].id && !variantes[0].sku && !tieneAtributos(variantes[0]);
  // null: lo decide la grilla (abierto mientras no hay nada cargado).
  const [generandoElegido, setGenerando] = useState<boolean | null>(null);
  const generando = generandoElegido ?? soloLaVacia;

  function alternar(a: Atributo) {
    let nuevos: Atributo[];
    if (elegidos.includes(a)) nuevos = elegidos.filter((x) => x !== a);
    else if (a === "medida") nuevos = [...elegidos.filter((x) => x !== "largo" && x !== "ancho"), a];
    else if (a === "largo" || a === "ancho") nuevos = [...elegidos.filter((x) => x !== "medida"), a];
    else nuevos = [...elegidos, a];
    setElegidos(normalizarAtributos(nuevos));
  }

  function cambiar<K extends keyof VarianteForm>(i: number, campo: K, valor: VarianteForm[K]) {
    setVariantes((prev) => prev.map((v, k) => (k !== i ? v : { ...v, [campo]: valor })));
  }

  /** El stock o el mínimo de una sucursal. Vacío es «no tocar» (stock) o 0 (mínimo). */
  function cambiarStock(i: number, sucursal: string, campo: "stock" | "minimo", valor: number | null) {
    setVariantes((prev) =>
      prev.map((v, k) => {
        if (k !== i) return v;
        const actual = v.stocks[sucursal] ?? { stock: 0, minimo: 0 };
        return {
          ...v,
          stocks: {
            ...v.stocks,
            [sucursal]: campo === "stock" ? { ...actual, stock: valor } : { ...actual, minimo: valor ?? 0 },
          },
        };
      }),
    );
  }

  /** La variante nueva copia la anterior, sin lo que identifica a una variante. */
  function agregar(desde?: number) {
    setVariantes((prev) => {
      const base = prev[desde ?? prev.length - 1];
      const nueva: VarianteForm = base ? copiaSinIdentidad(base) : vacia();
      const lista = [...prev];
      lista.splice(desde === undefined ? prev.length : desde + 1, 0, nueva);
      return lista;
    });
  }

  function quitar(i: number) {
    setVariantes((prev) => (prev.length > 1 ? prev.filter((_, k) => k !== i) : [vacia()]));
  }

  /** «Igualar»: el primer valor de la columna, a todas las variantes. */
  function igualar(campo: "precioGeneral" | { sucursal: string; cual: "stock" | "minimo" }) {
    setVariantes((prev) => {
      const primera = prev[0];
      if (!primera) return prev;
      return prev.map((v) => {
        if (typeof campo === "string") return v.id && !cambiaPrecios ? v : { ...v, [campo]: primera[campo] };
        const st = primera.stocks[campo.sucursal] ?? { stock: 0, minimo: 0 };
        const actual = v.stocks[campo.sucursal] ?? { stock: 0, minimo: 0 };
        return { ...v, stocks: { ...v.stocks, [campo.sucursal]: { ...actual, [campo.cual]: st[campo.cual] } } };
      });
    });
  }

  // Lo desplegado se recuerda por fila, no por posición.
  const claveDe = (v: VarianteForm, i: number) => v.id ?? v.clave ?? `pos-${i}`;
  const error = (i: number, campo: string) => campoConError === `variantes.${i}.${campo}`;
  const celda = (i: number, campo: string, extra = "") =>
    `h-11 w-full sm:h-10 min-w-0 rounded-lg bg-hundida px-2.5 text-base outline-none focus:ring-2 focus:ring-brand-orange aria-[invalid=true]:ring-2 aria-[invalid=true]:ring-destructive ${extra} ${
      error(i, campo) ? "ring-2 ring-destructive" : ""
    }`;

  // Las columnas de atributos de la grilla: la medida son dos campos.
  const columnas = elegidos;
  const sinAtributos = elegidos.length === 0;

  /** Enter y las flechas recorren la misma columna, como en una planilla. */
  function navegar(e: KeyboardEvent<HTMLElement>) {
    const t = e.target as HTMLElement;
    const col = t.dataset.col;
    const fila = Number(t.dataset.fila);
    if (!col || Number.isNaN(fila)) return;
    let destino: number | null = null;
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) destino = e.shiftKey ? fila - 1 : fila + 1;
    else if (e.key === "ArrowDown" && !e.altKey) destino = fila + 1;
    else if (e.key === "ArrowUp" && !e.altKey) destino = fila - 1;
    if (destino === null) return;
    // Enter nunca manda el formulario desde la grilla: es para bajar.
    if (e.key === "Enter") e.preventDefault();
    const el = (e.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-fila="${destino}"][data-col="${col}"]`);
    if (el) {
      e.preventDefault();
      el.focus();
      if (el instanceof HTMLInputElement) el.select();
    }
  }

  const nav = (i: number, col: string) => ({ "data-fila": i, "data-col": col });

  /** Los campos de un atributo de la fila `i`. */
  function camposDeAtributo(a: Atributo, v: VarianteForm, i: number, conEtiqueta = false) {
    const titulo = nombreDeAtributo(a, libre);
    const unidadDe = UNIDAD_DE_COLUMNA[a];
    const envolver = (hijo: React.ReactNode) =>
      conEtiqueta ? (
        <label className="space-y-1 text-sm text-muted-foreground">
          <span>
            {titulo}
            {unidadDe && <span className="text-muted-foreground/80"> ({unidadDe})</span>}
          </span>
          {hijo}
        </label>
      ) : (
        hijo
      );
    switch (a) {
      case "medida":
        return envolver(
          <span className="flex items-center gap-1">
            <CampoNumero
              id={`v-${i}-largoMm`}
              {...nav(i, "largo")}
              aria-label={`Largo en mm, variante ${i + 1}`}
              placeholder="Largo"
              valor={v.largoMm}
              alCambiar={(n) => cambiar(i, "largoMm", n)}
              invalido={error(i, "largoMm")}
              className={celda(i, "largoMm", "tabular text-right")}
            />
            <span aria-hidden className="text-muted-foreground">×</span>
            <CampoNumero
              id={`v-${i}-anchoMm`}
              {...nav(i, "ancho")}
              aria-label={`Ancho en mm, variante ${i + 1}`}
              placeholder="Ancho"
              valor={v.anchoMm}
              alCambiar={(n) => cambiar(i, "anchoMm", n)}
              invalido={error(i, "anchoMm")}
              className={celda(i, "anchoMm", "tabular text-right")}
            />
          </span>,
        );
      case "largo":
        return envolver(
          <CampoNumero
            id={`v-${i}-largoMm`}
            {...nav(i, "largo")}
            metros
            aria-label={`Largo en metros, variante ${i + 1}`}
            valor={v.largoMm}
            alCambiar={(n) => cambiar(i, "largoMm", n)}
            invalido={error(i, "largoMm")}
            className={celda(i, "largoMm", "tabular text-right")}
          />,
        );
      case "ancho":
      case "espesor": {
        const campo = a === "ancho" ? "anchoMm" : "espesorMm";
        return envolver(
          <CampoNumero
            id={`v-${i}-${campo}`}
            {...nav(i, a)}
            aria-label={`${titulo} en mm, variante ${i + 1}`}
            valor={v[campo]}
            alCambiar={(n) => cambiar(i, campo, n)}
            invalido={error(i, campo)}
            className={celda(i, campo, "tabular text-right")}
          />,
        );
      }
      default: {
        const campo = a === "libre" ? "valorLibre" : a;
        return envolver(
          <input
            id={`v-${i}-${campo}`}
            {...nav(i, a)}
            aria-label={`${titulo}, variante ${i + 1}`}
            aria-invalid={error(i, campo) || undefined}
            list={a === "libre" ? undefined : `atributos-${a}`}
            value={v[campo]}
            onChange={(e) => cambiar(i, campo, e.target.value)}
            className={celda(i, campo)}
          />,
        );
      }
    }
  }

  function precio(v: VarianteForm, i: number, conEtiqueta = false) {
    const campo = (
      <input
        id={`v-${i}-precioGeneral`}
        {...nav(i, "precio")}
        aria-label={`Precio de lista, variante ${i + 1}`}
        aria-invalid={error(i, "precioGeneral") || undefined}
        inputMode="decimal"
        autoComplete="off"
        value={v.precioGeneral === "0" ? "" : v.precioGeneral}
        placeholder="0"
        readOnly={!cambiaPrecios && !!v.id}
        title={!cambiaPrecios && v.id ? "El precio lo cambia administración" : undefined}
        onChange={(e) => cambiar(i, "precioGeneral", e.target.value)}
        className={`${celda(i, "precioGeneral", "tabular text-right")} read-only:text-muted-foreground`}
      />
    );
    return conEtiqueta ? (
      <label className="space-y-1 text-sm text-muted-foreground">
        <span>Precio de lista</span>
        {campo}
      </label>
    ) : (
      campo
    );
  }

  function stock(v: VarianteForm, i: number, s: SucursalDeFicha, k: number, conEtiqueta = false) {
    const campo = (
      <CampoNumero
        id={`v-${i}-stock-${s.slug}`}
        {...nav(i, `stock-${s.id}`)}
        aria-label={`Stock en ${s.nombre}, en ${nombreUnidad}, variante ${i + 1}`}
        valor={v.stocks[s.id]?.stock ?? (v.stocks[s.id] ? null : 0)}
        alCambiar={(n) => cambiarStock(i, s.id, "stock", n)}
        invalido={error(i, `stocks.${k}.stock`)}
        className={celda(i, `stocks.${k}.stock`, "tabular text-right")}
      />
    );
    return conEtiqueta ? (
      <label key={s.id} className="space-y-1 text-sm text-muted-foreground">
        <span className="block truncate">Stock {s.nombre}</span>
        {campo}
      </label>
    ) : (
      campo
    );
  }

  /** Lo que va plegado: cómo se muestra, precio profesional, código de barras y mínimos. */
  function detalle(v: VarianteForm, i: number) {
    const sugerido = etiquetaSugerida(v, elegidos);
    return (
      <div className="tarjeta-hundida grid gap-3 rounded-xl p-3 sm:grid-cols-2 xl:grid-cols-4">
        {!sinAtributos && (
          <label className="space-y-1 text-sm text-muted-foreground sm:col-span-2">
            <span>Cómo se muestra</span>
            <input
              id={`v-${i}-label`}
              aria-invalid={error(i, "label") || undefined}
              value={v.label}
              placeholder={sugerido || "Se arma con los atributos"}
              onChange={(e) => cambiar(i, "label", e.target.value)}
              className={`${celda(i, "label")} bg-card text-foreground shadow-sm`}
            />
          </label>
        )}
        <label className="space-y-1 text-sm text-muted-foreground">
          <span>Precio profesional</span>
          <input
            id={`v-${i}-precioProfesional`}
            inputMode="decimal"
            autoComplete="off"
            value={v.precioProfesional === "0" ? "" : v.precioProfesional}
            placeholder="por lista"
            readOnly={!cambiaPrecios && !!v.id}
            onChange={(e) => cambiar(i, "precioProfesional", e.target.value)}
            className={`${celda(i, "precioProfesional", "tabular text-right")} bg-card text-foreground shadow-sm`}
          />
        </label>
        <label className="space-y-1 text-sm text-muted-foreground">
          <span>Código de barras</span>
          <input
            id={`v-${i}-codigoBarras`}
            inputMode="numeric"
            autoComplete="off"
            value={v.codigoBarras}
            onChange={(e) => cambiar(i, "codigoBarras", e.target.value)}
            className={`${celda(i, "codigoBarras", "tabular")} bg-card text-foreground shadow-sm`}
          />
        </label>
        {sucursales.map((s, k) => (
          <label key={s.id} className="space-y-1 text-sm text-muted-foreground">
            <span className="block truncate">Mínimo {s.nombre}</span>
            <CampoNumero
              id={`v-${i}-min-${s.slug}`}
              valor={v.stocks[s.id]?.minimo ?? 0}
              alCambiar={(n) => cambiarStock(i, s.id, "minimo", n)}
              invalido={error(i, `stocks.${k}.minimo`)}
              className={`${celda(i, `stocks.${k}.minimo`, "tabular text-right")} bg-card text-foreground shadow-sm`}
            />
          </label>
        ))}
      </div>
    );
  }

  function alternarFila(clave: string) {
    setAbiertas((s) => {
      const n = new Set(s);
      if (n.has(clave)) n.delete(clave);
      else n.add(clave);
      return n;
    });
  }

  const nombreFila = (v: VarianteForm, i: number) => v.label.trim() || etiquetaSugerida(v, elegidos) || `Variante ${i + 1}`;

  return (
    <div className="space-y-6">
      {(["material", "color", "terminacion", "calidad"] as const).map((a) => (
        <datalist key={a} id={`atributos-${a}`}>
          {sugerencias[a].map((x) => (
            <option key={x} value={x} />
          ))}
        </datalist>
      ))}

      {/* 1. Qué atributos usa */}
      <section aria-labelledby="titulo-atributos" className="space-y-3">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h3 id="titulo-atributos" className="text-lg font-bold tracking-tight">
            Qué cambia entre una variante y otra
          </h3>
        </div>
        <div role="group" aria-labelledby="titulo-atributos" className="flex flex-wrap gap-2">
          {OPCIONES.map(({ atributo, detalle }) => {
            const activo = elegidos.includes(atributo);
            return (
              <label
                key={atributo}
                className="ficha-opcion flex min-h-11 cursor-pointer items-center gap-2 rounded-xl px-3.5 py-2 text-[15px] font-semibold"
              >
                <input type="checkbox" className="sr-only" checked={activo} onChange={() => alternar(atributo)} />
                {atributo === "libre" ? "Otro atributo" : nombreDeAtributo(atributo)}
                {detalle && <span className="text-sm font-normal opacity-70">{detalle}</span>}
              </label>
            );
          })}
        </div>
        {elegidos.includes("libre") && (
          <label className="flex max-w-md flex-col gap-1 text-sm text-muted-foreground">
            <span>Cómo se llama el otro atributo</span>
            <input
              id="atributoLibre"
              value={libre}
              onChange={(e) => setLibre(e.target.value)}
              placeholder="Presentación, Tipo, Medida…"
              aria-invalid={campoConError === "atributoLibre" || undefined}
              className={`h-11 rounded-lg bg-hundida px-3 text-base text-foreground outline-none focus:ring-2 focus:ring-brand-orange ${
                campoConError === "atributoLibre" ? "ring-2 ring-destructive" : ""
              }`}
            />
          </label>
        )}
      </section>

      {/* 2. Generar las combinaciones */}
      {!sinAtributos && (
        <section className="rounded-2xl border border-dashed border-linea">
          <button
            type="button"
            aria-expanded={generando}
            onClick={() => setGenerando(!generando)}
            className="flex w-full items-center gap-3 rounded-2xl px-4 py-3.5 text-left hover:bg-muted/40"
          >
            <span className="ficha-icono flex h-10 w-10 shrink-0 items-center justify-center rounded-xl">
              <Sparkles className="h-5 w-5" />
            </span>
            <span className="flex-1">
              <span className="block text-base font-semibold">Generar variantes</span>
              <span className="block text-sm text-muted-foreground">Elegí los valores y se arman todas las combinaciones</span>
            </span>
            <ChevronDown className={`h-5 w-5 text-muted-foreground transition-transform ${generando ? "rotate-180" : ""}`} />
          </button>
          {generando && (
            <Generador
              elegidos={elegidos}
              libre={libre}
              sugerencias={sugerencias}
              variantes={variantes}
              nombreProducto={nombreProducto}
              alGenerar={(nuevas) => {
                setVariantes((prev) => (prev.length === 1 && esVacia(prev[0]) ? nuevas : [...prev, ...nuevas]));
                setGenerando(false);
              }}
            />
          )}
        </section>
      )}

      {/* 3. La grilla */}
      <section aria-labelledby="titulo-variantes" className="space-y-3">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h3 id="titulo-variantes" className="text-lg font-bold tracking-tight">
            {variantes.length === 1 ? "1 variante" : `${variantes.length} variantes`}
          </h3>
          <p className="text-sm text-muted-foreground">Precios finales, con IVA · stock en {nombreUnidad}</p>
        </div>

        {angosto ? (
          <ol className="space-y-3" onKeyDown={navegar}>
            {variantes.map((v, i) => {
              const clave = claveDe(v, i);
              const abierta = abiertas.has(clave) || (campoConError?.startsWith(`variantes.${i}.`) ?? false);
              return (
                <li key={clave} className="tarjeta space-y-3 rounded-2xl p-4">
                  <div className="flex items-start gap-2">
                    <p className="min-w-0 flex-1 pt-2 text-base font-semibold leading-snug">{nombreFila(v, i)}</p>
                    <AccionesDeFila i={i} v={v} agregar={agregar} pedirQuitar={() => (v.id ? setAQuitar(i) : quitar(i))} />
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    <label className="col-span-2 space-y-1 text-sm text-muted-foreground">
                      <span>Código</span>
                      <input
                        id={`v-${i}-sku`}
                        aria-invalid={error(i, "sku") || undefined}
                        value={v.sku}
                        onChange={(e) => cambiar(i, "sku", e.target.value)}
                        className={celda(i, "sku")}
                      />
                    </label>
                    {sinAtributos && (
                      <label className="col-span-2 space-y-1 text-sm text-muted-foreground">
                        <span>Cómo se muestra</span>
                        <input
                          id={`v-${i}-label`}
                          aria-invalid={error(i, "label") || undefined}
                          value={v.label}
                          onChange={(e) => cambiar(i, "label", e.target.value)}
                          className={celda(i, "label")}
                        />
                      </label>
                    )}
                    {columnas.map((a) => (
                      <div key={a} className={a === "medida" || a === "libre" ? "col-span-2" : ""}>
                        {camposDeAtributo(a, v, i, true)}
                      </div>
                    ))}
                    <div className="col-span-2">{precio(v, i, true)}</div>
                    {sucursales.map((s, k) => stock(v, i, s, k, true))}
                  </div>
                  <button
                    type="button"
                    aria-expanded={abierta}
                    onClick={() => alternarFila(clave)}
                    className="flex min-h-11 items-center sm:min-h-10 gap-1.5 text-sm font-medium text-muted-foreground"
                  >
                    <ChevronDown className={`h-4 w-4 transition-transform ${abierta ? "rotate-180" : ""}`} />
                    Más datos
                  </button>
                  {abierta && detalle(v, i)}
                </li>
              );
            })}
          </ol>
        ) : (
          <div className="overflow-x-auto">
            <table
              className="w-full border-separate border-spacing-x-1.5 border-spacing-y-1"
              onKeyDown={navegar}
            >
              <thead>
                <tr className="whitespace-nowrap text-left align-bottom text-sm text-muted-foreground">
                  <th className="w-8" />
                  {/* Cada título en una caja del alto del botón de igualar:
                      sin ella, «Código» quedaba más abajo que «Precio lista»,
                      que lleva el botón al lado. */}
                  <th className="min-w-52 font-medium">
                    <span className="flex h-10 items-center">Código</span>
                  </th>
                  {sinAtributos && (
                    <th className="min-w-56 font-medium">
                      <span className="flex h-10 items-center">Cómo se muestra</span>
                    </th>
                  )}
                  {columnas.map((a) => (
                    <th key={a} className={`font-medium ${a === "medida" ? "min-w-48" : a === "largo" || a === "ancho" || a === "espesor" ? "w-24" : "min-w-40"}`}>
                      <span className="flex h-10 items-center gap-1">
                        {nombreDeAtributo(a, libre)}
                        {UNIDAD_DE_COLUMNA[a] && <span className="font-normal">({UNIDAD_DE_COLUMNA[a]})</span>}
                      </span>
                    </th>
                  ))}
                  <th className="w-32 font-medium">
                    <span className="flex items-center justify-between gap-1">
                      Precio lista
                      <BotonIgualar titulo="Igualar los precios al primero" alIgualar={() => igualar("precioGeneral")} />
                    </span>
                  </th>
                  {sucursales.map((s) => (
                    <th key={s.id} className="w-24 font-medium leading-tight" title={`Stock en ${s.nombre}`}>
                      <span className="flex items-center justify-between gap-1">
                        <span className="truncate">{s.nombre}</span>
                        <BotonIgualar
                          titulo={`Igualar el stock de ${s.nombre} al primero`}
                          alIgualar={() => igualar({ sucursal: s.id, cual: "stock" })}
                        />
                      </span>
                    </th>
                  ))}
                  <th className="w-[5.25rem]" />
                </tr>
              </thead>
              <tbody>
                {variantes.map((v, i) => {
                  const clave = claveDe(v, i);
                  const abierta = abiertas.has(clave) || (campoConError?.startsWith(`variantes.${i}.`) ?? false);
                  return (
                    <Fragment key={clave}>
                      <tr>
                        <td>
                          <button
                            type="button"
                            aria-label={abierta ? `Plegar la variante ${i + 1}` : `Más datos de la variante ${i + 1}`}
                            aria-expanded={abierta}
                            onClick={() => alternarFila(clave)}
                            className="flex h-10 w-8 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted"
                          >
                            <ChevronDown className={`h-5 w-5 transition-transform ${abierta ? "" : "-rotate-90"}`} />
                          </button>
                        </td>
                        <td>
                          <input
                            id={`v-${i}-sku`}
                            {...nav(i, "sku")}
                            aria-label={`Código de la variante ${i + 1}`}
                            aria-invalid={error(i, "sku") || undefined}
                            value={v.sku}
                            onChange={(e) => cambiar(i, "sku", e.target.value)}
                            className={celda(i, "sku")}
                          />
                        </td>
                        {sinAtributos && (
                          <td>
                            <input
                              id={`v-${i}-label`}
                              {...nav(i, "label")}
                              aria-label={`Cómo se muestra la variante ${i + 1}`}
                              aria-invalid={error(i, "label") || undefined}
                              value={v.label}
                              placeholder={etiquetaSugerida(v)}
                              onChange={(e) => cambiar(i, "label", e.target.value)}
                              className={celda(i, "label")}
                            />
                          </td>
                        )}
                        {columnas.map((a) => (
                          <td key={a}>{camposDeAtributo(a, v, i)}</td>
                        ))}
                        <td>{precio(v, i)}</td>
                        {sucursales.map((s, k) => (
                          <td key={s.id}>{stock(v, i, s, k)}</td>
                        ))}
                        <td>
                          <AccionesDeFila i={i} v={v} agregar={agregar} pedirQuitar={() => (v.id ? setAQuitar(i) : quitar(i))} />
                        </td>
                      </tr>
                      {abierta && (
                        <tr>
                          <td />
                          <td colSpan={3 + columnas.length + sucursales.length + (sinAtributos ? 1 : 0)} className="pb-3">
                            {detalle(v, i)}
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        <button
          type="button"
          onClick={() => agregar()}
          className="inline-flex h-11 items-center gap-1.5 rounded-lg bg-hundida px-4 text-base font-medium hover:bg-muted"
        >
          <Plus className="h-5 w-5" />
          Agregar variante
        </button>
      </section>

      <Confirmar
        abierto={aQuitar !== null}
        alCerrar={() => setAQuitar(null)}
        titulo={`¿Quitar ${aQuitar !== null && variantes[aQuitar] ? nombreFila(variantes[aQuitar], aQuitar) : ""}?`}
        detalle="Al guardar, sale del catálogo. Se vuelve a poner desde «Medidas sacadas», con su precio y su stock."
        confirmar="Quitar la variante"
        alConfirmar={() => {
          const i = aQuitar;
          setAQuitar(null);
          if (i !== null) quitar(i);
        }}
      />
      {/* El stock admite decimales según la unidad: lo valida Go. */}
      <span hidden data-decimales={decimales} />
    </div>
  );
}

function BotonIgualar({ titulo, alIgualar }: { titulo: string; alIgualar: () => void }) {
  return (
    <button
      type="button"
      title={titulo}
      aria-label={titulo}
      onClick={alIgualar}
      className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
    >
      <ArrowDownToLine className="h-4 w-4" />
    </button>
  );
}

function AccionesDeFila({
  i,
  v,
  agregar,
  pedirQuitar,
}: {
  i: number;
  v: VarianteForm;
  agregar: (desde: number) => void;
  pedirQuitar: () => void;
}) {
  return (
    <div className="flex items-center justify-end gap-1">
      <button
        type="button"
        aria-label={`Copiar la variante ${i + 1}`}
        title="Copiar esta variante"
        onClick={() => agregar(i)}
        className="flex h-11 w-11 sm:h-10 sm:w-10 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground"
      >
        <Copy className="h-4 w-4" />
      </button>
      <button
        type="button"
        aria-label={`Quitar la variante ${i + 1}`}
        title={v.id ? "Quitar esta variante" : "Sacar: esta no existe"}
        onClick={pedirQuitar}
        className="flex h-11 w-11 sm:h-10 sm:w-10 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-destructive"
      >
        <Trash2 className="h-4 w-4" />
      </button>
    </div>
  );
}

/* --- el generador --- */

/** Un valor elegido para un atributo: la clave con que se compara y lo que se guarda. */
interface Valor {
  texto: string;
  aplicar: Partial<VarianteForm>;
}

/**
 * Lee lo escrito en el generador. La medida va «2600 x 1830» (en mm, o en
 * metros si son números chicos: «2,60 x 1,83»); el largo en metros («3,05») o
 * en mm («3050»); el espesor y el ancho en mm, con coma si hace falta.
 */
export function leerValor(a: Atributo, crudo: string): Valor | null {
  const t = crudo.trim();
  if (!t) return null;
  const mm = (n: number) => (n < 100 ? Math.round(n * 1000) : Math.round(n));
  switch (a) {
    case "medida": {
      const m = /^(\d+(?:[.,]\d+)*)\s*[x×*]\s*(\d+(?:[.,]\d+)*)\s*(?:mm|m)?$/i.exec(t);
      if (!m) return null;
      const l = numeroDelCampo(m[1]);
      const an = numeroDelCampo(m[2]);
      if (!l || !an || Number.isNaN(l) || Number.isNaN(an)) return null;
      const v = { largoMm: mm(l), anchoMm: mm(an) };
      return { texto: `${v.largoMm} × ${v.anchoMm}`, aplicar: v };
    }
    case "largo": {
      const n = numeroDelCampo(t.replace(/\s*m$/i, ""));
      if (!n || Number.isNaN(n)) return null;
      return { texto: `${metrosDeEtiqueta(mm(n) / 1000)} m`, aplicar: { largoMm: mm(n) } };
    }
    case "ancho":
    case "espesor": {
      const n = numeroDelCampo(t.replace(/\s*mm$/i, ""));
      if (!n || Number.isNaN(n)) return null;
      const r = Math.round(n * 100) / 100;
      return { texto: `${numeroDeEtiqueta(r)} mm`, aplicar: a === "ancho" ? { anchoMm: Math.round(r) } : { espesorMm: r } };
    }
    case "libre":
      return { texto: t, aplicar: { valorLibre: t } };
    default:
      return { texto: t, aplicar: { [a]: t } };
  }
}

/** Qué separa un valor del siguiente: la coma es decimal en los números. */
const SEPARADOR: Record<Atributo, RegExp> = {
  // La coma seguida de un espacio también separa: «2440 x 1220, 2600 x
  // 1830» es como lo escribe cualquiera, y lo rechazaba. La coma pegada a un
  // número sigue siendo decimal («1220,5»).
  medida: /[;\n]|,\s+/,
  largo: /[;\s]+/,
  ancho: /[;\s]+/,
  espesor: /[;\s]+/,
  material: /[,;\n]/,
  color: /[,;\n]/,
  terminacion: /[,;\n]/,
  calidad: /[,;\n]/,
  libre: /[;\n]/,
};

const AYUDA: Record<Atributo, string> = {
  medida: "2600 x 1830, 2440 x 1220",
  largo: "2,15 3,05",
  ancho: "44 68",
  espesor: "15 18 12,5",
  material: "Pino, MDF",
  color: "Blanco, Negro",
  terminacion: "Texturada, Lisa",
  calidad: "Primera, Segunda",
  libre: "1 litro; 4 litros",
};

/** Las letras de un valor para el código: «Blanco» → «BLA», 18 → «18». */
function parteDeCodigo(a: Atributo, v: Partial<VarianteForm>): string {
  switch (a) {
    case "medida":
      return `${v.largoMm}X${v.anchoMm}`;
    case "largo":
      return String(v.largoMm);
    case "ancho":
      return String(v.anchoMm);
    case "espesor":
      return String(v.espesorMm).replace(".", "");
    default: {
      const t = String((a === "libre" ? v.valorLibre : v[a]) ?? "");
      const limpio = t.normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/[^A-Za-z0-9]/g, "").toUpperCase();
      return limpio.slice(0, 3);
    }
  }
}

/** El código base sugerido: las primeras letras del nombre («Melamina Blanca» → «MEL-BLA»). */
export function prefijoDeCodigo(nombre: string): string {
  return nombre
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .split(/[^A-Za-z0-9]+/)
    .filter((p) => p.length >= 3)
    .slice(0, 2)
    .map((p) => p.slice(0, 3).toUpperCase())
    .join("-");
}

function Generador({
  elegidos,
  libre,
  sugerencias,
  variantes,
  nombreProducto,
  alGenerar,
}: {
  elegidos: Atributo[];
  libre: string;
  sugerencias: Atributos;
  variantes: VarianteForm[];
  nombreProducto: string;
  alGenerar: (nuevas: VarianteForm[]) => void;
}) {
  const [valores, setValores] = useState<Partial<Record<Atributo, Valor[]>>>({});
  const [prefijo, setPrefijo] = useState<string | null>(null);
  const codigoBase = prefijo ?? prefijoDeCodigo(nombreProducto);

  const ejes = elegidos.map((a) => valores[a] ?? []);
  const combos = ejes.some((e) => e.length > 0) ? combinaciones(ejes) : [];
  // Las que ya están en la grilla no se vuelven a crear.
  const existentes = new Set(variantes.map((v) => etiquetaDeAtributos(elegidos, valoresDeForm(v))));
  const nuevas = combos
    .map((c) => {
      const usados = elegidos.filter((a) => (valores[a] ?? []).length > 0);
      const aplicar = Object.assign({}, ...c.map((x) => x.aplicar)) as Partial<VarianteForm>;
      return { usados, aplicar };
    })
    .filter(({ aplicar }) => !existentes.has(etiquetaDeAtributos(elegidos, valoresDeForm({ ...vacia(), ...aplicar }))));
  const repetidas = combos.length - nuevas.length;

  function generar() {
    const ocupados = new Set(variantes.map((v) => v.sku.toUpperCase()).filter(Boolean));
    const base = variantes.find((v) => !esVacia(v));
    const lista = nuevas.map(({ usados, aplicar }) => {
      let sku = [codigoBase, ...usados.map((a) => parteDeCodigo(a, aplicar))].filter(Boolean).join("-");
      for (let n = 2; ocupados.has(sku.toUpperCase()); n++) sku = `${sku.replace(/-\d+$/, "")}-${n}`;
      ocupados.add(sku.toUpperCase());
      // Lo que no es atributo (los mínimos) se copia de la primera que ya está.
      return { ...(base ? copiaSinIdentidad(base) : vacia()), ...aplicar, sku, label: "" };
    });
    alGenerar(lista);
  }

  return (
    <div className="space-y-4 border-t border-dashed border-linea px-4 pb-4 pt-4">
      {elegidos.map((a) => (
        <ValoresDeAtributo
          key={a}
          atributo={a}
          nombre={nombreDeAtributo(a, libre)}
          valores={valores[a] ?? []}
          sugerencias={a in sugerencias ? sugerencias[a as keyof Atributos] : []}
          alCambiar={(vs) => setValores((prev) => ({ ...prev, [a]: vs }))}
        />
      ))}
      <div className="flex flex-wrap items-end gap-3 border-t border-linea pt-4">
        <label className="space-y-1 text-sm text-muted-foreground">
          <span>Código base</span>
          <input
            id="codigo-base"
            value={codigoBase}
            onChange={(e) => setPrefijo(e.target.value.toUpperCase())}
            className="h-11 w-40 rounded-lg bg-hundida px-3 font-mono text-base text-foreground outline-none focus:ring-2 focus:ring-brand-orange"
          />
        </label>
        <div className="min-w-0 flex-1 text-sm text-muted-foreground" aria-live="polite">
          {combos.length === 0
            ? "Cargá al menos un valor."
            : `${ejes
                .filter((e) => e.length > 0)
                .map((e) => e.length)
                .join(" × ")} = ${combos.length} ${combos.length === 1 ? "combinación" : "combinaciones"}${
                repetidas > 0 ? ` · ${repetidas} ya ${repetidas === 1 ? "está" : "están"}` : ""
              }`}
        </div>
        <button
          type="button"
          disabled={nuevas.length === 0}
          onClick={generar}
          className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-semibold disabled:opacity-50"
        >
          <Layers className="h-5 w-5" />
          {nuevas.length === 0 ? "Generar" : `Generar ${nuevas.length === 1 ? "1 variante" : `${nuevas.length} variantes`}`}
        </button>
      </div>
    </div>
  );
}

/** Los valores de un atributo como fichas: se escriben y se cargan con Enter. */
function ValoresDeAtributo({
  atributo,
  nombre,
  valores,
  sugerencias,
  alCambiar,
}: {
  atributo: Atributo;
  nombre: string;
  valores: Valor[];
  sugerencias: string[];
  alCambiar: (v: Valor[]) => void;
}) {
  const [texto, setTexto] = useState("");
  const [malo, setMalo] = useState(false);
  const id = `generar-${atributo}`;

  function sumar(crudo: string): boolean {
    const partes = crudo.split(SEPARADOR[atributo]).map((p) => p.trim()).filter(Boolean);
    const nuevos = [...valores];
    let todos = true;
    for (const p of partes) {
      const v = leerValor(atributo, p);
      if (!v) {
        todos = false;
        continue;
      }
      if (!nuevos.some((x) => x.texto.toLowerCase() === v.texto.toLowerCase())) nuevos.push(v);
    }
    alCambiar(nuevos);
    return todos;
  }

  function cargar() {
    if (!texto.trim()) return;
    const ok = sumar(texto);
    setMalo(!ok);
    if (ok) setTexto("");
  }

  const disponibles = sugerencias.filter((s) => !valores.some((v) => v.texto.toLowerCase() === s.toLowerCase())).slice(0, 8);

  return (
    <div className="space-y-2">
      <label htmlFor={id} className="text-sm font-semibold">
        {nombre}
      </label>
      <div
        className={`flex min-h-12 flex-wrap items-center gap-1.5 rounded-xl bg-hundida p-1.5 focus-within:ring-2 focus-within:ring-brand-orange ${
          malo ? "ring-2 ring-destructive" : ""
        }`}
      >
        {valores.map((v) => (
          <span
            key={v.texto}
            className="inline-flex h-9 items-center gap-1 rounded-lg bg-card pl-3 pr-1 text-[15px] font-medium shadow-sm tabular-nums"
          >
            {v.texto}
            <button
              type="button"
              aria-label={`Sacar ${v.texto}`}
              onClick={() => alCambiar(valores.filter((x) => x !== v))}
              className="flex h-7 w-7 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <X className="h-4 w-4" />
            </button>
          </span>
        ))}
        <input
          id={id}
          value={texto}
          inputMode={atributo === "largo" || atributo === "ancho" || atributo === "espesor" ? "decimal" : "text"}
          autoComplete="off"
          placeholder={valores.length === 0 ? AYUDA[atributo] : ""}
          aria-invalid={malo || undefined}
          aria-describedby={malo ? `${id}-malo` : undefined}
          onChange={(e) => {
            setMalo(false);
            const t = e.target.value;
            // Lo pegado o lo escrito con separador entra solo.
            // La medida mira los dos últimos: su separador puede ser «, ».
            if (SEPARADOR[atributo].test(t.slice(atributo === "medida" ? -2 : -1)) && t.trim()) {
              const ok = sumar(t);
              setMalo(!ok);
              setTexto(ok ? "" : t);
            } else setTexto(t);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              cargar();
            } else if (e.key === "Backspace" && texto === "" && valores.length > 0) {
              alCambiar(valores.slice(0, -1));
            }
          }}
          onBlur={cargar}
          className="h-9 min-w-32 flex-1 bg-transparent px-2 text-base outline-none placeholder:text-muted-foreground/70"
        />
      </div>
      {malo && (
        <p id={`${id}-malo`} className="text-sm text-destructive">
          {atributo === "medida" ? "La medida va como «2600 x 1830»." : "Ese valor no se entiende: va un número, con coma si hace falta."}
        </p>
      )}
      {disponibles.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {disponibles.map((s) => (
            <button
              key={s}
              type="button"
              onClick={() => sumar(s)}
              className="inline-flex h-8 items-center gap-1 rounded-full border border-linea px-3 text-sm text-muted-foreground hover:border-foreground/30 hover:text-foreground"
            >
              <Plus className="h-3.5 w-3.5" />
              {s}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/* --- las variantes --- */

function nuevaClave(): string {
  return typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : String(Math.random());
}

export function vacia(): VarianteForm {
  return {
    clave: nuevaClave(),
    sku: "",
    label: "",
    largoMm: null,
    anchoMm: null,
    espesorMm: null,
    material: "",
    color: "",
    terminacion: "",
    calidad: "",
    valorLibre: "",
    codigoBarras: "",
    precioGeneral: "0",
    precioProfesional: "",
    stocks: {},
  };
}

/** Una copia sin lo que identifica a una variante: código, código de barras y stock. */
function copiaSinIdentidad(base: VarianteForm): VarianteForm {
  return {
    ...base,
    id: undefined,
    clave: nuevaClave(),
    sku: "",
    label: "",
    codigoBarras: "",
    // El stock arranca en cero; los mínimos se copian.
    stocks: Object.fromEntries(Object.entries(base.stocks).map(([s, st]) => [s, { stock: 0, minimo: st.minimo }])),
  };
}

function tieneAtributos(v: VarianteForm): boolean {
  return ATRIBUTOS.some((a) => valorDeAtributo(a, valoresDeForm(v)) !== "");
}

/** La fila vacía del alta: el generador la reemplaza. */
function esVacia(v: VarianteForm): boolean {
  return !v.id && !v.sku && !v.label && !tieneAtributos(v) && (!v.precioGeneral || v.precioGeneral === "0");
}
