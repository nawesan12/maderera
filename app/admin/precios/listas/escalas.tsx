"use client";

import { useActionState, useEffect, useId, useRef, useTransition } from "react";
import { toast } from "sonner";
import { Loader2, Trash2 } from "lucide-react";
import { borrarEscala, crearEscala, type EstadoLista } from "./actions";

interface Escala {
  id: string;
  categoria: string | null;
  medida: string | null;
  desde: number;
  porcentaje: number;
}

const numero = (n: number) => n.toLocaleString("es-AR", { maximumFractionDigits: 2 });

/**
 * Los descuentos por cantidad de una lista: «desde 10 unidades de Placas,
 * 5 %». Los aplica el carrito de la tienda a quien compra con esta lista; el
 * de una categoría gana sobre el de toda la lista. Antes no había dónde
 * cargarlos (panel sin objeciones, 17/12/2026).
 */
export function EscalasDeLista({
  listaId,
  escalas,
  categorias,
}: {
  listaId: string;
  escalas: Escala[];
  categorias: { id: string; nombre: string }[];
}) {
  const [estado, guardar, guardando] = useActionState(crearEscala, {} as EstadoLista);
  const [borrando, empezar] = useTransition();
  const formulario = useRef<HTMLFormElement>(null);
  const id = useId();

  useEffect(() => {
    if (estado.ok) {
      toast.success(estado.ok);
      formulario.current?.reset();
    }
  }, [estado]);

  return (
    <div className="border-t border-linea-suave pt-4">
      <p className="text-base font-semibold">Descuento por cantidad, en la tienda</p>
      {escalas.length === 0 ? (
        <p className="mt-1 text-base text-muted-foreground">Ninguno cargado.</p>
      ) : (
        <ul className="mt-2 divide-y divide-linea-suave">
          {escalas.map((e) => (
            <li key={e.id} className="flex items-center gap-3 py-2">
              <span className="tabular w-16 shrink-0 text-base font-semibold">{numero(e.porcentaje)} %</span>
              <span className="min-w-0 flex-1 text-base">
                desde {numero(e.desde)} unidades de {e.medida ?? e.categoria ?? "todo el catálogo"}
              </span>
              <button
                type="button"
                disabled={borrando}
                aria-label={`Borrar el ${numero(e.porcentaje)} % desde ${numero(e.desde)} unidades`}
                onClick={() =>
                  empezar(async () => {
                    const r = await borrarEscala(e.id);
                    if (r.error) toast.error(r.error);
                    else toast.success(r.ok ?? "Borrado.");
                  })
                }
                className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-destructive disabled:opacity-60"
              >
                <Trash2 className="h-4 w-4" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <form ref={formulario} action={guardar} className="mt-3 flex flex-wrap items-end gap-3">
        <input type="hidden" name="listaId" value={listaId} />
        <div>
          <label htmlFor={`${id}-pct`} className="block text-base font-medium">
            Descuento
          </label>
          <div className="relative mt-1">
            <input
              id={`${id}-pct`}
              name="porcentaje"
              required
              inputMode="decimal"
              className="tabular h-10 w-24 rounded-lg border bg-background pl-3 pr-7 text-right text-base"
            />
            <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-base text-muted-foreground">%</span>
          </div>
        </div>
        <div>
          <label htmlFor={`${id}-desde`} className="block text-base font-medium">
            Desde unidades
          </label>
          <input
            id={`${id}-desde`}
            name="desde"
            required
            inputMode="decimal"
            className="tabular mt-1 h-10 w-28 rounded-lg border bg-background px-3 text-right text-base"
          />
        </div>
        <div className="min-w-[180px] flex-1">
          <label htmlFor={`${id}-cat`} className="block text-base font-medium">
            De
          </label>
          <select id={`${id}-cat`} name="categoriaId" defaultValue="" className="mt-1 h-10 w-full rounded-lg border bg-background px-2.5 text-base">
            <option value="">Todo el catálogo</option>
            {categorias.map((c) => (
              <option key={c.id} value={c.id}>
                {c.nombre}
              </option>
            ))}
          </select>
        </div>
        <button
          type="submit"
          disabled={guardando}
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-60"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          Sumar
        </button>
        {estado.error && <p role="alert" className="w-full text-base text-destructive">{estado.error}</p>}
      </form>
    </div>
  );
}
