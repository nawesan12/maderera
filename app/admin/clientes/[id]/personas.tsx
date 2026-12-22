"use client";

import { useState, useTransition } from "react";
import { Loader2, Users } from "lucide-react";
import { toast } from "sonner";
import type { Esquemas } from "@/lib/api/tipos";
import { fechaSolaCorta } from "@/lib/formato";
import { sacarAccesoDePersona } from "../actions";

type Persona = Esquemas["PersonaConAcceso"];

const PERMISOS: { clave: keyof Persona["permisos"]; texto: string }[] = [
  { clave: "precios", texto: "precios" },
  { clave: "pedidos", texto: "pedidos" },
  { clave: "cuenta", texto: "cuenta y facturas" },
  { clave: "pagar", texto: "pagar" },
];

/**
 * Las personas que el titular sumó a su cuenta web (casos del portal y el
 * reparto, 6), en la ficha del cliente. La dueña le saca el acceso a quien
 * ya no trabaja ahí cuando el titular no avisó: Go corta sus sesiones al
 * instante y lo anota en la bitácora del cliente.
 */
export function PersonasConAcceso({ customerId, titular, personas }: { customerId: string; titular: string; personas: Persona[] }) {
  return (
    <div className="mt-4 border-t pt-4">
      <h3 className="mb-2 flex items-center gap-2 text-base font-medium">
        <Users className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
        Personas con acceso
      </h3>
      <ul className="divide-y rounded-lg border">
        {personas.map((p) => (
          <Fila key={p.id} customerId={customerId} titular={titular} persona={p} />
        ))}
      </ul>
    </div>
  );
}

function Fila({ customerId, titular, persona: p }: { customerId: string; titular: string; persona: Persona }) {
  const [confirmando, setConfirmando] = useState(false);
  const [pendiente, empezar] = useTransition();
  const puede = PERMISOS.filter((x) => p.permisos[x.clave]).map((x) => x.texto);

  return (
    <li className="space-y-2 px-3 py-3">
      <div className="min-w-0">
        <p className="text-base font-medium [overflow-wrap:anywhere]">{p.nombre}</p>
        <p className="text-sm text-muted-foreground [overflow-wrap:anywhere]">{p.correo}</p>
        <p className="mt-0.5 text-sm text-muted-foreground">
          {puede.length ? `Ve ${puede.join(", ")}` : "Solo sigue los pedidos"}
          {" · "}
          {p.entroAt ? `entró el ${fechaSolaCorta.format(new Date(p.entroAt))}` : "todavía no aceptó la invitación"}
        </p>
      </div>
      {confirmando ? (
        <div className="flex flex-wrap items-center justify-end gap-2">
          <span className="mr-auto text-sm font-medium">
            ¿Le sacás el acceso a la cuenta de {titular}?
          </span>
          <button
            type="button"
            onClick={() => setConfirmando(false)}
            className="inline-flex h-11 items-center rounded-lg px-4 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted"
          >
            No
          </button>
          <button
            type="button"
            disabled={pendiente}
            onClick={() =>
              empezar(async () => {
                const r = await sacarAccesoDePersona(customerId, p.id);
                if (r.ok) toast.success(r.ok);
                else {
                  toast.error(r.error ?? "No se pudo sacar el acceso.");
                  setConfirmando(false);
                }
              })
            }
            className="inline-flex h-11 items-center gap-2 rounded-lg bg-destructive px-4 text-sm font-semibold text-white disabled:opacity-60"
          >
            {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
            Sacar acceso
          </button>
        </div>
      ) : (
        <div className="flex justify-end">
          <button
            type="button"
            onClick={() => setConfirmando(true)}
            className="inline-flex h-11 items-center rounded-lg px-3 text-sm font-medium text-destructive transition-colors hover:bg-destructive/10"
          >
            Sacar acceso
          </button>
        </div>
      )}
    </li>
  );
}
