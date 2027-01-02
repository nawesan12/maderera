"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, useTransition } from "react";
import { Search, SlidersHorizontal, Tag, X } from "lucide-react";
import Link from "next/link";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetTrigger } from "@/components/ui/sheet";
import { useTienda } from "@/lib/tienda-context";
import { EntradaAlAsistente } from "@/components/asistente/entrada";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import type { FILTROS, TextosDe } from "@/lib/sitio/editables/catalogo";

/** Los textos de la barra y del panel, resueltos en el servidor (se editan en el panel). */
type TextosDeFiltros = TextosDe<typeof FILTROS>;

export interface CategoriaFiltro {
  slug: string;
  name: string;
  productCount: number;
}

const DISPONIBILIDAD = [
  { valor: "todos", texto: "todos" },
  { valor: "en-stock", texto: "conStock" },
] as const;

const ORDEN = [
  { valor: "relevancia", texto: "sugeridos" },
  { valor: "precio-asc", texto: "menorPrecio" },
  { valor: "precio-desc", texto: "mayorPrecio" },
  { valor: "nombre", texto: "nombre" },
] as const;

/**
 * Escribe los filtros en la URL.
 *
 * Los filtros están partidos en dos componentes —la barra de arriba y el panel
 * lateral— porque van en lugares distintos de la grilla. Un solo componente que
 * devolviera los dos dejaba que la grilla los repartiera por su cuenta, y el
 * panel de categorías terminaba ocupando la columna de los productos.
 */
function useFiltros(rutaBase = "/catalogo") {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [pendiente, startTransition] = useTransition();

  function actualizar(cambios: Record<string, string | null>) {
    const params = new URLSearchParams(searchParams.toString());
    for (const [clave, valor] of Object.entries(cambios)) {
      if (!valor || valor === "todos" || valor === "relevancia") {
        params.delete(clave);
      } else {
        params.set(clave, valor);
      }
    }

    // Cambiar un filtro vuelve a la primera página. El "ver más" acumula
    // páginas en la URL, así que sin esto alguien que venía scrolleando
    // Ferretería y toca Placas recibe tres páginas de Placas de una, o una
    // grilla vacía si la categoría nueva tiene menos productos.
    params.delete("pagina");
    startTransition(() => {
      router.replace(params.size > 0 ? `${rutaBase}?${params}` : rutaBase, {
        scroll: false,
      });
    });
  }

  function limpiar() {
    startTransition(() => router.replace(rutaBase, { scroll: false }));
  }

  return { actualizar, limpiar, pendiente };
}

/** Búsqueda, orden y acceso a los filtros en pantallas chicas. */
export function BarraCatalogo({
  busquedaActual,
  ordenActual,
  textos,
  children,
}: {
  busquedaActual: string;
  ordenActual: string;
  textos: TextosDeFiltros;
  /** El panel de categorías, para mostrarlo dentro del cajón en móvil. */
  children: React.ReactNode;
}) {
  const { actualizar } = useFiltros();
  const { activa } = useTienda();
  // Sin precios a la vista, ordenar por precio no sirve y deja adivinar cuál
  // es más barato (mes simulado, M2S1-203).
  const ordenes = activa ? ORDEN : ORDEN.filter((o) => !o.valor.startsWith("precio"));
  const [texto, setTexto] = useState(busquedaActual);

  // Si la búsqueda cambia desde afuera —el botón de atrás, un enlace—, el campo
  // la sigue. Durante el render y no en un efecto, que la dibujaba dos veces.
  const [busquedaPrevia, setBusquedaPrevia] = useState(busquedaActual);
  if (busquedaPrevia !== busquedaActual) {
    setBusquedaPrevia(busquedaActual);
    setTexto(busquedaActual);
  }

  useEffect(() => {
    if (texto === busquedaActual) return;
    const timer = setTimeout(() => actualizar({ buscar: texto }), 350);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [texto]);

  return (
    <div className="flex flex-wrap items-center gap-3">
      {/* Con «Buscar» del teclado del teléfono busca ya y lo cierra: antes
          la tecla no hacía nada y el teclado tapaba los resultados. */}
      <form
        role="search"
        className="relative min-w-56 flex-1"
        onSubmit={(e) => {
          e.preventDefault();
          if (texto !== busquedaActual) actualizar({ buscar: texto });
          (document.activeElement as HTMLElement | null)?.blur();
        }}
      >
        <Search className="absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          enterKeyHint="search"
          value={texto}
          onChange={(e) => setTexto(e.target.value)}
          placeholder={textos.buscar}
          className="h-12 rounded-[10px] border-linea bg-card pl-10 text-[16px]"
          aria-label="Buscar productos"
        />
      </form>

      {/* El asistente al lado del buscador: es donde está quien no sabe cómo
          se llama lo que busca. En el celular va en su propio renglón, abajo
          de todo, para no robarle ancho al campo. */}
      <EntradaAlAsistente className="order-last w-full justify-center sm:order-none sm:w-auto" />

      <div className="flex items-center gap-2">
        <label
          htmlFor="orden"
          className="hidden text-[14.5px] text-texto-2 sm:block"
        >
          {textos.ordenar}
        </label>
        <select
          id="orden"
          // La etiqueta visible se esconde en el teléfono; sin esto el lector
          // de pantalla anunciaba un desplegable sin nombre.
          aria-label={textos.ordenar}
          value={ordenes.some((o) => o.valor === ordenActual) ? ordenActual : "relevancia"}
          onChange={(e) => actualizar({ orden: e.target.value })}
          className="h-12 rounded-[10px] superficie px-3.5 text-[15px] outline-none focus:border-accion"
        >
          {ordenes.map((o) => (
            <option key={o.valor} value={o.valor}>
              {textos[o.texto]}
            </option>
          ))}
        </select>
      </div>

      <Sheet>
        <SheetTrigger className="inline-flex h-12 items-center justify-center gap-2 rounded-[10px] border border-linea bg-card px-4 text-[15px] font-medium lg:hidden">
          <SlidersHorizontal className="h-4 w-4" />
          {textos.filtros}
        </SheetTrigger>
        <SheetContent side="left" className="w-80 overflow-y-auto">
          <div className="mt-8 px-6 pb-8">{children}</div>
        </SheetContent>
      </Sheet>
    </div>
  );
}

/** Categorías, disponibilidad y ofertas. */
export function PanelCategorias({
  categorias,
  categoriaActual,
  rubros,
  rubroActual,
  stockActual,
  soloOfertas,
  cantidadOfertas,
  hayBusqueda,
  cantidadMoldava = null,
  textos,
  donde,
}: {
  categorias: CategoriaFiltro[];
  categoriaActual: string;
  /** Los rubros de la categoría elegida. Vacío si no hay ninguna elegida. */
  rubros: CategoriaFiltro[];
  rubroActual: string;
  stockActual: string;
  soloOfertas: boolean;
  cantidadOfertas: number;
  hayBusqueda: boolean;
  cantidadMoldava?: number | null;
  textos: TextosDeFiltros;
  /** Dónde se corta (`DONDE_SE_CORTA.frase`), para el recuadro del corte. */
  donde: string;
}) {
  const { actualizar, limpiar } = useFiltros();
  const { stockVisible } = useTienda();

  const hayFiltros =
    categoriaActual !== "todos" ||
    rubroActual !== "todos" ||
    stockActual !== "todos" ||
    soloOfertas ||
    hayBusqueda;

  return (
    <nav aria-label="Filtros del catálogo">
      {cantidadOfertas > 0 && (
        <button
          onClick={() => actualizar({ ofertas: soloOfertas ? null : "1" })}
          aria-pressed={soloOfertas}
          className={`mb-[22px] flex h-12 w-full items-center gap-2.5 rounded-[11px] px-3.5 text-[15px] font-bold transition-colors ${
            soloOfertas
              ? "bg-rojo-oferta text-white"
              : "bg-[#fbe9e6] text-rojo-oferta hover:bg-[#f7dbd7] dark:bg-rojo-oferta/15 dark:hover:bg-rojo-oferta/25"
          }`}
        >
          <Tag className="h-4 w-4" />
          {textos.ofertas}
          <span className="tabular ml-auto text-[13.5px]">
            {cantidadOfertas}
          </span>
        </button>
      )}

      <h2 className="mb-2.5 text-[11.5px] font-bold uppercase tracking-[0.11em] text-texto-3">
        {textos.categorias}
      </h2>
      <ul className="space-y-0.5">
        <li>
          <button
            onClick={() => actualizar({ cat: null })}
            className={`w-full rounded-lg px-3 py-2.5 text-left text-sm transition-colors ${
              categoriaActual === "todos"
                ? "bg-accion font-semibold text-white"
                : "text-texto-2 hover:bg-card"
            }`}
          >
            {textos.todoElCatalogo}
          </button>
        </li>
        {categorias.map((cat) =>
          /* Las molduras son Moldava (Nahuel, 22/12): el rubro va con el nombre
             de la línea y lleva a su página; adentro de un rubro de molduras
             queda marcado. */
          cat.slug === "molduras" ? (
            <li key={cat.slug}>
              <Link
                href="/moldava"
                aria-current={categoriaActual === cat.slug ? "page" : undefined}
                className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2.5 text-sm transition-colors ${
                  categoriaActual === cat.slug ? "bg-accion font-semibold text-white" : "text-texto-2 hover:bg-card"
                }`}
              >
                <span className="text-left">Moldava</span>
                {(cantidadMoldava ?? cat.productCount) > 0 && (
                  <span className={`tabular text-xs ${categoriaActual === cat.slug ? "text-white/80" : "text-texto-3"}`}>
                    {cantidadMoldava ?? cat.productCount}
                  </span>
                )}
              </Link>
            </li>
          ) : (
          <li key={cat.slug}>
            <button
              // Cambiar de categoría limpia el rubro: los rubros son de adentro
              // de una categoría, y arrastrar "Tornillos" a Placas dejaría la
              // grilla vacía sin que se entienda por qué.
              onClick={() => actualizar({ cat: cat.slug, rubro: null })}
              className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2.5 text-sm transition-colors ${
                categoriaActual === cat.slug
                  ? "bg-accion font-semibold text-white"
                  : "text-texto-2 hover:bg-card"
              }`}
            >
              <span className="text-left">{cat.name}</span>
              <span
                className={`tabular text-xs ${
                  categoriaActual === cat.slug
                    ? "text-white/80"
                    : "text-texto-3"
                }`}
              >
                {cat.productCount}
              </span>
            </button>
          </li>
          ),
        )}
      </ul>

      {rubros.length > 0 && (
        <>
          <h2 className="mb-2.5 mt-[22px] text-[11.5px] font-bold uppercase tracking-[0.11em] text-texto-3">
            {textos.rubro}
          </h2>
          <ul className="space-y-0.5">
            <li>
              <button
                onClick={() => actualizar({ rubro: null })}
                className={`w-full rounded-lg px-3 py-2.5 text-left text-sm transition-colors ${
                  rubroActual === "todos"
                    ? "bg-accion font-semibold text-white"
                    : "text-texto-2 hover:bg-card"
                }`}
              >
                {textos.todosLosRubros}
              </button>
            </li>
            {rubros.map((r) => (
              <li key={r.slug}>
                <button
                  onClick={() => actualizar({ rubro: r.slug })}
                  className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2.5 text-sm transition-colors ${
                    rubroActual === r.slug
                      ? "bg-accion font-semibold text-white"
                      : "text-texto-2 hover:bg-card"
                  }`}
                >
                  <span className="text-left">{r.name}</span>
                  <span
                    className={`tabular text-xs ${
                      rubroActual === r.slug ? "text-white/80" : "text-texto-3"
                    }`}
                  >
                    {r.productCount}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}

      {/* Con el stock todavía sin cargar, «Solo con stock» vaciaría el
          catálogo entero. */}
      {stockVisible && (
        <>
          <h2 className="mb-2.5 mt-[22px] text-[11.5px] font-bold uppercase tracking-[0.11em] text-texto-3">
            {textos.disponibilidad}
          </h2>
          <ul className="space-y-0.5">
            {DISPONIBILIDAD.map((d) => (
              <li key={d.valor}>
                <button
                  onClick={() => actualizar({ stock: d.valor })}
                  className={`w-full rounded-lg px-3 py-2.5 text-left text-sm transition-colors ${
                    stockActual === d.valor
                      ? "bg-accion font-semibold text-white"
                      : "text-texto-2 hover:bg-card"
                  }`}
                >
                  {textos[d.texto]}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}

      {hayFiltros && (
        <button
          onClick={limpiar}
          className="mt-5 flex w-full items-center justify-center gap-1.5 rounded-[10px] superficie py-2.5 text-xs text-texto-2 transition-colors hover:text-foreground"
        >
          <X className="h-3 w-3" />
          {textos.limpiar}
        </button>
      )}

      {/* El corte a medida es lo que resuelve la búsqueda que no encontró
          nada, así que va acá y no escondido en otra página. */}
      <div className="mt-[22px] rounded-xl bg-oscuro-marca p-4 text-white">
        <p className="text-[15px] font-semibold">{textos.corteTitulo}</p>
        <p className="mt-1.5 text-[13.5px] leading-normal text-white/70">
          {rellenar(textos.corteTexto, { donde })}
        </p>
        <Link
          href="/corte"
          className="mt-3 flex h-[42px] items-center justify-center rounded-[9px] bg-accion text-[14.5px] font-semibold text-white transition-colors hover:bg-accion-hover"
        >
          {textos.corteBoton}
        </Link>
      </div>
    </nav>
  );
}
