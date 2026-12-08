"use client";

import { useState, useTransition } from "react";
import { Pencil } from "lucide-react";
import { toast } from "sonner";
import { cn } from "@/lib/utils";
import type { Resultado } from "./actions";

/**
 * Un nombre que se cambia donde está: se toca, se escribe y Enter (o salir
 * del campo) lo guarda; Escape lo deja como estaba.
 *
 * Mientras contesta el servidor ya se ve el nombre nuevo, y vuelve al de
 * antes si falla: esperar el ida y vuelta para ver lo que uno acaba de
 * escribir se siente roto.
 */
export function NombreEditable({
  nombre,
  guardar,
  etiqueta,
  className,
  editando,
  setEditando,
}: {
  nombre: string;
  guardar: (nuevo: string) => Promise<Resultado>;
  /** «Nombre de Fenólicos»: para los lectores de pantalla. */
  etiqueta: string;
  className?: string;
  /** Lo puede abrir el menú de la fila («Cambiar nombre»). */
  editando: boolean;
  setEditando: (v: boolean) => void;
}) {
  const [optimista, setOptimista] = useState<{ de: string; a: string } | null>(null);
  const [, empezar] = useTransition();
  // El nombre nuevo vale mientras el servidor siga mandando el viejo.
  const visible = optimista && optimista.de === nombre ? optimista.a : nombre;

  function terminar(valor: string) {
    setEditando(false);
    const limpio = valor.trim();
    if (!limpio || limpio === visible) return;
    setOptimista({ de: nombre, a: limpio });
    empezar(async () => {
      const r = await guardar(limpio);
      if (r.error) {
        setOptimista(null);
        toast.error(r.error);
      }
    });
  }

  if (editando) {
    return (
      <input
        defaultValue={visible}
        aria-label={etiqueta}
        autoFocus
        maxLength={80}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={(e) => terminar(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            terminar(e.currentTarget.value);
          } else if (e.key === "Escape") {
            e.preventDefault();
            setEditando(false);
          }
        }}
        className={cn(
          "h-10 w-full min-w-0 rounded-lg border bg-card px-2.5 outline-none focus:border-accion/60 focus:ring-3 focus:ring-accion/20",
          className,
        )}
      />
    );
  }

  return (
    <button
      type="button"
      onClick={() => setEditando(true)}
      aria-label={`${visible}. Cambiar el nombre`}
      className={cn(
        "group/nombre inline-flex min-h-10 max-w-full items-center gap-2 rounded-lg text-left decoration-linea underline-offset-4 hover:underline",
        className,
      )}
    >
      <span className="min-w-0 break-words">{visible}</span>
      <Pencil
        className="h-4 w-4 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/nombre:opacity-100 group-focus-visible/nombre:opacity-100"
        aria-hidden="true"
      />
    </button>
  );
}
