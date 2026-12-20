"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Loader2, UserX } from "lucide-react";
import { toast } from "sonner";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { anonimizarCliente } from "../actions";

const PALABRA = "BORRAR";

/**
 * «Un cliente pide que borremos sus datos» (Ley 25.326; casos de la dueña,
 * 20). Solo administración. No tiene vuelta: se confirma escribiendo BORRAR,
 * no con un toque. Lo que queda y lo que se va lo dice el diálogo en dos
 * renglones; el detalle está en backend/internal/clientes/anonimizar.go.
 */
export function BorrarDatosPersonales({ customerId, nombre }: { customerId: string; nombre: string }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [texto, setTexto] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pendiente, empezar] = useTransition();
  const listo = texto.trim().toUpperCase() === PALABRA;

  return (
    <>
      <button
        type="button"
        onClick={() => {
          setTexto("");
          setError(null);
          setAbierto(true);
        }}
        className="inline-flex h-11 items-center gap-2 rounded-lg border px-4 text-base font-medium text-destructive transition-colors hover:bg-destructive/10"
      >
        <UserX className="h-5 w-5" aria-hidden="true" />
        Borrar sus datos personales
      </button>
      <Dialog open={abierto} onOpenChange={(v) => !pendiente && setAbierto(v)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Borrar los datos de {nombre}</DialogTitle>
            <DialogDescription className="text-base">
              Se borran su nombre, CUIT, teléfono, correo, direcciones, conversaciones de WhatsApp y su cuenta web. Las
              facturas, recibos y remitos quedan, como pide la ley. No se puede deshacer.
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!listo) return;
              empezar(async () => {
                const r = await anonimizarCliente(customerId, texto);
                if (r.error) {
                  setError(r.error);
                  return;
                }
                setAbierto(false);
                toast.success(r.ok ?? "Listo.");
                router.refresh();
              });
            }}
            className="space-y-3"
          >
            <label htmlFor="confirmar-borrado" className="block text-base font-medium">
              Escribí {PALABRA} para confirmar
            </label>
            <input
              id="confirmar-borrado"
              value={texto}
              onChange={(e) => {
                setTexto(e.target.value);
                setError(null);
              }}
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              className="h-11 w-full rounded-lg border bg-background px-3 text-base uppercase tracking-wide"
            />
            {error && (
              <p role="alert" className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base font-medium text-[var(--estado-tinta)]">
                {error}
              </p>
            )}
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button
                type="button"
                onClick={() => setAbierto(false)}
                disabled={pendiente}
                className="inline-flex h-11 items-center justify-center rounded-lg border px-4 text-base font-medium hover:bg-muted"
              >
                Mejor no
              </button>
              <button
                type="submit"
                disabled={!listo || pendiente}
                className="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-destructive px-4 text-base font-semibold text-white disabled:opacity-50"
              >
                {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
                Borrar sus datos
              </button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
