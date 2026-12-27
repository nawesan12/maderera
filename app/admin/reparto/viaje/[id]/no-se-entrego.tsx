"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Loader2, Undo2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { conSenal, SIN_SENAL } from "@/lib/sin-senal";
import { noSeEntrego } from "../../actions";

/** Los de Go (entregas.MotivosDeNoEntrega), en el orden en que pasan. */
const MOTIVOS_PARADA = ["No había nadie", "La dirección estaba mal", "No llegamos a tiempo"];
const MOTIVOS_VIAJE = ["El camión no pudo seguir", "No llegamos a tiempo"];

/**
 * Lo que vuelve en el camión (casos del portal y el reparto, 15 y 16).
 *
 * En una parada, «No se entregó»; arriba de la gira, «Volver con lo que
 * falta» para todas las que quedan (el camión se rompió). Un toque elige el
 * motivo y listo: el remito sin firmar se anula, la mercadería vuelve al
 * depósito reservada para el cliente y el pedido sale del viaje para sumarse
 * al próximo.
 */
export function NoSeEntrego({
  viaje,
  pedido,
  numero,
  pendientes,
}: {
  viaje: string;
  /** Sin pedido: todas las paradas que faltan. */
  pedido?: string;
  numero?: string;
  /** Cuántas faltan, para el título del viaje entero. */
  pendientes?: number;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [otro, setOtro] = useState("");
  const [pendiente, startTransition] = useTransition();
  const motivos = pedido ? MOTIVOS_PARADA : MOTIVOS_VIAJE;

  function elegir(motivo: string) {
    if (!motivo.trim()) return;
    startTransition(async () => {
      const r = await conSenal(() => noSeEntrego(viaje, motivo.trim(), pedido));
      if (r.error) {
        toast.error(r.error === SIN_SENAL ? SIN_SENAL : r.error);
        return;
      }
      // Arriba: abajo tapa los botones de la parada siguiente (jornada, 5).
      toast.success(r.ok ?? "Listo.", { position: "top-center" });
      setAbierto(false);
      setOtro("");
      router.refresh();
    });
  }

  const titulo = pedido
    ? `¿Por qué no se entregó ${numero ?? "el pedido"}?`
    : `Volver con ${pendientes === 1 ? "la parada que falta" : `las ${pendientes ?? ""} paradas que faltan`}`;

  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 items-center gap-1.5 rounded-[10px] border border-linea px-3.5 text-base font-medium hover:bg-muted"
      >
        <Undo2 className="h-4 w-4" aria-hidden="true" />
        {pedido ? "No se entregó" : "Volver con lo que falta"}
      </button>
      <Dialog open={abierto} onOpenChange={(v) => !pendiente && setAbierto(v)}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle className="text-xl">{titulo}</DialogTitle>
          </DialogHeader>
          <p className="text-base text-muted-foreground">
            La mercadería vuelve al depósito y el pedido queda para otro viaje.
          </p>
          <div className="grid gap-2">
            {motivos.map((m) => (
              <button
                key={m}
                type="button"
                disabled={pendiente}
                onClick={() => elegir(m)}
                className="flex h-12 items-center justify-between rounded-[10px] border border-linea px-4 text-left text-base font-medium hover:bg-muted disabled:opacity-60"
              >
                {m}
                {pendiente && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
              </button>
            ))}
          </div>
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              elegir(otro);
            }}
          >
            <Input
              value={otro}
              onChange={(e) => setOtro(e.target.value)}
              maxLength={120}
              placeholder="Otro motivo"
              aria-label="Otro motivo"
              className="h-12 text-base"
            />
            <button
              type="submit"
              disabled={pendiente || !otro.trim()}
              className="boton-accion inline-flex h-12 shrink-0 items-center rounded-[10px] px-4 text-base font-semibold disabled:opacity-60"
            >
              Listo
            </button>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
