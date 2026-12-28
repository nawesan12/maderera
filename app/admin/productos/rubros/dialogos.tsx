"use client";

import { startTransition, useState, useTransition } from "react";
import { Check, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { ElegirSubcategoria, type SubcategoriaElegible } from "@/components/admin/elegir-subcategoria";
import { borrarSubcategoria, moverSubcategoria } from "./actions";
import type { CategoriaConRubros, RubroListado } from "./lista";

const botonSecundario = "tarjeta-hundida h-11 rounded-lg px-4 text-base font-medium";

function plural(n: number, palabra: string) {
  return `${n} ${palabra}${n === 1 ? "" : "s"}`;
}

/**
 * Pasar una subcategoría a otra categoría. Las categorías van como fichas y
 * no en un desplegable: son pocas, y así se ven todas de una.
 */
export function DialogoMover({
  rubro,
  desde,
  categorias,
  cerrar,
}: {
  rubro: RubroListado | null;
  desde: string;
  categorias: CategoriaConRubros[];
  cerrar: () => void;
}) {
  const [elegida, setElegida] = useState("");
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();
  const otras = categorias.filter((c) => c.id !== desde);
  const cuantos = rubro ? rubro.productos + rubro.inactivos : 0;

  function salir() {
    setElegida("");
    setError(undefined);
    cerrar();
  }

  return (
    <Dialog open={rubro !== null} onOpenChange={(v) => !v && salir()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Pasar «{rubro?.name}» a otra categoría</DialogTitle>
          {cuantos > 0 && (
            <DialogDescription className="text-base">Se lleva sus {plural(cuantos, "producto")}.</DialogDescription>
          )}
        </DialogHeader>

        <div role="radiogroup" aria-label="Categoría" className="grid max-h-[50vh] gap-2 overflow-y-auto p-0.5 sm:grid-cols-2">
          {otras.map((c) => (
            <label
              key={c.id}
              className="ficha-opcion flex min-h-12 cursor-pointer items-center gap-3 rounded-xl px-4 text-base font-medium"
            >
              <input
                type="radio"
                name="categoria-destino"
                value={c.id}
                checked={elegida === c.id}
                onChange={() => {
                  setElegida(c.id);
                  setError(undefined);
                }}
                className="sr-only"
              />
              <span className="min-w-0 flex-1">{c.name}</span>
              {elegida === c.id && <Check className="h-4 w-4 shrink-0" aria-hidden="true" />}
            </label>
          ))}
        </div>

        {error && (
          <p role="alert" className="text-base text-saldo-debe">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" onClick={salir} className={botonSecundario}>
            Volver
          </button>
          <button
            type="button"
            disabled={!elegida || enCurso}
            onClick={() =>
              rubro &&
              empezar(async () => {
                const r = await moverSubcategoria(rubro.id, elegida);
                if (r.error) {
                  setError(r.error);
                  return;
                }
                startTransition(() => salir());
                toast.success(r.ok);
              })
            }
            className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium disabled:opacity-50"
          >
            {enCurso && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
            Pasar
          </button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Borrar una subcategoría. Vacía, se confirma y listo. Con productos hay que
 * elegir a cuál pasan —de esta categoría o de otra, o una nueva— porque Go no
 * deja borrarla con productos adentro: quedarían sueltos y desaparecerían de
 * los filtros del sitio.
 */
export function DialogoBorrar({
  rubro,
  desde,
  categorias,
  cerrar,
}: {
  rubro: RubroListado | null;
  desde: string;
  categorias: CategoriaConRubros[];
  cerrar: () => void;
}) {
  const todas: SubcategoriaElegible[] = categorias.flatMap((c) =>
    c.rubros.map((r) => ({ id: r.id, categoryId: c.id, name: r.name, active: r.active })),
  );
  const [categoria, setCategoria] = useState<string | null>(null);
  const [destino, setDestino] = useState<string | null>(null);
  const [error, setError] = useState<string>();
  const [enCurso, empezar] = useTransition();
  const cuantos = rubro ? rubro.productos + rubro.inactivos : 0;

  // Por omisión, la primera otra de la misma categoría: lo más común es
  // juntar dos que eran la misma escrita distinto.
  const cat = categoria ?? desde;
  const candidatas = todas.filter((s) => s.id !== rubro?.id);
  const sugerida = candidatas.find((s) => s.categoryId === cat)?.id ?? "";
  const elegido = destino ?? sugerida;
  const destinoValido = candidatas.some((s) => s.id === elegido && s.categoryId === cat);

  function salir() {
    setCategoria(null);
    setDestino(null);
    setError(undefined);
    cerrar();
  }

  function borrar() {
    if (!rubro) return;
    empezar(async () => {
      const r = await borrarSubcategoria(rubro.id, cuantos > 0 ? elegido : undefined);
      if (r.error) {
        setError(r.error);
        return;
      }
      startTransition(() => salir());
      toast.success(r.ok);
    });
  }

  return (
    <Dialog open={rubro !== null} onOpenChange={(v) => !v && salir()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>¿Borrar «{rubro?.name}»?</DialogTitle>
          <DialogDescription className="text-base">
            {cuantos > 0
              ? `Tiene ${plural(cuantos, "producto")}. Elegí a qué subcategoría pasan.`
              : "No tiene productos."}
          </DialogDescription>
        </DialogHeader>

        {cuantos > 0 && (
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <span id="borrar-categoria" className="block text-sm font-medium text-texto-2">
                Categoría
              </span>
              <Select
                value={cat}
                onValueChange={(v) => {
                  if (!v) return;
                  setCategoria(v);
                  setDestino(null);
                  setError(undefined);
                }}
                items={Object.fromEntries(categorias.map((c) => [c.id, c.name]))}
              >
                <SelectTrigger aria-labelledby="borrar-categoria" className="h-11 w-full text-base">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {categorias.map((c) => (
                    <SelectItem key={c.id} value={c.id} className="py-2 text-base">
                      {c.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <label htmlFor="borrar-destino" className="block text-sm font-medium text-texto-2">
                Pasan a
              </label>
              <ElegirSubcategoria
                id="borrar-destino"
                name={null}
                categoriaId={cat}
                subcategorias={candidatas}
                valor={elegido}
                alCambiar={(v) => {
                  setDestino(v);
                  setError(undefined);
                }}
                permitirVacia={false}
                vacia="Elegí una"
              />
            </div>
          </div>
        )}

        {error && (
          <p role="alert" className="text-base text-saldo-debe">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" onClick={salir} className={botonSecundario}>
            Volver
          </button>
          <button
            type="button"
            disabled={enCurso || (cuantos > 0 && !destinoValido)}
            onClick={borrar}
            className="inline-flex h-11 items-center gap-2 rounded-lg bg-destructive px-4 text-base font-medium text-white transition-opacity hover:opacity-90 disabled:opacity-50"
          >
            {enCurso && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
            {cuantos > 0 ? "Pasar y borrar" : "Borrar"}
          </button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
