"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Undo2 } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { volverCambioDePrecio } from "./actions";

/**
 * «Volver» en un renglón de Últimos cambios: el precio con un cero de más
 * vuelve al de antes en un toque (casos, 39). Solo aparece en el último
 * cambio de ese precio, mientras siga vigente.
 */
export function VolverCambio({
  id,
  producto,
  antes,
  ahora,
}: {
  id: string;
  producto: string;
  antes: string;
  ahora: string;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [pendiente, empezar] = useTransition();

  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-acento-texto transition-colors hover:bg-muted"
      >
        <Undo2 className="h-5 w-5" aria-hidden="true" />
        Volver a {antes}
      </button>
      <Confirmar
        abierto={abierto}
        alCerrar={() => setAbierto(false)}
        titulo={`¿Volver ${producto} a ${antes}?`}
        detalle={`Ahora está a ${ahora}. Queda en el historial y se puede volver a cambiar.`}
        confirmar={`Volver a ${antes}`}
        pendiente={pendiente}
        alConfirmar={() =>
          empezar(async () => {
            const r = await volverCambioDePrecio(id);
            if (r.error) toast.error(r.error);
            else toast.success(r.ok ?? "Listo.");
            setAbierto(false);
            router.refresh();
          })
        }
      />
    </>
  );
}
