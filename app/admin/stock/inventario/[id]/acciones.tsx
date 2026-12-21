"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Loader2, Plus } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { anularInventario, cerrarInventario, sumarSector } from "../actions";

/** Sumar un sector que faltó al abrir. */
export function SumarSector({ id }: { id: string }) {
  const router = useRouter();
  const [nombre, setNombre] = useState("");
  const [pendiente, empezar] = useTransition();
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        empezar(async () => {
          const r = await sumarSector(id, nombre);
          if (r.error) toast.error(r.error);
          else {
            setNombre("");
            router.refresh();
          }
        });
      }}
      className="mt-3 flex gap-2"
    >
      <input
        value={nombre}
        onChange={(e) => setNombre(e.target.value)}
        maxLength={60}
        aria-label="Otro sector"
        placeholder="Otro sector"
        className="h-11 min-w-0 flex-1 rounded-lg border bg-background px-3 text-base"
      />
      <button
        type="submit"
        disabled={pendiente || !nombre.trim()}
        className="inline-flex h-11 items-center gap-1.5 rounded-lg border px-4 text-base font-medium hover:bg-muted disabled:opacity-50"
      >
        {pendiente ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Plus className="h-4 w-4" aria-hidden="true" />}
        Sumar sector
      </button>
    </form>
  );
}

/** Ajustar el stock con lo contado (o anular el inventario). */
export function CerrarInventario({
  id,
  numero,
  diferencias,
  contadas,
  faltanSectores,
}: {
  id: string;
  numero: string;
  diferencias: number;
  contadas: number;
  faltanSectores: number;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState<"cerrar" | "anular" | null>(null);
  const [pendiente, empezar] = useTransition();
  const texto = diferencias === 0 ? "Cerrar sin cambios" : `Ajustar ${diferencias === 1 ? "1 medida" : `${diferencias} medidas`}`;

  function hacer(que: "cerrar" | "anular") {
    empezar(async () => {
      const r = que === "cerrar" ? await cerrarInventario(id) : await anularInventario(id);
      if (r.error) toast.error(r.error);
      else toast.success(r.ok ?? "Listo.");
      setAbierto(null);
      router.refresh();
    });
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      <button
        type="button"
        disabled={contadas === 0}
        onClick={() => setAbierto("cerrar")}
        className="boton-accion inline-flex h-12 flex-auto items-center justify-center gap-2 rounded-lg px-5 text-base font-semibold disabled:opacity-50 sm:flex-none"
      >
        {texto}
      </button>
      <button
        type="button"
        onClick={() => setAbierto("anular")}
        className="inline-flex h-12 items-center justify-center rounded-lg px-4 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
      >
        Anular
      </button>
      <Confirmar
        abierto={abierto === "cerrar"}
        alCerrar={() => setAbierto(null)}
        titulo={`${texto} y cerrar ${numero}`}
        detalle={
          faltanSectores > 0
            ? `Quedan ${faltanSectores === 1 ? "1 sector" : `${faltanSectores} sectores`} sin marcar como terminados. Lo que no se contó queda como está.`
            : "Lo que no se contó queda como está."
        }
        confirmar={texto}
        cancelar="Volver"
        pendiente={pendiente}
        alConfirmar={() => hacer("cerrar")}
      />
      <Confirmar
        abierto={abierto === "anular"}
        alCerrar={() => setAbierto(null)}
        titulo={`Anular ${numero}`}
        detalle="Se descarta lo contado y el stock queda como está."
        confirmar="Anular"
        peligro
        pendiente={pendiente}
        alConfirmar={() => hacer("anular")}
      />
    </div>
  );
}
