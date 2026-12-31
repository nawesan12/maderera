"use client";

import { useActionState, useRef, useState, useTransition, type FormEvent } from "react";
import { RefrescarSolo } from "@/components/admin/refrescar-solo";
import { sinRomper } from "@/lib/acciones/sin-romper";
import { CampoArchivo } from "@/components/campo-archivo";
import {
  AlertCircle,
  Banknote,
  Check,
  Clock,
  CreditCard,
  Loader2,
  Upload,
  XCircle,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { formatearMonto, formatearPrecio, importeParaElCampo } from "@/lib/formato";
import { faltaElComprobante, fueraDelTope as pasaElTope, type FueraDelTope } from "@/lib/pagos/tope-aviso";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import {
  pagarPedido,
  subirComprobante,
  type EstadoPago,
} from "@/app/(public)/pago-actions";
import type { DatosParaTransferir } from "@/lib/dal/pagos";
import { DatosBancarios } from "@/components/pagos/datos-bancarios";
import { caminoDelPago } from "@/lib/pagos/camino";
import type { PAGO, TextosDe } from "@/lib/sitio/editables/compra";
import { rellenar } from "@/lib/sitio/editables/rellenar";

/** Textos y fotos del sitio › Compra y pedido › Pagar un pedido. */
type TextosDelPago = TextosDe<typeof PAGO>;

/**
 * El bloque de pago de la pantalla de confirmación del pedido.
 *
 * Antes decía "te mandamos el enlace por WhatsApp", que era la forma amable de
 * decir que no había forma de pagar. Ahora resuelve los tres caminos del
 * contrato: Mercado Pago, transferencia con comprobante y cuenta corriente.
 *
 * Cuando el cobro corre con el proveedor de demostración lo dice en la cara:
 * nadie tiene que descubrir a mitad de una prueba que ese pago no era real.
 */

export interface EstadoDelPago {
  estado: string;
  proveedor: string;
  monto: number;
  comprobanteUrl: string | null;
  motivoRechazo: string | null;
}

interface Props {
  numero: string;
  /** Token del pedido: es lo que autoriza a pagarlo o a subirle un comprobante. */
  token: string;
  total: number;
  /**
   * Lo que falta cobrar fuera de la cuenta corriente (`sinCobrar` de Go). Un
   * pedido cobrado en el mostrador o con un recibo queda en cero aunque el
   * pago en línea no exista: pedirle que transfiera era cobrarle dos veces
   * (mes simulado, M2S3-010).
   */
  saldo: number;
  /** La etapa del pedido: «Ya estamos preparando» no se le dice a uno entregado. */
  estadoPedido: string;
  medioPago: string | null;
  estadoPago: string;
  cobro: EstadoDelPago | null;
  banco: DatosParaTransferir | null;
  enVivo: boolean;
  /** Hay con qué cobrar en línea: sin eso no se ofrece «Pagar» (M2S2-002). */
  disponible: boolean;
  textos: TextosDelPago;
  /** El número de WhatsApp de la casa, en dígitos: para avisar lo que pasa el tope. */
  whatsapp?: string | null;
  /**
   * Solo para la muestra de Textos y fotos (/muestra/pago): la transferencia
   * abre con el aviso del tope o el del comprobante que falta, que de
   * verdad aparecen recién al tocar «Informar el pago».
   */
  muestra?: AvisoDeMuestra;
}

export type AvisoDeMuestra = "tope" | "sin-archivo";

const inicial: EstadoPago = {};
// Si la acción se corta, el error queda en el formulario con el archivo
// elegido, sin pasar la página a «Se nos rompió algo».
const subir = sinRomper(subirComprobante);

export function BloquePago({
  numero,
  token,
  total,
  saldo,
  estadoPedido,
  medioPago,
  estadoPago,
  cobro,
  banco,
  enVivo,
  disponible,
  textos: tx,
  whatsapp = null,
  muestra,
}: Props) {
  const enCurso = estadoPedido === "pendiente" || estadoPedido === "preparando";
  const rechazado = cobro?.estado === "rechazado";
  const motivo = cobro?.motivoRechazo ?? null;
  // Lo que se pide transferir es lo que falta: una parte ya cobrada no se
  // vuelve a pedir.
  const aPagar = saldo > 0.009 && saldo < total ? saldo : total;
  if (
    estadoPago === "pagado" ||
    (saldo <= 0.009 && cobro?.estado !== "en_revision" && medioPago !== "cuenta_corriente")
  ) {
    return (
      <Card className="border-0 bg-brand-green/5 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-brand-green">
            <Check className="h-4 w-4 text-white" strokeWidth={3} />
          </span>
          <div className="text-sm">
            <p className="font-semibold">{tx.acreditado}</p>
            <p className="text-muted-foreground">
              {rellenar(tx.recibimos, { monto: formatearMonto(cobro?.estado === "aprobado" ? cobro.monto : total) })}
              {enCurso && ` ${tx.preparando}`}
            </p>
          </div>
        </CardContent>
      </Card>
    );
  }

  // Un pedido cancelado (lo venció el plazo, o lo canceló la casa) no se
  // paga: con un pago rechazado seguía ofreciendo «Pagar» y el comprobante.
  if (estadoPedido === "cancelado") {
    return (
      <Card className="border-0 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <XCircle className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <div className="text-[15px]">
            <p className="font-semibold">{tx.cancelado}</p>
            <p className="text-muted-foreground">{tx.canceladoTexto}</p>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (cobro?.estado === "en_revision") {
    return (
      <Card className="border-0 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <Clock className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" />
          <div className="text-sm">
            <p className="font-semibold">{tx.verificando}</p>
            {/* Al que ya retiró no se le promete «arrancamos con el
                pedido» (mes 23): paga lo que se llevó. */}
            <p className="text-muted-foreground">
              {enCurso ? tx.verificandoEnCurso : tx.verificandoTexto}
            </p>
          </div>
        </CardContent>
      </Card>
    );
  }

  // Mercado Pago dijo «pendiente» (efectivo en un punto de pago, o en
  // revisión): no se ofrece pagar de nuevo, y la página se vuelve a pedir
  // sola hasta que llegue el aviso (caso 33). Volver a pagar acá cobraba dos
  // veces.
  if (cobro?.estado === "pendiente" && (cobro.proveedor === "mercado_pago" || cobro.proveedor === "demo")) {
    return (
      <Card className="border-0 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <RefrescarSolo cadaSegundos={30} />
          <Clock className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" />
          <div className="text-[15px]">
            <p className="font-semibold">{tx.pendiente}</p>
            <p className="text-muted-foreground">{tx.pendienteTexto}</p>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (medioPago === "cuenta_corriente") {
    return (
      <Card className="border-0 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <Banknote className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
          <div className="text-sm">
            <p className="font-semibold">{tx.cuenta}</p>
            {/* Prometía «podés cancelarlo cuando quieras desde el portal», y
                el portal no cancela (mes simulado, M2S3-032). */}
            <p className="text-muted-foreground">
              {tx.cuentaTexto}
            </p>
          </div>
        </CardContent>
      </Card>
    );
  }

  // Solo Mercado Pago con con qué cobrar ofrece «Pagar»: débito, crédito y
  // efectivo se pagan al retirar (M2S3-051, ver `caminoDelPago`).
  const camino = caminoDelPago(medioPago, disponible, banco !== null);
  if (camino === "al_retirar") {
    return (
      <Card className="border-0 shadow-sm">
        <CardContent className="flex items-start gap-3 p-5">
          <Banknote className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
          <p className="text-sm text-muted-foreground">
            {tx.alRetirar}
          </p>
        </CardContent>
      </Card>
    );
  }

  if (camino === "transferencia") {
    return (
      <TransferenciaBancaria
        numero={numero}
        token={token}
        total={aPagar}
        banco={banco}
        rechazado={rechazado}
        motivo={motivo}
        tx={tx}
        whatsapp={whatsapp}
        muestra={muestra}
      />
    );
  }

  return (
    <PagoOnline
      numero={numero}
      token={token}
      total={aPagar}
      enVivo={enVivo}
      rechazado={rechazado}
      motivo={motivo}
      banco={banco}
      tx={tx}
      whatsapp={whatsapp}
    />
  );
}

function PagoOnline({
  numero,
  token,
  total,
  enVivo,
  rechazado,
  motivo,
  banco,
  tx,
  whatsapp,
}: {
  tx: TextosDelPago;
  whatsapp: string | null;
  numero: string;
  token: string;
  total: number;
  enVivo: boolean;
  rechazado: boolean;
  motivo: string | null;
  banco: DatosParaTransferir | null;
}) {
  const [estado, accion, pendiente] = useActionState(pagarPedido, inicial);
  // Con el pago rechazado, otra forma de pagar sin rehacer el pedido: la
  // transferencia con su comprobante (caso 33).
  const [transferir, setTransferir] = useState(false);
  if (transferir && banco) {
    return (
      <TransferenciaBancaria
        numero={numero}
        token={token}
        total={total}
        banco={banco}
        rechazado={false}
        motivo={null}
        tx={tx}
        whatsapp={whatsapp}
      />
    );
  }

  return (
    <Card className="border-0 shadow-sm">
      <CardContent className="p-5">
        <div className="mb-4 flex items-center gap-3">
          <CreditCard className="h-5 w-5 shrink-0 text-brand-orange" />
          <div className="text-sm">
            <p className="font-semibold">{tx.mercadoPago}</p>
            <p className="text-muted-foreground">
              {tx.mercadoPagoTexto}
            </p>
          </div>
        </div>

        {rechazado && (
          <p className="mb-3 flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>
              {rellenar(tx.noAprobado, { motivo: motivo ? ` (${motivo})` : "" })}
            </span>
          </p>
        )}

        {estado.error && (
          <p className="mb-3 flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            {estado.error}
          </p>
        )}

        <form action={accion}>
          <input type="hidden" name="numero" value={numero} />
          <input type="hidden" name="token" value={token} />
          <Button
            type="submit"
            disabled={pendiente}
            className="h-12 w-full bg-accion text-base text-white hover:bg-brand-orange-dark"
          >
            {pendiente ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                {tx.abriendo}
              </>
            ) : (
              rellenar(tx.pagar, { monto: formatearMonto(total) })
            )}
          </Button>
        </form>

        {rechazado && banco && (
          <Button
            type="button"
            variant="outline"
            onClick={() => setTransferir(true)}
            className="mt-3 h-12 w-full text-base"
          >
            <Banknote className="mr-2 h-4 w-4" />
            {tx.otraForma}
          </Button>
        )}

        {!enVivo && !estado.error && (
          <p className="mt-3 text-xs text-muted-foreground">
            Los cobros están en modo de prueba: todavía no se cargaron las
            credenciales de Mercado Pago, así que no se mueve plata.
          </p>
        )}
      </CardContent>
    </Card>
  );
}

function TransferenciaBancaria({
  numero,
  token,
  total,
  banco,
  rechazado,
  motivo,
  tx,
  whatsapp,
  muestra,
}: {
  tx: TextosDelPago;
  whatsapp: string | null;
  numero: string;
  token: string;
  total: number;
  banco: DatosParaTransferir | null;
  rechazado: boolean;
  motivo: string | null;
  muestra?: AvisoDeMuestra;
}) {
  const [estado, accion] = useActionState(subir, inicial);
  const [pendiente, empezar] = useTransition();
  const [fueraDelTope, setFueraDelTope] = useState<FueraDelTope | null>(() =>
    muestra === "tope" ? pasaElTope(importeParaElCampo(total * 3), total, { numero, whatsapp, textos: tx }) : null,
  );
  const [sinArchivo, setSinArchivo] = useState(muestra === "sin-archivo");
  const campoMonto = useRef<HTMLInputElement>(null);

  // Con `onSubmit` y no con `action`: con `action`, React vacía el formulario
  // al volver, y un error se llevaba el archivo elegido (H076).
  function enviar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const datos = new FormData(e.currentTarget);
    // Más que el tope lo carga la casa (Go lo frena igual): se avisa antes
    // de subir el archivo. El importe primero y el archivo después, con
    // mensajes propios (sin el `required` del navegador, que frenaba antes).
    const fuera = pasaElTope(String(datos.get("monto") ?? ""), total, { numero, whatsapp, textos: tx });
    setFueraDelTope(fuera);
    if (fuera) {
      // De vuelta al importe: es lo que hay que corregir (o avisar).
      campoMonto.current?.focus();
      return;
    }
    const noHayArchivo = faltaElComprobante(datos);
    setSinArchivo(noHayArchivo);
    if (noHayArchivo) {
      document.getElementById("comprobante")?.focus();
      return;
    }
    empezar(() => accion(datos));
  }
  const error = fueraDelTope?.aviso ?? (sinArchivo ? tx.faltaComprobante : estado.error);

  return (
    <Card className="border-0 shadow-sm">
      <CardContent className="p-5">
        <div className="mb-4 flex items-center gap-3">
          <Banknote className="h-5 w-5 shrink-0 text-brand-orange" />
          <div className="text-sm">
            <p className="font-semibold">
              {rellenar(tx.transferi, { monto: formatearMonto(total) })}
            </p>
            <p className="text-muted-foreground">
              {rellenar(tx.referencia, { numero })}
            </p>
          </div>
        </div>

        {/* El comprobante que no se aceptó, con el motivo (M3S2-014). */}
        {rechazado && !estado.ok && (
          <p role="alert" className="mb-4 flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>
              {rellenar(tx.noAcreditado, { motivo: motivo ? `: ${motivo}` : "" })}
            </span>
          </p>
        )}

        {banco ? (
          <DatosBancarios banco={banco} className="mb-4" />
        ) : null}

        {estado.ok ? (
          <p className="flex items-start gap-2 rounded-lg bg-brand-green/10 p-3 text-sm">
            <Check className="mt-0.5 h-4 w-4 shrink-0 text-brand-green" />
            {estado.ok}
          </p>
        ) : (
          <form onSubmit={enviar} className="space-y-3">
            <input type="hidden" name="numero" value={numero} />
            <input type="hidden" name="token" value={token} />

            {/* Lo que transfirió, por si no es lo que falta: lo de más le
                queda a favor o se le devuelve (Go, deMasDeLaTransferencia). */}
            <div>
              <Label htmlFor="monto-transferido" className="text-sm">
                {tx.cuanto}
              </Label>
              <Input
                ref={campoMonto}
                id="monto-transferido"
                name="monto"
                inputMode="decimal"
                autoComplete="off"
                defaultValue={importeParaElCampo(muestra === "tope" ? total * 3 : total)}
                aria-invalid={fueraDelTope ? true : undefined}
                aria-describedby="monto-transferido-ayuda"
                className="tabular mt-1.5 h-12 text-base"
              />
              <p id="monto-transferido-ayuda" className="mt-1 text-xs text-muted-foreground">{tx.cuantoAyuda}</p>
            </div>

            <div>
              <Label htmlFor="comprobante" className="text-sm">
                {tx.comprobante}
              </Label>
              <CampoArchivo
                id="comprobante"
                name="comprobante"
                accept="image/jpeg,image/png,image/webp,application/pdf"
                invalido={sinArchivo}
                alCambiar={(a) => a && setSinArchivo(false)}
                className="mt-1.5"
              />
              <p className="mt-1 text-xs text-muted-foreground">
                {tx.comprobanteAyuda}
              </p>
            </div>

            {error && (
              <div role="alert" className="space-y-3 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
                <p className="flex items-start gap-2">
                  <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
                  {error}
                </p>
                {fueraDelTope?.enlace && (
                  <BotonWhatsapp enlace={fueraDelTope.enlace} className="w-full">
                    {tx.topeAvisar}
                  </BotonWhatsapp>
                )}
              </div>
            )}

            <Button
              type="submit"
              disabled={pendiente}
              className="h-12 w-full bg-accion text-base text-white hover:bg-brand-orange-dark"
            >
              {pendiente ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {tx.subiendo}
                </>
              ) : (
                <>
                  <Upload className="mr-2 h-4 w-4" />
                  {tx.informar}
                </>
              )}
            </Button>
          </form>
        )}
      </CardContent>
    </Card>
  );
}
