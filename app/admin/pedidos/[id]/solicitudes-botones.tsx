"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { resolverSolicitud } from "./solicitudes-actions";

/** Los botones de una solicitud del cliente en la ficha del pedido. */
export function BotonesDeSolicitud({
  pedidoId,
  solicitudId,
  tipo,
  cancelado,
  pagado,
}: {
  pedidoId: string;
  solicitudId: string;
  tipo: "direccion" | "cancelar";
  cancelado: boolean;
  pagado: boolean;
}) {
  const [enCurso, empezar] = useTransition();
  const hacer = (accion: "aplicar" | "hecha" | "descartar") =>
    empezar(async () => {
      const r = await resolverSolicitud(pedidoId, solicitudId, accion);
      if (r.error) toast.error(r.error);
      else if (r.ok) toast.success(r.ok);
    });
  return (
    <div className="flex flex-wrap gap-2">
      {tipo === "direccion" ? (
        <Button type="button" disabled={enCurso} onClick={() => hacer("aplicar")} className="h-11 px-4 text-[15px]">
          Cambiar a esta dirección
        </Button>
      ) : cancelado ? (
        <Button type="button" disabled={enCurso} onClick={() => hacer("hecha")} className="h-11 px-4 text-[15px]">
          Ya está cancelado
        </Button>
      ) : (
        <span className="self-center text-[15px] text-muted-foreground">
          {pagado ? "Pagado: primero devolvé la plata, después «Cancelar pedido»" : "Con «Cancelar pedido», arriba"}
        </span>
      )}
      <Button type="button" variant="outline" disabled={enCurso} onClick={() => hacer("descartar")} className="h-11 px-4 text-[15px]">
        No se puede
      </Button>
    </div>
  );
}
