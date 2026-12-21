"use client";

import { useActionState, useState } from "react";
import { AlertCircle, Loader2, RefreshCcw } from "lucide-react";
import { rehacerComoA, type EstadoFactura } from "../actions";

const inicial: EstadoFactura = {};

/**
 * «Me hiciste B y necesitaba A» (casos de la tercera tanda, 41).
 *
 * La B autorizada no se toca: Go la anula con su nota de crédito y emite la A
 * por lo mismo, enlazadas, y pide los dos CAE. La pantalla pide solo lo que
 * cambia: el CUIT, la condición y la razón social.
 */
export function RehacerComoA({ id, nombre, cuit }: { id: string; nombre: string; cuit: string | null }) {
  const [abierto, setAbierto] = useState(false);
  const [estado, accion, pendiente] = useActionState(rehacerComoA, inicial);
  /* Controlados: el formulario de una acción se vacía al volver, y un CUIT
     mal tipeado borraba también la razón social. */
  const [datos, setDatos] = useState({
    cuit: cuit && cuit.replace(/\D/g, "").length === 11 ? cuit : "",
    condicionIva: "responsable_inscripto",
    nombre: /^consumidor final$/i.test(nombre.trim()) ? "" : nombre,
    domicilio: "",
  });
  const campo = (k: keyof typeof datos) => ({
    name: k,
    value: datos[k],
    onChange: (e: { target: { value: string } }) => setDatos((d) => ({ ...d, [k]: e.target.value })),
  });

  if (!abierto) {
    return (
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="mt-3 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg border px-3 text-base font-medium transition-colors hover:bg-muted"
      >
        <RefreshCcw className="h-5 w-5" />
        Rehacer como A
      </button>
    );
  }

  return (
    <form action={accion} className="mt-3 space-y-3 rounded-xl border bg-background p-4">
      <input type="hidden" name="id" value={id} />
      <p className="text-base text-muted-foreground">Sale una nota de crédito de esta B y la A nueva.</p>
      <label className="block text-base font-medium">
        CUIT
        <input
          {...campo("cuit")}
          required
          autoFocus
          inputMode="numeric"
          maxLength={20}
          className="tabular mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        />
      </label>
      <label className="block text-base font-medium">
        Condición frente al IVA
        <select
          {...campo("condicionIva")}
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        >
          <option value="responsable_inscripto">Responsable inscripto</option>
          <option value="monotributista">Monotributista</option>
        </select>
      </label>
      <label className="block text-base font-medium">
        Razón social
        <input
          {...campo("nombre")}
          required
          maxLength={160}
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        />
      </label>
      <label className="block text-base font-medium">
        Domicilio
        <input {...campo("domicilio")} maxLength={200} className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base" />
      </label>
      {estado.error && (
        <p
          role="alert"
          className="estado-problema flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base text-[var(--estado-tinta)]"
        >
          <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" />
          {estado.error}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          disabled={pendiente}
          className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-accion px-4 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {pendiente && <Loader2 className="h-5 w-5 animate-spin" />}
          Hacer la nota y la A
        </button>
        <button
          type="button"
          onClick={() => setAbierto(false)}
          className="inline-flex min-h-11 items-center rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
        >
          Cancelar
        </button>
      </div>
    </form>
  );
}
