"use client";

import { useActionState, useEffect, useState } from "react";
import {
  AlertCircle,
  Banknote,
  CreditCard,
  Loader2,
  MapPin,
  Plus,
  Receipt,
  Store,
  Truck,
  Wallet,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { formatearPrecio, medidasEnMetros, horarioParaLeer } from "@/lib/formato";
import { PrecioSecundario } from "@/components/precio";
import {
  descuentoPorMedioDePago,
  mediosHabilitados,
  montoDelDescuentoDePago,
  type EscalaDePago,
} from "@/lib/precios/medio-pago";
import { confirmarCompra, type EstadoDeCompra } from "./actions";
import type { ZonaEnvio } from "@/lib/dal/envios";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { FORMULARIO_COMPRA } from "@/lib/sitio/editables/carrito";

type TextosDelFormulario = TextosDe<typeof FORMULARIO_COMPRA> & { subtotal: string };

interface ItemResumen {
  id: string;
  descripcion: string;
  unidad: string;
  cantidad: number;
  subtotal: number;
}

export interface DireccionElegible {
  id: string;
  etiqueta: string;
  calle: string;
  localidad: string;
  notas: string | null;
  predeterminada: boolean;
}

/**
 * Los medios de pago, con sus nombres de Textos y fotos del sitio (20/12/2026:
 * la clienta los cambia y apaga desde el panel). Apagar uno lo saca de esta
 * pantalla; si los apagara todos, se ofrecen igual: un pedido sin forma de
 * pago no se puede confirmar.
 */
function mediosDe(tx: TextosDelFormulario) {
  return [
    { valor: "mercado_pago", titulo: tx.mercadoPago, detalle: tx.mercadoPagoDetalle, icono: CreditCard, mostrar: tx.mercadoPagoMostrar },
    { valor: "transferencia", titulo: tx.transferencia, detalle: tx.transferenciaDetalle, icono: Banknote, mostrar: tx.transferenciaMostrar },
    { valor: "debito", titulo: tx.debito, detalle: tx.debitoDetalle, icono: CreditCard, mostrar: tx.debitoMostrar },
    { valor: "efectivo", titulo: tx.efectivo, detalle: tx.efectivoDetalle, icono: Wallet, mostrar: tx.efectivoMostrar },
  ] as const;
}

export function FormularioDeCompra({
  items,
  subtotal,
  zonas,
  sucursales,
  retiro = [],
  textosRetiro,
  textos: tx,
  datosIniciales,
  cuentaCorriente,
  direcciones,
  escalasDePago,
  precioMayorista,
  pagoOnline,
  hayDatosBancarios,
  reglas,
}: {
  items: ItemResumen[];
  subtotal: number;
  zonas: ZonaEnvio[];
  sucursales: { id: string; nombre: string; direccion: string; horario: string | null }[];
  /**
   * Qué sucursal tiene todo lo del carrito para retirar (sin cantidades). Go
   * lo vuelve a mirar al confirmar, con el candado del stock: esto es para
   * que nadie elija una sucursal sin enterarse de que no tiene.
   */
  retiro?: { sucursalId: string; alcanza: boolean; faltan: string[] }[];
  /** Los textos del aviso (Textos y fotos del sitio › Compra y pedido). */
  textosRetiro: { noTieneTodo: string; falta: string };
  /** Textos y fotos del sitio › Compra y pedido. */
  textos: TextosDelFormulario;
  datosIniciales: { nombre: string; email: string; telefono: string };
  cuentaCorriente: {
    habilitado: boolean;
    disponible: number;
    motivo: string | null;
    /** Sin crédito: lo que ofrece es el saldo a favor del cliente. */
    soloSaldoAFavor: boolean;
    limiteCredito: number;
  };
  direcciones: DireccionElegible[];
  /** Descuentos por forma de pago. El servidor los vuelve a calcular al confirmar. */
  escalasDePago: EscalaDePago[];
  /**
   * Si los precios que se están mostrando son los de una lista diferenciada.
   *
   * Cuando lo son, la tarjeta de crédito y Mercado Pago no se ofrecen: el
   * precio mayorista es de contado. `confirmarCompra` lo vuelve a verificar.
   */
  precioMayorista: boolean;
  /** Hay con qué cobrar en línea: sin eso Mercado Pago no se ofrece (M2S2-002). */
  pagoOnline: boolean;
  /** La casa cargó a dónde transferir: sin eso la transferencia no se ofrece (M3S1-016). */
  hayDatosBancarios: boolean;
  /** Las reglas de /admin/reglas que Go aplica al confirmar (M3S2-013, M3S3-020). */
  reglas: { alFlete: boolean; sinEscalaConLista: boolean };
}) {
  const [estado, accion, pendiente] = useActionState(
    confirmarCompra,
    {} as EstadoDeCompra,
  );

  const [entrega, setEntrega] = useState<"retiro" | "envio">("retiro");
  const noAlcanza = (id: string) => retiro.find((r) => r.sucursalId === id && !r.alcanza);
  // Arranca en la primera sucursal que tiene todo: elegir por defecto una
  // que no tiene era mandar al cliente al rechazo.
  const [sucursalId, setSucursalIdElegida] = useState(
    sucursales.find((s) => !noAlcanza(s.id))?.id ?? sucursales[0]?.id ?? "",
  );
  // El rechazo de la sucursal se muestra junto al selector, hasta que se
  // elige otra o se vuelve a confirmar.
  const [errorVisto, setErrorVisto] = useState<EstadoDeCompra | null>(null);
  const errorDeSucursal = estado.campo === "sucursalId" && errorVisto !== estado ? estado.error : undefined;
  const setSucursalId = (id: string) => {
    setSucursalIdElegida(id);
    setErrorVisto(estado);
  };
  // El botón de confirmar queda lejos del selector (en el teléfono, abajo de
  // todo): sin llevar la vista al aviso, el rechazo no se veía.
  useEffect(() => {
    if (errorDeSucursal) document.getElementById("error-sucursal")?.scrollIntoView({ behavior: "smooth", block: "center" });
  }, [errorDeSucursal]);
  const [zonaId, setZonaId] = useState(zonas[0]?.id ?? "");
  const posibles = mediosHabilitados(mediosDe(tx), precioMayorista).filter(
    (m) =>
      (m.valor !== "mercado_pago" || pagoOnline) &&
      (m.valor !== "transferencia" || hayDatosBancarios),
  );
  const prendidos = posibles.filter((m) => m.mostrar !== "no");
  const medios = prendidos.length > 0 ? prendidos : posibles;
  // Tipado como string y no como la unión de `MEDIOS`: la cuenta corriente es
  // una opción más de esta pantalla y no sale de esa lista. Arranca sin
  // elegir: quedaba marcado Mercado Pago y, sin cuenta corriente a la vista,
  // salía un pedido que no se podía pagar (mes simulado, M3S1-031).
  const [medioPago, setMedioPago] = useState<string>("");
  const [faltaMedio, setFaltaMedio] = useState(false);
  const elegirMedio = (m: string) => {
    setMedioPago(m);
    setFaltaMedio(false);
  };
  // Pasado el límite, la cuenta corriente se ve apagada con su motivo en vez
  // de desaparecer (M3S1-031).
  const cuentaApagada =
    !cuentaCorriente.habilitado && cuentaCorriente.limiteCredito > 0 && cuentaCorriente.motivo !== null;

  // Dirección guardada elegida. Arranca en la predeterminada, que es el caso
  // habitual: se compra para el mismo lugar de siempre.
  const [direccionId, setDireccionId] = useState(
    direcciones.find((d) => d.predeterminada)?.id ?? direcciones[0]?.id ?? "",
  );
  const guardada = direcciones.find((d) => d.id === direccionId);

  const zona = zonas.find((z) => z.id === zonaId);
  const envioGratis =
    zona !== undefined &&
    zona.envioGratisDesde > 0 &&
    subtotal >= zona.envioGratisDesde;
  // Espeja `calcularEnvio`, que es lo que se cobra de verdad al confirmar.
  const costoEnvio =
    entrega === "envio" && zona && !zona.aCotizar
      ? envioGratis
        ? 0
        : zona.costo
      : 0;

  // El descuento va sobre la mercadería, y sobre el flete con la regla
  // descuento_al_flete. Es el mismo cálculo que hace `confirmarCompra`
  // (CuentasDeLaCompraCon); acá solo se muestra.
  const baseEscala = subtotal + (reglas.alFlete ? costoEnvio : 0);
  const escala =
    precioMayorista && reglas.sinEscalaConLista
      ? null
      : descuentoPorMedioDePago(escalasDePago, medioPago, baseEscala);
  const descuento = escala
    ? montoDelDescuentoDePago(baseEscala, escala.porcentaje)
    : 0;

  const total = subtotal - descuento + costoEnvio;

  return (
    <form
      action={accion}
      onSubmit={(e) => {
        if (medioPago) return;
        e.preventDefault();
        setFaltaMedio(true);
        document.getElementById("como-pagas")?.scrollIntoView({ behavior: "smooth", block: "center" });
      }}
      className="grid gap-6 lg:grid-cols-[1fr_360px]"
    >
      <input type="hidden" name="entrega" value={entrega} />
      <input type="hidden" name="sucursalId" value={sucursalId} />
      <input type="hidden" name="zonaId" value={entrega === "envio" ? zonaId : ""} />
      <input type="hidden" name="medioPago" value={medioPago} />

      <div className="space-y-4">
        {estado.error && estado.campo !== "sucursalId" && (
          <p
            role="alert"
            className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive"
          >
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            {estado.error}
          </p>
        )}

        {/* Datos */}
        <Card className="rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <CardContent className="px-6 py-[22px]">
            <TituloPaso numero={1}>{tx.pasoDatos}</TituloPaso>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="nombre">{tx.nombre}</Label>
                <Input
                  className="h-12"
                  id="nombre"
                  name="nombre"
                  key={`nombre-${estado.intento ?? 0}`}
                  defaultValue={estado.datos?.nombre ?? datosIniciales.nombre}
                  required
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="telefono">{tx.telefono}</Label>
                <Input
                  className="h-12"
                  id="telefono"
                  name="telefono"
                  inputMode="tel"
                  key={`telefono-${estado.intento ?? 0}`}
                  defaultValue={estado.datos?.telefono ?? datosIniciales.telefono}
                  placeholder={tx.telefonoEjemplo}
                  required
                />
              </div>
              <div className="space-y-2 sm:col-span-2">
                <Label htmlFor="email">{tx.correo}</Label>
                <Input
                  className="h-12"
                  id="email"
                  name="email"
                  type="email"
                  key={`email-${estado.intento ?? 0}`}
                  defaultValue={estado.datos?.email ?? datosIniciales.email}
                  required
                />
                <p className="text-xs text-muted-foreground">
                  {tx.correoAyuda}
                </p>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Entrega */}
        <Card className="rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <CardContent className="px-6 py-[22px]">
            <TituloPaso numero={2}>{tx.pasoEntrega}</TituloPaso>

            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              <OpcionGrande
                activa={entrega === "retiro"}
                onClick={() => setEntrega("retiro")}
                icono={Store}
                titulo={tx.retiro}
                detalle={tx.retiroDetalle}
              />
              <OpcionGrande
                activa={entrega === "envio"}
                onClick={() => setEntrega("envio")}
                icono={Truck}
                titulo={tx.envio}
                detalle={tx.envioDetalle}
              />
            </div>

            {entrega === "retiro" ? (
              <div className="mt-4 space-y-2">
                {sucursales.map((s) => {
                  const falta = noAlcanza(s.id);
                  return (
                    <OpcionLista
                      key={s.id}
                      activa={sucursalId === s.id}
                      onClick={() => setSucursalId(s.id)}
                      titulo={s.nombre}
                      detalle={s.direccion}
                      extra={s.horario ? horarioParaLeer(s.horario) : undefined}
                      aviso={
                        falta
                          ? falta.faltan.length > 0
                            ? `${textosRetiro.noTieneTodo} · ${rellenar(textosRetiro.falta, { productos: falta.faltan.join(", ") })}`
                            : textosRetiro.noTieneTodo
                          : undefined
                      }
                    />
                  );
                })}
                {errorDeSucursal && (
                  <p
                    id="error-sucursal"
                    role="alert"
                    className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive"
                  >
                    <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
                    {errorDeSucursal}
                  </p>
                )}
              </div>
            ) : (
              <div className="mt-4 space-y-4">
                <div className="space-y-2">
                  {zonas.map((z) => {
                    const gratis =
                      z.envioGratisDesde > 0 && subtotal >= z.envioGratisDesde;
                    return (
                      <OpcionLista
                        key={z.id}
                        activa={zonaId === z.id}
                        onClick={() => setZonaId(z.id)}
                        titulo={z.nombre}
                        detalle={z.demoraEstimada ?? ""}
                        valor={
                          z.aCotizar
                            ? tx.aCotizar
                            : gratis
                              ? tx.sinCargo
                              : formatearPrecio(String(z.costo))
                        }
                        nota={
                          !z.aCotizar && !gratis && z.envioGratisDesde > 0
                            ? rellenar(tx.gratisDesde, { monto: formatearPrecio(String(z.envioGratisDesde)) })
                            : undefined
                        }
                      />
                    );
                  })}
                  {/* Una sola vez para todas las zonas a cotizar, no en
                      cada tarjeta (M2S2-112), y solo con una de ellas
                      elegida: con la de tarifa fija el resumen ya suma el
                      envío (M4-055). */}
                  {zona?.aCotizar && (
                    <p className="px-1 text-[13.5px] text-acento-texto">
                      {tx.fleteAlConfirmar}
                    </p>
                  )}
                </div>

                {/* Direcciones guardadas: para quien ya compró, elegir una es
                    un click en vez de volver a escribir la obra entera. */}
                {direcciones.length > 0 && (
                  <div className="space-y-2">
                    <Label>{tx.direcciones}</Label>
                    <div className="space-y-2">
                      {direcciones.map((d) => (
                        <OpcionLista
                          key={d.id}
                          activa={direccionId === d.id}
                          onClick={() => setDireccionId(d.id)}
                          titulo={d.etiqueta}
                          detalle={`${d.calle}, ${d.localidad}`}
                          icono={MapPin}
                        />
                      ))}
                      <OpcionLista
                        activa={direccionId === ""}
                        onClick={() => setDireccionId("")}
                        titulo={tx.otraDireccion}
                        detalle={tx.otraDireccionDetalle}
                        icono={Plus}
                      />
                    </div>
                  </div>
                )}

                <div className="space-y-2">
                  <Label htmlFor="direccion">{tx.direccion}</Label>
                  <Input
                    id="direccion"
                    name="direccion"
                    // `key` fuerza a React a rehacer el campo cuando cambia la
                    // dirección elegida: sin eso, el `defaultValue` nuevo no se
                    // refleja y el pedido sale con la dirección anterior.
                    key={`${direccionId}-${estado.intento ?? 0}`}
                    defaultValue={
                      estado.datos?.direccion
                        ? estado.datos.direccion
                        : guardada
                        ? `${guardada.calle}, ${guardada.localidad}${
                            guardada.notas ? ` (${guardada.notas})` : ""
                          }`
                        : ""
                    }
                    placeholder={tx.direccionEjemplo}
                    required={entrega === "envio"}
                  />
                </div>
              </div>
            )}
          </CardContent>
        </Card>

        {/* Pago */}
        <Card id="como-pagas" className="rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <CardContent className="px-6 py-[22px]">
            <TituloPaso numero={3}>{tx.pasoPago}</TituloPaso>
            {/* El aviso del precio de profesional nombraba cuotas que no se
                ofrecen y callaba la cuenta corriente: los medios que se ven
                ya son los que valen (M3S2-058). */}
            <div className="mt-4 space-y-2">
              {medios.map((m) => (
                <OpcionLista
                  key={m.valor}
                  activa={medioPago === m.valor}
                  onClick={() => elegirMedio(m.valor)}
                  titulo={m.titulo}
                  detalle={m.detalle}
                  icono={m.icono}
                />
              ))}
              {/* La cuenta corriente se ofrece solo a quien la tiene
                  habilitada, y con el margen que le queda a la vista. La
                  acción lo vuelve a verificar al confirmar. */}
              {cuentaCorriente.habilitado && (
                <OpcionLista
                  activa={medioPago === "cuenta_corriente"}
                  onClick={() => elegirMedio("cuenta_corriente")}
                  titulo={cuentaCorriente.soloSaldoAFavor ? tx.saldoAFavor : tx.cuentaCorriente}
                  detalle={rellenar(cuentaCorriente.soloSaldoAFavor ? tx.saldoDisponible : tx.cuentaDisponible, {
                    monto: formatearPrecio(cuentaCorriente.disponible),
                  })}
                  icono={Receipt}
                />
              )}
              {cuentaApagada && (
                <OpcionLista
                  activa={false}
                  deshabilitada
                  onClick={() => {}}
                  titulo={tx.cuentaCorriente}
                  detalle={cuentaCorriente.motivo ?? ""}
                  icono={Receipt}
                />
              )}
            </div>
            {faltaMedio && (
              <p role="alert" className="mt-3 flex items-center gap-2 text-sm font-medium text-destructive">
                <AlertCircle className="h-4 w-4 shrink-0" />
                {tx.faltaMedio}
              </p>
            )}

            {/* El saldo a favor que no alcanza no se esconde sin decir nada:
                el cliente sabe que lo tiene y lo va a buscar. */}
            {!cuentaCorriente.habilitado &&
              cuentaCorriente.soloSaldoAFavor &&
              cuentaCorriente.disponible > 0 && (
                <p className="mt-3 rounded-lg bg-sitio-alt px-3.5 py-2.5 text-sm text-texto-2">
                  {rellenar(tx.saldoNoAlcanza, { monto: formatearPrecio(cuentaCorriente.disponible) })}
                </p>
              )}

            {medioPago === "cuenta_corriente" &&
              cuentaCorriente.habilitado &&
              total > cuentaCorriente.disponible && (
                <p
                  role="alert"
                  className="mt-3 rounded-lg bg-brand-red/10 px-3.5 py-2.5 text-sm text-brand-red"
                >
                  {rellenar(tx.superaCredito, { monto: formatearPrecio(total - cuentaCorriente.disponible) })}
                </p>
              )}
          </CardContent>
        </Card>

        <Card className="rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <CardContent className="px-6 py-[22px]">
            <TituloPaso numero={4}>{tx.pasoNotas}</TituloPaso>
            <Textarea
              id="notas"
              name="notas"
              // Lo tipeado vuelve después de un rechazo (ver EstadoDeCompra.datos).
              key={`notas-${estado.intento ?? 0}`}
              defaultValue={estado.datos?.notas ?? ""}
              rows={3}
              className="mt-4 min-h-24"
              placeholder={tx.notasEjemplo}
            />
          </CardContent>
        </Card>
      </div>

      {/* Resumen */}
      <aside className="lg:sticky lg:top-[92px] lg:self-start">
        <Card className="rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <CardContent className="px-6 py-[22px]">
            <h2 className="mb-4 text-xs font-bold uppercase tracking-[0.1em] text-texto-3">
              {tx.tuPedido}
            </h2>

            <ul className="space-y-2.5 border-b pb-4">
              {items.map((item) => (
                <li key={item.id} className="flex justify-between gap-3 text-sm">
                  <span className="min-w-0">
                    <span className="tabular text-muted-foreground">
                      {item.cantidad}×
                    </span>{" "}
                    {medidasEnMetros(item.descripcion)}
                  </span>
                  <span className="tabular shrink-0">
                    {formatearPrecio(String(item.subtotal))}
                  </span>
                </li>
              ))}
            </ul>

            <dl className="space-y-2 py-4 text-sm">
              <div className="flex justify-between">
                <dt className="text-muted-foreground">{tx.subtotal}</dt>
                <dd className="tabular">{formatearPrecio(String(subtotal))}</dd>
              </div>
              {/* Es plata a favor: en el color del saldo a favor, no en el
                  rojo de las deudas y los errores (M3S3-047). */}
              {escala && descuento > 0 && (
                <div className="flex justify-between font-medium text-saldo-favor">
                  <dt>{escala.etiqueta || `Descuento ${escala.porcentaje}%`}</dt>
                  <dd className="tabular">
                    − {formatearPrecio(String(descuento))}
                  </dd>
                </div>
              )}
              <div className="flex justify-between">
                <dt className="text-muted-foreground">{tx.envioResumen}</dt>
                {/* La letra de los números solo para el importe: «Retirás
                    vos» en monoespaciada parecía código (M3S3-047). */}
                <dd className={entrega === "envio" && !zona?.aCotizar && !envioGratis ? "tabular" : ""}>
                  {entrega === "retiro"
                    ? tx.retirasVos
                    : zona?.aCotizar
                      ? tx.aCotizar
                      : envioGratis
                        ? tx.sinCargo
                        : formatearPrecio(String(costoEnvio))}
                </dd>
              </div>
            </dl>

            <div className="flex items-baseline justify-between border-t pt-4">
              <span className="font-semibold">{tx.total}</span>
              <span className="tabular text-2xl font-bold">
                {formatearPrecio(String(total))}
              </span>
            </div>

            {/* Ley 27.743: se informa el neto junto al precio final, que es el
                que efectivamente se cobra. */}
            <PrecioSecundario precioFinal={total} className="mt-1 text-right" />

            <Button
              type="submit"
              size="lg"
              disabled={pendiente}
              className="mt-6 w-full boton-accion"
            >
              {pendiente ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  {tx.confirmando}
                </>
              ) : (
                tx.confirmar
              )}
            </Button>

            <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
              {tx.letraChica}
            </p>
          </CardContent>
        </Card>
      </aside>
    </form>
  );
}

/**
 * Título de sección con su número.
 *
 * Confirmar la compra son cuatro pasos, y numerarlos dice cuántos faltan sin una barra
 * de progreso aparte. El número va en monoespaciada como el resto de las
 * cifras del sitio.
 */
function TituloPaso({
  numero,
  children,
}: {
  numero: number;
  children: React.ReactNode;
}) {
  return (
    <h2 className="flex items-center gap-2.5 text-[19px] font-bold tracking-[-0.02em]">
      <span
        className="tabular flex h-[26px] w-[26px] items-center justify-center rounded-full bg-oscuro-marca text-[13px] text-white"
        aria-hidden="true"
      >
        {numero}
      </span>
      {children}
    </h2>
  );
}

function OpcionGrande({
  activa,
  onClick,
  icono: Icono,
  titulo,
  detalle,
}: {
  activa: boolean;
  onClick: () => void;
  icono: React.ElementType;
  titulo: string;
  detalle: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={activa}
      className={`flex items-center gap-3 rounded-xl p-4 text-left transition-colors ${
        activa
          ? "border-[1.5px] border-accion bg-naranja-tenue"
          : "border border-linea hover:border-accion/40"
      }`}
    >
      <Icono
        className={`h-6 w-6 shrink-0 ${activa ? "text-acento-texto" : "text-texto-3"}`}
      />
      <span>
        <span className="block font-medium">{titulo}</span>
        <span className="block text-[13.5px] text-texto-2">{detalle}</span>
      </span>
    </button>
  );
}

function OpcionLista({
  activa,
  deshabilitada = false,
  onClick,
  titulo,
  detalle,
  valor,
  nota,
  extra,
  aviso,
  icono: Icono,
}: {
  activa: boolean;
  deshabilitada?: boolean;
  onClick: () => void;
  titulo: string;
  detalle: string;
  valor?: string;
  nota?: string;
  extra?: string;
  /** Algo que conviene saber antes de elegirla (la sucursal que no tiene todo). */
  aviso?: string;
  icono?: React.ElementType;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={activa}
      disabled={deshabilitada}
      className={`flex w-full items-center gap-3 rounded-xl px-4 py-3 text-left transition-colors ${
        activa
          ? "border-[1.5px] border-accion bg-naranja-tenue"
          : deshabilitada
            ? "cursor-not-allowed border border-dashed border-linea opacity-70"
            : "border border-linea hover:border-accion/40"
      }`}
    >
      <span
        className={`flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-full ${
          activa
            ? "border-[5px] border-accion"
            : "border-2 border-texto-3/50"
        }`}
        aria-hidden="true"
      />

      {Icono && <Icono className="h-5 w-5 shrink-0 text-texto-3" />}

      <span className="min-w-0 flex-1">
        <span className="block font-medium">{titulo}</span>
        {detalle && (
          <span className="block text-[13.5px] text-texto-2">{detalle}</span>
        )}
        {extra && (
          <span className="block text-[13.5px] text-texto-2">{extra}</span>
        )}
        {nota && (
          <span className="block text-[13.5px] text-acento-texto">{nota}</span>
        )}
        {aviso && (
          <span className="mt-0.5 flex items-start gap-1.5 text-[13.5px] font-medium text-brand-orange-dark">
            <AlertCircle className="mt-[3px] h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            {aviso}
          </span>
        )}
      </span>

      {valor && (
        <span className="tabular shrink-0 text-sm font-medium">{valor}</span>
      )}
    </button>
  );
}
