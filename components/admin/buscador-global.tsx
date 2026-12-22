"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import { Loader2, Search } from "lucide-react";
import {
  buscarEnPanel,
  type ResultadoBusqueda,
} from "@/app/admin/buscar/actions";

/**
 * Buscador del encabezado.
 *
 * El que estaba antes era un input sin comportamiento. Este consulta de verdad y
 * lleva directo a la ficha: se abre con ⌘K desde cualquier pantalla, se recorre
 * con las flechas y se entra con Enter, para no tener que soltar el teclado
 * mientras se carga mercadería.
 */
export function BuscadorGlobal({
  // Corto: a 375 px la promesa larga se cortaba en «Buscar cliente, ped»
  // (M2S4-050).
  queBusca = "Buscar",
  grande = false,
}: {
  /** Lo que de verdad encuentra para el rol: el aserradero solo cortes (M2S4-041). */
  queBusca?: string;
  /**
   * La barra grande del inicio (20/12/2026: «la búsqueda ella nunca la va a
   * usar, habría que ponerla más visible»). El ⌘K lo atiende la del
   * encabezado: con las dos escuchándolo, el foco caía en la que se montó
   * última.
   */
  grande?: boolean;
} = {}) {
  const router = useRouter();
  const inputRef = useRef<HTMLInputElement>(null);
  const resaltadoRef = useRef<HTMLButtonElement>(null);
  const [texto, setTexto] = useState("");
  const [resultados, setResultados] = useState<ResultadoBusqueda[]>([]);
  /**
   * Si el panel se cerró a mano (Escape, clic afuera, o al navegar).
   *
   * El panel abierto no es estado propio: se deriva de si hay algo que buscar.
   * Guardarlo aparte obligaba a apagarlo desde un efecto cada vez que el texto
   * se acortaba, que es un `setState` sincrónico dentro de un efecto —lo que
   * React 19 marca como error— y además dejaba dos fuentes de verdad para la
   * misma pregunta.
   */
  const [cerrado, setCerrado] = useState(false);
  const [resaltado, setResaltado] = useState(0);
  const [buscando, startTransition] = useTransition();

  const hayQueBuscar = texto.trim().length >= 2;
  const abierto = hayQueBuscar && !cerrado;

  // ⌘K / Ctrl+K enfoca el buscador desde cualquier parte del panel.
  useEffect(() => {
    if (grande) return;
    function atajo(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        inputRef.current?.focus();
      }
    }
    window.addEventListener("keydown", atajo);
    return () => window.removeEventListener("keydown", atajo);
  }, [grande]);

  // Solo dispara la búsqueda. Con menos de dos letras no hace nada: el panel
  // ya está cerrado porque `abierto` se deriva de la longitud del texto.
  useEffect(() => {
    if (texto.trim().length < 2) return;

    const timer = setTimeout(() => {
      startTransition(async () => {
        const encontrados = await buscarEnPanel(texto);
        setResultados(encontrados);
        setResaltado(0);
      });
    }, 250);

    return () => clearTimeout(timer);
  }, [texto]);

  // Con seis grupos de resultados la lista scrollea, y la flecha abajo tiene
  // que arrastrar la vista o se navega a ciegas.
  useEffect(() => {
    resaltadoRef.current?.scrollIntoView({ block: "nearest" });
  }, [resaltado]);

  function ir(resultado: ResultadoBusqueda) {
    setTexto("");
    setCerrado(false);
    router.push(resultado.href);
  }

  function teclas(e: React.KeyboardEvent) {
    if (!abierto || resultados.length === 0) return;
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setResaltado((i) => (i + 1) % resultados.length);
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      setResaltado((i) => (i - 1 + resultados.length) % resultados.length);
    }
    if (e.key === "Enter") {
      e.preventDefault();
      ir(resultados[resaltado]);
    }
    if (e.key === "Escape") setCerrado(true);
  }

  return (
    <div className={`relative w-full ${grande ? "" : "max-w-[420px]"}`}>
      <Search
        className={`pointer-events-none absolute top-1/2 -translate-y-1/2 ${
          grande ? "left-4 h-6 w-6 text-acento-texto" : "left-3 h-5 w-5 text-texto-2"
        }`}
      />
      <input
        ref={inputRef}
        value={texto}
        onChange={(e) => {
          setTexto(e.target.value);
          setCerrado(false);
        }}
        onKeyDown={teclas}
        onFocus={() => setCerrado(false)}
        // El retardo deja que el clic sobre un resultado llegue antes de que
        // el panel se cierre; sin él, el blur lo desmonta primero.
        onBlur={() => setTimeout(() => setCerrado(true), 150)}
        placeholder={queBusca}
        aria-label="Buscar en el panel"
        // El lugar del ⌘K solo donde se ve: en el teléfono «Buscar corte o
        // pedido…» se cortaba en «Buscar corte» (M4-092).
        type="search"
        enterKeyHint="search"
        className={
          grande
            ? "h-16 w-full rounded-2xl border-2 border-accion/40 bg-card pl-14 pr-4 !text-[19px] font-medium shadow-[0_1px_2px_rgb(60_50_40/0.06),0_10px_30px_-14px_rgb(60_50_40/0.35)] outline-none transition-colors placeholder:font-normal placeholder:text-texto-2 focus:border-accion focus-visible:ring-2 focus-visible:ring-ring"
            : "h-11 w-full rounded-xl border border-linea bg-card pl-10 pr-3 !text-[16px] outline-none transition-colors placeholder:text-texto-2 focus:border-accion focus-visible:ring-2 focus-visible:ring-ring sm:pr-14"
        }
      />
      {!grande && (
        <kbd className="tabular pointer-events-none absolute right-2.5 top-1/2 hidden -translate-y-1/2 rounded-[5px] border border-linea px-1.5 py-0.5 text-xs text-texto-2 sm:block">
          ⌘K
        </kbd>
      )}

      {abierto && (
        <div className={`absolute left-0 right-0 z-50 ${grande ? "top-[4.5rem]" : "top-13"} overflow-hidden rounded-xl border bg-popover shadow-lg`}>
          {buscando && resultados.length === 0 ? (
            <p className="flex items-center gap-2 px-3 py-3 text-base text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" />
              Buscando…
            </p>
          ) : resultados.length === 0 ? (
            <p className="px-3 py-3 text-base text-muted-foreground">
              Nada coincide con “{texto}”.
            </p>
          ) : (
            <ul role="listbox" className="max-h-[70vh] overflow-y-auto py-1">
              {resultados.map((resultado, i) => (
                <li key={`${resultado.tipo}-${resultado.id}`}>
                  {/*
                    El encabezado aparece cuando cambia el tipo. Los resultados
                    ya vienen agrupados del servidor, así que alcanza con mirar
                    el anterior: agrupar de nuevo acá sería repetir un orden que
                    ya está decidido, y que además decide el servidor porque
                    depende de qué secciones ve este rol.
                  */}
                  {resultados[i - 1]?.tipo !== resultado.tipo && (
                    <p className="px-3 pb-1 pt-2.5 text-xs font-semibold uppercase tracking-[0.07em] text-texto-3">
                      {resultado.tipo}
                    </p>
                  )}
                  <button
                    type="button"
                    ref={i === resaltado ? resaltadoRef : undefined}
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => ir(resultado)}
                    onMouseEnter={() => setResaltado(i)}
                    className={`flex w-full flex-col items-start gap-0.5 px-3 py-2 text-left transition-colors ${
                      i === resaltado ? "bg-muted" : ""
                    }`}
                  >
                    <span className="text-base font-medium">{resultado.titulo}</span>
                    {resultado.detalle && (
                      <span className="text-sm text-muted-foreground">
                        {resultado.detalle}
                      </span>
                    )}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
