import type { Metadata } from "next";
import { enlaceWhatsapp, numeroWhatsapp } from "@/lib/whatsapp/enlace";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { CargandoDocumento } from "@/components/sitio/cargando";
import { existe } from "@/lib/dal/existencia";
import { sucursalDelSitio } from "@/lib/sitio/sucursales";
import {
  ArrowRight,
  Check,
  Package,
  PackageCheck,
  PenLine,
  Store,
  Truck,
  UserRound,
  XCircle,
  CreditCard,
  AlertTriangle,
  ReceiptText,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { getSession } from "@/lib/dal/session";
import { pedidoParaSeguimiento } from "@/lib/dal/seguimiento";
import { cobroDelPedido, datosParaTransferir } from "@/lib/dal/pagos";
import { BloquePago } from "@/components/pagos/bloque-pago";
import { diaConSemana, fechaCorta, formatearMonto, medidasEnMetros, plural } from "@/lib/formato";
import { estadoDelCorte } from "@/lib/sitio/corte-seguido";
import { cuentasDelPedido } from "@/lib/cuenta/cuentas-del-pedido";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { CAMBIOS, CUENTA_DEL_PEDIDO, OPINAR, CUENTA_NUEVA_DEL_PEDIDO, PAGO, SEGUIMIENTO, type TextosDe } from "@/lib/sitio/editables/compra";
import { CambiarPedido } from "@/components/pedidos/cambiar-pedido";
import { OpinarDelPedido } from "@/components/pedidos/opinar-del-pedido";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { ZonaSinFlotante } from "@/components/whatsapp/zona-sin-flotante";
import { OlvidarBorrador } from "./olvidar-borrador";

/*
 * El título se resuelve consultando, y no como constante, porque esta ruta cae
 * en no-encontrado cuando el número no existe o el enlace no trae token: con un
 * título fijo la pestaña decía "Pedido confirmado" sobre la pantalla que avisa
 * que no hay nada. La consulta está memoizada, así que no cuesta una de más.
 */
export async function generateMetadata({
  params,
  searchParams,
}: {
  params: Promise<{ numero: string }>;
  searchParams: Promise<{ t?: string; payment_id?: string }>;
}): Promise<Metadata> {
  const [{ numero }, { t, payment_id }] = await Promise.all([params, searchParams]);
  // El cobro de la vuelta antes que el pedido, también acá: la lectura del
  // pedido queda memorizada para toda la página.
  await cobroAlVolver(numero, t, payment_id);
  const [pedido, tx] = await Promise.all([pedidoParaSeguimiento(numero, t), textos()]);

  return {
    title: pedido ? rellenar(tx.t("pedido.pestana"), { numero: pedido.numero }) : tx.t("pedido.no-encontrado"),
    robots: { index: false, follow: false },
  };
}

/**
 * Con la vuelta de Mercado Pago (`payment_id`), el cobro se consulta antes de
 * leer el pedido: si el aviso no llegó, Go lo acredita ahí
 * (pagos.CobroDePedidoAlVolver). La lectura del pedido queda memorizada para
 * toda la página (generateMetadata y el cuerpo piden la misma dirección), así
 * que tiene que ir después; si no, decía «Pagar» con el pago aprobado. El
 * pedido del cobro también se memoriza: se consulta una sola vez.
 */
async function cobroAlVolver(numero: string, t: string | undefined, pago: string | undefined) {
  return typeof pago === "string" ? cobroDelPedido(numero, t, pago) : undefined;
}

/**
 * Un número para el build, que no existe.
 *
 * Con Cache Components, leer el parámetro de una ruta sin esta lista es un dato
 * por pedido, y obligaría a resolver el 404 detrás de un `<Suspense>` —que es
 * lo que lo dejaba en 200—. No se arma ningún pedido de antemano: el seguimiento
 * es de cada uno. El de muestra da 404 en el build y la ruta se verifica igual.
 */
export async function generateStaticParams() {
  return [{ numero: "0" }];
}

export default async function PedidoConfirmadoPage({
  params,
  searchParams,
}: {
  params: Promise<{ numero: string }>;
  searchParams: Promise<{ t?: string }>;
}) {
  const { numero } = await params;

  // El 404 se decide acá, con la caché, antes de que salga el esqueleto: lo que
  // se resuelve detrás del `<Suspense>` ya no puede cambiar el código. Quién
  // puede ver el pedido —el token o la sesión— se sigue decidiendo adentro.
  if (!(await existe("pedido-por-numero", numero))) notFound();

  return (
    <Suspense fallback={<CargandoDocumento />}>
      <Seguimiento numero={numero} searchParams={searchParams} />
    </Suspense>
  );
}

async function Seguimiento({
  numero,
  searchParams,
}: {
  numero: string;
  searchParams: Promise<{ t?: string; payment_id?: string }>;
}) {
  // payment_id: la vuelta de Mercado Pago (pagos.CobroDePedidoAlVolver).
  const { t, payment_id: pagoAlVolver } = await searchParams;

  // La consulta vive en el DAL, con el control de acceso adentro. Antes estaba
  // suelta acá y filtraba solo por número, que es consecutivo: alcanzaba con
  // contar para leer el pedido de cualquiera.
  // Con la vuelta de Mercado Pago, el cobro primero: si el aviso no llegó,
  // Go lo acredita ahí, y el pedido de abajo ya sale pagado (si no, la
  // página decía «Pagar» con el pago aprobado).
  const vuelta = await cobroAlVolver(numero, t, pagoAlVolver);
  const pedido = await pedidoParaSeguimiento(numero, t);

  if (!pedido) notFound();

  const items = pedido.items;

  const tx = await textos();
  const txSeguimiento = resolver(tx.t, SEGUIMIENTO);
  const [sesion, estadoDelCobro, banco, whatsapp, sucursal, numeroDeWhatsapp] = await Promise.all([
    getSession(),
    vuelta !== undefined ? vuelta : cobroDelPedido(pedido.numero, t),
    datosParaTransferir(),
    // Con el número puesto: es lo primero que se le pregunta a quien
    // escribe. Antes se le sumaba un segundo «?text=» al enlace.
    enlaceWhatsapp(rellenar(txSeguimiento.mensaje, { numero: pedido.numero })),
    pedido.sucursalSlug ? sucursalDelSitio(pedido.sucursalSlug) : undefined,
    numeroWhatsapp(),
  ]);
  const cobro = estadoDelCobro?.cobro ?? null;
  // El pago va arriba de todo cuando es lo que falta: rechazado, o Mercado
  // Pago sin pagar todavía (el botón de pagar quedaba abajo del detalle).
  // Un pedido cancelado (vencido) ya no se paga: no se lo pone arriba.
  const rechazado =
    pedido.estado !== "cancelado" &&
    (cobro?.estado === "rechazado" ||
    (pedido.medioPago === "mercado_pago" &&
      pedido.estadoPago !== "pagado" &&
      pedido.estado === "pendiente" &&
      !pedido.sinPrecios &&
      cobro?.estado !== "pendiente" &&
      cobro?.estado !== "aprobado"));
  const cabecera = cabeceraDelEstado(pedido, txSeguimiento, cobro?.estado ?? null);
  const Icono = cabecera.icono;

  const sumaRenglones = items.reduce((s, i) => s + Number(i.subtotal), 0);
  const cuentas = cuentasDelPedido({
    sumaRenglones,
    descuento: pedido.descuento,
    costoEnvio: Number(pedido.costoEnvio ?? 0),
    total: Number(pedido.total),
  });
  const txCuenta = resolver(tx.t, CUENTA_DEL_PEDIDO);
  const txCuentaNueva = resolver(tx.t, CUENTA_NUEVA_DEL_PEDIDO);
  // El descuento del medio de pago se dice como en el checkout («10% por
  // transferencia»): sin el renglón, Subtotal y Total no cerraban (M2S2-060).
  const porcentaje = Number(pedido.subtotal) > 0 ? Math.round((pedido.descuento / Number(pedido.subtotal)) * 100) : 0;
  // Con su nombre, como en la confirmación (M2S4-044), si lo tiene.
  const etiquetaDescuento =
    pedido.descuentoMotivo ??
    (pedido.medioPago === "transferencia" && porcentaje > 0
      ? rellenar(txSeguimiento.descuentoTransferencia, { porcentaje })
      : txSeguimiento.descuento);

  const pago = (
    <BloquePago
      numero={pedido.numero}
      token={pedido.publicToken}
      total={Number(pedido.total)}
      saldo={pedido.sinCobrar}
      estadoPedido={pedido.estado}
      medioPago={pedido.medioPago}
      estadoPago={pedido.estadoPago}
      cobro={
        cobro
          ? {
              estado: cobro.estado,
              proveedor: cobro.proveedor,
              monto: cobro.monto,
              comprobanteUrl: cobro.comprobanteUrl,
              motivoRechazo: cobro.motivoRechazo,
            }
          : null
      }
      banco={banco}
      enVivo={estadoDelCobro?.enVivo ?? false}
      disponible={estadoDelCobro?.disponible ?? false}
      textos={resolver(tx.t, PAGO)}
      whatsapp={numeroDeWhatsapp}
    />
  );

  return (
    <div className="min-h-screen bg-sitio-alt">
      <div className="mx-auto max-w-2xl px-4 py-10 sm:px-6 sm:py-12">
        {/* La cabecera dice en qué está el pedido: decía «Listo, recibimos
            tu pedido» y «Ya estamos preparando» a un pedido retirado y
            firmado (M2S1-103, M3S4-043). */}
        <OlvidarBorrador />
        <div className="mb-8 text-center">
          <div className={`mx-auto mb-5 flex h-16 w-16 items-center justify-center rounded-full ${cabecera.fondo}`}>
            <Icono className="h-8 w-8 text-white" strokeWidth={2.5} />
          </div>
          <h1 className="text-3xl font-bold text-balance">{cabecera.titulo}</h1>
          <p className="mt-2 text-muted-foreground">
            {cabecera.bajada ?? rellenar(txSeguimiento.pedido, { numero: pedido.numero })}
          </p>
        </div>

        {/* Un pago que no se aceptó va primero, con el motivo y el campo
            para subir otro comprobante (M3S2-014). */}
        {/* El WhatsApp flotante se va mientras se ve el pago: tapaba el borde
            de la tarjeta en el teléfono (M2S2-142). */}
        {rechazado && (
          <ZonaSinFlotante soloEnCelular className="mb-4">
            {pago}
          </ZonaSinFlotante>
        )}

        <Card className="border-0 shadow-sm">
          <CardContent className="p-5 sm:p-6">
            <ul className="divide-y">
              {items.map((item) => (
                <li key={item.id} className="flex justify-between gap-4 py-3 first:pt-0">
                  <span className="min-w-0">
                    <span className="tabular text-muted-foreground">
                      {Number(item.cantidad)}×
                    </span>{" "}
                    {medidasEnMetros(item.descripcion)}
                    {/* Un renglón que salió en parte: el «Listo» de arriba
                        hablaba de todo a quien ya había firmado una parte. */}
                    {pedido.estado !== "entregado" && Number(item.recibido) > 0 && (
                      <span className="block text-sm text-muted-foreground">
                        {Number(item.recibido) >= Number(item.cantidad)
                          ? txSeguimiento.recibisteTodo
                          : rellenar(txSeguimiento.recibiste, { cantidad: String(Number(item.recibido)) })}
                      </span>
                    )}
                  </span>
                  {/* Una persona de la cuenta sin «ver precios» sigue el
                      pedido sin importes (Go se los manda en cero). */}
                  {!pedido.sinPrecios && (
                    <span className="tabular shrink-0">
                      {formatearMonto(item.subtotal)}
                    </span>
                  )}
                </li>
              ))}
            </ul>

            {!pedido.sinPrecios && (
            <>
            {/* Sin descuento ni envío, el subtotal repetía el total. */}
            {(cuentas.ahorro > 0 || Number(pedido.costoEnvio) > 0) && (
            <dl className="space-y-2 border-t pt-4 text-sm">
              <div className="flex justify-between">
                <dt className="text-muted-foreground">
                  {cuentas.enLosPrecios ? txCuenta.sinDescuento : txCuenta.subtotal}
                </dt>
                <dd className="tabular">
                  {formatearMonto(cuentas.restaElAhorro ? cuentas.subtotal : Number(pedido.subtotal))}
                </dd>
              </div>
              {cuentas.ahorro > 0 && (
                <div className="flex justify-between text-saldo-favor">
                  <dt>{etiquetaDescuento}</dt>
                  <dd className="tabular">−{formatearMonto(cuentas.ahorro)}</dd>
                </div>
              )}
              {Number(pedido.costoEnvio) > 0 && (
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">{txSeguimiento.envio}</dt>
                  <dd className="tabular">
                    {formatearMonto(pedido.costoEnvio)}
                  </dd>
                </div>
              )}
            </dl>
            )}

            <div className="mt-3 flex items-baseline justify-between border-t pt-3">
              <span className="font-semibold">{txSeguimiento.total}</span>
              <span className="tabular text-2xl font-bold">
                {formatearMonto(pedido.total)}
              </span>
            </div>
            </>
            )}
          </CardContent>
        </Card>

        {/* Los cortes del taller, con el día que sale (casos, 55): si el
            local sube otro urgente, el día se corre y se ve acá. */}
        {pedido.cortes.length > 0 && (
          <section className="mt-4 rounded-xl bg-card p-5 shadow-sm" aria-labelledby="cortes-del-pedido">
            <h2 id="cortes-del-pedido" className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted-foreground">
              {txSeguimiento.cortes}
            </h2>
            <ul className="divide-y">
              {pedido.cortes.map((c) => (
                <li key={c.numero} className="py-3 first:pt-0 last:pb-0">
                  <p className="flex flex-wrap items-baseline justify-between gap-x-3">
                    <span className="min-w-0 text-base">{c.material ?? c.numero}</span>
                    <span className="codigo text-sm text-muted-foreground">{c.numero}</span>
                  </p>
                  <p className="mt-0.5 text-lg font-semibold" data-cola-del-corte>
                    {estadoDelCorte(c, txSeguimiento)}
                  </p>
                </li>
              ))}
            </ul>
          </section>
        )}

        <section className="mt-4 rounded-xl bg-card p-5 shadow-sm">
          <h2 className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted-foreground">
            {txSeguimiento.entrega}
          </h2>
          {pedido.tipoEntrega === "retiro" ? (
            <p className="flex items-start gap-2 text-sm">
              <Store className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
              <span>
                {pedido.estado === "entregado" || pedido.estado === "por-firmar" ? txSeguimiento.retiraste : txSeguimiento.retiras} {pedido.sucursal}
                <span className="block text-muted-foreground">
                  {sucursal?.direccion}
                </span>
              </span>
            </p>
          ) : (
            <p className="flex items-start gap-2 text-sm">
              <Truck className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
              <span>
                {/* El día del viaje, si ya lo tiene (casos del cliente web, 11). */}
                {pedido.repartoEl && (
                  <span className="mb-1 block text-base font-semibold">
                    {rellenar(txSeguimiento.reparto, { dia: diaConSemana.format(new Date(`${pedido.repartoEl}T00:00:00Z`)) })}
                  </span>
                )}
                {/* En camino: cuántas paradas faltan antes de la suya. La hora
                    no se promete (casos del portal y el reparto, 14). */}
                {pedido.paradasAntes != null && (
                  <span className="mb-1 block text-base font-semibold text-brand-orange-dark" data-paradas-antes>
                    {pedido.paradasAntes === 0
                      ? txSeguimiento.proximaParada
                      : rellenar(txSeguimiento.paradasAntes, { paradas: plural(pedido.paradasAntes, "parada") })}
                  </span>
                )}
                {pedido.direccionEntrega}
                <span className="block text-muted-foreground">
                  {pedido.zonaEnvio}
                </span>
              </span>
            </p>
          )}
        </section>

        {/* La factura que pidió a un CUIT en la compra (29/12/2026). */}
        {pedido.factura && (
          <section className="mt-4 rounded-xl bg-card p-5 shadow-sm" aria-labelledby="factura-del-pedido">
            <h2 id="factura-del-pedido" className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted-foreground">
              {txSeguimiento.factura}
            </h2>
            <p className="flex items-start gap-2 text-sm">
              <ReceiptText className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              <span className="min-w-0 break-words">{pedido.factura}</span>
            </p>
          </section>
        )}

        {!rechazado && !pedido.sinPrecios && pedido.estado !== "cancelado" && (
          <ZonaSinFlotante soloEnCelular className="mt-4">
            {pago}
          </ZonaSinFlotante>
        )}

        {/* La reseña, a donde lleva el correo de después de la entrega (casos, 34). */}
        <OpinarDelPedido numero={pedido.numero} token={t} productos={pedido.paraOpinar} textos={resolver(tx.t, OPINAR)} />

        {/* Cambiar la dirección o cancelar, mientras no salió (casos, 30). */}
        <CambiarPedido
          numero={pedido.numero}
          token={t}
          envio={pedido.tipoEntrega === "envio"}
          pagado={pedido.estadoPago === "pagado"}
          sePuede={pedido.sePuedeCambiar}
          solicitudes={pedido.solicitudes}
          textos={resolver(tx.t, CAMBIOS)}
        />

        {/* Con sesión, el pedido vive en el portal. Quien ya tiene cuenta y
            abrió el enlace del correo entra a la suya; a quien no tiene, se
            le ofrece crearla (M2S1-103: «Creá tu cuenta» a una clienta que
            ya la tenía). */}
        {/* Con la sesión de otra persona —o del local—, nada: el pedido no
            está en esa cuenta y el enlace llevaba a un 404. */}
        {sesion && !pedido.deLaSesion ? null : pedido.deLaSesion || pedido.conCuenta ? (
          <Link
            href={pedido.deLaSesion ? `/mi-cuenta/pedidos/${pedido.numero}` : `/ingresar?volver=/mi-cuenta/pedidos/${pedido.numero}`}
            className="mt-4 flex items-center gap-3 rounded-xl bg-card p-5 shadow-sm transition-shadow hover:shadow-md"
          >
            <UserRound className="h-5 w-5 shrink-0 text-brand-orange" />
            <span className="flex-1 text-sm font-medium">
              {pedido.deLaSesion ? txSeguimiento.desdeTuCuenta : txSeguimiento.entraATuCuenta}
            </span>
            <ArrowRight className="h-4 w-4 shrink-0 text-muted-foreground" />
          </Link>
        ) : (
          <div className="mt-4 flex flex-wrap items-center gap-4 rounded-xl bg-card p-5 shadow-sm">
            <UserRound className="h-5 w-5 shrink-0 text-brand-orange" />
            <span className="min-w-[12rem] flex-1 text-sm">
              <span className="block font-medium">{txCuentaNueva.titulo}</span>
              <span className="text-muted-foreground">{txCuentaNueva.texto}</span>
            </span>
            <Button
              render={<Link href="/registro" />}
              className="h-11 bg-accion px-5 text-[15px] text-white hover:bg-brand-orange-dark"
            >
              {txCuentaNueva.boton}
            </Button>
          </div>
        )}

        <div className="mt-6 flex flex-wrap justify-center gap-3">
          <BotonWhatsapp enlace={whatsapp}>{txSeguimiento.whatsapp}</BotonWhatsapp>
          {/* De la misma altura que el de WhatsApp: al lado, uno de 44 px y otro
              de 32 se veían como dos botones de pantallas distintas. */}
          <Button render={<Link href={txSeguimiento.seguirEnlace} />} variant="outline" className="h-11 px-5 text-[15px]">
            {txSeguimiento.seguir}
          </Button>
        </div>
      </div>
    </div>
  );
}

type PedidoSeguido = NonNullable<Awaited<ReturnType<typeof pedidoParaSeguimiento>>>;

/**
 * El título de la página según la etapa del pedido, la del tablero del
 * panel. La fecha de la entrega va en hora argentina.
 */
function cabeceraDelEstado(
  p: PedidoSeguido,
  tx: TextosDe<typeof SEGUIMIENTO>,
  cobro: string | null,
): {
  titulo: string;
  bajada?: React.ReactNode;
  icono: typeof Check;
  fondo: string;
} {
  const verde = "bg-brand-green";
  const naranja = "bg-accion";
  switch (p.estado) {
    case "cancelado":
      // Se canceló solo porque nadie lo pagó a tiempo: que diga eso y cómo
      // volver a pedirlo (abajo están el catálogo y el WhatsApp).
      // Un pago que llegó después de vencer queda en revisión para
      // devolverlo: decía «No se acreditó el pago a tiempo» a quien acababa
      // de pagar (la tienda encendida, 26/12/2026).
      return p.vencidoAt
        ? {
            titulo: tx.vencido,
            bajada: cobro === "en_revision" || cobro === "aprobado" ? tx.pagoTarde : tx.vencidoBajada,
            icono: XCircle,
            fondo: "bg-muted-foreground",
          }
        : { titulo: tx.cancelado, icono: XCircle, fondo: "bg-muted-foreground" };
    case "entregado": {
      const dia = p.entregadoAt ? ` el ${fechaCorta.format(new Date(p.entregadoAt))}` : "";
      return {
        titulo: rellenar(p.tipoEntrega === "retiro" ? tx.retirado : tx.entregado, { dia }),
        icono: PackageCheck,
        fondo: verde,
      };
    }
    // Se lo llevó y falta la firma del remito (fragmentos.EstadoParaElCliente):
    // decía «Listo para retirar» con el panel en «Entregado» (mes 23, PED-1150).
    case "por-firmar":
      return { titulo: tx.porFirmar, icono: PenLine, fondo: naranja };
    case "en-camino":
      return { titulo: tx.enCamino, icono: Truck, fondo: naranja };
    case "listo":
      return p.tipoEntrega === "retiro"
        ? { titulo: tx.listoRetiro, bajada: rellenar(tx.listoRetiroBajada, { sucursal: p.sucursal ?? "la sucursal" }), icono: Store, fondo: verde }
        : { titulo: tx.listoEnvio, icono: Truck, fondo: verde };
    case "preparando":
      return { titulo: tx.preparando, icono: Package, fondo: naranja };
    default:
      // Se paga antes de preparar y todavía no se pagó: el tilde verde y
      // «Listo, recibimos tu pedido» se leían como una compra cerrada, aun
      // con el pago rechazado (la tienda encendida, 26/12/2026).
      if (p.medioPago === "mercado_pago" && p.estadoPago !== "pagado" && cobro !== "pendiente" && cobro !== "aprobado") {
        return cobro === "rechazado"
          ? { titulo: tx.pagoRechazado, bajada: rellenar(tx.pagoRechazadoBajada, { numero: p.numero }), icono: AlertTriangle, fondo: naranja }
          : { titulo: tx.faltaPagar, bajada: rellenar(tx.faltaPagarBajada, { numero: p.numero }), icono: CreditCard, fondo: naranja };
      }
      return {
        titulo: tx.recibido,
        bajada: rellenar(tx.recibidoBajada, { numero: p.numero }),
        icono: Check,
        fondo: verde,
      };
  }
}
