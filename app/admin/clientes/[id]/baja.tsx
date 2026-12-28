"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Loader2, UserMinus, UserCheck } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { darDeBajaAlCliente } from "../actions";

const MOTIVOS = [
  { valor: "cerro", texto: "Cerró" },
  { valor: "fallecio", texto: "Falleció" },
  { valor: "no-compra", texto: "No compra más" },
] as const;

/**
 * «Un cliente cerró» o «falleció» (casos, quinta tanda, 89). Se da de baja
 * sin borrar nada: sus compras, facturas y su cuenta quedan, y si debe sigue
 * en Por cobrar. Deja de ofrecerse en Al día, las campañas y «Dejaron de
 * comprar», y no se le vende a cuenta. Tiene vuelta: «Volver a activar».
 */
export function DarDeBaja({ customerId, nombre }: { customerId: string; nombre: string }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pendiente, empezar] = useTransition();

  function elegir(motivo: (typeof MOTIVOS)[number]["valor"]) {
    setError(null);
    empezar(async () => {
      const r = await darDeBajaAlCliente(customerId, true, motivo);
      if (r.error) {
        setError(r.error);
        return;
      }
      setAbierto(false);
      toast.success(r.ok ?? "Listo.");
      router.refresh();
    });
  }

  return (
    <>
      <button
        type="button"
        onClick={() => {
          setError(null);
          setAbierto(true);
        }}
        className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
      >
        <UserMinus className="h-5 w-5" aria-hidden="true" />
        Dar de baja
      </button>
      <Dialog open={abierto} onOpenChange={(v) => !pendiente && setAbierto(v)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>¿Dar de baja a {nombre}?</DialogTitle>
            <DialogDescription className="text-base">
              Sus compras, facturas y su cuenta quedan. No se le vende más a cuenta ni le llegan campañas.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            {MOTIVOS.map((m) => (
              <button
                key={m.valor}
                type="button"
                disabled={pendiente}
                onClick={() => elegir(m.valor)}
                className="inline-flex h-12 items-center justify-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-50"
              >
                {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
                {m.texto}
              </button>
            ))}
          </div>
          {error && (
            <p role="alert" className="rounded-lg bg-destructive/10 px-3 py-2.5 text-base text-destructive">
              {error}
            </p>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

/** La franja de la ficha dada de baja, con «Volver a activar» para el admin. */
export function AvisoDeBaja({
  customerId,
  fecha,
  motivo,
  puedeActivar,
}: {
  customerId: string;
  fecha: string;
  motivo: string | null;
  puedeActivar: boolean;
}) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const dia = new Date(fecha).toLocaleDateString("es-AR", { timeZone: "America/Argentina/Buenos_Aires" });
  return (
    <div className="tarjeta-hundida flex flex-wrap items-center gap-3 rounded-xl px-4 py-3 text-base" data-baja>
      <UserMinus className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
      <p className="min-w-0 flex-1">
        <span className="font-semibold">Dado de baja</span> el {dia}
        {motivo && ` · ${motivo}`}
      </p>
      {puedeActivar && (
        <button
          type="button"
          disabled={pendiente}
          onClick={() =>
            empezar(async () => {
              const r = await darDeBajaAlCliente(customerId, false);
              if (r.error) toast.error(r.error);
              else toast.success(r.ok ?? "Listo.");
              router.refresh();
            })
          }
          className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-50"
        >
          {pendiente ? <Loader2 className="h-5 w-5 animate-spin" /> : <UserCheck className="h-5 w-5" aria-hidden="true" />}
          Volver a activar
        </button>
      )}
    </div>
  );
}
