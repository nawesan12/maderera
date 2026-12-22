"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { Loader2, ShieldCheck } from "lucide-react";
import { pedirBorrarMisDatos } from "../actions";

const fecha = new Intl.DateTimeFormat("es-AR", { day: "numeric", month: "long", timeZone: "America/Argentina/Buenos_Aires" });

/**
 * «Borrar mis datos» (Ley 25.326; casos del portal y el reparto, 9): dos
 * toques, para no pedirlo sin querer. Pedido, dice desde cuándo. Lo hace un
 * administrador desde la ficha, porque las facturas se guardan por ley y con
 * deuda o un pedido en curso todavía hace falta saber a quién.
 */
export function BorrarMisDatos({ pedidoAt }: { pedidoAt: string | null }) {
  const [confirmando, setConfirmando] = useState(false);
  const [pendiente, startTransition] = useTransition();

  return (
    <section className="flex items-start gap-3 rounded-xl border px-4 py-4">
      <ShieldCheck className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
      <div className="min-w-0 flex-1">
        <p className="font-medium">Borrar mis datos</p>
        {pedidoAt ? (
          <p className="mt-0.5 text-sm text-muted-foreground" data-borrar-pedido>
            Lo pediste el {fecha.format(new Date(pedidoAt))}. Los borramos en cinco días hábiles.
          </p>
        ) : (
          <>
            <p className="mt-0.5 text-sm text-muted-foreground">Las facturas se guardan porque lo pide la ley.</p>
            <button
              type="button"
              disabled={pendiente}
              onClick={() => {
                if (!confirmando) {
                  setConfirmando(true);
                  return;
                }
                startTransition(async () => {
                  const r = await pedirBorrarMisDatos();
                  if (r.error) toast.error(r.error);
                  else toast.success(r.ok);
                  setConfirmando(false);
                });
              }}
              className={`mt-3 inline-flex h-11 items-center gap-2 rounded-lg border px-4 font-medium transition-colors disabled:opacity-60 ${
                confirmando ? "border-brand-red text-brand-red hover:bg-brand-red/5" : "border-linea hover:bg-sitio-alt"
              }`}
            >
              {pendiente && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
              {confirmando ? "Sí, pedir que los borren" : "Pedir que borren mis datos"}
            </button>
          </>
        )}
      </div>
    </section>
  );
}
