"use client";

import { useActionState, useState } from "react";
import { Loader2, Plus, X } from "lucide-react";
import { abrirInventario, type EstadoInventario } from "./actions";

const SUGERIDOS = ["Placas", "Tirantería", "Ferretería", "Depósito"];

/** Abrir un inventario: la sucursal y sus sectores (casos, 57). */
export function AbrirInventario({ sucursales }: { sucursales: { id: string; nombre: string }[] }) {
  const [estado, accion, pendiente] = useActionState(abrirInventario, {} as EstadoInventario);
  const [sucursal, setSucursal] = useState(sucursales[0]?.id ?? "");
  const [sectores, setSectores] = useState<string[]>(SUGERIDOS);
  const [nuevo, setNuevo] = useState("");

  function sumar() {
    const n = nuevo.trim();
    if (n && !sectores.some((s) => s.toLowerCase() === n.toLowerCase())) setSectores([...sectores, n]);
    setNuevo("");
  }

  return (
    <form action={accion} className="tarjeta space-y-5 rounded-xl p-5">
      <h2 className="text-lg font-semibold">Abrir un inventario</h2>
      <input type="hidden" name="sectores" value={sectores.join("\n")} />

      {sucursales.length > 1 ? (
        <div className="space-y-2">
          <label htmlFor="inventario-sucursal" className="block text-base font-medium">
            Sucursal
          </label>
          <select
            id="inventario-sucursal"
            name="sucursalId"
            value={sucursal}
            onChange={(e) => setSucursal(e.target.value)}
            className="h-11 w-full rounded-lg border bg-background px-3 text-base"
          >
            {sucursales.map((s) => (
              <option key={s.id} value={s.id}>
                {s.nombre}
              </option>
            ))}
          </select>
        </div>
      ) : (
        <>
          <input type="hidden" name="sucursalId" value={sucursal} />
          <p className="text-base">{sucursales[0]?.nombre}</p>
        </>
      )}

      <fieldset className="space-y-2">
        <legend className="text-base font-medium">Sectores</legend>
        <ul className="flex flex-wrap gap-2">
          {sectores.map((s) => (
            <li key={s} className="inline-flex h-11 items-center gap-1 rounded-full bg-hundida pl-4 pr-1 text-base">
              {s}
              <button
                type="button"
                onClick={() => setSectores(sectores.filter((x) => x !== s))}
                aria-label={`Sacar ${s}`}
                className="inline-flex h-11 w-11 items-center justify-center rounded-full text-muted-foreground hover:text-foreground"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </button>
            </li>
          ))}
        </ul>
        <div className="flex gap-2">
          <input
            value={nuevo}
            onChange={(e) => setNuevo(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                sumar();
              }
            }}
            maxLength={60}
            aria-label="Otro sector"
            placeholder="Otro sector"
            className="h-11 min-w-0 flex-1 rounded-lg border bg-background px-3 text-base"
          />
          <button
            type="button"
            onClick={sumar}
            disabled={!nuevo.trim()}
            className="inline-flex h-11 items-center gap-1.5 rounded-lg border px-4 text-base font-medium hover:bg-muted disabled:opacity-50"
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            Sumar
          </button>
        </div>
      </fieldset>

      {estado.error && (
        <p role="alert" className="rounded-lg bg-destructive/10 px-3 py-2.5 text-base text-destructive">
          {estado.error}
        </p>
      )}

      <button
        type="submit"
        disabled={pendiente || sectores.length === 0 || !sucursal}
        className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-lg px-5 text-base font-semibold disabled:opacity-50 sm:w-auto"
      >
        {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
        Abrir el inventario
      </button>
    </form>
  );
}
