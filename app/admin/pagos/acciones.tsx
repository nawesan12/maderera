"use client";

import { useActionState, useId, useState } from "react";
import { useRouter } from "next/navigation";
import { Check, ExternalLink, Loader2, RefreshCw, X } from "lucide-react";
import { toast } from "sonner";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  conciliarTransferencia,
  reconsultarCobro,
  type EstadoAccionPago,
} from "./actions";

import { boton } from "@/components/ui/boton";
import { CampoImporte } from "@/components/admin/campo-importe";
import { formatearImporte, importeDelCampo, importeIlegible, importeParaElCampo } from "@/lib/formato";
import { loQueQueda } from "@/lib/pagos/conciliar";
import { dejarBorrador } from "@/lib/whatsapp/borrador";
const inicial: EstadoAccionPago = {};


/**
 * Lo que se le escribe al cliente que mandó el comprobante por WhatsApp; se
 * puede cambiar antes de mandarlo. Si entró otra cosa que lo que faltaba, lo
 * dice: «¡Gracias!» a secas a quien sigue debiendo la mitad le hacía creer
 * que estaba pagado (recorrido del 29/12).
 */
function textoParaElCliente(
  acreditada: boolean,
  pedido: string | null,
  motivo: string,
  cuentas?: { entro: number; falta: number | null | undefined; conCliente: boolean },
) {
  const de = pedido ? ` del pedido *${pedido}*` : "";
  if (acreditada) {
    const resto =
      cuentas && cuentas.entro > 0 && cuentas.falta !== null && cuentas.falta !== undefined
        ? Math.round((cuentas.entro - Math.max(cuentas.falta, 0)) * 100) / 100
        : 0;
    const monto = cuentas && cuentas.entro > 0 ? ` de ${formatearImporte(cuentas.entro).replace(/\u00a0/g, " ")}` : "";
    const importe = (n: number) => formatearImporte(n).replace(/\u00a0/g, " ");
    if (resto < -0.005) return `Se acreditó tu transferencia${monto}${de}. Falta pagar ${importe(-resto)}.`;
    if (resto > 0.005) {
      return cuentas?.conCliente
        ? `Se acreditó tu transferencia${monto}${de}. Te quedan ${importe(resto)} a favor en tu cuenta. ¡Gracias!`
        : `Se acreditó tu transferencia${monto}${de}. Vinieron ${importe(resto)} de más: te escribimos para devolvértelos.`;
    }
    return `Se acreditó tu transferencia${de}. ¡Gracias!`;
  }
  const porque = motivo.trim() ? ` (${motivo.trim().replace(/\.$/, "")})` : "";
  return `No pudimos acreditar la transferencia${de}${porque}. Fijate el comprobante y mandanos otro por acá.`;
}

/**
 * Acciones sobre un cobro.
 *
 * Solo aparecen las que tienen sentido para ese estado: confirmar o rechazar
 * una transferencia que espera verificación, y reconsultar un cobro de Mercado
 * Pago cuyo aviso se perdió. Mostrar botones que no hacen nada es la forma más
 * rápida de que se deje de confiar en la pantalla.
 */
export function AccionesCobro({
  pagoId,
  estado,
  proveedor,
  comprobanteUrl,
  cliente,
  monto,
  revisar,
  pedidoCancelado = false,
  whatsapp,
  informado,
  falta,
  pedido = null,
  conCliente = false,
}: {
  /** Lo que informó el cliente: precarga «Lo que entró al banco». */
  informado?: number;
  /** Lo que falta del pedido (o lo que debe en la cuenta), como referencia. */
  falta?: number | null;
  /** El número del pedido, si es la transferencia de un pedido. */
  pedido?: string | null;
  /** Si lo de más puede quedar a favor (hay cliente). */
  conCliente?: boolean;
  /**
   * El comprobante llegó por WhatsApp: la conversación y el pedido. Al
   * cliente se le dijo «te avisamos por acá cuando se acredite» y nada se lo
   * avisaba: el aviso de éxito ofrece abrir la charla con el mensaje escrito.
   */
  whatsapp?: { conversacionId: string; pedido: string | null };
  /** El pedido se canceló antes de que llegara el pago: se devuelve, no se acredita (casos, 37). */
  pedidoCancelado?: boolean;
  pagoId: string;
  estado: string;
  proveedor: string;
  comprobanteUrl: string | null;
  /** Para el título del rechazo: nombra el cobro, no la acción. */
  cliente?: string | null;
  monto?: string;
  /** Si hay algo que mirar antes de acreditar (repetido, cuenta en cero): pide confirmar. */
  revisar?: string;
}) {
  const router = useRouter();
  const [confirmando, setConfirmando] = useState(false);
  /*
   * Rechazar una transferencia pide motivo y se confirma en un diálogo: antes
   * era un botón suelto pegado a «Acreditar», sin preguntar nada, y el motivo
   * —que el cliente lee en el aviso y en Mi cuenta— no se podía escribir.
   */
  const [rechazando, setRechazando] = useState(false);
  const [motivo, setMotivo] = useState("");
  const idMotivo = useId();
  /*
   * Lo que entró al banco (revisión de seguridad del 29/12): antes solo se
   * aceptaba o se rechazaba lo que escribió el cliente, y si escribió de más,
   * acreditarla le dejaba lo de más a favor. Go acredita este importe.
   */
  const corrige = proveedor === "transferencia" && informado !== undefined;
  const [entro, setEntro] = useState(() => importeParaElCampo(informado ?? null));
  const idEntro = useId();
  const idForm = useId();
  const entroIlegible = importeIlegible(entro) || !(importeDelCampo(entro) > 0);
  const consecuencia = corrige ? loQueQueda(importeDelCampo(entro), falta, { pedido, conCliente }) : null;
  // Lo de más de un pedido sin cliente hay que devolverlo: pide atención.
  const hayQueDevolver =
    !conCliente && falta !== null && falta !== undefined && importeDelCampo(entro) - Math.max(falta, 0) > 0.005;
  // El botón apagado dice por qué, al lado: vacío o en cero no decía nada.
  const faltaElImporte = corrige && !importeIlegible(entro) && !(importeDelCampo(entro) > 0);
  const [resultado, conciliar, conciliando] = useActionState(
    async (previo: EstadoAccionPago, formData: FormData) => {
      const r = await conciliarTransferencia(previo, formData);
      /*
       * Al decidir, el renglón se muda de grupo (Rechazados, Acreditados) y
       * este componente se vuelve a montar en otro lado: el mensaje escrito
       * acá se perdía con él (M2S1-053). La confirmación va en un aviso.
       */
      if (r.ok) {
        setRechazando(false);
        const texto = whatsapp
          ? textoParaElCliente(formData.get("decision") === "aprobar", whatsapp.pedido, String(formData.get("motivo") ?? ""), {
              entro: corrige ? importeDelCampo(String(formData.get("importe") ?? "")) : 0,
              falta,
              conCliente,
            })
          : null;
        // Lo de más de la transferencia (a favor o para devolver), o lo que
        // queda debiendo, aparte y en amarillo: pegado al verde del éxito no
        // se lee. Va antes que el verde: el último queda adelante, y el
        // amarillo tapaba «Avisarle por WhatsApp» (recorrido del 29/12).
        if (r.aviso) toast.warning(r.aviso, { duration: 15_000 });
        toast.success(
          r.ok,
          whatsapp && texto
            ? {
                duration: 15_000,
                action: {
                  label: "Avisarle por WhatsApp",
                  // El mensaje va por sessionStorage, no por la dirección
                  // (lib/whatsapp/borrador).
                  onClick: () => {
                    dejarBorrador(whatsapp.conversacionId, texto);
                    router.push(`/admin/whatsapp?chat=${whatsapp.conversacionId}`);
                  },
                },
              }
            : undefined,
        );

      }
      return r;
    },
    inicial,
  );
  const [consulta, reconsultar, consultando] = useActionState(
    reconsultarCobro,
    inicial,
  );

  // El error de acreditar va adentro del bloque de la confirmación, al lado
  // del botón que lo dio; el del rechazo, en el diálogo.
  const errorFuera = rechazando || confirmando ? undefined : resultado.error;
  const mensaje = errorFuera ?? consulta.error ?? consulta.ok;
  const esError = Boolean(errorFuera ?? consulta.error);

  return (
    <div className={`flex w-full flex-wrap items-center justify-end gap-2 ${confirmando ? "" : "sm:w-auto"}`}>
      {comprobanteUrl && (
        <a
          href={comprobanteUrl}
          target="_blank"
          rel="noreferrer"
          className={boton({ tono: "secundario", tamano: "chico" })}
        >
          <ExternalLink className="h-4 w-4" />
          Comprobante
        </a>
      )}

      {/*
        Antes de acreditar, un solo bloque debajo del renglón: la
        pregunta, lo que entró al banco con lo que pasa, y los botones
        debajo. Repartido en el renglón, la pregunta quedaba sola a la
        derecha, el campo al medio y «Sí, acreditar» pegado al campo
        (recorrido del 29/12).
      */}
      {estado === "en_revision" && !pedidoCancelado && confirmando && (
        <div className="order-last basis-full space-y-3 rounded-xl bg-hundida p-4">
          <p
            role="alert"
            className={`${revisar ? "estado-espera rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-[var(--estado-tinta)]" : ""} text-base font-semibold`}
          >
            {revisar ?? "¿Ya viste la plata en el banco?"}
          </p>
          {corrige && (
            <div className="max-w-md">
              <label htmlFor={idEntro} className="block text-base font-medium">
                Lo que entró al banco
              </label>
              <CampoImporte
                id={idEntro}
                form={idForm}
                name="importe"
                autoFocus
                valor={entro}
                alCambiar={setEntro}
                aria-describedby={`${idEntro}-ref ${idEntro}-pasa`}
                className="tabular mt-1 h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
              />
              <p id={`${idEntro}-ref`} className="tabular mt-1 text-sm text-muted-foreground">
                Informó {formatearImporte(informado ?? 0)}
                {falta !== null && falta !== undefined && falta > 0.005
                  ? ` · ${pedido ? "falta" : "debe"} ${formatearImporte(falta)}`
                  : ""}
              </p>
            </div>
          )}
          {corrige && (consecuencia || faltaElImporte) && (
            <p
              id={`${idEntro}-pasa`}
              aria-live="polite"
              className={`${hayQueDevolver && consecuencia ? "estado-espera" : "estado-info"} max-w-md rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base font-medium text-[var(--estado-tinta)]`}
            >
              {consecuencia ?? "Poné lo que entró al banco."}
            </p>
          )}
          {resultado.error && !rechazando && (
            <p role="alert" className="estado-problema text-base font-medium">
              {resultado.error}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="submit"
              form={idForm}
              disabled={conciliando || (corrige && entroIlegible)}
              title={corrige && entroIlegible ? "Poné lo que entró al banco" : undefined}
              className={boton({ tamano: "grande" })}
            >
              {conciliando ? <Loader2 className="h-4 w-4 animate-spin" /> : <Check className="h-4 w-4" />}
              {revisar ? "Acreditar igual" : "Sí, acreditar"}
            </button>
            {!conciliando && (
              <button
                type="button"
                onClick={() => {
                  setConfirmando(false);
                  setEntro(importeParaElCampo(informado ?? null));
                }}
                className={boton({ tono: "secundario", tamano: "grande" })}
              >
                Volver
              </button>
            )}
          </div>
        </div>
      )}

      {estado === "en_revision" && !pedidoCancelado && (
        <>
          <form
            id={idForm}
            action={conciliar}
            onSubmit={(e) => {
              // Siempre pide el «sí»: acreditar mueve la plata y era un toque
              // (manual, 28/11/2026).
              if (!confirmando) {
                e.preventDefault();
                setConfirmando(true);
              }
            }}
          >
            <input type="hidden" name="pagoId" value={pagoId} />
            <input type="hidden" name="decision" value="aprobar" />
            {/* Confirmando, el botón va en el bloque de arriba (form={idForm}). */}
            {!confirmando && (
              <button type="submit" disabled={conciliando} className={boton({ tamano: "chico" })}>
                <Check className="h-4 w-4" />
                Acreditar
              </button>
            )}
          </form>

          <button
            type="button"
            disabled={conciliando}
            onClick={() => setRechazando(true)}
            className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-destructive transition-colors hover:bg-destructive/10 disabled:opacity-60"
          >
            <X className="h-4 w-4" />
            Rechazar
          </button>

          <Dialog open={rechazando} onOpenChange={(v) => !v && setRechazando(false)}>
            <DialogContent className="sm:max-w-md">
              <DialogHeader>
                <DialogTitle>
                  Rechazar la transferencia{cliente ? ` de ${cliente}` : ""}
                  {monto ? ` por ${monto}` : ""}
                </DialogTitle>
              </DialogHeader>
              <form action={conciliar} className="space-y-3">
                <input type="hidden" name="pagoId" value={pagoId} />
                <input type="hidden" name="decision" value="rechazar" />
                <label htmlFor={idMotivo} className="block text-base font-medium">
                  Motivo
                </label>
                <input
                  id={idMotivo}
                  name="motivo"
                  autoFocus
                  data-enter="enviar"
                  maxLength={300}
                  value={motivo}
                  onChange={(e) => setMotivo(e.target.value)}
                  placeholder="No está en el extracto, el importe no coincide…"
                  className="h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
                />
                {resultado.error && (
                  <p role="alert" className="estado-problema text-base font-medium">{resultado.error}</p>
                )}
                <div className="flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setRechazando(false)}
                    className={boton({ tono: "secundario", tamano: "grande" })}
                  >
                    Volver
                  </button>
                  <button
                    type="submit"
                    disabled={conciliando || !motivo.trim()}
                    className={boton({ tono: "peligro", tamano: "grande" })}
                  >
                    {conciliando && <Loader2 className="h-4 w-4 animate-spin" />}
                    Rechazar
                  </button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
        </>
      )}

      {proveedor === "mercado_pago" &&
        (estado === "iniciado" || estado === "pendiente" || (estado === "en_revision" && pedidoCancelado)) && (
          <form action={reconsultar}>
            <input type="hidden" name="pagoId" value={pagoId} />
            <button
              type="submit"
              disabled={consultando}
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              {consultando ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <RefreshCw className="h-4 w-4" />
              )}
              Consultar
            </button>
          </form>
        )}

      {mensaje && (
        <p
          className={`w-full text-right text-base ${esError ? "text-destructive" : "text-muted-foreground"}`}
        >
          {mensaje}
        </p>
      )}
    </div>
  );
}
