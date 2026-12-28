"use client";

import { useTransition } from "react";
import { useRouter } from "next/navigation";
import { Loader2, RotateCcw } from "lucide-react";
import { toast } from "sonner";
import { reintentarTrabajo } from "./actions";

import { boton } from "@/components/ui/boton";
/** Reintenta todos los del renglón: el mismo trabajo con el mismo error. */
export function Reintentar({ ids }: { ids: string[] }) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  return (
    <button
      type="button"
      disabled={pendiente}
      onClick={() =>
        empezar(async () => {
          let error: string | undefined;
          for (const id of ids) {
            const r = await reintentarTrabajo(id);
            error ??= r.error;
          }
          if (error) toast.error(error);
          else toast.success("Vuelve a la cola.");
          router.refresh();
        })
      }
      className={boton({ tono: "secundario" })}
    >
      {pendiente ? <Loader2 className="h-4 w-4 animate-spin" /> : <RotateCcw className="h-4 w-4" />}
      Reintentar
    </button>
  );
}
