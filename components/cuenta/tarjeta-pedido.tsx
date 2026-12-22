import Link from "next/link";
import { ChevronRight, Store, Truck, UserRound } from "lucide-react";
import {
  AcentoEstado,
  EtiquetaEstado,
  estiloDeEstado,
} from "@/components/admin/etiqueta-estado";
import { ETAPAS_PEDIDO, ETAPAS_RETIRO, Pasos } from "@/components/admin/pasos";
import { fechaCorta, formatearMonto, haceCuanto, plural } from "@/lib/formato";
import type { PedidoPropio } from "@/lib/dal/cuenta";
import { estadoDelPago } from "@/lib/cuenta/portal";

/**
 * Un pedido en la lista del cliente.
 *
 * Lleva el recorrido adentro, no solo la etiqueta de estado: la pregunta que
 * trae a alguien a esta pantalla es "¿cuánto falta?", y eso no se contesta con
 * la palabra "Preparando" sola. Con la barra se ve de un vistazo cuánto del
 * camino ya pasó, sin abrir el detalle.
 *
 * La franja de color al costado es la misma que usa el panel para ese estado,
 * así el cliente y quien lo atiende por teléfono están mirando lo mismo.
 */
/**
 * `sinPrecios`: la mira una persona de la cuenta sin permiso de ver precios
 * (Go le manda los importes en cero): no se muestra el total.
 */
export function TarjetaPedido({
  pedido,
  compacta = false,
  sinPrecios = false,
}: {
  pedido: PedidoPropio;
  compacta?: boolean;
  sinPrecios?: boolean;
}) {
  const etapas =
    pedido.tipoEntrega === "retiro" ? ETAPAS_RETIRO : ETAPAS_PEDIDO;
  const cancelado = pedido.estado === "cancelado";
  const { abierto } = estiloDeEstado(pedido.estado);
  const pago = estadoDelPago(pedido);
  // La línea de abajo solo cuando hay algo que hacer o que saber: lo que
  // falta pagar (también de uno ya entregado, H393) o lo que queda en acopio.
  const avisaPago =
    !cancelado &&
    (pago?.clave === "pendiente" ||
      pago?.clave === "parcial" ||
      pago?.clave === "en_revision");

  // Los terminados, en un renglón: número, fecha, total y un solo estado.
  // Cada tarjeta decía tres veces lo mismo (la pastilla, la barra llena y
  // «Retirado · 4 de 4») y seis pedidos ocupaban dos pantallas (M3S4-039).
  if (compacta) {
    return (
      <Link
        href={`/mi-cuenta/pedidos/${pedido.numero}`}
        className="group relative flex items-center gap-3 overflow-hidden rounded-xl border bg-card px-4 py-3 pl-5 transition-shadow hover:shadow-md"
      >
        <AcentoEstado estado={pedido.estado} />
        <span className="min-w-0 flex-1">
          <span className="tabular block font-semibold">{pedido.numero}</span>
          <span className="block text-sm text-muted-foreground">
            {fechaCorta.format(pedido.createdAt)}
            {pedido.direccionEntrega && <> · {pedido.direccionEntrega}</>}
            {/* Quién lo pidió, si no fue el titular (casos del portal y el reparto, 6). */}
            {pedido.hechoPor && <> · por {pedido.hechoPor}</>}
            {avisaPago && pago && (
              <span className="text-brand-orange-dark"> · {pago.etiqueta}</span>
            )}
          </span>
        </span>
        {!sinPrecios && <span className="tabular shrink-0 font-semibold">{formatearMonto(pedido.total)}</span>}
        <EtiquetaEstado estado={pedido.estado} contexto="pedido" retiro={pedido.tipoEntrega === "retiro"} />
      </Link>
    );
  }

  return (
    <Link
      href={`/mi-cuenta/pedidos/${pedido.numero}`}
      className="group relative block overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-md"
    >
      <AcentoEstado estado={pedido.estado} />

      <div className="p-5 pl-6">
        <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
          <div className="min-w-0">
            <p className="flex items-center gap-2 font-semibold">
              <span className="tabular">{pedido.numero}</span>
              <ChevronRight className="h-4 w-4 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
            </p>
            <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-sm text-muted-foreground">
              <span>{fechaCorta.format(pedido.createdAt)}</span>
              <span aria-hidden>·</span>
              <span>{plural(pedido.items, "producto")}</span>
              <span aria-hidden>·</span>
              <span className="inline-flex items-center gap-1">
                {pedido.tipoEntrega === "retiro" ? (
                  <>
                    <Store className="h-3.5 w-3.5" />
                    {pedido.sucursal ?? "Retiro"}
                  </>
                ) : (
                  <>
                    <Truck className="h-3.5 w-3.5" />
                    {/* Con dos obras, a cuál va (casos del portal y el reparto, 5). */}
                    <span className="max-w-[15rem] truncate">{pedido.direccionEntrega ?? "Envío"}</span>
                  </>
                )}
              </span>
              {pedido.hechoPor && (
                <>
                  <span aria-hidden>·</span>
                  <span className="inline-flex items-center gap-1">
                    <UserRound className="h-3.5 w-3.5" />
                    Pedido por {pedido.hechoPor}
                  </span>
                </>
              )}
            </p>
          </div>

          <div className="flex items-center gap-3">
            {!sinPrecios && (
              <span className="tabular text-xl font-semibold">
                {formatearMonto(pedido.total)}
              </span>
            )}
            {/* En curso el estado lo dice la barra; la pastilla, solo en el
                cancelado, que no la lleva (M3S4-039). */}
            {cancelado && <EtiquetaEstado estado={pedido.estado} contexto="pedido" />}
          </div>
        </div>

        {/* Cancelado, la etiqueta ya lo dice: el recorrido no suma nada. */}
        {!cancelado && (
          <div className="mt-4">
            <Pasos etapas={etapas} actual={pedido.estado} />
          </div>
        )}

        {!cancelado && (abierto || avisaPago || pedido.enAcopio) && (
          <p className="mt-3 text-sm text-muted-foreground">
            {[
              abierto && (
                <span key="hecho">Hecho {haceCuanto(pedido.createdAt)}</span>
              ),
              pedido.enAcopio && (
                <span key="acopio" className="text-brand-orange-dark">
                  Te queda mercadería en acopio
                </span>
              ),
              avisaPago && (
                <span
                  key="pago"
                  className={
                    pago?.clave === "en_revision"
                      ? "text-foreground"
                      : "text-brand-orange-dark"
                  }
                >
                  {pago?.etiqueta}
                  {pago?.falta != null && pago.falta < pedido.total - 0.005 && (
                    <>
                      {" "}
                      · faltan{" "}
                      <span className="tabular">
                        {formatearMonto(pago.falta)}
                      </span>
                    </>
                  )}
                </span>
              ),
            ]
              .filter(Boolean)
              .flatMap((parte, i) =>
                i === 0
                  ? [parte]
                  : [
                      <span key={`sep-${i}`} aria-hidden>
                        {" "}
                        ·{" "}
                      </span>,
                      parte,
                    ],
              )}
          </p>
        )}
      </div>
    </Link>
  );
}
