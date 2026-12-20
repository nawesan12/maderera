import { api } from "@/lib/api/servidor";
import { fechaHora } from "@/lib/formato";
import { BotonesDeSolicitud } from "./solicitudes-botones";

/**
 * Lo que el cliente pidió desde el seguimiento y nadie resolvió todavía
 * (casos, 30): cambiar la dirección o cancelar. Va arriba de la ficha, con
 * el borde de lo que pide una decisión. La cancelación se hace con «Cancelar
 * pedido», que no deja cancelar algo pagado sin el reintegro (decisión del
 * 19/11); al cancelar, esto se cierra solo.
 */
export async function SolicitudesDelCliente({
  pedidoId,
  cancelado,
  pagado,
}: {
  pedidoId: string;
  cancelado: boolean;
  pagado: boolean;
}) {
  const r = await (await api()).GET("/api/v1/admin/pedidos/{id}/solicitudes", { params: { path: { id: pedidoId } } });
  const abiertas = (r.data ?? []).filter((s) => s.estado === "pendiente");
  if (abiertas.length === 0) return null;
  return (
    <section className="tarjeta-atencion space-y-3 p-5" aria-label="Lo que pidió el cliente">
      {abiertas.map((s) => (
        <div key={s.id} className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <p className="text-lg font-semibold">
              {s.tipo === "cancelar" ? "El cliente pide cancelar" : "El cliente pide otra dirección"}
            </p>
            {s.direccion && <p className="text-base">{s.direccion}</p>}
            {s.motivo && <p className="text-base text-muted-foreground">«{s.motivo}»</p>}
            <p className="tabular text-sm text-muted-foreground">{fechaHora.format(new Date(s.createdAt))}</p>
          </div>
          <BotonesDeSolicitud pedidoId={pedidoId} solicitudId={s.id} tipo={s.tipo} cancelado={cancelado} pagado={pagado} />
        </div>
      ))}
    </section>
  );
}
