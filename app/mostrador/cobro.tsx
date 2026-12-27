"use client";

import { useEffect, useRef } from "react";
import Link from "next/link";
import { Banknote, ClipboardList, Loader2, Plus, FileText, Printer } from "lucide-react";
import type { PromoVigente } from "@/lib/dal/contenido";
import { formatearMonto, importeDelCampo, importeIlegible } from "@/lib/formato";
import type { TipoDescuento, MedioDeMostrador } from "@/lib/mostrador/importes";
import { medioPermitido } from "@/lib/precios/medio-pago";
import { BuscadorDeCliente, CuitSuelto } from "./cliente";
import {
  MEDIOS_DE_CONTADO,
  type TipoDeOperacion,
  TIPOS_DE_OPERACION,
  esElTipo,
  type ParteDePago,
  type ChequeEnPantalla,
} from "./medios";
import { CamposDeCheque, DatosDeTarjeta, PagoPartido } from "./medios-de-pago";
import { PromosDelBanco } from "./promos";
import { type Cliente, type UltimaVenta, papelDeLaVenta } from "./tipos";
import { cuentaSinConexion } from "@/lib/mostrador/cuenta-sin-conexion";
import { CampoPin, type ADistancia, type Autorizacion } from "@/components/autorizacion/campo-pin";
import { AvisarPorWhatsapp } from "@/components/admin/avisar-por-whatsapp";
import type { AvisoManualListo } from "@/lib/whatsapp/aviso-manual-datos";

export function Cobro({
  cheque,
  onCheque,
  branchId,
  buscarClienteLocal,
  sinFicha = null,
  subtotal,
  descuento,
  etiquetaDelDescuento,
  tipoDesc,
  onTipoDesc,
  valorDesc,
  onValorDesc,
  motivoDesc,
  onMotivoDesc,
  total,
  cliente,
  onCliente,
  otrosPrecios,
  onAplicarPrecios,
  comprobante,
  onComprobante,
  cuit,
  onCuit,
  pideDocumento,
  montoIdentificar,
  cuitMal = false,
  loteObligatorio = true,
  letra,
  medio,
  onMedio,
  listaDeContado,
  aLista,
  onALista,
  recibido,
  onRecibido,
  parteEfectivo,
  cambio,
  faltaRecibido,
  escalaSinCorrer,
  faltaCaja,
  onAbrirCaja,
  enviando,
  puede,
  puedeCobrar,
  onCobrar,
  porAutorizar,
  pidePin,
  onPin,
  onCancelarPin,
  aDistancia,
  aviso,
  ultima,
  ultimaCompacta,
  puedeFacturar,
  acopio,
  onTipo,
  onPartir,
  promos,
  tarjeta,
  onTarjeta,
  partes,
  onPartes,
  restante,
  enLinea,
  onRemito,
  onPresupuesto,
  onSaldo,
  cuentaNoDisponible = null,
  escalaReemplazada = null,
  repetida = null,
  onCobrarRepetida,
  onCancelarRepetida,
  onIrALoQueFalta,
}: {
  /** Sin poder cobrar, lleva el cursor a lo que falta (M2S1-185). */
  onIrALoQueFalta?: () => void;
  /** El saldo del cliente elegido, leído al elegirlo. */
  onSaldo?: (de: string, monto: number) => void;
  /** La cuenta corriente no se puede usar: está bloqueada o no tiene (M3S2-031, M3S3-050). */
  cuentaNoDisponible?: string | null;
  /** El descuento por forma de pago que el tipeado reemplazó: se ve tachado (M2S2-018). */
  escalaReemplazada?: string | null;
  /** Igual a una venta de recién al mismo cliente: se confirma (M3S4-015). */
  repetida?: string | null;
  onCobrarRepetida?: () => void;
  onCancelarRepetida?: () => void;
  subtotal: number;
  descuento: number;
  /** El motivo tipeado o el nombre de la escala de la forma de pago. */
  etiquetaDelDescuento: string;
  tipoDesc: TipoDescuento;
  onTipoDesc: (t: TipoDescuento) => void;
  valorDesc: string;
  onValorDesc: (v: string) => void;
  motivoDesc: string;
  onMotivoDesc: (v: string) => void;
  total: number;
  cliente: Cliente | null;
  onCliente: (c: Cliente | null) => void;
  otrosPrecios: boolean;
  onAplicarPrecios: () => void;
  comprobante: "interno" | "fiscal";
  onComprobante: (c: "interno" | "fiscal") => void;
  cuit: string;
  onCuit: (v: string) => void;
  /** Una B desde el umbral de ARCA: el documento se pide antes de cobrar. */
  pideDocumento: boolean;
  montoIdentificar: number;
  /** Con factura, el CUIT de la ficha no pasa el verificador: no se cobra. */
  cuitMal?: boolean;
  /** Regla lote_y_cupon: si la tarjeta se cobra con lote y cupón. */
  loteObligatorio?: boolean;
  letra: string | null;
  medio: MedioDeMostrador;
  onMedio: (m: MedioDeMostrador) => void;
  /** La lista del cliente le da algo mejor en esta venta: es de contado. */
  listaDeContado: boolean;
  /** La venta va a la lista general aunque el cliente tenga la suya. */
  aLista: boolean;
  /** Pasar la venta a la lista general y volver; nulo sin lista propia. */
  onALista?: () => void;
  recibido: string;
  onRecibido: (v: string) => void;
  /** Lo que se paga en efectivo (con el pago partido, su parte): el vuelto es contra eso. */
  parteEfectivo: number;
  cambio: number | null;
  /** Con cuánto paga no alcanza: cuánto falta (cero si alcanza). */
  faltaRecibido: number;
  /** El descuento por forma de pago que el pago partido deja sin correr. */
  escalaSinCorrer: string | null;
  /**
   * Hay efectivo en el cobro (solo o en una parte del pago partido) y la
   * sucursal no tiene turno abierto: Go lo rechazaría.
   */
  faltaCaja: boolean;
  /** Abre el panel de la caja para abrir el turno y volver a este cobro. */
  onAbrirCaja: () => void;
  enviando: boolean;
  /** Hay algo cargado: alcanza para un presupuesto. */
  puede: boolean;
  /** Además, están los datos que la venta necesita para cobrarse. */
  puedeCobrar: boolean;
  onCobrar: () => void;
  /** Lo que la venta deja de cobrar pasado lo libre: va a pedir el PIN. */
  porAutorizar: number;
  /** Go pidió el PIN de un admin: el campo va en el lugar del botón. */
  pidePin: Autorizacion | null;
  onPin: (pin: string) => void;
  onCancelarPin: () => void;
  /** Pedir la autorización al teléfono de los admins (casos del mostrador, 9 y 10). */
  aDistancia?: ADistancia;
  aviso: { tipo: "ok" | "error"; texto: string; pendiente?: string; vuelto?: number; whatsapp?: AvisoManualListo } | null;
  ultima: UltimaVenta | null;
  /** Ya empezó otra venta: el papel de la anterior queda en un botón. */
  ultimaCompacta: boolean;
  /** Si entra a Facturación: sin eso, «Facturar» no aparece (H022). */
  puedeFacturar: boolean;
  acopio: boolean;
  /** Elegir contado, cuenta corriente o acopio: acomoda el medio de pago. */
  onTipo: (t: TipoDeOperacion) => void;
  /** Abrir el pago partido con dos renglones. */
  onPartir: () => void;
  promos: PromoVigente[];
  tarjeta: { nroLote: string; nroCupon: string; marca: string; cuotas: number };
  onTarjeta: (v: {
    nroLote: string;
    nroCupon: string;
    marca: string;
    cuotas: number;
  }) => void;
  partes: ParteDePago[] | null;
  onPartes: (v: ParteDePago[] | null) => void;
  cheque: ChequeEnPantalla;
  onCheque: (c: ChequeEnPantalla) => void;
  /** Lo que falta repartir en el pago partido. Cero es "cierra". */
  restante: number;
  enLinea: boolean;
  branchId: string;
  /** La copia local del padrón de clientes. */
  buscarClienteLocal: (texto: string) => Cliente[];
  /** El nombre del presupuesto traído sin ficha: la venta sale a ese nombre. */
  sinFicha?: string | null;
  onRemito: () => void;
  onPresupuesto: () => void;
}) {
  /*
   * Sin caja, el botón grande abre la caja: la tecla y el botón hacen lo que
   * el botón dice. Antes había tres avisos de «no hay caja» —la barra, un
   * párrafo rojo acá y el botón apagado— y ninguno la abría (T4, hallazgo 19).
   */
  const alCobrar = faltaCaja ? onAbrirCaja : onCobrar;

  /*
   * El precio de profesional es de contado.
   *
   * `registrarVentaDeMostrador` lo rechaza igual, pero enterarse al cobrar es
   * tarde: hay alguien esperando enfrente y ya se cargó toda la venta. Acá el
   * crédito se apaga apenas se elige el cliente, y el cartel dice cuál es la
   * salida —cobrar a consumidor final, que es precio de catálogo—.
   */
  const precioProfesional = listaDeContado;

  /** La columna de «Cómo paga» no tiene nada: el pago partido lo lleva abajo. */
  const izquierdaVacia =
    partes !== null &&
    medio !== "cuenta_corriente" &&
    !(onALista && (precioProfesional || aLista)) &&
    // Con una parte en efectivo queda «Con cuánto paga» (casos del mostrador, 11).
    !(parteEfectivo > 0);

  /*
   * Lo que mide el pie fijo, para que la página deje ese lugar abajo. Con un
   * `pb-80` fijo, el aviso y el papel de la venta lo hacían más alto y el pie
   * tapaba a medias «Promociones vigentes» (mes simulado).
   */
  const pie = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = pie.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const raiz = document.documentElement;
    const medir = () => raiz.style.setProperty("--pie-del-cobro", `${Math.ceil(el.getBoundingClientRect().height) + 16}px`);
    const observador = new ResizeObserver(medir);
    observador.observe(el);
    medir();
    return () => {
      observador.disconnect();
      raiz.style.removeProperty("--pie-del-cobro");
    };
  }, []);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b border-linea p-4">
        <BuscadorDeCliente
          cliente={cliente}
          onCliente={onCliente}
          branchId={branchId}
          enLinea={enLinea}
          buscarLocal={buscarClienteLocal}
          sinFicha={sinFicha}
          onSaldo={onSaldo}
          aCuenta={medio === "cuenta_corriente" && !partes ? total : (partes?.filter((p) => p.medio === "cuenta_corriente").reduce((s, p) => s + importeDelCampo(p.importe), 0) ?? 0)}
        />
      </div>

      <div className="p-4 lg:min-h-0 lg:flex-1 lg:overflow-y-auto">
        {/*
          Qué clase de operación es. Va primero porque decide el resto: contado
          deja elegir el medio, cuenta corriente lo fija y acopio reserva en vez
          de entregar.

          La clienta pidió "más tipos de factura, como de acopio, cuenta
          corriente, contado". Leído de cerca, no son tipos de comprobante
          fiscal —esos los decide la condición de IVA del cliente y no se
          eligen— sino **tres formas distintas de vender**, y las tres ya
          existían repartidas en controles que no se miraban juntos: un
          checkbox acá, un medio de pago allá.

          Puestas en un solo lugar se elige una vez y la pantalla se acomoda. El
          botón de cobrar y el papel que sale después dicen cuál fue.
        */}
        <p className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
          Tipo de operación
        </p>
        <div
          // «Cuenta corriente» es la más larga: se lleva el sobrante. Con
          // tres tercios iguales se partía en dos renglones a 1024 y se salía
          // de los 44 px del botón (mes simulado, tercera prueba).
          className="mt-2.5 grid grid-cols-[auto_minmax(0,1fr)_auto] gap-2"
          role="group"
          aria-label="Tipo de operación"
        >
          {TIPOS_DE_OPERACION.map((t) => {
            const activo = esElTipo(t.clave, acopio, medio);
            // La cuenta bloqueada, o el cliente sin cuenta, no se ofrece: se
            // elegía y recién al cobrar decía otra cosa (M3S2-031, M3S3-050).
            const apagado = t.clave === "cuenta" && Boolean(cuentaNoDisponible) && !activo;
            return (
              <button
                key={t.clave}
                type="button"
                aria-pressed={activo}
                disabled={apagado}
                onClick={() => onTipo(t.clave)}
                // Una sola línea: con la bajada de cada tarjeta, a 1024 «Qué
                // se lleva» quedaba abajo del pliegue (mes simulado, H276).
                title={apagado ? (cuentaNoDisponible ?? undefined) : t.detalle}
                // Elegido, igual que el medio y el papel: lleno. Con el tinte
                // de antes, en oscuro casi no se distinguía (M2S1-184).
                className={`h-11 whitespace-nowrap rounded-xl border px-3 text-center text-base font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
                  activo
                    ? "border-accion bg-accion text-white"
                    : "border-linea hover:bg-hundida"
                }`}
              >
                {t.texto}
              </button>
            );
          })}
        </div>

        {/*
          Lo que se toca en toda venta, en dos columnas: cómo paga y con cuánto,
          contra el descuento y el papel. En el panel angosto de antes esto era
          una fila atrás de la otra y había que scrollear para llegar al vuelto,
          que es lo último que se tipea antes de cobrar.
        */}
        <div className="mt-5 grid gap-x-4 gap-y-5 xl:grid-cols-2">
          {/* Con el pago partido «Cómo paga» se va a los renglones de abajo y
              la columna quedaba vacía, un hueco al lado del papel y el
              descuento (M2S2-128): sin nada que mostrar no se arma, y el
              papel y el descuento se reparten el ancho. */}
          {!izquierdaVacia && (
          <div className="min-w-0">
            {/* En cuenta corriente no se elige medio: el medio *es* la cuenta
                corriente, y tenerlo dos veces en pantalla era el control
                duplicado que hacía elegir lo mismo dos veces. En su lugar, la
                columna dice a quién se le anota, que es el dato que falta. */}
            {medio === "cuenta_corriente" && (
              <>
                <p className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
                  Se le anota a
                </p>
                {cliente && !enLinea && cuentaSinConexion(cliente) ? (
                  <p className="estado-problema mt-2.5 rounded-xl bg-[var(--estado-fondo)] p-3.5 text-base text-[var(--estado-tinta)]">
                    {cuentaSinConexion(cliente)}
                  </p>
                ) : cliente ? (
                  <p className="mt-2.5 rounded-xl border border-linea p-3.5 text-base">
                    {/* Se lleva la mercadería y el total queda como deuda en su cuenta. */}
                    <span className="font-medium">{cliente.nombre}</span>
                  </p>
                ) : (
                  <p className="estado-espera mt-2.5 rounded-xl bg-[var(--estado-fondo)] p-3.5 text-base text-[var(--estado-tinta)]">
                    Elegí el cliente.{" "}
                    <kbd className="whitespace-nowrap rounded border border-current px-1.5 py-0.5 text-xs">
                      Alt + C
                    </kbd>
                  </p>
                )}
              </>
            )}

            {medio !== "cuenta_corriente" && (
              <>
                {/* Con el pago partido los medios van en cada renglón de
                    abajo: la grilla de arriba quedaba marcada y parecían dos
                    selectores activos (mes simulado, M2S2-128). */}
                {partes === null && (
                  <>
                <p className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
                  Cómo paga
                </p>
                <div className="mt-2.5 grid grid-cols-2 gap-2">
                  {MEDIOS_DE_CONTADO.map(({ valor, texto }, i) => {
                    // El que la lista del cliente no admite no se apaga: al
                    // elegirlo, la venta pasa a precio de lista (M3S4-017).
                    const conLista =
                      precioProfesional && !medioPermitido(valor, true);

                    return (
                      <button
                        key={valor}
                        onClick={() => onMedio(valor)}
                        title={conLista ? "A precio de lista" : `Alt + ${i + 1}`}
                        className={`inline-flex h-12 items-center justify-center gap-1.5 rounded-xl border px-2 text-base font-medium transition-colors ${
                          medio === valor
                            ? "border-accion bg-accion text-white"
                            : conLista
                              ? "border-dashed border-linea text-muted-foreground hover:bg-hundida"
                              : "border-linea hover:bg-hundida"
                        }`}
                      >
                        {texto}
                      </button>
                    );
                  })}
                </div>
                  </>
                )}


                {/* Lo que antes estaba solo en el title, a la vista, y la salida
                    al lado: cobrar a precio de lista sin sacar al cliente
                    (H031). Dice «su lista» y no «profesional»: también es la
                    constructora (H182). */}
                {onALista && (precioProfesional || aLista) && (
                  <div className="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg bg-hundida px-3 py-2">
                    <span className="text-sm text-muted-foreground">
                      {aLista ? "A precio de lista." : "Su lista es de contado."}
                    </span>
                    <button
                      type="button"
                      onClick={onALista}
                      aria-pressed={aLista}
                      data-foco="a-lista"
                      className="inline-flex h-9 items-center rounded-lg bg-background px-3 text-sm font-medium shadow-[var(--sombra-hoja)] transition-colors hover:bg-card"
                    >
                      {aLista ? "Volver a su lista" : "A precio de lista"}
                    </button>
                  </div>
                )}
              </>
            )}

            {parteEfectivo > 0 && (
              <label className="mt-4 block">
                <span className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
                  {partes ? `Con cuánto paga los ${formatearMonto(parteEfectivo)} en efectivo` : "Con cuánto paga"}
                </span>
                <input
                  type="text"
                  inputMode="decimal"
                  aria-label="Con cuánto paga"
                  value={recibido}
                  onChange={(e) => onRecibido(e.target.value)}
                  data-foco="recibido"
                  onKeyDown={(e) => {
                    // Es el último dato de la venta en efectivo: Enter cobra.
                    if (e.key === "Enter") {
                      e.preventDefault();
                      if (faltaCaja) onAbrirCaja();
                      else if (puedeCobrar) onCobrar();
                    }
                  }}
                  placeholder="0"
                  aria-invalid={faltaRecibido > 0 || importeIlegible(recibido) || undefined}
                  className={`tabular mt-1.5 h-14 w-full rounded-xl border bg-background px-3.5 text-right text-2xl font-semibold ${
                    faltaRecibido > 0 ? "border-[var(--estado-acento)] estado-problema" : "border-linea"
                  }`}
                />
                {faltaRecibido > 0 ? (
                  <span className="estado-problema mt-2 flex items-baseline justify-between text-lg font-bold">
                    <span>Faltan</span>
                    <span className="tabular">{formatearMonto(faltaRecibido)}</span>
                  </span>
                ) : cambio !== null && (
                  <span className="mt-2 flex items-baseline justify-between text-lg">
                    <span className="text-muted-foreground">Vuelto</span>
                    <span className="tabular font-bold text-saldo-favor">
                      {formatearMonto(cambio)}
                    </span>
                  </span>
                )}
              </label>
            )}

          </div>
          )}

          <div className={izquierdaVacia ? "min-w-0 gap-x-4 xl:col-span-2 xl:grid xl:grid-cols-2" : "min-w-0"}>
            <div className="min-w-0">
            {/* Antes que el descuento, que es de cada tantas ventas: el papel
                se elige en todas (H276). */}
            <p className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
              Qué se lleva
            </p>
            <div className="mt-2.5 grid grid-cols-2 gap-2">
              <button
                onClick={() => onComprobante("interno")}
                className={`inline-flex h-12 items-center justify-center gap-1.5 rounded-xl border px-2 text-base font-medium transition-colors ${
                  comprobante === "interno"
                    ? "border-accion bg-accion text-white"
                    : "border-linea hover:bg-hundida"
                }`}
              >
                Comprobante
              </button>
              <button
                onClick={() => onComprobante("fiscal")}
                className={`inline-flex h-12 items-center justify-center gap-1.5 rounded-xl border px-2 text-base font-medium transition-colors ${
                  comprobante === "fiscal"
                    ? "border-accion bg-accion text-white"
                    : "border-linea hover:bg-hundida"
                }`}
              >
                {/* La letra la calcula el servidor con la condición de las dos
                    partes. Antes de que conteste se dice "Factura" a secas:
                    mejor eso que anunciar una letra que después cambia. */}
                {letra ? `Factura ${letra}` : "Factura"}
              </button>
            </div>

            {cuitMal && (
              <p role="alert" className="estado-problema mt-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-sm font-medium text-[var(--estado-tinta)]">
                El CUIT de la ficha no es válido.
              </p>
            )}

            {/* Con un cliente sin CUIT el campo vuelve si la venta llega al
                umbral de la B: el documento tipeado es el que va a ARCA. */}
            {comprobante === "fiscal" && (!cliente || (pideDocumento && !cliente.cuit)) && (
              <CuitSuelto
                cuit={cuit}
                onCuit={onCuit}
                enLinea={enLinea}
                onCliente={onCliente}
                obligatorio={pideDocumento}
                desde={montoIdentificar}
              />
            )}
            </div>

            <div className={`min-w-0 ${izquierdaVacia ? "mt-4 xl:mt-0" : "mt-4"}`}>
            <p className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
              Descuento
            </p>
            <div className="mt-2.5 flex gap-2">
              <div className="flex shrink-0 overflow-hidden rounded-lg border border-linea">
                {(["porcentaje", "monto"] as const).map((t) => (
                  <button
                    key={t}
                    onClick={() => onTipoDesc(t)}
                    className={`h-12 px-3.5 text-base font-medium transition-colors ${
                      tipoDesc === t ? "bg-accion text-white" : "hover:bg-hundida"
                    }`}
                  >
                    {t === "porcentaje" ? "%" : "$"}
                  </button>
                ))}
              </div>
              <input
                type="text"
                inputMode="decimal"
                aria-label="Descuento"
                value={valorDesc}
                aria-invalid={importeIlegible(valorDesc) || undefined}
                onChange={(e) => onValorDesc(e.target.value)}
                data-foco="descuento"
                placeholder="0"
                className="tabular h-12 min-w-0 flex-1 rounded-lg border border-linea bg-background px-3 text-right text-base"
              />
            </div>

            {/* El motivo, en su propia línea: al lado del importe no entraba y
                es lo que después explica el descuento en el cierre. */}
            <input
              value={motivoDesc}
              onChange={(e) => onMotivoDesc(e.target.value)}
              placeholder="Motivo del descuento"
              className="mt-2 h-12 w-full rounded-lg border border-linea bg-background px-3 text-base"
            />
            </div>

          </div>
        </div>

        {/* El cheque de un pago de un solo medio. */}
        {!partes && medio === "cheque" && (
          <CamposDeCheque valor={cheque} onCambio={onCheque} />
        )}

        {/* La tarjeta de un pago de un solo medio: marca, lote, cupón y cuotas. */}
        {!partes && (
          <DatosDeTarjeta
            medio={medio}
            tarjeta={tarjeta}
            onTarjeta={onTarjeta}
            total={total}
            obligatorio={loteObligatorio}
          />
        )}

        {/* El pago partido, cada renglón con su medio y su importe. */}
        {partes !== null && (
          <PagoPartido partes={partes} onPartes={onPartes} restante={restante} loteObligatorio={loteObligatorio} />
        )}

        {/* Lo que se consulta de vez en cuando, plegado y junto: partir el pago
            —una venta de cada tantas— y las promociones de los bancos, que se
            abren cuando el cliente pregunta "¿qué promociones tienen?". Están
            para decirlas, no para descontarlas. */}
        <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2">
          {partes === null && (
            <button
              type="button"
              onClick={() => onPartir()}
              className="text-sm font-medium text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
            >
              Partir el pago en más de un medio
            </button>
          )}
          <PromosDelBanco
            promos={promos}
            alAplicar={(p) => {
              onTipoDesc("porcentaje");
              onValorDesc(String(p.porcentaje ?? "").replace(".", ","));
              onMotivoDesc(`Promo ${p.medio}: ${p.titulo}`);
            }}
          />
        </div>

        {otrosPrecios && (
          <div className="estado-info mt-4 rounded-xl bg-[var(--estado-fondo)] p-3.5 text-[var(--estado-tinta)]">
            <p className="text-base leading-relaxed">
              {cliente?.nombre} tiene otra lista de precios. Los productos que ya
              cargaste están a precio de mostrador.
            </p>
            <button
              onClick={onAplicarPrecios}
              className="mt-2.5 inline-flex h-10 items-center rounded-lg bg-[var(--estado-tinta)] px-3.5 text-sm font-semibold text-[var(--estado-fondo)]"
            >
              Aplicar su lista
            </button>
          </div>
        )}


      </div>

      {/* El aviso, el papel de la venta y el total con «Cobrar», juntos. Abajo
          de `lg` van fijos al pie de la pantalla: en la tablet vertical la
          página scrollea, y el aviso que quedaba al final de la página no se
          veía desde los renglones («no pasa nada», revisión del carril F). */}
      <div ref={pie} className="fixed inset-x-0 bottom-0 z-30 bg-card shadow-[0_-8px_24px_rgb(0_0_0/0.08)] lg:static lg:z-auto lg:shadow-none">
      {/* Cómo salió la venta. Fuera del scroll a propósito: un "no se pudo
          cobrar" al final de una columna que hay que scrollear es un aviso que
          nadie lee. */}
      {aviso && (
        <div role="status"
          className={`flex flex-wrap items-baseline justify-between gap-3 border-t border-linea px-4 py-3 text-base ${
            aviso.tipo === "ok" ? "estado-ok" : "estado-problema"
          } bg-[var(--estado-fondo)] text-[var(--estado-tinta)]`}
        >
          <p className="min-w-0">
            {aviso.texto}
            {aviso.pendiente && (
              <span className="estado-espera ml-2 inline rounded-md bg-[var(--estado-fondo)] px-1.5 py-0.5 font-medium text-[var(--estado-tinta)] [box-decoration-break:clone]">
                {aviso.pendiente}
              </span>
            )}
          </p>
          {/* El presupuesto recién emitido se manda desde acá (Alt + W). */}
          {aviso.whatsapp && (
            <div className="w-full">
              <AvisarPorWhatsapp aviso={aviso.whatsapp} atajo compacto />
            </div>
          )}
          {/* El vuelto, grande y hasta la próxima venta: es lo que se cuenta
              con el cliente delante (mes simulado, M2S1-176). */}
          {aviso.vuelto !== undefined && (
            <p className="shrink-0 text-right">
              <span className="block text-sm">Vuelto</span>
              <span className="tabular block text-2xl font-bold">{formatearMonto(aviso.vuelto)}</span>
            </p>
          )}
        </div>
      )}

      {/* El papel de la venta recién cobrada, fuera del scroll.
          Es lo primero que se toca después de cobrar y estaba al final de una
          columna que había que scrollear, con el cliente esperando el ticket en
          la mano. */}
      {ultima && (
        <div className={`flex flex-wrap gap-2 border-t border-linea px-4 ${ultimaCompacta ? "py-2" : "py-3"}`}>
          {/* Si salió factura se imprime la factura, que es el papel que vale.
              Si no, el ticket del pedido, que dice expresamente que no es un
              comprobante fiscal. Las dos rutas piden ids distintos: la primera
              el de la factura, la segunda el del pedido. */}
          <Link
            href={papelDeLaVenta(ultima)}
            target="_blank"
            className={`inline-flex items-center gap-2 rounded-lg border border-linea font-medium transition-colors hover:bg-hundida ${
              ultimaCompacta ? "h-9 px-3 text-sm text-muted-foreground" : "h-11 px-4 text-base"
            }`}
          >
            <Printer className="h-4 w-4 shrink-0" />
            Imprimir {ultima.numero}
            <kbd className="rounded border border-linea px-1.5 py-0.5 text-xs text-muted-foreground">
              Alt + I
            </kbd>
          </Link>
          {!ultima.invoiceId && puedeFacturar && !ultimaCompacta && (
            <Link
              href={`/admin/facturacion?pedido=${ultima.orderId}`}
              target="_blank"
              className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
            >
              <Plus className="h-4 w-4 shrink-0" />
              Facturar
            </Link>
          )}

          {/* El remito del retiro: qué se llevó y si pagó. En un acopio no
              se llevó nada todavía; el retiro se registra en la ficha del
              pedido, que es lo que descuenta el stock. */}
          {ultima.orderId && !ultimaCompacta &&
            (ultima.acopio ? (
              <Link
                href={`/admin/pedidos/${ultima.orderId}`}
                target="_blank"
                className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
              >
                <FileText className="h-4 w-4" />
                Registrar retiro
              </Link>
            ) : ultima.remitoId ? (
              <Link
                href={`/remito/${ultima.remitoId}`}
                target="_blank"
                className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida"
              >
                <Printer className="h-4 w-4" />
                Remito
              </Link>
            ) : (
              <button
                type="button"
                onClick={onRemito}
                disabled={enviando}
                className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida disabled:opacity-50"
              >
                <FileText className="h-4 w-4 shrink-0" />
                Remito
              </button>
            ))}
        </div>
      )}

      <div className="border-t border-linea p-4">
        {descuento > 0 && (
          <>
            <p className="flex items-baseline justify-between text-base text-muted-foreground">
              <span>Subtotal</span>
              <span className="tabular">{formatearMonto(subtotal)}</span>
            </p>
            {/* El motivo se recorta y el importe va entero en su columna: con
                un motivo largo el «−» quedaba en un renglón y el importe en
                otro (mes simulado, M2S1-180 y M3S3-053). */}
            <p className="flex items-baseline justify-between gap-3 text-base">
              <span className="min-w-0 truncate text-muted-foreground" title={etiquetaDelDescuento || undefined}>
                Descuento{etiquetaDelDescuento ? ` · ${etiquetaDelDescuento}` : ""}
              </span>
              <span className="tabular shrink-0 whitespace-nowrap font-semibold text-saldo-favor">
                −{formatearMonto(descuento)}
              </span>
            </p>
            {escalaReemplazada && (
              <p className="truncate text-sm text-muted-foreground line-through">{escalaReemplazada}</p>
            )}
          </>
        )}

        <div className="flex items-baseline justify-between">
          <span className="text-lg font-semibold">Total</span>
          {/* Pasado lo libre, el total se pone naranja y dice cuánto queda
              abajo del precio: se llama al admin mientras se termina de cargar. */}
          <span className="text-right">
            <span
              className={`tabular block text-[34px] font-bold leading-none tracking-tight ${porAutorizar > 0 ? "text-acento-texto" : ""}`}
            >
              {formatearMonto(total)}
            </span>
            {porAutorizar > 0 && !pidePin && (
              <span className="tabular mt-1 block text-sm font-semibold text-acento-texto">
                {formatearMonto(porAutorizar)} abajo del precio · PIN admin
              </span>
            )}
            {escalaSinCorrer && (
              <span className="mt-1 block text-sm text-muted-foreground">Partido: sin «{escalaSinCorrer}»</span>
            )}
          </span>
        </div>

        {/* El PIN de un admin en el lugar del botón: la venta no se corta, no
            abre otra pantalla. Enter reenvía la misma venta y Esc vuelve. */}
        {repetida ? (
          /* Igual a una venta de recién al mismo cliente: se cobra solo si
             quien atiende lo confirma (M3S4-015). */
          <div className="mt-3.5 space-y-2">
            <p role="status" className="text-base font-semibold text-acento-texto">
              Igual a <span className="codigo">{repetida}</span>
            </p>
            <div className="flex gap-2">
              <button
                type="button"
                autoFocus
                onClick={onCancelarRepetida}
                className="inline-flex h-16 min-w-0 flex-1 items-center justify-center rounded-xl border border-linea text-lg font-semibold transition-colors hover:bg-hundida"
              >
                No cobrar
              </button>
              <button
                type="button"
                onClick={onCobrarRepetida}
                disabled={enviando}
                className="inline-flex h-16 min-w-0 flex-1 items-center justify-center rounded-xl bg-accion text-lg font-bold text-white transition-colors hover:bg-accion-hover disabled:opacity-40"
              >
                Cobrar igual
              </button>
            </div>
          </div>
        ) : pidePin ? (
          <div className="mt-3.5">
            <CampoPin
              autorizacion={pidePin}
              enviando={enviando}
              onEnviar={onPin}
              onCancelar={onCancelarPin}
              grande
              aDistancia={aDistancia}
            />
          </div>
        ) : (
        /* Cobrar y el presupuesto en la misma fila: el presupuesto es de cada
            tantas ventas y no necesita el ancho entero, y esos 55 px de alto
            son los que hacían falta arriba. */
        <div className="mt-3.5 flex gap-2">
          <button
            // Sin poder cobrar, el botón lleva a lo que falta, como Ctrl+Enter.
            onClick={() => (faltaCaja || puedeCobrar ? alCobrar() : onIrALoQueFalta?.())}
            disabled={faltaCaja ? enviando : !puedeCobrar && !onIrALoQueFalta}
            aria-disabled={!faltaCaja && !puedeCobrar ? true : undefined}
            data-foco="cobrar"

            // Sin caja es la acción primaria, como cobrar, y no una alarma:
            // abrirla es el primer paso de cada mañana (comité de T4).
            className="inline-flex h-16 min-w-0 flex-1 items-center justify-center gap-2.5 rounded-xl bg-accion text-xl font-bold text-white transition-colors hover:bg-accion-hover disabled:cursor-not-allowed disabled:opacity-40 aria-disabled:opacity-40"

          >
            {enviando ? (
              <Loader2 className="h-6 w-6 animate-spin" />
            ) : faltaCaja ? (
              <>
                <Banknote className="h-6 w-6" />
                Abrir la caja
                <kbd className="rounded border border-white/40 px-1.5 py-0.5 text-xs font-medium">
                  Ctrl + Enter
                </kbd>
              </>
            ) : (
              <>
                {/* A cuenta no se cobra nada: se anota (manual, 28/11). */}
                {acopio ? "Cobrar y dejar en acopio" : medio === "cuenta_corriente" && !partes ? "Anotar a cuenta" : "Cobrar"}
                <kbd className="rounded border border-white/40 px-1.5 py-0.5 text-xs font-medium">
                  Ctrl + Enter
                </kbd>
              </>
            )}
          </button>

          {/* El papel para quien pregunta un precio y se va a pensarlo: mismo
              carro, sin cobrar. Necesita servidor porque numera y arma el PDF. */}
          <button
            type="button"
            onClick={onPresupuesto}
            disabled={!puede || enviando || !enLinea}
            aria-busy={enviando || undefined}
            title={
              !enLinea
                ? "Sin conexión no se puede numerar el presupuesto."
                : "Emitir presupuesto sin cobrar · Alt + U"
            }
            className="inline-flex h-16 w-32 shrink-0 flex-col items-center justify-center gap-1 rounded-xl border border-linea text-sm font-medium transition-colors hover:bg-hundida disabled:cursor-not-allowed disabled:opacity-40"
          >
            {enviando ? <Loader2 className="h-4 w-4 animate-spin" /> : <ClipboardList className="h-4 w-4" />}
            Presupuesto
          </button>
        </div>
        )}
      </div>
      </div>
    </div>
  );
}
