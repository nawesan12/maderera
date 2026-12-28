"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { atenderPedidoDelCatalogo } from "./actions";

import { boton } from "@/components/ui/boton";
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
      className={boton({ tono: "secundario" })}
    >
      {atendido ? "Volver a pendientes" : "Atendido"}
    </button>
  );
}
