"use client";

import Link from "next/link";
import { useActionState, useState } from "react";
import { CheckCircle2, CircleHelp, Clock, FileText, Loader2, Receipt, XCircle } from "lucide-react";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { DetalleConversacion, MensajeDeLaBandeja } from "@/lib/dal/admin/whatsapp";
import { formatearMonto, parsearImporte } from "@/lib/formato";
import { cargarComprobante, type EstadoWhatsapp } from "./actions";
import { ConfirmarTope } from "./confirmar-tope";

import { pastilla } from "@/components/admin/etiqueta-estado";
import { boton } from "@/components/ui/boton";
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
 * Cómo quedó el cobro del comprobante ya cargado. Decía «en revisión» para
 * siempre, también después de acreditarlo o rechazarlo en Cobranzas.
 */
function PastillaCargado({ numero, estado }: { numero: string; estado: string | undefined }) {
  const [familia, Icono, cola] =
    estado === "aprobado"
      ? (["ok", CheckCircle2, "acreditado"] as const)
      : estado === "rechazado"
        ? (["problema", XCircle, "rechazado"] as const)
        : estado === "reintegrado"
          ? (["cerrado", XCircle, "reintegrado"] as const)
          : (["espera", Clock, "en revisión"] as const);
  return (
    <p className={pastilla(familia, "mt-1")}>
      <Icono className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span>
        Comprobante del pedido <span className="tabular">{numero}</span>, {cola}
      </span>
    </p>
  );
}

/**
 * Debajo de la foto o el PDF que mandó el cliente: «Es el comprobante del
 * pedido PED-…». Abre la confirmación —el pedido (el de la conversación
 * primero, o uno de los suyos sin pagar), el importe (lo que falta) y si se
 * le contesta— y lo deja en revisión en el pedido, como el que sube desde la
 * página del pedido. Ya cargado, la burbuja dice en qué pedido y cómo quedó.
 */
export function ComprobanteDelPedido({
  mensaje,
  pedidos,
  ventanaAbierta,
  gratis,
  clienteId,
}: {
  mensaje: MensajeDeLaBandeja;
  pedidos: Pedido[];
  ventanaAbierta: boolean;
  gratis: string | null;
  /** La ficha de la conversación, si tiene. */
  clienteId: string | null;
}) {
  if (mensaje.comprobanteDe) return <PastillaCargado numero={mensaje.comprobanteDe} estado={mensaje.comprobanteEstado} />;
  if (!puedeSerComprobante(mensaje)) return null;
  if (pedidos.length === 0) return <SinPedidoParaPagar clienteId={clienteId} />;
  return <Cargar mensaje={mensaje} pedidos={pedidos} ventanaAbierta={ventanaAbierta} gratis={gratis} />;
}

/**
 * La foto puede ser un comprobante aunque no haya pedido por pagar: el pedido
 * ya se cobró de otra forma (pagó dos veces), es de otro teléfono, o no es
 * cliente. Sin el botón no se sabía qué hacer; plegado, para no llenar de
 * avisos las fotos que no son comprobantes.
 */
function SinPedidoParaPagar({ clienteId }: { clienteId: string | null }) {
  return (
    <details className="group mt-1 text-sm">
      <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 rounded-lg font-medium text-texto-2 hover:text-foreground sm:min-h-9 [&::-webkit-details-marker]:hidden">
        <CircleHelp className="h-4 w-4 shrink-0" aria-hidden="true" />
        ¿Es un comprobante de pago?
      </summary>
      <div className="mt-1 max-w-72 space-y-1.5 rounded-lg bg-background px-3 py-2 text-base leading-snug">
        {clienteId ? (
          <>
            <p>No tiene pedidos por pagar. Si el pedido ya estaba pagado y esto es otro pago, cargalo en su ficha con <strong>Registrar cobro</strong>: le queda a favor.</p>
            <Link href={`/admin/clientes/${clienteId}`} className={boton({ tono: "secundario", tamano: "chico" })}>
              Abrir su ficha
            </Link>
          </>
        ) : (
          <p>
            Este número no tiene pedidos por pagar. Si el pedido se hizo con otro teléfono, vinculá la conversación a la ficha del
            cliente (arriba, a la derecha) y aparece acá. Si no es de ningún pedido, preguntale por qué es.
          </p>
        )}
      </div>
    </details>
  );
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

  // Lo de más se dice antes de cargarlo, no recién al acreditarlo: con
  // ficha le queda a favor; sin ficha hay que devolverlo.
  const leido = parsearImporte(importe);
  const deMas = Number.isFinite(leido) ? Math.round((leido - elegido.falta) * 100) / 100 : 0;

  // El de la conversación va primero: el botón lo nombra. Si no hay uno
  // vinculado, se elige entre los suyos.
  const rotulo = pedidos[0].vinculado ? `Es el comprobante del pedido ${pedidos[0].numero}` : "Es el comprobante de un pedido";
  const esImagen = mensaje.mediaTipo === "image";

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
        className={boton({ tamano: "grande" }, "mt-1 h-auto min-h-11 w-full py-2 sm:w-auto")}
      >
        <Receipt className="h-5 w-5" aria-hidden="true" />
        <span className="min-w-0 text-left">{rotulo}</span>
      </button>

      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent className="max-h-[92dvh] overflow-y-auto sm:max-w-md" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>Comprobante de la transferencia</DialogTitle>
          </DialogHeader>
          <form action={accion} className="space-y-4">
            <input type="hidden" name="mensajeId" value={mensaje.id} />
            <input type="hidden" name="pedidoId" value={elegido.id} />
            <input type="hidden" name="avisar" value={avisar && ventanaAbierta ? "si" : "no"} />

            {/* El comprobante a la vista: el importe se copia de ahí, y con el
                diálogo abierto la foto quedaba tapada. */}
            {mensaje.mediaUrl &&
              (esImagen ? (
                <a href={mensaje.mediaUrl} target="_blank" rel="noopener noreferrer" className="block" title="Ver el comprobante entero">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={mensaje.mediaUrl}
                    alt="El comprobante que mandó el cliente"
                    className="mx-auto max-h-56 rounded-lg bg-hundida object-contain"
                  />
                </a>
              ) : (
                <a
                  href={mensaje.mediaUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={boton({ tono: "secundario" }, "w-full justify-start")}
                >
                  <FileText className="h-5 w-5" aria-hidden="true" />
                  <span className="min-w-0 truncate">Ver {mensaje.mediaNombre ?? "el comprobante"}</span>
                </a>
              ))}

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
                    className="flex min-h-14 cursor-pointer items-center gap-3 rounded-[12px] bg-hundida px-4 py-2.5 has-[:checked]:bg-card has-[:checked]:shadow-[inset_0_0_0_2px_var(--color-accion)] has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring"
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
                  aria-describedby={`importe-${mensaje.id}`}
                  className="tabular h-12 w-full rounded-lg border border-input bg-hundida pl-7 pr-3 text-right text-lg font-semibold outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring"
                />
              </span>
              {deMas > 0.005 ? (
                <span
                  id={`importe-${mensaje.id}`}
                  className="estado-espera block rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-sm text-[var(--estado-tinta)]"
                >
                  Son <span className="tabular font-semibold">{formatearMonto(deMas)}</span> más de lo que falta.{" "}
                  {elegido.conCliente
                    ? "Al acreditarla, le quedan a favor en su cuenta."
                    : "El pedido no tiene ficha: al acreditarla, hay que devolvérselos."}
                </span>
              ) : (
                <span id={`importe-${mensaje.id}`} className="block text-sm text-muted-foreground">
                  Fijate que coincida con el comprobante.
                </span>
              )}
            </label>

            <div className="space-y-2">
              <label className={`flex min-h-11 items-center gap-3 text-base ${ventanaAbierta ? "cursor-pointer" : "text-muted-foreground"}`}>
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
                    className="block w-full resize-y rounded-lg border border-input bg-hundida px-3 py-2.5 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring"
                  />
                )
              )}
            </div>

            <p className="text-sm text-muted-foreground">
              Queda en revisión hasta que alguien vea la plata en el banco y la acredite en Cobranzas.
            </p>

            {estado.error && (
              <p role="alert" className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base">
                {estado.error}
              </p>
            )}
            {estado.requiereConfirmacionTope && <ConfirmarTope gratis={gratis} />}

            {/* Volver a la izquierda y la acción a la derecha (glosario); en
                el teléfono, uno arriba del otro y la acción primero: lado a
                lado «Cargar comprobante» se partía en dos renglones. */}
            <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:items-center sm:justify-end">
              <button type="button" onClick={() => setAbierto(false)} className={boton({ tono: "fantasma", tamano: "grande" })}>
                Volver
              </button>
              <button type="submit" disabled={cargando} className={boton({ tamano: "grande" })}>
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
