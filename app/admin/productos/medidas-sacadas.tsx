"use client";

import { useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Undo2 } from "lucide-react";
import { volverAPonerMedida } from "./actions";

/**
 * Las medidas que se sacaron de la ficha (casos, 40). No se borran —tienen
 * ventas, precio y stock—: vuelven con un toque. La ficha se vuelve a armar
 * para que la medida aparezca en la tabla.
 */
export function MedidasSacadas({
  productId,
  medidas,
}: {
  productId: string;
  medidas: { id: string; sku: string; label: string }[];
}) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  if (medidas.length === 0) return null;

  return (
    <div className="mt-4 space-y-2 border-t border-linea pt-4">
      <p className="text-base font-medium text-texto-2">Medidas sacadas</p>
      <ul className="space-y-1">
        {medidas.map((m) => (
          <li key={m.id} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
            <span className="min-w-0 text-base">
              {m.label || m.sku} <span className="text-texto-2">· {m.sku}</span>
            </span>
            <button
              type="button"
              disabled={pendiente}
              onClick={() =>
                empezar(async () => {
                  const r = await volverAPonerMedida(productId, m.id);
                  if (r.error) {
                    toast.error(r.error);
                    return;
                  }
                  toast.success(r.ok ?? "Volvió a la ficha.");
                  router.push(`/admin/productos/${productId}?guardado=${Date.now()}&pestana=medidas`);
                })
              }
              className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-acento-texto transition-colors hover:bg-muted disabled:opacity-50"
            >
              <Undo2 className="h-5 w-5" aria-hidden="true" />
              Volver a poner
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
