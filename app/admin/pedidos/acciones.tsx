"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { ArrowRight, Ban, FileText, Loader2, PackageX, PenLine, Scissors } from "lucide-react";
import { avanzarPedido, cancelarPedido } from "@/app/admin/ventas-actions";
import { DialogoCobro } from "@/components/cobros/dialogo-cobro";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Confirmar } from "@/components/admin/confirmar";
import { hecho, pregunta } from "@/lib/confirmacion";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { formatearMonto } from "@/components/admin/formato";
import type { MedioDeCobro } from "@/lib/cobros/partes";
import { CampoPin, type Autorizacion } from "@/components/autorizacion/campo-pin";
import { revisarDocumentoDeRetiro } from "@/lib/entregas/documento";
import { conSenal, SIN_SENAL } from "@/lib/sin-senal";

import { pastilla } from "@/components/admin/etiqueta-estado";
import { boton } from "@/components/ui/boton";
import { dondeSeAnulanLosRecibos, RECIBOS_DEL_PEDIDO } from "@/lib/pedidos/recibos";
/** Lo que dice Go (entregas.CorteNoEstaEnElTaller) cuando falta mandar el corte. */
const CORTE_NO_ESTA_EN_EL_TALLER = "cobra un corte que no está en el taller";

type ResultadoDeAvance = { ok?: string; error?: string; autorizacion?: Autorizacion; firmaToken?: string; campo?: string };

const SIGUIENTE: Record<string, string> = {
  pendiente: "Preparar",
  preparando: "Marcar listo",
  listo: "Despachar",
  "en-camino": "Marcar entregado",
};

export function AccionesPedido({
  id,
  estado,
  estadoPago,
  tipoEntrega,
  compacto = false,
  secundario = false,
  cobro,
  sinCobrar,
  pedido,
  cortesSinTerminar = [],
  corteSinOrden = false,
  esperaMercaderia = false,
  acopio = false,
  enLaFicha = false,
  porLlevar = false,
  firmar = null,
  remitoAFirmar = null,
  sinAvance = false,
  fleteSinCotizar = false,
}: {
  id: string;
  estado: string;
  estadoPago: string;
  tipoEntrega: string;
  /** En una tarjeta de tablero los botones ocupan el ancho disponible. */
  compacto?: boolean;
  /**
   * El botón de avanzar sin el naranja de acción: en una lista de cuatro
   * pedidos por preparar, cuatro llamados principales iguales no dicen por
   * dónde empezar (mes simulado, M2S4-047).
   */
  secundario?: boolean;
  /**
   * Para cobrar: con recibo, tenga o no cliente, y el efectivo a la caja de su
   * sucursal (cobros.CobrarPedido). Antes «Cobrar» marcaba el pedido pagado
   * sin recibo ni caja. Sin esto (el depósito, que no mueve plata), el botón
   * no aparece.
   */
  cobro?: { numero: string; aCobrar: number; customerId: string | null; nombre: string; medio?: MedioDeCobro; aFavor?: boolean } | null;
  /**
   * Lo que falta cobrar fuera de la cuenta corriente (`sinCobrar` del
   * pedido, la misma regla que «Me deben»). Con algo, «Marcar entregado»
   * pregunta antes, en el tablero y en el reparto por igual: lo fuerte es
   * «Cobrar y entregar» (el pago contra entrega es lo normal), y entregar sin
   * cobrar queda al lado, sin bloquearse. El servidor deja la firma en el
   * historial igual.
   */
  sinCobrar?: { numero: string; monto: number } | null;
  /**
   * El número (para el título de la confirmación) y quién figura como
   * contacto: precarga «quién retira», que casi siempre es el mismo.
   */
  pedido?: { numero: string; nombre?: string | null };
  /**
   * Los cortes del pedido que todavía no salieron de la máquina: el pedido
   * no se marca listo ni sale (Go lo rechaza). En el lugar del botón va el
   * corte que espera (mes simulado: se marcaba listo con el corte en cola).
   */
  cortesSinTerminar?: string[];
  /**
   * Cobra un corte que no está en el taller (Go, entregas.CorteSinOrden): no
   * se marca listo ni sale. En el lugar del botón, «Mandar a cortar»
   * (decisión del 31/12/2026).
   */
  corteSinOrden?: boolean;
  /**
   * El depósito anotó que falta algo (faltantes): no se marca listo ni sale
   * entero hasta que llegue. En el lugar del botón, lo dice.
   */
  esperaMercaderia?: boolean;
  /**
   * Un acopio en curso: lo que se hace en cada visita es un remito con lo
   * que se lleva, no «Marcar entregado», que se lleva todo lo que queda.
   */
  acopio?: boolean;
  /** En la ficha, «Preparar remito» abre el formulario sin salir de la página. */
  enLaFicha?: boolean;
  /**
   * Queda algo que no salió en ningún remito. Un envío en camino así no se
   * marca entregado (Go lo rechaza: «tiene productos por llevar»): lo que
   * sigue es la firma del remito que va en el camión.
   */
  porLlevar?: boolean;
  /** La firma del remito de envío que está en la calle (la ficha la tiene). */
  firmar?: string | null;
  /**
   * El número de ese remito: el diálogo de entregar lo nombra en el botón
   * de firmar (venía sin decir qué remito faltaba, mes 23).
   */
  remitoAFirmar?: string | null;
  /**
   * En la ficha, cuando lo que sigue es el remito (que va arriba con su
   * «Preparar remito»): el encabezado deja solo el cobro.
   */
  sinAvance?: boolean;
  /**
   * Un envío a una zona «a cotizar» sin flete (M4-077): despachar pregunta
   * antes, con el chip a la vista. Con la regla en «frena», Go no lo deja
   * salir.
   */
  fleteSinCotizar?: boolean;
}) {
  const router = useRouter();
  const [pendiente, startTransition] = useTransition();
  const [confirmando, setConfirmando] = useState(false);
  // «Cobrar y entregar» abre el cobro y, cobrado, entrega.
  const [cobrandoParaEntregar, setCobrandoParaEntregar] = useState(false);
  // Quién retira: el remito que sale al entregar un retiro lo lleva, y el
  // nombre y el documento son obligatorios como en el remito a mano. Se
  // propone una persona y nunca la empresa (`receptorSugerido` de Go): con la
  // razón social del presupuesto, el remito pedía el DNI de una SRL.
  const [receptorNombre, setReceptorNombre] = useState(pedido?.nombre ?? "");
  const [errorNombre, setErrorNombre] = useState<string | null>(null);
  const [receptorDocumento, setReceptorDocumento] = useState("");
  // El error del documento, recién después de intentar (mes simulado 2: se
  // veía apenas se abría el diálogo, antes de tipear nada).
  const [intento, setIntento] = useState(false);
  const [errorDocumento, setErrorDocumento] = useState<string | null>(null);
  // El PIN de un admin para soltar lo que no se cobró, cuando Go lo pide.
  const [pidePin, setPidePin] = useState<Autorizacion | null>(null);

  // Un pedido de retiro no se despacha: el cliente lo busca.
  const etiqueta =
    estado === "listo" && tipoEntrega === "retiro"
      ? "Marcar entregado"
      : SIGUIENTE[estado];

  const entregaUnRetiro = estado === "listo" && tipoEntrega === "retiro";
  const despacha = etiqueta === "Despachar";

  function accion(fn: () => Promise<ResultadoDeAvance>) {
    startTransition(async () => {
      // En la ruta la señal va y viene: sin ella, el aviso lo dice y el
      // diálogo queda como estaba para volver a tocar (E-14).
      const resultado = await conSenal(fn);
      if (resultado.error === SIN_SENAL) {
        toast.error(SIN_SENAL);
        return;
      }
      if (resultado.autorizacion) {
        setPidePin(resultado.autorizacion);
        setConfirmando(true);
        return;
      }
      if (resultado.campo === "receptorNombre") {
        setErrorNombre(resultado.error ?? null);
        setConfirmando(true);
        return;
      }
      if (resultado.campo === "receptorDocumento") {
        setErrorDocumento(resultado.error ?? null);
        setConfirmando(true);
        return;
      }
      if (resultado.error?.includes(CORTE_NO_ESTA_EN_EL_TALLER)) {
        // El freno ofrece lo que lo destraba (31/12/2026).
        toast.error(resultado.error, {
          duration: 15_000,
          action: { label: "Mandar a cortar", onClick: () => router.push(`/admin/cortes/nuevo?pedido=${id}`) },
        });
      } else if (resultado.error) toast.error(resultado.error);
      else {
        setConfirmando(false);
        setPidePin(null);
        // Arriba también en el teléfono: abajo tapaba el botón que sigue
        // («Despachar» → «Marcar entregado») mientras el dedo estaba encima,
        // y el aviso no se iba (jornada del depósito, 5). El diálogo ya cerró.
        toast.success(resultado.ok ?? "Listo.", { position: "top-center" });
        // En un retiro el cliente está ahí: lo que sigue es la firma, en la
        // misma pantalla (mes simulado 2: quedaba «Sin firmar» y se olvidaba).
        if (entregaUnRetiro && resultado.firmaToken) {
          router.push(`/firmar/${resultado.firmaToken}?volver=${encodeURIComponent(`/admin/pedidos/${id}`)}`);
          return;
        }
      }
      // También con error: si fue un 409 («ya estaba en la máquina»), la
      // pantalla tiene que mostrar el estado de verdad.
      router.refresh();
    });
  }

  const esperaCorte =
    cortesSinTerminar.length > 0 && ["Marcar listo", "Despachar", "Marcar entregado"].includes(etiqueta ?? "");
  const esperaFaltante = esperaMercaderia && ["Marcar listo", "Despachar", "Marcar entregado"].includes(etiqueta ?? "");
  const faltaMandarElCorte = corteSinOrden && ["Marcar listo", "Despachar", "Marcar entregado"].includes(etiqueta ?? "");
  // Un acopio que ya empezó a salir se atiende de a remitos, esté como esté
  // el pedido: «Preparar» o «Marcar entregado» se llevaban todo lo que
  // queda (mes simulado, H104). Preparando, no: «Marcar listo» no se lleva
  // nada, y sin él el acopio con un remito parcial quedaba «Preparando» para
  // siempre (mes 23, PED-1153).
  const preparaRemito = acopio && tipoEntrega === "retiro" && ["pendiente", "listo"].includes(estado);
  // El envío en camino con algo por llevar: se firma el remito del camión.
  const esperaFirma = estado === "en-camino" && porLlevar;
  // Lo que falta cobrar se pregunta cuando la mercadería sale: al entregar
  // un retiro y al despachar un envío (mes simulado 2: despachar no
  // preguntaba nada). En camino ya salió.
  const debe = (entregaUnRetiro || despacha) && sinCobrar != null && sinCobrar.monto > 0;
  // El envío en camino con el remito sin firmar: firmarlo es lo principal y
  // entregar sin firma queda al lado (el diálogo venía vacío). Sin remito
  // pendiente, se confirma en el lugar.
  const firmaDelCamion = estado === "en-camino" && !porLlevar && firmar ? firmar : null;
  const avisaFlete = despacha && fleteSinCotizar;
  const preguntar = debe || entregaUnRetiro || firmaDelCamion != null || avisaFlete;
  const numero = pedido?.numero ?? sinCobrar?.numero ?? cobro?.numero;
  // El documento entero se revisa antes de cobrar o entregar, como Go
  // (entregas.RevisarDocumento): uno mal escrito se avisaba recién después
  // de cobrar o de la pregunta «sin cobrar».
  const problemaDocumento = entregaUnRetiro ? revisarDocumentoDeRetiro(receptorDocumento) : null;
  const faltaDocumento = problemaDocumento != null;
  const faltaQuien = entregaUnRetiro && receptorNombre.trim() === "";
  const incompleto = faltaQuien || faltaDocumento;

  function avanzar(pin?: string) {
    return avanzarPedido(id, estado, {
      ...(entregaUnRetiro ? { receptorNombre: receptorNombre.trim(), receptorDocumento: receptorDocumento.trim() } : {}),
      ...(pin ? { pin } : {}),
    });
  }

  const sinCobrarEtiqueta = despacha ? "Despachar sin cobrar" : "Entregar sin cobrar";
  const cobrarEtiqueta = despacha ? "y despachar" : "y entregar";
  const ancho = compacto ? "min-w-0 flex-1 basis-0" : "";

  return (
    <div className={`flex items-center gap-2 ${compacto ? "w-full" : ""}`}>
      {estadoPago !== "pagado" && estado !== "cancelado" && cobro && cobro.aCobrar > 0 && (
        <DialogoCobro
          customerId={cobro.customerId}
          nombre={cobro.nombre}
          aCobrar={cobro.aCobrar}
          medio={cobro.medio}
          pedido={{ id, numero: cobro.numero }}
          aFavor={cobro.aFavor}
          etiqueta="Cobrar"
          claseBoton={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg border px-3 text-base font-medium transition-colors hover:bg-muted ${ancho}`}
        />
      )}

      {sinAvance ? null : preparaRemito ? (
        <Link
          href={enLaFicha ? "?remito=1#remito" : `/admin/pedidos/${id}?remito=1#remito`}
          className={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg boton-accion px-3 text-base font-medium ${ancho}`}
        >
          <FileText className="h-5 w-5" />
          Preparar remito
        </Link>
      ) : esperaFirma ? (
        firmar || !enLaFicha ? (
          <Link
            href={firmar ?? `/admin/pedidos/${id}#remito`}
            className={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg boton-accion px-3 text-base font-medium ${ancho}`}
          >
            <PenLine className="h-5 w-5" aria-hidden="true" />
            Firmar
          </Link>
        ) : null
      ) : esperaFaltante ? (
        <span
          className={`estado-problema inline-flex h-11 items-center justify-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-3 text-base font-medium text-[var(--estado-tinta)] ${ancho}`}
        >
          <PackageX className="h-5 w-5 shrink-0" aria-hidden="true" />
          <span className="truncate">Espera mercadería</span>
        </span>
      ) : faltaMandarElCorte ? (
        <Link
          href={`/admin/cortes/nuevo?pedido=${id}`}
          title="Cobra un corte que no está en el taller"
          className={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg boton-accion px-3 text-base font-medium ${ancho}`}
        >
          <Scissors className="h-5 w-5 shrink-0" aria-hidden="true" />
          <span className="truncate">Mandar a cortar</span>
        </Link>
      ) : esperaCorte ? (
        <span
          className={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg bg-hundida px-3 text-base font-medium text-muted-foreground ${ancho}`}
        >
          <Scissors className="h-5 w-5 shrink-0" aria-hidden="true" />
          <span className="truncate">{cortesSinTerminar.join(", ")}</span>
        </span>
      ) : etiqueta && (
        <button
          onClick={() => {
            if (!preguntar) return accion(() => avanzar());
            setIntento(false);
            setErrorDocumento(null);
            setPidePin(null);
            setConfirmando(true);
          }}
          disabled={pendiente}
          className={`inline-flex h-11 items-center justify-center gap-1.5 rounded-lg ${secundario ? "border bg-card" : "boton-accion"} px-3 text-base font-medium transition-colors disabled:opacity-50 ${ancho}`}
        >
          {pendiente ? (
            <Loader2 className="h-5 w-5 animate-spin" />
          ) : (
            <ArrowRight className="h-5 w-5" />
          )}
          {etiqueta}
        </button>
      )}

      {preguntar && !esperaCorte && !preparaRemito && !esperaFirma && (
        <Dialog open={confirmando} onOpenChange={(abierto) => !pendiente && setConfirmando(abierto)}>
          <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
            <DialogHeader>
              <DialogTitle>
                {debe && sinCobrar ? (
                  <>
                    {sinCobrar.numero} sin cobrar · <span className="tabular">{formatearMonto(sinCobrar.monto)}</span>
                  </>
                ) : entregaUnRetiro ? (
                  "Quién retira"
                ) : despacha ? (
                  <>Despachar {numero && <span className="tabular whitespace-nowrap">{numero}</span>}</>
                ) : (
                  <>Entregar {numero && <span className="tabular whitespace-nowrap">{numero}</span>}</>
                )}
              </DialogTitle>
            </DialogHeader>
            {pidePin ? (
              <CampoPin
                autorizacion={pidePin}
                enviando={pendiente}
                onEnviar={(pin) => accion(() => avanzar(pin))}
                onCancelar={() => {
                  setPidePin(null);
                  setConfirmando(false);
                }}
              />
            ) : firmaDelCamion ? (
              <div className="flex flex-wrap justify-end gap-2 pt-2">
                <button
                  type="button"
                  disabled={pendiente}
                  onClick={() => accion(() => avanzar())}
                  className="inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium hover:bg-hundida disabled:opacity-50"
                >
                  {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
                  Entregar sin firma
                </button>
                <Link
                  href={firmaDelCamion}
                  autoFocus
                  className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium"
                >
                  <PenLine className="h-5 w-5" aria-hidden="true" />
                  {remitoAFirmar ? (
                    <>
                      Firmar <span className="tabular whitespace-nowrap">{remitoAFirmar}</span>
                    </>
                  ) : (
                    "Firmar el remito"
                  )}
                </Link>
              </div>
            ) : (
              /* Un <form>: Enter hace lo principal (entregar, o cobrar y
                 entregar si se debe). */
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  setIntento(true);
                  if (pendiente || incompleto) return;
                  if (debe && sinCobrar && cobro) {
                    setConfirmando(false);
                    setCobrandoParaEntregar(true);
                  } else accion(() => avanzar());
                }}
                className="space-y-3"
                noValidate
              >
                {entregaUnRetiro && (
                  <div className="grid gap-3 sm:grid-cols-2">
                    <label className="grid gap-1.5 text-base font-medium">
                      Nombre y apellido
                      <Input
                        name="receptorNombre"
                        value={receptorNombre}
                        onChange={(e) => {
                          setReceptorNombre(e.target.value);
                          setErrorNombre(null);
                        }}
                        maxLength={120}
                        autoComplete="off"
                        // Vacío, se empieza por el nombre; precargado con la
                        // persona del pedido, lo que falta es el documento.
                        autoFocus={!receptorNombre}
                        aria-invalid={(intento && faltaQuien) || Boolean(errorNombre) || undefined}
                        aria-describedby="falta-quien"
                      />
                    </label>
                    <label className="grid gap-1.5 text-base font-medium">
                      Documento
                      {/* Texto y sin teclado numérico: un pasaporte o una
                          cédula extranjera llevan letras. */}
                      <Input
                        name="receptorDocumento"
                        value={receptorDocumento}
                        onChange={(e) => {
                          setReceptorDocumento(e.target.value);
                          setErrorDocumento(null);
                        }}
                        maxLength={30}
                        autoFocus={Boolean(receptorNombre)}
                        autoComplete="off"
                        aria-invalid={(intento && faltaDocumento) || Boolean(errorDocumento) || undefined}
                        aria-describedby="falta-documento"
                      />
                    </label>
                    {((intento && faltaQuien) || errorNombre) && (
                      <p id="falta-quien" role="alert" className="estado-problema text-sm font-medium sm:col-span-2">
                        {errorNombre ?? "Escribí quién retira: el nombre de la persona que se lleva la mercadería."}
                      </p>
                    )}
                    {((intento && faltaDocumento) || errorDocumento) && (
                      <p id="falta-documento" role="alert" className="estado-problema text-sm font-medium sm:col-span-2">
                        {errorDocumento ?? problemaDocumento}
                      </p>
                    )}
                  </div>
                )}
                {avisaFlete && (
                  <span className={pastilla("problema", "inline-block")}>
                    Flete sin cotizar
                  </span>
                )}
                <div className="flex flex-wrap justify-end gap-2 pt-2">
                  {/* Quien no cobra (el depósito) tiene dos caminos con peso:
                      no soltar la mercadería, que es lo que queda a mano, o
                      soltarla con el PIN de un admin. */}
                  {((debe && !cobro) || (avisaFlete && !debe)) && (
                    <button
                      type="button"
                      autoFocus={!entregaUnRetiro}
                      onClick={() => setConfirmando(false)}
                      className="inline-flex h-11 items-center rounded-lg px-4 text-base font-medium hover:bg-hundida"
                    >
                      Volver
                    </button>
                  )}
                  {debe ? (
                    <button
                      type={cobro ? "button" : "submit"}
                      disabled={pendiente}
                      onClick={
                        cobro
                          ? () => {
                              setIntento(true);
                              if (!incompleto) accion(() => avanzar());
                            }
                          : undefined
                      }
                      className={`inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium disabled:opacity-50 ${
                        cobro ? "hover:bg-hundida" : "estado-problema border"
                      }`}
                    >
                      {pendiente && !cobro && <Loader2 className="h-4 w-4 animate-spin" />}
                      {sinCobrarEtiqueta}
                    </button>
                  ) : (
                    <button
                      type="submit"
                      disabled={pendiente}
                      className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium disabled:opacity-50"
                    >
                      {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
                      {despacha ? "Despachar" : "Entregar y firmar"}
                    </button>
                  )}
                  {/* Cobrar ahí mismo, con recibo. Quien no cobra no ve el
                      cobro. */}
                  {debe && sinCobrar && cobro && (
                    <button
                      type="submit"
                      autoFocus={!entregaUnRetiro}
                      disabled={pendiente}
                      className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium disabled:opacity-50"
                    >
                      Cobrar <span className="tabular">{formatearMonto(sinCobrar.monto)}</span> {cobrarEtiqueta}
                    </button>
                  )}
                </div>
              </form>
            )}
          </DialogContent>
        </Dialog>
      )}

      {debe && sinCobrar && cobro && !esperaFirma && !preparaRemito && (
        <DialogoCobro
          sinBoton
          abierto={cobrandoParaEntregar}
          alCambiarAbierto={setCobrandoParaEntregar}
          customerId={cobro.customerId}
          nombre={cobro.nombre}
          aCobrar={sinCobrar.monto}
          medio={cobro.medio}
          pedido={{ id, numero: cobro.numero }}
          alCobrar={() => accion(() => avanzar())}
        />
      )}
    </div>
  );
}

/**
 * Cancelar el pedido, con el motivo. Libera lo reservado y, si cargó deuda,
 * la devuelve. La acción existía en el servidor y no tenía botón: un pedido
 * que el cliente no quería más quedaba en el tablero para siempre.
 */
export function CancelarPedido({
  id,
  numero,
  cobrado,
  recibos = [],
  customerId = null,
  manejaPlata = false,
  cortesEnCola = [],
  corteAvanzado,
  cobradoAparte,
  remitos = [],
  devolvible = false,
}: {
  id: string;
  numero: string;
  cobrado: boolean;
  /**
   * Los remitos vivos: con mercadería afuera, Go no cancela (primero se
   * anula el remito). En un acopio a medio retirar, lo que queda se devuelve
   * con «Devolver»: el diálogo mandaba a anular el recibo, que devolvía
   * también la plata de lo que el cliente ya se llevó (recorrido del 31/12).
   */
  remitos?: string[];
  /** Si el pedido ofrece «Devolver» (lo que queda en acopio vuelve por ahí). */
  devolvible?: boolean;
  /**
   * Los recibos vivos del pedido: con uno, Go no cancela (primero se anula
   * y se devuelve la plata). El diálogo decía «hay que devolvérsela» y dejaba
   * tocar «Cancelar el pedido», que fallaba.
   */
  recibos?: string[];
  /** La ficha donde se anula el recibo. */
  customerId?: string | null;
  /**
   * Sin cliente, el recibo se anula en la ficha del pedido, y lo hace quien
   * maneja plata (`dondeSeAnulanLosRecibos`).
   */
  manejaPlata?: boolean;
  /** Los cortes que esperan en la cola: se anulan con el pedido (Go, anularLosCortes). */
  cortesEnCola?: string[];
  /**
   * Uno que ya entró a la máquina o se retiró frena la cancelación; uno
   * terminado se cierra con el pedido (sus piezas quedan como retazos).
   */
  corteAvanzado?: { id: string; numero: string; estado: string };
  /**
   * Un corte cuyo trabajo se cobra en un pedido aparte vivo: Go frena hasta
   * cancelar ese. El diálogo anunciaba «También se anula el corte» y fallaba.
   */
  cobradoAparte?: { numero: string; cobraEn: string };
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [motivo, setMotivo] = useState("");
  const [pendiente, startTransition] = useTransition();
  const cierraElCorte = corteAvanzado?.estado === "terminado";
  // En la máquina o retirado, Go frena: el botón quedaba prendido, pedía el
  // motivo y recién al tocarlo decía lo mismo que la franja.
  const frenadoPorElCorte = corteAvanzado != null && !cierraElCorte;
  // Con plata adentro tampoco: un recibo vivo, o el pago en línea del pedido
  // cobrado sin recibo (Go: «primero devolvé el pago»).
  const frenadoPorLaPlata = recibos.length > 0 || cobrado;
  const frenadoPorLosRemitos = remitos.length > 0;
  const frenado = frenadoPorElCorte || frenadoPorLaPlata || frenadoPorLosRemitos || cobradoAparte != null;
  // Dónde se anula el recibo que frena: la ficha del cliente, o (sin
  // cliente) los recibos de esta misma ficha. Decía «Ir a la ficha del
  // cliente» y un pedido sin cliente no tiene ficha (recorrido del 29/12).
  const anulaEn = recibos.length > 0 ? dondeSeAnulanLosRecibos({ customerId, manejaPlata }) : null;
  const [aLosRecibos, setALosRecibos] = useState(false);

  function cancelar() {
    startTransition(async () => {
      const r = await conSenal(() => cancelarPedido(id, motivo.trim() || undefined, cierraElCorte));
      if (r.error) toast.error(r.error);
      else {
        toast.success(r.ok ?? hecho(numero, "cancelado"));
        setAbierto(false);
        router.refresh();
      }
    });
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 items-center gap-1.5 rounded-lg px-3 text-base font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
      >
        <Ban className="h-5 w-5" />
        Cancelar pedido
      </button>
      <Confirmar
        abierto={abierto}
        alCerrar={() => setAbierto(false)}
        titulo={pregunta("cancelar", numero)}
        detalle="Lo reservado vuelve al stock y, si cargó deuda, se descuenta."
        confirmar="Cancelar el pedido"
        irreversible
        pendiente={pendiente}
        deshabilitado={frenado}
        alConfirmar={cancelar}
        focoAlCerrar={
          aLosRecibos
            ? () => {
                setALosRecibos(false);
                const anular = document.querySelector<HTMLElement>(`#${RECIBOS_DEL_PEDIDO} [data-anular-recibo]`);
                anular?.scrollIntoView({ block: "center" });
                return anular;
              }
            : undefined
        }
      >
        {frenadoPorLosRemitos && (
          <p className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]">
            {`Ya se llevó mercadería con ${remitos.length === 1 ? "el remito" : "los remitos"} ${remitos.join(", ")}. `}
            {devolvible
              ? `Lo que queda por retirar se devuelve con «Devolver»; para cancelar todo, primero ${remitos.length === 1 ? "anulá el remito" : "anulá los remitos"}.`
              : `Para cancelar, primero ${remitos.length === 1 ? "anulá el remito" : "anulá los remitos"} en «Entregas y acopio».`}
          </p>
        )}
        {frenadoPorLaPlata && !frenadoPorLosRemitos && (
          <div className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]">
            <p>
              {recibos.length > 0
                ? `Ya se cobró con ${recibos.length === 1 ? "el recibo" : "los recibos"} ${recibos.join(", ")}: primero ${recibos.length === 1 ? "anulalo" : "anulalos"} y devolvé la plata; después cancelá el pedido.`
                : "Ya se cobró sin recibo (una transferencia acreditada o Mercado Pago): primero devolvé el pago y después cancelá el pedido."}
            </p>
            {anulaEn?.en === "cliente" && (
              <Link
                href={anulaEn.href}
                className={boton({ tono: "secundario", tamano: "chico" }, "mt-2 flex w-fit")}
              >
                Ir a la ficha del cliente
              </Link>
            )}
            {anulaEn?.en === "pedido" && (
              // Cierra el diálogo y deja el foco en «Anular» del primer
              // recibo vivo, que queda a la vista.
              <button
                type="button"
                onClick={() => {
                  setALosRecibos(true);
                  setAbierto(false);
                }}
                className={boton({ tono: "secundario", tamano: "chico" }, "mt-2 flex w-fit")}
              >
                {recibos.length === 1 ? "Ir al recibo" : "Ir a los recibos"}
              </button>
            )}
          </div>
        )}
        {corteAvanzado ? (
          <p
            className={`${cierraElCorte ? "estado-espera" : "estado-problema"} rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]`}
          >
            {corteAvanzado.estado === "en-proceso"
              ? `El corte ${corteAvanzado.numero} está en la máquina: volvelo a la cola y después cancelá el pedido.`
              : cierraElCorte
                ? `El corte ${corteAvanzado.numero} ya está terminado: la placa ya se cortó y sale del stock, y sus piezas quedan como retazos.`
                : `El corte ${corteAvanzado.numero} ya se retiró: el cliente se llevó las piezas y el pedido no se cancela.`}
            {corteAvanzado.estado === "en-proceso" && (
              <Link
                href={`/admin/cortes/${corteAvanzado.id}`}
                className={boton({ tono: "secundario", tamano: "chico" }, "mt-2 flex w-fit")}
              >
                <Scissors className="h-4 w-4" />
                Abrir {corteAvanzado.numero}
              </Link>
            )}
          </p>
        ) : cobradoAparte ? (
          <p className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]">
            Lo del corte <span className="whitespace-nowrap">{cobradoAparte.numero}</span> se cobra en{" "}
            <span className="whitespace-nowrap">{cobradoAparte.cobraEn}</span>: primero cancelá{" "}
            <span className="whitespace-nowrap">{cobradoAparte.cobraEn}</span>.
            {/* El camino, como «Ir al recibo»: el diálogo frenaba sin decir
                dónde estaba el otro pedido (recorrido del 29/12). */}
            <Link
              href={`/admin/pedidos?buscar=${encodeURIComponent(cobradoAparte.cobraEn)}`}
              className={boton({ tono: "secundario", tamano: "chico" }, "mt-2 flex w-fit")}
            >
              Ir a {cobradoAparte.cobraEn}
            </Link>
          </p>
        ) : (
          !frenado &&
          cortesEnCola.length > 0 && (
            <p className="estado-espera rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]">
              {cortesEnCola.length === 1
                ? `También se anula el corte ${cortesEnCola[0]}, que está en la cola del taller.`
                : `También se anulan los cortes ${cortesEnCola.join(", ")}, que están en la cola del taller.`}
            </p>
          )
        )}
        {!frenado && (
          <>
            <label htmlFor="motivo-cancelacion" className="text-base font-medium">
              Por qué
            </label>
            <Textarea
              id="motivo-cancelacion"
              value={motivo}
              onChange={(e) => setMotivo(e.target.value)}
              maxLength={500}
              rows={3}
            />
          </>
        )}
      </Confirmar>
    </>
  );
}
