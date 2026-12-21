"use client";

import { useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Check, Loader2, RotateCcw, X } from "lucide-react";
import { marcarConsulta } from "./actions";

/** «Ya la contesté», «Descartar» o «Volver a nuevas», según cómo está. */
export function AccionesDeConsulta({ id, estado }: { id: string; estado: "nueva" | "contestada" | "descartada" }) {
  const [pendiente, empezar] = useTransition();
  const router = useRouter();
  const marcar = (nuevo: "nueva" | "contestada" | "descartada", aviso: string) =>
    empezar(async () => {
      const r = await marcarConsulta(id, nuevo);
      if (r.error) {
        toast.error(r.error);
        return;
      }
      toast.success(aviso);
      router.refresh();
    });

  const clase =
    "inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-muted disabled:opacity-60 sm:flex-none";
  if (estado !== "nueva") {
    return (
      <button type="button" disabled={pendiente} onClick={() => marcar("nueva", "Volvió a las nuevas")} className={clase}>
        {pendiente ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden /> : <RotateCcw className="h-5 w-5" aria-hidden />}
        Volver a nuevas
      </button>
    );
  }
  return (
    <>
      <button type="button" disabled={pendiente} onClick={() => marcar("contestada", "Marcada como contestada")} className={clase}>
        {pendiente ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden /> : <Check className="h-5 w-5" aria-hidden />}
        Ya la contesté
      </button>
      <button
        type="button"
        disabled={pendiente}
        onClick={() => marcar("descartada", "Descartada")}
        className="inline-flex min-h-11 items-center justify-center gap-2 rounded-lg px-3 text-base font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-60"
      >
        <X className="h-5 w-5" aria-hidden />
        Descartar
      </button>
    </>
  );
}
