"use client";

import { useId, useState, useTransition } from "react";
import { toast } from "sonner";
import { Loader2, Send } from "lucide-react";
import { reenviarCorreo } from "./actions";

/**
 * «Reenviar» manda el mismo correo a la misma dirección; «A otra dirección»
 * deja corregirla antes (la del cliente estaba mal escrita).
 */
export function Reenviar({ id, para }: { id: string; para: string }) {
  const [otra, setOtra] = useState(false);
  const [direccion, setDireccion] = useState(para);
  const [mandando, empezar] = useTransition();
  const campo = useId();

  function mandar(a: string) {
    empezar(async () => {
      const r = await reenviarCorreo(id, a);
      if (r.ok) {
        toast.success(r.ok);
        setOtra(false);
      } else toast.error(r.error ?? "No se pudo reenviar. Probá de nuevo en un momento.");
    });
  }

  if (otra) {
    return (
      <form
        className="flex w-full flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          mandar(direccion);
        }}
      >
        <label htmlFor={campo} className="min-w-0 flex-1 basis-56 text-base font-medium">
          Mandarlo a
          <input
            id={campo}
            type="email"
            required
            value={direccion}
            onChange={(e) => setDireccion(e.target.value)}
            className="mt-1 h-11 w-full rounded-[10px] bg-hundida px-3 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion"
          />
        </label>
        <button
          type="submit"
          disabled={mandando}
          className="boton-accion inline-flex h-11 items-center gap-2 rounded-[10px] px-4 text-base font-semibold disabled:opacity-60"
        >
          {mandando ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Send className="h-4 w-4" aria-hidden="true" />}
          Reenviar
        </button>
        <button
          type="button"
          onClick={() => setOtra(false)}
          className="inline-flex h-11 items-center rounded-[10px] px-3 text-base font-medium text-muted-foreground hover:text-foreground"
        >
          Cancelar
        </button>
      </form>
    );
  }
  return (
    <div className="flex flex-wrap gap-2">
      <button
        type="button"
        disabled={mandando}
        onClick={() => mandar("")}
        className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea px-4 text-base font-semibold transition-colors hover:bg-muted disabled:opacity-60"
      >
        {mandando ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Send className="h-4 w-4" aria-hidden="true" />}
        Reenviar
      </button>
      <button
        type="button"
        onClick={() => setOtra(true)}
        className="inline-flex h-11 items-center rounded-[10px] px-3 text-base font-medium text-muted-foreground hover:text-foreground"
      >
        A otra dirección
      </button>
    </div>
  );
}
