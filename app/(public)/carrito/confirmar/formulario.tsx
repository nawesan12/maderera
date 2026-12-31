"use client";

import { cloneElement, useActionState, useEffect, useId, useRef, useState } from "react";
import {
  AlertCircle,
  Banknote,
  Building2,
  ChevronUp,
  Clock,
  CreditCard,
  Loader2,
  MapPin,
  PenLine,
  Plus,
  Receipt,
  Scissors,
  Store,
  Truck,
  User,
  Wallet,
} from "lucide-react";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { formatearPrecio, medidasEnMetros, horarioParaLeer } from "@/lib/formato";
import { PrecioSecundario } from "@/components/precio";
import {
  descuentoPorMedioDePago,
  mediosHabilitados,
  montoDelDescuentoDePago,
  type EscalaDePago,
} from "@/lib/precios/medio-pago";
import { listoParaRetirar, nombreDelDia } from "@/lib/checkout/estimado";
import {
  primerError,
  validarCompra,
  type CampoDeLaCompra,
  type ErroresDeLaCompra,
} from "@/lib/checkout/validar";
import {
  CONDICIONES_CON_CUIT,
  PROVINCIAS,
  cuitMientrasSeEscribe,
  problemaDelCuit,
  type CampoDeFactura,
  type CondicionConCuit,
  type DatosDeFactura,
} from "@/lib/checkout/factura";
import { soloDigitos } from "@/lib/cuit";
import { formatearCuit } from "@/lib/formato";
import { confirmarCompra, type EstadoDeCompra } from "./actions";
import {
  guardarBorrador,
  leerBorrador,
  restaurarBorrador,
  textoDeDireccion,
  type Borrador,
} from "@/lib/checkout/borrador";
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
  /** Un corte a medida: va con su ícono, no es un producto con cantidad. */
  esCorte?: boolean;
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

const ID_DE_CAMPO: Record<CampoDeLaCompra, string> = {
  nombre: "nombre",
  telefono: "telefono",
  email: "email",
  sucursalId: "sucursal-elegida",
  zonaId: "zona-elegida",
  direccion: "direccion",
  medioPago: "medio-elegido",
  facturaCuit: "facturaCuit",
  facturaRazonSocial: "facturaRazonSocial",
  facturaCondicionIva: "facturaCondicionIva",
  facturaCalle: "facturaCalle",
  facturaLocalidad: "facturaLocalidad",
  facturaProvincia: "facturaProvincia",
  facturaCodigoPostal: "facturaCodigoPostal",
  facturaEmail: "facturaEmail",
};

/** El select nativo con el relieve de los campos: anda igual en cualquier teléfono. */
const CLASE_SELECT =
  "h-12 w-full min-w-0 rounded-lg border border-input bg-transparent px-2.5 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring dark:bg-input/30";
/** Con una dirección guardada elegida, el error de la dirección va en ese grupo. */
const ID_DIRECCIONES_GUARDADAS = "direcciones-guardadas";

export function FormularioDeCompra({
  items,
  subtotal,
  ahorroPorVolumen = 0,
  hayCortes = false,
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
  duenio,
  factura,
}: {
  items: ItemResumen[];
  subtotal: number;
  /** Lo que ya descontó la escala por cantidad (está adentro del subtotal). */
  ahorroPorVolumen?: number;
  /** Hay un corte a medida: el retiro espera al taller. */
  hayCortes?: boolean;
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
   * Si los precios que se están mostrando son los de una lista diferenciada:
   * la tarjeta de crédito y Mercado Pago no se ofrecen, el precio mayorista
   * es de contado. Go lo vuelve a verificar.
   */
  precioMayorista: boolean;
  /** Hay con qué cobrar en línea: sin eso Mercado Pago no se ofrece (M2S2-002). */
  pagoOnline: boolean;
  /** La casa cargó a dónde transferir: sin eso la transferencia no se ofrece (M3S1-016). */
  hayDatosBancarios: boolean;
  /** Las reglas de /admin/reglas que Go aplica al confirmar (M3S2-013, M3S3-020). */
  reglas: { alFlete: boolean; sinEscalaConLista: boolean };
  /**
   * De quién es el borrador guardado en el navegador: el id de la sesión o
   * «anon». Lo de otra persona no se restaura (compu compartida).
   */
  duenio: string;
  /**
   * «¿Qué factura necesitás?»: lo precargado (lo último que pidió la cuenta,
   * o su ficha), el CUIT de la ficha para avisar si escribe otro, y qué
   * letra sale con cada condición. Go valida todo de nuevo.
   */
  factura: { inicial: DatosDeFactura; cuitDeLaFicha: string; letras: Record<string, string> };
}) {
  const [estado, accion, pendiente] = useActionState(confirmarCompra, {} as EstadoDeCompra);

  const noAlcanza = (id: string) => retiro.find((r) => r.sucursalId === id && !r.alcanza);
  const sucursalQueTiene = sucursales.find((s) => !noAlcanza(s.id))?.id ?? sucursales[0]?.id ?? "";
  const predeterminada = direcciones.find((d) => d.predeterminada) ?? direcciones[0];
  // Nunca más largo que lo que acepta Go: con una nota larga, la compra se
  // rechazaba sobre un campo que no se ve.
  const textoDe = (d: DireccionElegible | undefined) => (d ? textoDeDireccion(d) : "");

  const posibles = mediosHabilitados(mediosDe(tx), precioMayorista).filter(
    (m) => (m.valor !== "mercado_pago" || pagoOnline) && (m.valor !== "transferencia" || hayDatosBancarios),
  );
  const prendidos = posibles.filter((m) => m.mostrar !== "no");
  const medios = prendidos.length > 0 ? prendidos : posibles;

  const [b, setB] = useState<Borrador>({
    entrega: "retiro",
    // Arranca en la primera sucursal que tiene todo: elegir por defecto una
    // que no tiene era mandar al cliente al rechazo.
    sucursalId: sucursalQueTiene,
    zonaId: zonas[0]?.id ?? "",
    direccionId: predeterminada?.id ?? "",
    direccion: textoDe(predeterminada),
    // Arranca sin elegir: quedaba marcado Mercado Pago y, sin cuenta
    // corriente a la vista, salía un pedido que no se podía pagar (M3S1-031).
    medioPago: "",
    nombre: datosIniciales.nombre,
    telefono: datosIniciales.telefono,
    email: datosIniciales.email,
    notas: "",
  });
  // Recién se guarda después de restaurar: si no, la primera pasada (y la
  // doble de React en desarrollo) pisaba lo guardado con lo de arranque.
  const [restaurado, setRestaurado] = useState(false);
  // Lo guardado vuelve después de hidratar (el servidor no lo conoce). Lo que
  // ya no existe —una sucursal, una zona, un medio apagado— no se restaura,
  // y lo que trae la sesión (nombre, teléfono, correo) no se pisa.
  useEffect(() => {
    const g = leerBorrador(duenio);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- idem: marca que ya se leyó lo guardado
    setRestaurado(true);
    if (Object.keys(g).length === 0) return;
    setB((v) =>
      restaurarBorrador(v, g, {
        sucursales: sucursales.map((s) => s.id),
        zonas: zonas.map((z) => z.id),
        direcciones: direcciones.map((d) => ({ id: d.id, texto: textoDe(d) })),
        medios: [...medios.map((m) => m.valor), ...(cuentaCorriente.habilitado ? ["cuenta_corriente"] : [])],
        sesion: datosIniciales,
      }),
    );
    // Solo al montar.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    if (restaurado) guardarBorrador(b, duenio);
  }, [b, restaurado, duenio]);
  const [f, setF] = useState<DatosDeFactura>(factura.inicial);
  const ponerF = <K extends keyof DatosDeFactura>(k: K, v: DatosDeFactura[K], campo?: CampoDeFactura) => {
    setF((x) => ({ ...x, [k]: v }));
    if (!campo) return;
    setErrores((e) => {
      if (!e[campo]) return e;
      const n = { ...e };
      delete n[campo];
      return n;
    });
  };
  const conCuit = f.tipo === "cuit";
  const letra = conCuit ? (factura.letras[f.condicionIva] ?? "A") : (factura.letras.consumidor_final ?? "B");
  const cuitTipeado = soloDigitos(f.cuit);
  // Otro CUIT que el de su cuenta: la cuenta no cambia, y se lo decimos.
  const otroCuit = conCuit && factura.cuitDeLaFicha !== "" && cuitTipeado.length === 11 && cuitTipeado !== factura.cuitDeLaFicha;
  const nombresDeCondicion: Record<CondicionConCuit, string> = {
    responsable_inscripto: tx.facturaInscripto,
    monotributista: tx.facturaMonotributo,
    exento: tx.facturaExento,
  };

  const poner = <K extends keyof Borrador>(k: K, v: Borrador[K]) => {
    setB((x) => ({ ...x, [k]: v }));
    setErrores((e) => {
      const campo = (k === "direccionId" ? "direccion" : k) as CampoDeLaCompra;
      if (!e[campo]) return e;
      const n = { ...e };
      delete n[campo];
      return n;
    });
  };

  // Los errores, al lado de cada campo. Los de Go (estado.campo) se suman a
  // los de la pantalla hasta que se toca ese campo o se vuelve a confirmar.
  const [errores, setErrores] = useState<ErroresDeLaCompra>({});
  const [intentoVisto, setIntentoVisto] = useState<number | undefined>(undefined);
  if (estado.intento !== intentoVisto) {
    setIntentoVisto(estado.intento);
    if (estado.campo && estado.error) setErrores({ [estado.campo]: estado.error });
  }
  const errorGeneral = estado.error && !estado.campo && estado.intento === intentoVisto ? estado.error : undefined;
  // Con una dirección guardada elegida no hay campo de dirección: su error
  // (de Go) va en el grupo de las guardadas.
  const conGuardada = b.entrega === "envio" && direcciones.length > 0 && b.direccionId !== "";
  const idDeCampo = (c: CampoDeLaCompra) =>
    c === "direccion" && conGuardada ? ID_DIRECCIONES_GUARDADAS : ID_DE_CAMPO[c];
  useEffect(() => {
    const c = primerError(errores);
    if (!c || estado.campo !== c) return;
    const el = document.getElementById(idDeCampo(c));
    el?.focus();
    el?.scrollIntoView({ behavior: "smooth", block: "center" });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- solo cuando llega un error nuevo
  }, [errores, estado.campo]);
  // El error sin campo va en la franja de arriba: en el teléfono, con la
  // barra fija abajo, nadie la veía. Se la lleva a la vista y se le da el foco.
  const franjaDeError = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (!errorGeneral) return;
    franjaDeError.current?.focus();
    franjaDeError.current?.scrollIntoView({ behavior: "smooth", block: "center" });
  }, [errorGeneral, estado.intento]);

  // Con todos los datos ya conocidos (sesión con teléfono), la tarjeta los
  // muestra en un renglón y se abren solo si hay que cambiarlos.
  const conocidos =
    datosIniciales.nombre.trim().length >= 2 && datosIniciales.telefono.trim().length >= 6 && datosIniciales.email.includes("@");
  const [editarDatos, setEditarDatos] = useState(!conocidos);
  const datosAbiertos = editarDatos || Boolean(errores.nombre || errores.telefono || errores.email);

  const [conNota, setConNota] = useState(false);
  const notaAbierta = conNota || b.notas.length > 0;

  // El estimado se calcula en el navegador: es la hora de quien compra, y el
  // servidor corre en UTC.
  const [estimado, setEstimado] = useState<string | null>(null);
  useEffect(() => {
    const e = listoParaRetirar(new Date());
    // eslint-disable-next-line react-hooks/set-state-in-effect -- la hora del navegador, no la del servidor (UTC)
    setEstimado(rellenar(tx.listoDesde, { dia: nombreDelDia(e), hora: e.hora }));
  }, [tx.listoDesde]);

  // Pasado el límite, la cuenta corriente se ve apagada con su motivo en vez
  // de desaparecer (M3S1-031).
  const cuentaApagada = !cuentaCorriente.habilitado && cuentaCorriente.limiteCredito > 0 && cuentaCorriente.motivo !== null;

  const zona = zonas.find((z) => z.id === b.zonaId);
  const envioGratis = zona !== undefined && zona.envioGratisDesde > 0 && subtotal >= zona.envioGratisDesde;
  // Espeja `calcularEnvio`, que es lo que se cobra de verdad al confirmar.
  const costoEnvio = b.entrega === "envio" && zona && !zona.aCotizar ? (envioGratis ? 0 : zona.costo) : 0;

  // El descuento va sobre la mercadería, y sobre el flete con la regla
  // descuento_al_flete. Es el mismo cálculo de Go (CuentasDeLaCompraCon);
  // acá solo se muestra.
  const baseEscala = subtotal + (reglas.alFlete ? costoEnvio : 0);
  const escalaDe = (medio: string) =>
    precioMayorista && reglas.sinEscalaConLista ? null : descuentoPorMedioDePago(escalasDePago, medio, baseEscala);
  const escala = escalaDe(b.medioPago);
  const descuento = escala ? montoDelDescuentoDePago(baseEscala, escala.porcentaje) : 0;
  const total = subtotal - descuento + costoEnvio;

  const enviando = useRef(false);
  useEffect(() => {
    if (!pendiente) enviando.current = false;
  }, [pendiente]);

  const sucursal = sucursales.find((s) => s.id === b.sucursalId);
  const faltaEnLaElegida = b.entrega === "retiro" ? noAlcanza(b.sucursalId) : undefined;
  const cuando =
    b.entrega === "retiro"
      ? hayCortes
        ? tx.conCorte
        : faltaEnLaElegida
          ? null
          : estimado
      : zona?.demoraEstimada && !zona.aCotizar
        ? zona.demoraEstimada
        : tx.envioCoordinamos;

  const [detalleAbierto, setDetalleAbierto] = useState(false);
  const idDetalle = useId();
  const cantidadDeRenglones = items.length;

  const resumen = (
    <ResumenDelPedido
      tx={tx}
      items={items}
      subtotal={subtotal}
      total={total}
      ahorroPorVolumen={ahorroPorVolumen}
      escala={escala && descuento > 0 ? { etiqueta: escala.etiqueta || `Descuento ${escala.porcentaje}%`, monto: descuento } : null}
      envio={
        b.entrega === "retiro"
          ? { texto: tx.retirasVos, importe: false }
          : zona?.aCotizar
            ? { texto: tx.aCotizar, importe: false }
            : envioGratis
              ? { texto: tx.sinCargo, importe: false }
              : { texto: formatearPrecio(String(costoEnvio)), importe: true }
      }
      factura={conCuit && f.razonSocial.trim() ? rellenar(tx.facturaResumen, { letra, razon: f.razonSocial.trim() }) : null}
      cuando={
        cuando
          ? {
              donde: b.entrega === "retiro" ? (sucursal?.nombre ?? "") : (zona?.nombre ?? ""),
              texto: cuando,
              icono: b.entrega === "retiro" ? (hayCortes ? Scissors : Store) : Truck,
            }
          : null
      }
    />
  );

  const boton = (
    <button
      type="submit"
      disabled={pendiente}
      aria-disabled={pendiente}
      className="boton-accion inline-flex h-[52px] w-full items-center justify-center gap-2 rounded-[12px] px-5 text-[16.5px] font-semibold disabled:opacity-80"
    >
      {pendiente ? (
        <>
          <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
          {tx.confirmando}
        </>
      ) : (
        tx.confirmar
      )}
    </button>
  );
  const letraChica = b.medioPago === "mercado_pago" ? tx.letraChicaMercadoPago : tx.letraChica;

  return (
    <form
      action={accion}
      noValidate
      onSubmit={(e) => {
        // El botón de confirmar no se toca dos veces: el segundo envío se
        // frena acá antes de que `pendiente` llegue a apagar el botón, y Go
        // además bloquea el carrito (dos clics hacen un pedido).
        if (enviando.current) {
          e.preventDefault();
          return;
        }
        const encontrados = validarCompra(b, { faltaMedio: tx.faltaMedio }, f);
        const primero = primerError(encontrados);
        if (primero) {
          e.preventDefault();
          setErrores(encontrados);
          if (primero === "nombre" || primero === "telefono" || primero === "email") setEditarDatos(true);
          // Después de pintar: el campo puede estar recién abierto.
          requestAnimationFrame(() => {
            const el = document.getElementById(idDeCampo(primero));
            el?.focus();
            el?.scrollIntoView({ behavior: "smooth", block: "center" });
          });
          return;
        }
        enviando.current = true;
        setErrores({});
      }}
      className="grid gap-6 pb-36 lg:grid-cols-[minmax(0,1fr)_380px] lg:items-start lg:gap-8 lg:pb-0"
    >
      <input type="hidden" name="entrega" value={b.entrega} />
      <input type="hidden" name="sucursalId" value={b.entrega === "retiro" ? b.sucursalId : ""} />
      <input type="hidden" name="zonaId" value={b.entrega === "envio" ? b.zonaId : ""} />
      <input type="hidden" name="medioPago" value={b.medioPago} />
      <input type="hidden" name="factura" value={f.tipo} />
      {/* Lo que se ve: si un precio subió con la página abierta, Go no
          confirma a ciegas (checkout.TotalVisto). */}
      <input type="hidden" name="totalVisto" value={String(total)} />
      {!datosAbiertos && (
        <>
          <input type="hidden" name="nombre" value={b.nombre} />
          <input type="hidden" name="telefono" value={b.telefono} />
          <input type="hidden" name="email" value={b.email} />
        </>
      )}

      <div className="min-w-0 space-y-5">
        {(errorGeneral || Object.keys(errores).length > 1) && (
          <p
            ref={franjaDeError}
            role="alert"
            tabIndex={-1}
            className="flex scroll-mt-24 items-start gap-2.5 rounded-[12px] bg-destructive/8 px-4 py-3 text-[15px] font-medium text-destructive outline-none"
          >
            <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
            {errorGeneral ?? tx.revisa}
          </p>
        )}

        {/* 1. Cómo lo recibís */}
        <Seccion numero={1} titulo={tx.pasoEntrega} id="como-lo-recibis">
          <div role="radiogroup" aria-label={tx.pasoEntrega} className="grid grid-cols-2 gap-3">
            <OpcionGrande
              nombre="entrega-opcion"
              valor="retiro"
              elegida={b.entrega === "retiro"}
              onElegir={() => poner("entrega", "retiro")}
              icono={Store}
              titulo={tx.retiro}
              detalle={tx.retiroDetalle}
            />
            <OpcionGrande
              nombre="entrega-opcion"
              valor="envio"
              elegida={b.entrega === "envio"}
              onElegir={() => poner("entrega", "envio")}
              icono={Truck}
              titulo={tx.envio}
              detalle={tx.envioDetalle}
            />
          </div>

          {b.entrega === "retiro" ? (
            <Grupo id={ID_DE_CAMPO.sucursalId} etiqueta={tx.retiro} error={errores.sucursalId} className="mt-4">
              {sucursales.map((s) => {
                const falta = noAlcanza(s.id);
                return (
                  <Opcion
                    key={s.id}
                    nombre="sucursal-opcion"
                    valor={s.id}
                    elegida={b.sucursalId === s.id}
                    onElegir={() => poner("sucursalId", s.id)}
                    titulo={s.nombre}
                    lineas={[s.direccion, s.horario ? horarioParaLeer(s.horario) : null]}
                    estado={
                      falta
                        ? {
                            tono: "aviso",
                            texto:
                              falta.faltan.length > 0
                                ? `${textosRetiro.noTieneTodo} · ${rellenar(textosRetiro.falta, { productos: falta.faltan.join(", ") })}`
                                : textosRetiro.noTieneTodo,
                          }
                        : retiro.length > 0
                          ? { tono: "bien", texto: tx.stockTodo }
                          : undefined
                    }
                  />
                );
              })}
            </Grupo>
          ) : (
            <div className="mt-4 space-y-4">
              <Grupo id={ID_DE_CAMPO.zonaId} etiqueta={tx.envio} error={errores.zonaId}>
                {zonas.map((z) => {
                  const gratis = z.envioGratisDesde > 0 && subtotal >= z.envioGratisDesde;
                  return (
                    <Opcion
                      key={z.id}
                      nombre="zona-opcion"
                      valor={z.id}
                      elegida={b.zonaId === z.id}
                      onElegir={() => poner("zonaId", z.id)}
                      titulo={z.nombre}
                      lineas={[
                        z.demoraEstimada ?? null,
                        !z.aCotizar && !gratis && z.envioGratisDesde > 0
                          ? rellenar(tx.gratisDesde, { monto: formatearPrecio(String(z.envioGratisDesde)) })
                          : null,
                      ]}
                      valorDerecha={z.aCotizar ? tx.aCotizar : gratis ? tx.sinCargo : formatearPrecio(String(z.costo))}
                    />
                  );
                })}
              </Grupo>
              {/* Una sola vez y solo con una zona a cotizar elegida: con la
                  de tarifa fija el resumen ya suma el envío (M4-055). */}
              {zona?.aCotizar && (
                <p className="tarjeta-hundida flex items-start gap-3 rounded-[12px] px-4 py-3.5 text-[15px] text-texto-2">
                  <Truck className="mt-0.5 h-5 w-5 shrink-0 text-acento-texto" aria-hidden="true" />
                  {tx.fleteExplicado}
                </p>
              )}

              {/* Direcciones guardadas: para quien ya compró, elegir una es
                  un toque en vez de volver a escribir la obra entera. */}
              {direcciones.length > 0 && (
                <div className="space-y-2.5">
                  <p className="text-[15px] font-semibold">{tx.direcciones}</p>
                  <Grupo
                    id={ID_DIRECCIONES_GUARDADAS}
                    etiqueta={tx.direcciones}
                    error={b.direccionId !== "" ? errores.direccion : undefined}
                  >
                    {direcciones.map((d) => (
                      <Opcion
                        key={d.id}
                        nombre="direccion-opcion"
                        valor={d.id}
                        elegida={b.direccionId === d.id}
                        onElegir={() => {
                          poner("direccionId", d.id);
                          poner("direccion", textoDe(d));
                        }}
                        titulo={d.etiqueta}
                        lineas={[`${d.calle}, ${d.localidad}`]}
                        icono={MapPin}
                      />
                    ))}
                    <Opcion
                      nombre="direccion-opcion"
                      valor=""
                      elegida={b.direccionId === ""}
                      onElegir={() => {
                        poner("direccionId", "");
                        poner("direccion", "");
                      }}
                      titulo={tx.otraDireccion}
                      lineas={[]}
                      icono={Plus}
                    />
                  </Grupo>
                </div>
              )}

              {(direcciones.length === 0 || b.direccionId === "") && (
                <Campo id="direccion" etiqueta={tx.direccion} error={errores.direccion}>
                  <Input
                    id="direccion"
                    name="direccion"
                    autoComplete="street-address"
                    value={b.direccion}
                    onChange={(e) => poner("direccion", e.target.value)}
                    placeholder={tx.direccionEjemplo}
                    maxLength={240}
                    className="h-12 text-base"
                    aria-invalid={errores.direccion ? true : undefined}
                    aria-describedby={errores.direccion ? "direccion-error" : undefined}
                  />
                </Campo>
              )}
              {direcciones.length > 0 && b.direccionId !== "" && <input type="hidden" name="direccion" value={b.direccion} />}
            </div>
          )}

          {/* La nota es para pocos: abierta solo a pedido (menos campos). */}
          <div className="mt-4">
            {notaAbierta ? (
              <Campo id="notas" etiqueta={tx.pasoNotas}>
                <Textarea
                  id="notas"
                  name="notas"
                  value={b.notas}
                  onChange={(e) => poner("notas", e.target.value)}
                  rows={3}
                  maxLength={600}
                  className="min-h-24 text-base"
                  placeholder={tx.notasEjemplo}
                  autoFocus={conNota && b.notas === ""}
                />
              </Campo>
            ) : (
              <button
                type="button"
                onClick={() => setConNota(true)}
                className="inline-flex min-h-11 items-center gap-2 rounded-[10px] px-1 text-[15px] font-semibold text-acento-texto hover:underline"
              >
                <PenLine className="h-4 w-4" aria-hidden="true" />
                {tx.agregarNota}
              </button>
            )}
          </div>
        </Seccion>

        {/* 2. Tus datos */}
        <Seccion numero={2} titulo={tx.pasoDatos} id="tus-datos">
          {datosAbiertos ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <Campo id="nombre" etiqueta={tx.nombre} error={errores.nombre} className="sm:col-span-2">
                <Input
                  id="nombre"
                  name="nombre"
                  autoComplete="name"
                  value={b.nombre}
                  onChange={(e) => poner("nombre", e.target.value)}
                  maxLength={120}
                  className="h-12 text-base"
                  aria-invalid={errores.nombre ? true : undefined}
                  aria-describedby={errores.nombre ? "nombre-error" : undefined}
                />
              </Campo>
              <Campo id="telefono" etiqueta={tx.telefono} error={errores.telefono}>
                <Input
                  id="telefono"
                  name="telefono"
                  type="tel"
                  inputMode="tel"
                  autoComplete="tel"
                  value={b.telefono}
                  onChange={(e) => poner("telefono", e.target.value)}
                  placeholder={tx.telefonoEjemplo}
                  maxLength={40}
                  className="h-12 text-base"
                  aria-invalid={errores.telefono ? true : undefined}
                  aria-describedby={errores.telefono ? "telefono-error" : undefined}
                />
              </Campo>
              <Campo id="email" etiqueta={tx.correo} error={errores.email} ayuda={tx.correoAyuda}>
                <Input
                  id="email"
                  name="email"
                  type="email"
                  inputMode="email"
                  autoComplete="email"
                  value={b.email}
                  onChange={(e) => poner("email", e.target.value)}
                  className="h-12 text-base"
                  aria-invalid={errores.email ? true : undefined}
                  aria-describedby={errores.email ? "email-error" : "email-ayuda"}
                />
              </Campo>
            </div>
          ) : (
            <div className="flex items-start justify-between gap-4">
              <div className="min-w-0 text-[15.5px] leading-relaxed">
                <p className="font-semibold">{b.nombre}</p>
                <p className="tabular text-texto-2">{b.telefono}</p>
                <p className="break-all text-texto-2">{b.email}</p>
              </div>
              <button
                type="button"
                onClick={() => setEditarDatos(true)}
                className="inline-flex h-11 shrink-0 items-center rounded-[10px] px-3 text-[15px] font-semibold text-acento-texto hover:bg-sitio-alt"
              >
                {tx.cambiarDatos}
              </button>
            </div>
          )}

          {/* La factura: consumidor final (B, lo de siempre) o a un CUIT.
              Go valida el CUIT con su verificador y guarda todo en el pedido. */}
          <div className="mt-6 border-t border-linea-suave pt-6">
            <h3 id="factura-titulo" className="text-[17px] font-bold tracking-[-0.01em]">
              {tx.facturaTitulo}
            </h3>
            <div role="radiogroup" aria-labelledby="factura-titulo" className="mt-3 grid grid-cols-2 gap-3">
              <OpcionGrande
                nombre="factura-opcion"
                valor="consumidor_final"
                elegida={!conCuit}
                onElegir={() => ponerF("tipo", "consumidor_final")}
                icono={User}
                titulo={tx.facturaFinal}
                detalle={tx.facturaFinalDetalle}
              />
              <OpcionGrande
                nombre="factura-opcion"
                valor="cuit"
                elegida={conCuit}
                onElegir={() => ponerF("tipo", "cuit")}
                icono={Building2}
                titulo={tx.facturaCuit}
                detalle={tx.facturaCuitDetalle}
              />
            </div>

            {conCuit && (
              <div className="mt-4 grid gap-4 sm:grid-cols-2">
                <Campo id="facturaCuit" etiqueta={tx.facturaCampoCuit} error={errores.facturaCuit}>
                  <Input
                    id="facturaCuit"
                    name="facturaCuit"
                    inputMode="numeric"
                    autoComplete="off"
                    value={f.cuit}
                    onChange={(e) => ponerF("cuit", cuitMientrasSeEscribe(e.target.value), "facturaCuit")}
                    onBlur={() => {
                      const p = f.cuit.trim() ? problemaDelCuit(f.cuit) : null;
                      if (p) setErrores((e) => ({ ...e, facturaCuit: p }));
                    }}
                    placeholder="30-12345678-9"
                    maxLength={20}
                    className="tabular h-12 text-base"
                    aria-invalid={errores.facturaCuit ? true : undefined}
                    aria-describedby={errores.facturaCuit ? "facturaCuit-error" : undefined}
                  />
                </Campo>
                <Campo id="facturaCondicionIva" etiqueta={tx.facturaCampoCondicion} error={errores.facturaCondicionIva}>
                  <select
                    id="facturaCondicionIva"
                    name="facturaCondicionIva"
                    value={f.condicionIva}
                    onChange={(e) => ponerF("condicionIva", e.target.value as CondicionConCuit, "facturaCondicionIva")}
                    className={CLASE_SELECT}
                    aria-invalid={errores.facturaCondicionIva ? true : undefined}
                    aria-describedby={errores.facturaCondicionIva ? "facturaCondicionIva-error" : "factura-letra"}
                  >
                    {CONDICIONES_CON_CUIT.map((c) => (
                      <option key={c} value={c}>
                        {nombresDeCondicion[c]}
                      </option>
                    ))}
                  </select>
                </Campo>
                {otroCuit && (
                  <p
                    role="status"
                    className="tarjeta-hundida flex items-start gap-2.5 rounded-[12px] px-4 py-3 text-[14.5px] text-texto-2 sm:col-span-2"
                  >
                    <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange-dark" aria-hidden="true" />
                    {rellenar(tx.facturaOtroCuit, { cuit: formatearCuit(factura.cuitDeLaFicha) })}
                  </p>
                )}
                <Campo id="facturaRazonSocial" etiqueta={tx.facturaCampoRazon} error={errores.facturaRazonSocial} className="sm:col-span-2">
                  <Input
                    id="facturaRazonSocial"
                    name="facturaRazonSocial"
                    autoComplete="organization"
                    value={f.razonSocial}
                    onChange={(e) => ponerF("razonSocial", e.target.value, "facturaRazonSocial")}
                    maxLength={160}
                    className="h-12 text-base"
                    aria-invalid={errores.facturaRazonSocial ? true : undefined}
                    aria-describedby={errores.facturaRazonSocial ? "facturaRazonSocial-error" : undefined}
                  />
                </Campo>
                <Campo id="facturaCalle" etiqueta={tx.facturaCampoCalle} error={errores.facturaCalle} className="sm:col-span-2">
                  <Input
                    id="facturaCalle"
                    name="facturaCalle"
                    autoComplete="billing street-address"
                    value={f.calle}
                    onChange={(e) => ponerF("calle", e.target.value, "facturaCalle")}
                    maxLength={160}
                    className="h-12 text-base"
                    aria-invalid={errores.facturaCalle ? true : undefined}
                    aria-describedby={errores.facturaCalle ? "facturaCalle-error" : undefined}
                  />
                </Campo>
                <Campo id="facturaLocalidad" etiqueta={tx.facturaCampoLocalidad} error={errores.facturaLocalidad}>
                  <Input
                    id="facturaLocalidad"
                    name="facturaLocalidad"
                    autoComplete="billing address-level2"
                    value={f.localidad}
                    onChange={(e) => ponerF("localidad", e.target.value, "facturaLocalidad")}
                    maxLength={80}
                    className="h-12 text-base"
                    aria-invalid={errores.facturaLocalidad ? true : undefined}
                    aria-describedby={errores.facturaLocalidad ? "facturaLocalidad-error" : undefined}
                  />
                </Campo>
                <Campo id="facturaProvincia" etiqueta={tx.facturaCampoProvincia} error={errores.facturaProvincia}>
                  <select
                    id="facturaProvincia"
                    name="facturaProvincia"
                    autoComplete="billing address-level1"
                    value={f.provincia}
                    onChange={(e) => ponerF("provincia", e.target.value, "facturaProvincia")}
                    className={CLASE_SELECT}
                    aria-invalid={errores.facturaProvincia ? true : undefined}
                    aria-describedby={errores.facturaProvincia ? "facturaProvincia-error" : undefined}
                  >
                    {PROVINCIAS.map((p) => (
                      <option key={p} value={p}>
                        {p}
                      </option>
                    ))}
                  </select>
                </Campo>
                <Campo id="facturaCodigoPostal" etiqueta={tx.facturaCampoCodigo} error={errores.facturaCodigoPostal}>
                  <Input
                    id="facturaCodigoPostal"
                    name="facturaCodigoPostal"
                    autoComplete="billing postal-code"
                    value={f.codigoPostal}
                    onChange={(e) => ponerF("codigoPostal", e.target.value.toUpperCase(), "facturaCodigoPostal")}
                    maxLength={10}
                    className="tabular h-12 text-base"
                    aria-invalid={errores.facturaCodigoPostal ? true : undefined}
                    aria-describedby={errores.facturaCodigoPostal ? "facturaCodigoPostal-error" : undefined}
                  />
                </Campo>
                <Campo id="facturaEmail" etiqueta={tx.facturaCampoCorreo} error={errores.facturaEmail}>
                  <Input
                    id="facturaEmail"
                    name="facturaEmail"
                    type="email"
                    inputMode="email"
                    autoComplete="email"
                    value={f.email}
                    onChange={(e) => ponerF("email", e.target.value, "facturaEmail")}
                    placeholder={b.email}
                    maxLength={160}
                    className="h-12 text-base"
                    aria-invalid={errores.facturaEmail ? true : undefined}
                    aria-describedby={errores.facturaEmail ? "facturaEmail-error" : undefined}
                  />
                </Campo>
                <p id="factura-letra" className="flex items-center gap-2 text-[15px] font-semibold sm:col-span-2" aria-live="polite">
                  <Receipt className="h-[18px] w-[18px] shrink-0 text-acento-texto" aria-hidden="true" />
                  {rellenar(tx.facturaSale, { letra })}
                </p>
              </div>
            )}
          </div>
        </Seccion>

        {/* 3. Cómo pagás */}
        <Seccion numero={3} titulo={tx.pasoPago} id="como-pagas">
          {/* El aviso del precio de profesional nombraba cuotas que no se
              ofrecen: los medios que se ven ya son los que valen (M3S2-058). */}
          <Grupo id={ID_DE_CAMPO.medioPago} etiqueta={tx.pasoPago} error={errores.medioPago}>
            {medios.map((m) => {
              const e = escalaDe(m.valor);
              return (
                <Opcion
                  key={m.valor}
                  nombre="medio-opcion"
                  valor={m.valor}
                  elegida={b.medioPago === m.valor}
                  onElegir={() => poner("medioPago", m.valor)}
                  titulo={m.titulo}
                  lineas={[m.detalle]}
                  icono={m.icono}
                  insignia={e && e.porcentaje > 0 ? `−${e.porcentaje}%` : undefined}
                />
              );
            })}
            {/* La cuenta corriente, solo a quien la tiene, con el margen a la
                vista. Go lo vuelve a verificar al confirmar. */}
            {cuentaCorriente.habilitado && (
              <Opcion
                nombre="medio-opcion"
                valor="cuenta_corriente"
                elegida={b.medioPago === "cuenta_corriente"}
                onElegir={() => poner("medioPago", "cuenta_corriente")}
                titulo={cuentaCorriente.soloSaldoAFavor ? tx.saldoAFavor : tx.cuentaCorriente}
                lineas={[
                  rellenar(cuentaCorriente.soloSaldoAFavor ? tx.saldoDisponible : tx.cuentaDisponible, {
                    monto: formatearPrecio(cuentaCorriente.disponible),
                  }),
                ]}
                icono={Receipt}
                estado={
                  b.medioPago === "cuenta_corriente" && total > cuentaCorriente.disponible
                    ? { tono: "error", texto: rellenar(tx.superaCredito, { monto: formatearPrecio(total - cuentaCorriente.disponible) }) }
                    : undefined
                }
              />
            )}
            {cuentaApagada && (
              <Opcion
                nombre="medio-opcion"
                valor="cuenta_corriente"
                elegida={false}
                deshabilitada
                onElegir={() => {}}
                titulo={tx.cuentaCorriente}
                lineas={[cuentaCorriente.motivo ?? ""]}
                icono={Receipt}
              />
            )}
          </Grupo>
          {/* El saldo a favor que no alcanza no se esconde sin decir nada. */}
          {!cuentaCorriente.habilitado && cuentaCorriente.soloSaldoAFavor && cuentaCorriente.disponible > 0 && (
            <p className="tarjeta-hundida mt-3 rounded-[12px] px-4 py-3 text-[15px] text-texto-2">
              {rellenar(tx.saldoNoAlcanza, { monto: formatearPrecio(cuentaCorriente.disponible) })}
            </p>
          )}
        </Seccion>
      </div>

      {/* El resumen: a la derecha en la compu, siempre a la vista. */}
      {/* Nunca más alto que la pantalla, y terminando por encima del
          WhatsApp flotante: en una notebook (768 px) o con muchos renglones,
          «Confirmar pedido» quedaba abajo del borde, fijo, sin forma de
          llegar, y la letra chica quedaba debajo de la píldora. El detalle
          se desplaza adentro; el botón va último, siempre a la vista. */}
      <aside className="hidden lg:sticky lg:top-[96px] lg:block" aria-label={tx.tuPedido}>
        <div className="superficie flex max-h-[calc(100dvh-96px-112px)] flex-col rounded-[16px] px-6 py-6">
          {cloneElement(resumen, { listaConScroll: true })}
          <p className="mt-4 text-[13.5px] leading-relaxed text-texto-2">{letraChica}</p>
          <div className="mt-3">{boton}</div>
        </div>
      </aside>

      {/* En el teléfono: el total y el botón abajo, siempre a mano, y el
          detalle se despliega hacia arriba. */}
      <div className="fixed inset-x-0 bottom-0 z-40 lg:hidden" data-sin-flotantes>
        <div className="superficie rounded-t-[18px] px-4 pb-[calc(0.875rem+env(safe-area-inset-bottom))] pt-3 shadow-[0_-12px_30px_-18px_rgb(60_50_40_/_0.45)]">
          {detalleAbierto && (
            <div id={idDetalle} className="mb-3 max-h-[55vh] overflow-y-auto overscroll-contain border-b border-linea-suave pb-4">
              {resumen}
            </div>
          )}
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => setDetalleAbierto((v) => !v)}
              aria-expanded={detalleAbierto}
              aria-controls={idDetalle}
              className="flex min-h-12 min-w-0 flex-1 flex-col items-start justify-center rounded-[10px] text-left"
            >
              <span className="tabular text-[20px] font-bold leading-tight">{formatearPrecio(String(total))}</span>
              <span className="inline-flex items-center gap-1 text-[13.5px] font-semibold text-acento-texto">
                {detalleAbierto ? tx.ocultarDetalle : `${tx.verDetalle} · ${cantidadDeRenglones}`}
                <ChevronUp
                  className={`h-4 w-4 transition-transform motion-reduce:transition-none ${detalleAbierto ? "" : "rotate-180"}`}
                  aria-hidden="true"
                />
              </span>
            </button>
            <div className="w-[56%] max-w-[240px] shrink-0">{boton}</div>
          </div>
        </div>
      </div>
    </form>
  );
}

/** Lo que se lleva y cuánto sale: el mismo bloque en la compu y en el teléfono. */
function ResumenDelPedido({
  tx,
  items,
  subtotal,
  total,
  ahorroPorVolumen,
  escala,
  envio,
  cuando,
  factura = null,
  listaConScroll = false,
}: {
  tx: TextosDelFormulario;
  items: ItemResumen[];
  subtotal: number;
  total: number;
  ahorroPorVolumen: number;
  escala: { etiqueta: string; monto: number } | null;
  envio: { texto: string; importe: boolean };
  cuando: { donde: string; texto: string; icono: React.ElementType } | null;
  /** «Factura A · Razón social», si la pidió a un CUIT. */
  factura?: string | null;
  /** En la columna fija de la compu: solo la lista se desplaza; el total,
   *  el envío y cuándo se retira quedan siempre a la vista. */
  listaConScroll?: boolean;
}) {
  const Icono = cuando?.icono;
  return (
    <div className={listaConScroll ? "flex min-h-0 flex-1 flex-col" : undefined}>
      <h2 className="text-[17px] font-bold tracking-[-0.01em]">{tx.tuPedido}</h2>
      <ul className={listaConScroll ? "-mx-2 mt-3 min-h-0 flex-1 space-y-3 overflow-y-auto px-2" : "mt-3 space-y-3"}>
        {items.map((item) => (
          <li key={item.id} className="flex items-start justify-between gap-3 text-[15px]">
            <span className="flex min-w-0 items-start gap-2">
              {item.esCorte ? (
                <Scissors className="mt-1 h-4 w-4 shrink-0 text-acento-texto" aria-hidden="true" />
              ) : (
                <span className="tabular mt-px shrink-0 text-texto-2">{item.cantidad}×</span>
              )}
              <span className="min-w-0 leading-snug">{medidasEnMetros(item.descripcion)}</span>
            </span>
            <span className="tabular shrink-0">{formatearPrecio(String(item.subtotal))}</span>
          </li>
        ))}
      </ul>

      <dl className="mt-4 space-y-2 border-t border-linea-suave pt-4 text-[15px]">
        <div className="flex justify-between gap-3">
          <dt className="text-texto-2">{tx.subtotal}</dt>
          <dd className="tabular">{formatearPrecio(String(subtotal))}</dd>
        </div>
        {ahorroPorVolumen > 0 && (
          <p className="text-[13.5px] text-saldo-favor">
            {rellenar(tx.ahorroVolumen, { monto: formatearPrecio(String(ahorroPorVolumen)) })}
          </p>
        )}
        {/* Plata a favor: en el color del saldo a favor, no en el rojo de
            las deudas (M3S3-047). */}
        {escala && (
          <div className="flex justify-between gap-3 font-medium text-saldo-favor">
            <dt>{escala.etiqueta}</dt>
            <dd className="tabular">− {formatearPrecio(String(escala.monto))}</dd>
          </div>
        )}
        <div className="flex justify-between gap-3">
          <dt className="text-texto-2">{tx.envioResumen}</dt>
          {/* La letra de los números solo para el importe (M3S3-047). */}
          <dd className={envio.importe ? "tabular" : ""}>{envio.texto}</dd>
        </div>
      </dl>

      <div className="mt-4 flex items-baseline justify-between gap-3 border-t border-linea-suave pt-4">
        <span className="text-[16px] font-semibold">{tx.total}</span>
        <span className="tabular text-[28px] font-bold tracking-[-0.02em]" aria-live="polite">
          {formatearPrecio(String(total))}
        </span>
      </div>
      {/* Ley 27.743: el neto junto al precio final, que es el que se cobra. */}
      <PrecioSecundario precioFinal={total} className="mt-0.5 text-right" />

      {factura && (
        <p className="mt-3 flex min-w-0 items-start gap-2 text-[14.5px] text-texto-2">
          <Building2 className="mt-0.5 h-4 w-4 shrink-0 text-acento-texto" aria-hidden="true" />
          <span className="min-w-0 break-words">{factura}</span>
        </p>
      )}

      {cuando && Icono && (
        <p className="tarjeta-hundida mt-4 flex items-start gap-3 rounded-[12px] px-3.5 py-3 text-[14.5px]">
          <Icono className="mt-0.5 h-[18px] w-[18px] shrink-0 text-acento-texto" aria-hidden="true" />
          <span>
            {cuando.donde && <span className="block font-semibold">{cuando.donde}</span>}
            <span className="text-texto-2">{cuando.texto}</span>
          </span>
        </p>
      )}
    </div>
  );
}

/** Una sección del formulario con su número: son tres pasos, en orden. */
function Seccion({
  numero,
  titulo,
  id,
  children,
}: {
  numero: number;
  titulo: string;
  id: string;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={`${id}-titulo`} className="superficie rounded-[16px] px-5 py-6 sm:px-7">
      <h2 id={`${id}-titulo`} className="mb-4 flex items-center gap-3 text-[20px] font-bold tracking-[-0.02em]">
        <span
          className="tabular flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-oscuro-marca text-[14px] text-white"
          aria-hidden="true"
        >
          {numero}
        </span>
        {titulo}
      </h2>
      {children}
    </section>
  );
}

/** Un grupo de opciones (radio) con su error al pie. El id recibe el foco. */
function Grupo({
  id,
  etiqueta,
  error,
  className = "",
  children,
}: {
  id: string;
  etiqueta: string;
  error?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={className}>
      <div
        id={id}
        role="radiogroup"
        aria-label={etiqueta}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        tabIndex={-1}
        className="space-y-2.5 rounded-[14px] outline-none"
      >
        {children}
      </div>
      {error && <ErrorDeCampo id={`${id}-error`}>{error}</ErrorDeCampo>}
    </div>
  );
}

function Campo({
  id,
  etiqueta,
  error,
  ayuda,
  className = "",
  children,
}: {
  id: string;
  etiqueta: string;
  error?: string;
  ayuda?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={`space-y-2 ${className}`}>
      <label htmlFor={id} className="block text-[15px] font-semibold">
        {etiqueta}
      </label>
      {children}
      {error ? (
        <ErrorDeCampo id={`${id}-error`}>{error}</ErrorDeCampo>
      ) : (
        ayuda && (
          <p id={`${id}-ayuda`} className="text-[13.5px] text-texto-2">
            {ayuda}
          </p>
        )
      )}
    </div>
  );
}

function ErrorDeCampo({ id, children }: { id: string; children: React.ReactNode }) {
  return (
    <p id={id} className="mt-2 flex items-start gap-1.5 text-[14.5px] font-medium text-destructive">
      <AlertCircle className="mt-[3px] h-4 w-4 shrink-0" aria-hidden="true" />
      {children}
    </p>
  );
}

/** Retiro o envío: dos tarjetas grandes, radio de verdad (teclado y lector). */
function OpcionGrande({
  nombre,
  valor,
  elegida,
  onElegir,
  icono: Icono,
  titulo,
  detalle,
}: {
  nombre: string;
  valor: string;
  elegida: boolean;
  onElegir: () => void;
  icono: React.ElementType;
  titulo: string;
  detalle: string;
}) {
  return (
    <label className="ficha-opcion relative flex min-h-[104px] cursor-pointer flex-col justify-between gap-3 rounded-[14px] p-4">
      <input type="radio" name={nombre} value={valor} checked={elegida} onChange={onElegir} className="sr-only" />
      <span className="ficha-icono flex h-10 w-10 items-center justify-center rounded-[10px]">
        <Icono className="h-5 w-5" aria-hidden="true" />
      </span>
      <span>
        <span className="block text-[16px] font-semibold leading-tight">{titulo}</span>
        <span className="opcion-detalle mt-0.5 block text-[14px]">{detalle}</span>
      </span>
    </label>
  );
}

/** Una opción de una lista (sucursal, zona, dirección, medio de pago). */
function Opcion({
  nombre,
  valor,
  elegida,
  deshabilitada = false,
  onElegir,
  titulo,
  lineas,
  icono: Icono,
  valorDerecha,
  insignia,
  estado,
}: {
  nombre: string;
  valor: string;
  elegida: boolean;
  deshabilitada?: boolean;
  onElegir: () => void;
  titulo: string;
  lineas: (string | null)[];
  icono?: React.ElementType;
  valorDerecha?: string;
  /** El descuento del medio («−10%»). */
  insignia?: string;
  estado?: { tono: "bien" | "aviso" | "error"; texto: string };
}) {
  const visibles = lineas.filter((l): l is string => Boolean(l));
  return (
    <label
      className={`ficha-opcion flex min-h-[60px] items-start gap-3 rounded-[12px] px-4 py-3.5 ${
        deshabilitada ? "cursor-not-allowed opacity-60" : "cursor-pointer"
      }`}
    >
      <input
        type="radio"
        name={nombre}
        value={valor}
        checked={elegida}
        disabled={deshabilitada}
        onChange={onElegir}
        className="sr-only"
      />
      <span
        aria-hidden="true"
        className={`mt-1 flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-full ${
          elegida ? "border-[5px] border-accion bg-white" : "border-2 border-texto-3/60"
        }`}
      />
      {Icono && <Icono className="mt-0.5 h-5 w-5 shrink-0 opacity-70" aria-hidden="true" />}
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="text-[16px] font-semibold leading-snug">{titulo}</span>
          {insignia && (
            <span className="tabular rounded-full bg-saldo-favor/12 px-2 py-0.5 text-[13px] font-bold text-saldo-favor">{insignia}</span>
          )}
        </span>
        {visibles.map((l) => (
          <span key={l} className="opcion-detalle block text-[14px] leading-snug">
            {l}
          </span>
        ))}
        {estado && (
          <span
            className={`mt-1 flex items-start gap-1.5 text-[14px] font-medium ${
              estado.tono === "bien" ? "text-saldo-favor" : estado.tono === "aviso" ? "text-brand-orange-dark" : "text-destructive"
            }`}
          >
            {estado.tono === "bien" ? (
              <span className="mt-[7px] h-2 w-2 shrink-0 rounded-full bg-current" aria-hidden="true" />
            ) : estado.tono === "aviso" ? (
              <Clock className="mt-[3px] h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            ) : (
              <AlertCircle className="mt-[3px] h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            )}
            {estado.texto}
          </span>
        )}
      </span>
      {/* Las cifras en la letra de los números; «A cotizar» no (M3S3-047). */}
      {valorDerecha && (
        <span className={`shrink-0 text-[15px] font-semibold ${/\d/.test(valorDerecha) ? "tabular" : ""}`}>{valorDerecha}</span>
      )}
    </label>
  );
}
