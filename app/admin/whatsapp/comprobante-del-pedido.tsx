"use client";

import { useActionState, useState } from "react";
import { CheckCircle2, Loader2, Receipt } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { DetalleConversacion, MensajeDeLaBandeja } from "@/lib/dal/admin/whatsapp";
import { formatearMonto } from "@/lib/formato";
import { cargarComprobante, type EstadoWhatsapp } from "./actions";
import { ConfirmarTope } from "./confirmar-tope";

type Pedido = NonNullable<DetalleConversacion["paraComprobante"]>[number];

/** Una foto o un PDF: lo que acepta el comprobante del pedido (Go lo vuelve a mirar). */
export function puedeSerComprobante(m: MensajeDeLaBandeja) {
  if (m.direccion !== "entrante" || !m.mediaUrl) return false;
  const mime = (m.mediaMime ?? "").split(";")[0].trim().toLowerCase();
  const imagen = mime === "image/jpeg" || mime === "image/png" || mime === "image/webp";
  return m.mediaTipo === "image" ? imagen : m.mediaTipo === "document" && (imagen || mime === "application/pdf");
}

/** Lo que va en el campo: «100.000» o «95.500,5», como se escribe acá. */
const enElCampo = (n: number) => new Intl.NumberFormat("es-AR", { maximumFractionDigits: 2 }).format(n);

const textoParaElCliente = (numero: string) =>
  `Recibimos el comprobante del pedido *${numero}*. Te avisamos por acá cuando se acredite.`;

/**
 * Debajo de la foto o el PDF que mandó el cliente: «Es el comprobante del
 * pedido PED-…». Abre la confirmación —el pedido (el de la conversación
 * primero, o uno de los suyos sin pagar), el importe (lo que falta) y si se
 * le contesta— y lo deja en revisión en el pedido, como el que sube desde la
 * página del pedido. Ya cargado, la burbuja dice en qué pedido.
 */
export function ComprobanteDelPedido({
  mensaje,
  pedidos,
  ventanaAbierta,
  gratis,
}: {
  mensaje: MensajeDeLaBandeja;
  pedidos: Pedido[];
  ventanaAbierta: boolean;
  gratis: string | null;
}) {
  if (mensaje.comprobanteDe) {
    return (
      <p className="estado-ok mt-1 inline-flex items-center gap-1.5 rounded-full bg-[var(--estado-fondo)] px-3 py-1 text-sm font-medium text-[var(--estado-tinta)]">
        <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" />
        Comprobante del pedido <span className="tabular">{mensaje.comprobanteDe}</span>, en revisión
      </p>
    );
  }
  if (!puedeSerComprobante(mensaje) || pedidos.length === 0) return null;
  return <Cargar mensaje={mensaje} pedidos={pedidos} ventanaAbierta={ventanaAbierta} gratis={gratis} />;
}

function Cargar({
  mensaje,
  pedidos,
  ventanaAbierta,
  gratis,
}: {
  mensaje: MensajeDeLaBandeja;
  pedidos: Pedido[];
  ventanaAbierta: boolean;
  gratis: string | null;
}) {
  const [abierto, setAbierto] = useState(false);
  const [pedidoId, setPedidoId] = useState(pedidos[0].id);
  const elegido = pedidos.find((p) => p.id === pedidoId) ?? pedidos[0];
  const [importe, setImporte] = useState(enElCampo(elegido.falta));
  const [avisar, setAvisar] = useState(ventanaAbierta);
  const [texto, setTexto] = useState(textoParaElCliente(elegido.numero));
  const [estado, accion, cargando] = useActionState(async (previo: EstadoWhatsapp, datos: FormData) => {
    const r = await cargarComprobante(previo, datos);
    if (r.ok) {
      toast.success(r.ok);
      setAbierto(false);
    }
    return r;
  }, {} as EstadoWhatsapp);

  function elegir(p: Pedido) {
    setPedidoId(p.id);
    setImporte(enElCampo(p.falta));
    setTexto(textoParaElCliente(p.numero));
  }

  // El de la conversación va primero: el botón lo nombra. Si no hay uno
  // vinculado, se elige entre los suyos.
  const rotulo = pedidos[0].vinculado ? `Es el comprobante del pedido ${pedidos[0].numero}` : "Es el comprobante de un pedido";

  return (
    <>
      <button
        type="button"
        onClick={() => {
          // Cada vez desde lo que hay ahora: el pedido y lo que falta pueden
          // haber cambiado desde la última.
          elegir(pedidos[0]);
          setAvisar(ventanaAbierta);
          setAbierto(true);
        }}
        className="boton-accion mt-1 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg px-3.5 text-base font-semibold sm:w-auto"
      >
        <Receipt className="h-5 w-5 shrink-0" aria-hidden="true" />
        <span className="min-w-0 text-left">{rotulo}</span>
      </button>

      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-md" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>Comprobante de la transferencia</DialogTitle>
          </DialogHeader>
          <form action={accion} className="space-y-4">
            <input type="hidden" name="mensajeId" value={mensaje.id} />
            <input type="hidden" name="pedidoId" value={elegido.id} />
            <input type="hidden" name="avisar" value={avisar && ventanaAbierta ? "si" : "no"} />

            {pedidos.length === 1 ? (
              <div className="rounded-[12px] bg-hundida px-4 py-3">
                <p className="text-base font-semibold">
                  Pedido <span className="tabular">{elegido.numero}</span>
                </p>
                <p className="text-sm text-muted-foreground">
                  Falta pagar <span className="tabular">{formatearMonto(elegido.falta)}</span>
                  {elegido.falta !== elegido.total && (
                    <>
                      {" "}
                      de <span className="tabular">{formatearMonto(elegido.total)}</span>
                    </>
                  )}
                </p>
              </div>
            ) : (
              <fieldset className="space-y-2">
                <legend className="mb-2 text-base font-medium">¿De qué pedido?</legend>
                {pedidos.map((p) => (
                  <label
                    key={p.id}
                    className="flex min-h-14 cursor-pointer items-center gap-3 rounded-[12px] bg-hundida px-4 py-2.5 has-[:checked]:bg-card has-[:checked]:shadow-[inset_0_0_0_2px_var(--color-accion)] has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/50"
                  >
                    <input
                      type="radio"
                      name="eleccion"
                      value={p.id}
                      checked={p.id === elegido.id}
                      onChange={() => elegir(p)}
                      className="sr-only"
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block text-base font-semibold">
                        <span className="tabular">{p.numero}</span>
                        {p.vinculado && <span className="ml-2 text-sm font-normal text-muted-foreground">de esta conversación</span>}
                      </span>
                      <span className="block text-sm text-muted-foreground">
                        Falta pagar <span className="tabular">{formatearMonto(p.falta)}</span>
                      </span>
                    </span>
                  </label>
                ))}
              </fieldset>
            )}

            <label className="block space-y-1.5">
              <span className="text-base font-medium">Importe de la transferencia</span>
              <span className="relative block">
                <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-muted-foreground">$</span>
                <input
                  name="importe"
                  inputMode="decimal"
                  autoComplete="off"
                  required
                  value={importe}
                  onChange={(e) => setImporte(e.target.value)}
                  className="tabular h-12 w-full rounded-lg border border-input bg-hundida pl-7 pr-3 text-right text-lg font-semibold outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
                />
              </span>
              <span className="block text-sm text-muted-foreground">Fijate que coincida con el comprobante.</span>
            </label>

            <div className="space-y-2">
              <label className={`flex items-center gap-3 text-base ${ventanaAbierta ? "cursor-pointer" : "text-muted-foreground"}`}>
                <input
                  type="checkbox"
                  checked={avisar && ventanaAbierta}
                  disabled={!ventanaAbierta}
                  onChange={(e) => setAvisar(e.target.checked)}
                  className="h-5 w-5 shrink-0 accent-[var(--color-accion)]"
                />
                Contestarle que lo recibimos
              </label>
              {!ventanaAbierta ? (
                <p className="text-sm text-muted-foreground">Pasaron más de 24 horas: desde acá solo sale un mensaje preparado.</p>
              ) : (
                avisar && (
                  <textarea
                    name="mensaje"
                    rows={3}
                    maxLength={1000}
                    value={texto}
                    onChange={(e) => setTexto(e.target.value)}
                    aria-label="Lo que se le contesta"
                    className="block w-full resize-y rounded-lg border border-input bg-hundida px-3 py-2.5 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
                  />
                )
              )}
            </div>

            <p className="text-sm text-muted-foreground">Queda en revisión hasta que se acredite en Cobros, como el que sube el cliente.</p>

            {estado.error && (
              <p role="alert" className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base">
                {estado.error}
              </p>
            )}
            {estado.requiereConfirmacionTope && <ConfirmarTope gratis={gratis} />}

            <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={() => setAbierto(false)}
                className="h-11 rounded-lg px-4 text-base font-medium hover:bg-hundida max-sm:flex-1"
              >
                Cancelar
              </button>
              <button
                type="submit"
                disabled={cargando}
                className="boton-accion inline-flex h-11 items-center justify-center gap-2 rounded-lg px-4 text-base font-semibold disabled:opacity-60 max-sm:flex-1"
              >
                {cargando && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
                Cargar comprobante
              </button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
