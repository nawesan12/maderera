"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { atenderPedidoDelCatalogo } from "./actions";

export function AtenderCatalogo({ id, atendido }: { id: string; atendido: boolean }) {
  const [pendiente, startTransition] = useTransition();
  return (
    <button
      type="button"
      disabled={pendiente}
      onClick={() =>
        startTransition(async () => {
          const r = await atenderPedidoDelCatalogo(id, !atendido);
          if (r.error) toast.error(r.error);
        })
      }
      className="h-10 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted disabled:opacity-60"
    >
      {atendido ? "Volver a pendientes" : "Atendido"}
    </button>
  );
}
