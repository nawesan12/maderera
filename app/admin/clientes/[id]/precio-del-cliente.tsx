"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Loader2, Tag } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { cambiarPrecioDelCliente } from "./precio-actions";

type Opcion = { id: string; nombre: string };

/**
 * «A este cliente grande le hago un precio especial» (casos de la dueña, 12).
 *
 * El renglón «Precio» de la ficha y, para el admin, «Cambiar»: la lista
 * general, una de las listas o un porcentaje propio sobre la general. El
 * descuento puntual en una venta sigue en el mostrador y el presupuesto, con
 * el tope del rol.
 */
export function PrecioDelCliente({
  customerId,
  nombre,
  actual,
  listaId,
  porcentaje,
  listas,
  editable,
}: {
  customerId: string;
  nombre: string;
  /** Cómo se lee hoy: «General», «Lista profesional», «10 % menos que la general». */
  actual: string;
  /** La lista elegida, si es una de las listas (no la general ni la propia). */
  listaId: string | null;
  /** El descuento propio, si lo tiene. */
  porcentaje: number | null;
  listas: Opcion[];
  editable: boolean;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const inicial = porcentaje != null ? "propio" : (listaId ?? "general");
  const [eleccion, setEleccion] = useState(inicial);
  const [pct, setPct] = useState(porcentaje != null ? String(porcentaje).replace(".", ",") : "");
  const [error, setError] = useState<string | null>(null);
  const [aviso, setAviso] = useState<string | null>(null);
  const [trabajando, empezar] = useTransition();

  const numero = Number(pct.trim().replace(",", "."));
  const pctValido = Number.isFinite(numero) && numero > 0 && numero <= 50;

  function guardar() {
    setError(null);
    empezar(async () => {
      const r = await cambiarPrecioDelCliente(
        customerId,
        eleccion === "propio" ? { porcentaje: numero } : { lista: eleccion === "general" ? null : eleccion },
      );
      if (r.error) {
        setError(r.error);
        return;
      }
      setAviso(r.ok ?? null);
      setAbierto(false);
      router.refresh();
    });
  }

  const opciones: Opcion[] = [{ id: "general", nombre: "Lista general" }, ...listas];

  return (
    // Un solo grupo dt/dd: dentro de un <dl> no puede ir otro <div> en el
    // medio, y el lector perdía el par «Precio: Lista general».
    <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
      <dt className="shrink-0 text-muted-foreground">Precio</dt>
      <dd className="text-right">
        {actual}
        {editable && (
          <button
            type="button"
            onClick={() => {
              setAbierto(true);
              setAviso(null);
              setEleccion(inicial);
            }}
            className="ml-2 inline-flex min-h-11 items-center gap-1 rounded-lg px-2 text-base font-medium text-acento-texto underline-offset-4 hover:underline"
          >
            <Tag className="h-4 w-4" aria-hidden="true" />
            Cambiar
          </button>
        )}
      </dd>
      {aviso && (
        <dd role="status" className="basis-full text-right text-sm text-saldo-favor">
          {aviso}
        </dd>
      )}

      <Dialog open={abierto} onOpenChange={(v) => !trabajando && setAbierto(v)}>
        <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-md" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle className="text-xl font-bold tracking-tight">Precio de {nombre}</DialogTitle>
          </DialogHeader>
          <div role="group" aria-label="Precio" className="space-y-2">
            {opciones.map((o) => (
              <button
                key={o.id}
                type="button"
                role="radio"
                aria-checked={eleccion === o.id}
                onClick={() => setEleccion(o.id)}
                className={`flex min-h-12 w-full items-center rounded-xl border px-4 text-left text-base font-medium transition-colors ${
                  eleccion === o.id ? "border-accion bg-accion/10" : "border-linea hover:bg-hundida"
                }`}
              >
                {o.nombre}
              </button>
            ))}
            {/* El porcentaje propio no es un radio con un campo adentro (un
                control dentro de otro: el lector no anuncia el campo, axe
                «nested-interactive»). Es el campo solo, y tocarlo o escribir
                en él elige esta opción; la caja se marca igual que un radio. */}
            <div
              onClick={() => setEleccion("propio")}
              className={`flex min-h-12 w-full cursor-pointer flex-wrap items-center gap-x-2 gap-y-1 rounded-xl border px-4 py-2 text-base font-medium transition-colors ${
                eleccion === "propio" ? "border-accion bg-accion/10" : "border-linea hover:bg-hundida"
              }`}
            >
              <input
                aria-label="Precio propio: porcentaje menos que la general"
                inputMode="decimal"
                value={pct}
                onFocus={() => setEleccion("propio")}
                onChange={(e) => setPct(e.target.value)}
                placeholder="10"
                className="tabular h-11 w-20 rounded-lg border border-linea bg-background px-2 text-right text-base"
              />
              % menos que la general
            </div>
          </div>
          {eleccion !== "general" && (
            <p className="text-base text-texto-2">Con precio especial paga de contado: efectivo, débito o transferencia.</p>
          )}
          {error && <p role="alert" className="estado-problema text-base font-semibold">{error}</p>}
          <div className="grid grid-cols-2 gap-2 pt-1">
            <button
              type="button"
              onClick={() => setAbierto(false)}
              className="h-12 rounded-xl border text-base font-medium hover:bg-hundida"
            >
              Cancelar
            </button>
            <button
              type="button"
              disabled={trabajando || (eleccion === "propio" && !pctValido) || eleccion === inicial && (eleccion !== "propio" || numero === porcentaje)}
              onClick={guardar}
              className="boton-accion inline-flex h-12 items-center justify-center gap-2 rounded-xl text-base font-semibold disabled:opacity-40"
            >
              {trabajando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
              Guardar
            </button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
