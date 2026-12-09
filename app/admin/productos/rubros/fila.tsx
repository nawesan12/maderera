"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  Ellipsis,
  Eye,
  EyeOff,
  FolderInput,
  GripVertical,
  Link2,
  Pencil,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { Switch } from "@/components/ui/switch";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { cn } from "@/lib/utils";
import { engancharSubcategoria, prenderSubcategoria, renombrarSubcategoria } from "./actions";
import { NombreEditable } from "./nombre-editable";
import type { RubroListado } from "./lista";

/**
 * Una subcategoría en la lista de su categoría: la manija para ordenarla, el
 * nombre (se toca y se cambia), cuántos productos tiene —con el enlace a
 * esos productos—, el interruptor del sitio y el menú con el resto.
 *
 * El interruptor está a la vista y no en el menú porque es lo que más se
 * toca: prender una que estaba esperando productos.
 */
export function FilaDeSubcategoria({
  ref,
  rubro,
  categoriaSlug,
  posicion,
  total,
  desplazamiento,
  arrastrando,
  hayArrastre,
  alTomar,
  alCorrer,
  alMover,
  alBorrar,
  descripcionManija,
}: {
    ref: React.Ref<HTMLLIElement>;
    rubro: RubroListado;
    categoriaSlug: string;
    posicion: number;
    total: number;
    /** El corrimiento mientras se arrastra otra (o esta). */
    desplazamiento: number;
    arrastrando: boolean;
    hayArrastre: boolean;
    alTomar: (e: React.PointerEvent<HTMLButtonElement>) => void;
    alCorrer: (paso: -1 | 1) => void;
    alMover: () => void;
    alBorrar: () => void;
    descripcionManija: string;
}) {
  const [editando, setEditando] = useState(false);
  const [activa, setActiva] = useState<{ de: boolean; a: boolean } | null>(null);
  const [, empezar] = useTransition();
  const encendida = activa && activa.de === rubro.active ? activa.a : rubro.active;
  const cuantos = rubro.productos + rubro.inactivos;

  function prender(v: boolean) {
    setActiva({ de: rubro.active, a: v });
    empezar(async () => {
      const r = await prenderSubcategoria(rubro.id, v);
      if (r.error) {
        setActiva(null);
        toast.error(r.error);
      } else toast.success(`${rubro.name}: ${v ? "se ve en el sitio" : "no se ve en el sitio"}.`);
    });
  }

  function enganchar() {
    empezar(async () => {
      const r = await engancharSubcategoria(rubro.id);
      if (r.error) toast.error(r.error);
      else if (r.ok) toast.success(r.ok);
    });
  }

  return (
    <li
      ref={ref}
      style={{ transform: desplazamiento ? `translateY(${desplazamiento}px)` : undefined }}
      className={cn(
        "relative flex items-center gap-1 bg-card py-1.5 pr-2 pl-1 sm:gap-2 sm:pr-3",
        arrastrando
          ? "z-10 rounded-xl shadow-[0_18px_36px_-18px_rgb(60_50_40_/_0.55)] ring-1 ring-accion/40"
          : hayArrastre && "transition-transform duration-150 ease-out",
      )}
    >
      <button
        type="button"
        onPointerDown={alTomar}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp" && posicion > 0) {
            e.preventDefault();
            alCorrer(-1);
          } else if (e.key === "ArrowDown" && posicion < total - 1) {
            e.preventDefault();
            alCorrer(1);
          }
        }}
        aria-label={`Ordenar ${rubro.name}, ${posicion + 1} de ${total}`}
        aria-describedby={descripcionManija}
        className={cn(
          "flex h-11 w-9 shrink-0 touch-none items-center justify-center rounded-lg text-muted-foreground/70 transition-colors hover:bg-hundida hover:text-foreground focus-visible:text-foreground",
          arrastrando ? "cursor-grabbing" : "cursor-grab",
        )}
      >
        <GripVertical className="h-5 w-5" aria-hidden="true" />
      </button>

      <div className="flex min-w-0 flex-1 flex-col gap-x-4 sm:flex-row sm:items-center">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <NombreEditable
            nombre={rubro.name}
            etiqueta={`Nombre de ${rubro.name}`}
            guardar={(n) => renombrarSubcategoria(rubro.id, n)}
            editando={editando}
            setEditando={setEditando}
            className={cn("text-base font-medium", !encendida && "text-muted-foreground")}
          />
          {!encendida && !editando && (
            <span className="shrink-0 rounded-full bg-chip px-2 py-0.5 text-[13px] font-medium text-texto-2">
              Apagada
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 max-sm:-mt-1 max-sm:pb-1">
          {cuantos > 0 ? (
            <Link
              href={`/admin/productos?cat=${categoriaSlug}&rubro=${rubro.id}`}
              className="group/ver inline-flex min-h-8 items-center gap-1 text-sm text-texto-2 transition-colors hover:text-foreground"
            >
              <span className="tabular font-semibold text-foreground">{cuantos}</span>
              {cuantos === 1 ? "producto" : "productos"}
              {rubro.inactivos > 0 && <span className="text-muted-foreground">· {rubro.inactivos} ocultos</span>}
              <ArrowRight
                className="h-3.5 w-3.5 transition-transform group-hover/ver:translate-x-0.5"
                aria-hidden="true"
              />
            </Link>
          ) : (
            <span className="text-sm text-muted-foreground">Sin productos</span>
          )}
          {rubro.sueltos > 0 && (
            <button
              type="button"
              onClick={enganchar}
              title={`${rubro.sueltos} productos dicen «${rubro.name}» y no la tienen asignada`}
              className="inline-flex h-8 items-center gap-1.5 rounded-full bg-brand-orange/12 px-2.5 sm:order-first text-sm font-medium text-brand-orange-dark transition-colors hover:bg-brand-orange/20 dark:text-acento-texto"
            >
              <Link2 className="h-3.5 w-3.5" aria-hidden="true" />
              Enganchar {rubro.sueltos}
            </button>
          )}
        </div>
      </div>

      <Switch
        checked={encendida}
        onCheckedChange={(v) => prender(v)}
        aria-label={`Mostrar ${rubro.name} en el sitio`}
        className="mx-1.5 shrink-0"
      />

      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={`Más acciones de ${rubro.name}`}
          className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-hundida hover:text-foreground data-popup-open:bg-hundida"
        >
          <Ellipsis className="h-5 w-5" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-60">
          <DropdownMenuItem className="h-11 text-base" onClick={() => setEditando(true)}>
            <Pencil aria-hidden="true" />
            Cambiar nombre
          </DropdownMenuItem>
          <DropdownMenuItem className="h-11 text-base" disabled={posicion === 0} onClick={() => alCorrer(-1)}>
            <ArrowUp aria-hidden="true" />
            Subir
          </DropdownMenuItem>
          <DropdownMenuItem className="h-11 text-base" disabled={posicion === total - 1} onClick={() => alCorrer(1)}>
            <ArrowDown aria-hidden="true" />
            Bajar
          </DropdownMenuItem>
          <DropdownMenuItem className="h-11 text-base" onClick={alMover}>
            <FolderInput aria-hidden="true" />
            Pasar a otra categoría
          </DropdownMenuItem>
          <DropdownMenuItem className="h-11 text-base" onClick={() => prender(!encendida)}>
            {encendida ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
            {encendida ? "Apagar en el sitio" : "Prender en el sitio"}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" className="h-11 text-base" onClick={alBorrar}>
            <Trash2 aria-hidden="true" />
            Borrar
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}
