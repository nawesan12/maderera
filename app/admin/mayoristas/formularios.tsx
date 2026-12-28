"use client";

import { useActionState, useId, useState, useTransition } from "react";
import { toast } from "sonner";
import { Loader2, Mail } from "lucide-react";
import {
  crearListaMayorista,
  guardarListaMayorista,
  mandarMoldavaPorCorreo,
  type EstadoMayorista,
} from "./actions";

const inicial: EstadoMayorista = {};

const campo =
  "tabular mt-1 h-11 w-full rounded-[10px] bg-hundida px-3 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion";

/**
 * Alta o cambio de una lista mayorista: el nombre, cuánto sobre la general
 * (−20 es un 20 % menos) y el pedido mínimo.
 */
export function FormularioLista({
  lista,
  alGuardar,
}: {
  lista?: { id: string; nombre: string; porcentaje?: number | null; pedidoMinimo: number };
  alGuardar?: () => void;
}) {
  const [estado, accion, guardando] = useActionState(async (previo: EstadoMayorista, datos: FormData) => {
    const r = await (lista ? guardarListaMayorista : crearListaMayorista)(previo, datos);
    if (r.ok) {
      toast.success(r.ok);
      alGuardar?.();
    }
    return r;
  }, inicial);
  const id = useId();
  return (
    <form action={accion} className="grid gap-3 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end">
      {lista && <input type="hidden" name="id" value={lista.id} />}
      <label htmlFor={`${id}-n`} className="block text-base font-medium">
        Nombre
        <input id={`${id}-n`} name="nombre" required maxLength={60} defaultValue={lista?.nombre} className={campo} />
      </label>
      <label htmlFor={`${id}-p`} className="block text-base font-medium">
        % sobre la general
        <input
          id={`${id}-p`}
          name="porcentaje"
          inputMode="decimal"
          defaultValue={lista?.porcentaje == null ? "" : String(lista.porcentaje)}
          className={`${campo} text-right`}
        />
      </label>
      <label htmlFor={`${id}-m`} className="block text-base font-medium">
        Pedido mínimo $
        <input
          id={`${id}-m`}
          name="pedidoMinimo"
          inputMode="decimal"
          defaultValue={lista ? String(lista.pedidoMinimo) : ""}
          className={`${campo} text-right`}
        />
      </label>
      <button
        type="submit"
        disabled={guardando}
        className="boton-accion inline-flex h-11 items-center justify-center gap-2 rounded-[10px] px-5 text-base font-semibold disabled:opacity-60"
      >
        {guardando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
        {lista ? "Guardar" : "Crear la lista"}
      </button>
      {estado.error && (
        <p role="alert" className="text-base text-destructive sm:col-span-4">
          {estado.error}
        </p>
      )}
    </form>
  );
}

/** «Cambiar» abre el formulario de la lista en su lugar. */
export function CambiarLista(props: { lista: { id: string; nombre: string; porcentaje?: number | null; pedidoMinimo: number } }) {
  const [abierto, setAbierto] = useState(false);
  if (!abierto) {
    return (
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 items-center rounded-[10px] px-4 text-base font-medium text-texto-2 transition-colors hover:bg-hundida hover:text-foreground"
      >
        Cambiar mínimo o porcentaje
      </button>
    );
  }
  return (
    <div className="w-full rounded-[12px] bg-hundida/60 p-4">
      <FormularioLista lista={props.lista} alGuardar={() => setAbierto(false)} />
    </div>
  );
}

/** Le manda la lista de Moldava con sus precios al correo de la ficha. */
export function MandarPorCorreo({ clienteId, email }: { clienteId: string; email?: string | null }) {
  const [mandando, empezar] = useTransition();
  return (
    <button
      type="button"
      disabled={mandando || !email}
      title={email ? `A ${email}` : "Sin correo en la ficha"}
      onClick={() =>
        empezar(async () => {
          const r = await mandarMoldavaPorCorreo(clienteId);
          if (r.ok) toast.success(r.ok);
          else toast.error(r.error ?? "No se pudo mandar. Probá de nuevo en un momento.");
        })
      }
      className="inline-flex h-11 items-center gap-1.5 rounded-[10px] border border-linea px-3.5 text-base font-medium transition-colors hover:bg-muted disabled:opacity-50"
    >
      {mandando ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <Mail className="h-4 w-4" aria-hidden="true" />}
      {email ? "Mandar por correo" : "Sin correo"}
    </button>
  );
}
