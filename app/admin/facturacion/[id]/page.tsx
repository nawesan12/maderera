import { motivosDeRechazo } from "@/lib/fiscal/rechazos-arca";
import type { Metadata } from "next";
import Link from "next/link";
import { MandarPorWhatsapp } from "@/app/admin/whatsapp/mandar-por-whatsapp";
import { AvisarPorWhatsapp } from "@/components/admin/avisar-por-whatsapp";
import { avisoManual } from "@/lib/whatsapp/aviso-manual-datos";
import { notFound } from "next/navigation";
import { esUuid } from "@/lib/uuid";
import {
  ArrowLeft,
  Download,
  Printer,
  RefreshCcw,
  ShieldCheck,
  ShieldAlert,
  Truck,
} from "lucide-react";
import { EtiquetaEstado } from "@/components/admin/etiqueta-estado";
import { RehacerComoA } from "./rehacer";
import { cantidadConUnidad, fechaCorta, fechaLarga, formatearCuit, formatearMonto, formatearMontoContable, hoyEnArgentina, plural, decimalesDeLaColumna, unitarioConDecimales, ZONA } from "@/lib/formato";
import { datosDeDevolucion, obtenerComprobante, serieDelComprobante } from "@/lib/dal/admin/facturacion";
import {
  discriminaIva,
  nombreComprobante,
  numeroFormateado,
} from "@/lib/fiscal/comprobantes";
import {
  AnularComprobante,
  BotonAutorizar,
  CorregirReceptor,
  FormularioCobro,
} from "./acciones";
import { NotasSobreElComprobante } from "./notas";
import { DarDeBaja } from "./baja";
import { AnularRecibo } from "@/components/cobros/anular-recibo";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar, puedeModificar } from "@/lib/roles";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

const MES = new Intl.DateTimeFormat("es-AR", { month: "long", timeZone: ZONA });

/**
 * Lo que cambia al mandar a ARCA un comprobante sin CAE: sale con la fecha de
 * hoy si es de otro día (ARCA acepta pocos días para atrás) y, si cambia el
 * mes, la venta pasa al mes de hoy en el libro IVA; antes salen los
 * anteriores de la serie que tampoco tienen CAE.
 */
function consecuenciasDelEnvio(fecha: Date, anteriores: number): string[] {
  const out: string[] = [];
  const dia = hoyEnArgentina(fecha);
  const hoy = hoyEnArgentina();
  if (dia < hoy) {
    out.push("Sale con fecha de hoy");
    if (dia.slice(0, 7) !== hoy.slice(0, 7)) out.push(`pasa a ${MES.format(new Date())}`);
  }
  if (anteriores > 0) out.push(`antes ${anteriores === 1 ? "sale" : "salen"} ${plural(anteriores, "anterior", "anteriores")}`);
  return out;
}

const CONDICIONES: Record<string, string> = {
  responsable_inscripto: "Responsable inscripto",
  monotributista: "Monotributista",
  exento: "Exento",
  consumidor_final: "Consumidor final",
  no_categorizado: "No categorizado",
};

// Por dónde volvió la plata de una devolución.
const DEVUELTO_POR: Record<string, string> = {
  caja: "Por la caja, en efectivo",
  cuenta: "A la cuenta corriente",
  deuda: "Baja lo que debía",
  afuera: "Por afuera",
};

const MEDIOS: Record<string, string> = {
  efectivo: "Efectivo",
  transferencia: "Transferencia",
  mercado_pago: "Mercado Pago",
  tarjeta: "Tarjeta",
  cheque: "Cheque",
  echeq: "e-Cheq",
  // El pase a la cuenta no es un cobro: lo paga el recibo que venga.
  cuenta_corriente: "Pasada a cuenta corriente",
  debito: "Débito",
  credito: "Crédito",
  tarjeta_debito: "Débito",
  tarjeta_credito: "Crédito",
  deposito: "Depósito",
  retencion: "Retención",
};

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  if (!esUuid(id)) notFound();
  const comprobante = await obtenerComprobante(id);

  return {
    title: comprobante
      ? `${nombreComprobante(comprobante.tipo)} ${numeroFormateado(comprobante.puntoVenta, comprobante.numero)}`
      : "Comprobante",
  };
}

export default async function FichaComprobantePage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ aviso?: string }>;
}) {
  const { id } = await params;
  // Lo deja la factura manual de contado cuando el efectivo no pudo entrar a
  // ninguna caja. Es un código y no el texto, para que un enlace armado no
  // pueda poner cualquier cosa en la pantalla.
  const sinArqueo = (await searchParams).aviso === "caja";
  if (!esUuid(id)) notFound();
  const [comprobante, usuario] = await Promise.all([obtenerComprobante(id), requireStaff()]);

  if (!comprobante) notFound();

  /*
   * El contador mira el comprobante y no lo toca (17/12/2026): sin autorizar,
   * corregir, dar de baja, cobrar, notas, anular ni mandarlo. Go lo frena
   * igual (roles.QuienModifica); esto es para no ofrecerle botones que
   * rebotan. Tampoco se le enlaza el cliente ni el pedido: no entra ahí.
   */
  const editable = puedeModificar("/admin/facturacion", usuario.staffRole);
  const veCliente = puedeEntrar("/admin/clientes", usuario.staffRole);
  const vePedido = puedeEntrar("/admin/pedidos", usuario.staffRole);

  // Solo lo que ya tiene número de verdad se le manda al cliente.
  const aviso = editable && comprobante.estado !== "borrador" ? await avisoManual("documento", { tipo: "invoice", id }) : null;

  const discrimina = discriminaIva(comprobante.tipo);
  const decimalesDelUnitario = decimalesDeLaColumna(
    comprobante.items.map((i) => ({ subtotal: Number(discrimina ? i.neto : i.subtotal), cantidad: Number(i.cantidad) })),
  );
  const totalIva =
    Number(comprobante.iva21) +
    Number(comprobante.iva105) +
    Number(comprobante.iva27);
  const anulada = comprobante.estado === "anulada";
  // La factura sin CAE de una venta anulada no se manda a ARCA: se da de
  // baja (Go también lo frena: TestLaVentaAnuladaNoSeAutoriza).
  const autorizable = !anulada && !comprobante.ventaAnulada;
  // La serie solo importa sin CAE: el reintento y la baja.
  const serie = comprobante.cae ? null : await serieDelComprobante(id);
  // La factura de una venta, ya autorizada, se corrige con una devolución, y
  // no se anula sola: se anula la venta, que devuelve el stock y la plata.
  // Con la venta anulada queda solo anular la factura.
  // Sin CAE también: el faltante o lo que volvió se devuelve igual, con la
  // nota esperando el CAE detrás de la factura (H294).
  const deLaVenta =
    editable && comprobante.orderId && comprobante.tipo.startsWith("factura") && comprobante.estado !== "anulada" && comprobante.estado !== "borrador"
      ? await datosDeDevolucion(id)
      : null;
  const devolucion = deLaVenta && !deLaVenta.ventaAnulada ? deLaVenta : null;
  // Devuelta entera, ya no hay venta que anular: falta cerrar la factura.
  const devueltaEntera = devolucion?.renglones.every((r) => r.queda <= 0) ?? false;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/facturacion"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a facturación
      </Link>

      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-semibold tracking-tight">
              {nombreComprobante(comprobante.tipo)}
            </h1>
            <span className="tabular text-2xl font-semibold text-muted-foreground">
              {numeroFormateado(comprobante.puntoVenta, comprobante.numero)}
            </span>
            <EtiquetaEstado estado={comprobante.estado} />
          </div>
          <p className="mt-0.5 text-base text-muted-foreground">
            Emitida el {fechaLarga.format(comprobante.fechaEmision)}
            {comprobante.fechaEmisionOriginal &&
              ` · antes ${fechaCorta.format(comprobante.fechaEmisionOriginal)}`}
            {comprobante.sucursal ? ` · ${comprobante.sucursal}` : ""}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Dos salidas distintas y las dos hacen falta: la hoja se abre para
              mirarla o mandarla a la impresora, y el PDF se descarga para
              adjuntarlo a un correo o dárselo al contador. */}
          <Link
            href={`/comprobante/${comprobante.id}`}
            target="_blank"
            className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
          >
            <Printer className="h-5 w-5" />
            Imprimir
          </Link>
          <a
            href={`/api/comprobantes/${comprobante.id}/pdf`}
            className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
          >
            <Download className="h-5 w-5" />
            PDF
          </a>
          {editable && <MandarPorWhatsapp tipo="comprobante" id={comprobante.id} />}
        </div>
      </div>

      {sinArqueo && (
        <p
          role="status"
          className="estado-espera flex items-center gap-2 rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]"
        >
          <ShieldAlert className="h-5 w-5 shrink-0" />
          El efectivo no entró a ningún arqueo: registralo a mano desde el mostrador.
        </p>
      )}

      {comprobante.ventaAnulada && !anulada && (
        <p
          role="status"
          className="estado-problema flex items-center gap-2 rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base font-medium text-[var(--estado-tinta)]"
        >
          <ShieldAlert className="h-5 w-5 shrink-0" />
          Venta anulada{comprobante.pedido ? ` · ${comprobante.pedido}` : ""}
        </p>
      )}

      {/* Estado fiscal: es lo primero que hay que saber del comprobante */}
      {comprobante.cae && comprobante.caeAmbiente === "homologacion" ? (
        // Un CAE de prueba no es una autorización: no va al libro IVA.
        <section className="tarjeta-atencion flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3.5">
          <ShieldAlert className="h-5 w-5 shrink-0 text-acento-texto" />
          <p className="text-base">
            De prueba · <span className="tabular">CAE {comprobante.cae}</span>
          </p>
        </section>
      ) : comprobante.cae ? (
        <section className="estado-ok flex flex-wrap items-center gap-x-4 gap-y-1 rounded-xl border border-[var(--estado-tinta)]/30 bg-[var(--estado-fondo)] px-5 py-3.5">
          <ShieldCheck className="h-5 w-5 shrink-0" />
          <p className="text-base">
            Autorizada por ARCA · <span className="tabular">CAE {comprobante.cae}</span>
          </p>
          {comprobante.caeVencimiento && (
            <p className="text-base opacity-80">
              vence el {fechaCorta.format(comprobante.caeVencimiento)}
            </p>
          )}
        </section>
      ) : (
        <section className="tarjeta-atencion p-5">
          <h2 className="flex items-center gap-2 text-base font-medium">
            <ShieldAlert className="h-5 w-5 text-acento-texto" />
            Sin autorización de ARCA
          </h2>
          {/* El motivo de ARCA viene crudo («[10016] El numero o fecha…»):
              se muestra qué hay que hacer y el texto original queda plegado
              para el contador o para quien mantiene el sistema
              (lib/fiscal/rechazos-arca.ts). */}
          {motivosDeRechazo(comprobante.observacionesArca).map((m, i) => (
            <div key={i} className="mt-2">
              <p className="text-base font-medium">{m.queHacer}</p>
              <details className="mt-1 text-base text-muted-foreground">
                <summary className="cursor-pointer">Lo que dijo ARCA</summary>
                <p className="mt-1">{m.original}</p>
              </details>
            </div>
          ))}
          {/* Sin certificado no hay a quién pedirle el CAE: el botón solo
              devolvía un error. Queda el camino a cargarlo (mes 23). */}
          {editable && autorizable && !comprobante.cae && comprobante.conArca === false && (
            <div className="mt-3">
              <Link
                href="/admin/arca/configuracion"
                className="inline-flex h-10 items-center rounded-lg border border-linea px-3.5 text-base font-medium hover:bg-hundida"
              >
                Cargar el certificado de ARCA
              </Link>
            </div>
          )}
          {editable && autorizable && comprobante.conArca !== false && serie?.tramo && (
            // Con más de 15 sin CAE atrás (facturacion.maxAnteriores), ARCA no
            // se pide desde acá: la serie se autoriza de a 15, desde el que
            // tiene justo 15 atrás. El botón autoriza ese tramo desde acá
            // mismo, del primero sin CAE a ese: antes era un enlace con cara
            // de acción que llevaba a otra factura donde había que volver a
            // tocar «Autorizar» (M2S3-091).
            <div className="mt-3">
              <BotonAutorizar
                id={serie.tramo.invoiceId}
                rechazado={false}
                etiqueta={`Autorizar del ${numeroFormateado(comprobante.puntoVenta, serie.tramo.desde)} al ${numeroFormateado(comprobante.puntoVenta, serie.tramo.numero)}`}
                consecuencias={[plural(serie.anterioresSinCae, "anterior", "anteriores") + " sin CAE"]}
              />
            </div>
          )}
          {editable && autorizable && comprobante.conArca !== false && !serie?.tramo && (
            <div className="mt-3">
              <BotonAutorizar
                id={comprobante.id}
                rechazado={comprobante.estado === "rechazada"}
                consecuencias={consecuenciasDelEnvio(
                  comprobante.fechaEmision,
                  serie?.anterioresSinCae ?? 0,
                )}
              />
            </div>
          )}
          {editable && autorizable && (comprobante.estado === "rechazada" || comprobante.estado === "emitida") && (
            <div className="mt-3">
              <CorregirReceptor
                rechazado={comprobante.estado === "rechazada"}
                id={comprobante.id}
                nombre={comprobante.receptorNombre}
                cuit={comprobante.receptorCuit}
                condicion={comprobante.receptorCondicionIva}
                domicilio={comprobante.receptorDomicilio}
              />
            </div>
          )}
          {/* La salida de una serie trabada: irreversible, así que va última
              y plegada. Un borrador no tiene número que liberar. */}
          {editable && serie && comprobante.estado !== "borrador" && (
            <div className="mt-3">
              <DarDeBaja
                id={comprobante.id}
                puntoVenta={comprobante.puntoVenta}
                numero={comprobante.numero}
                corren={serie.corren}
                deuda={serie.deuda}
                receptor={comprobante.receptorNombre}
                bloqueo={serie.bloqueo}
              />
            </div>
          )}
        </section>
      )}

      {aviso && (
        <section className="tarjeta p-5">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
            Mandársela por WhatsApp
          </h2>
          <AvisarPorWhatsapp aviso={aviso} atajo />
        </section>
      )}

      <div className="grid gap-4 lg:grid-cols-[1fr_20rem]">
        <div className="space-y-4">
          {/* Detalle */}
          <section className="tarjeta overflow-hidden">
            <h2 className="border-b px-5 py-3.5 text-base font-medium">
              Detalle
              <span className="ml-2 text-base font-normal text-muted-foreground">
                {plural(comprobante.items.length, "renglón", "renglones")}
              </span>
            </h2>

            {/* Sin ancho mínimo ni desplazamiento: debajo de 640 px la tabla
                se apila sola (tablas-apilables). */}
            <div>
              <table className="w-full text-left">
                <thead>
                  <tr className="border-b text-sm uppercase tracking-[0.06em] text-muted-foreground">
                    <th scope="col" className="px-5 py-2.5 font-semibold">Descripción</th>
                    <th scope="col" className="px-3 py-2.5 text-right font-semibold">Cantidad</th>
                    <th scope="col" className="px-3 py-2.5 text-right font-semibold">
                      {discrimina ? "P. unit. neto" : "P. unitario"}
                    </th>
                    {discrimina && (
                      <th scope="col" className="px-3 py-2.5 text-right font-semibold">IVA</th>
                    )}
                    <th scope="col" className="px-5 py-2.5 text-right font-semibold">Subtotal</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {comprobante.items.map((item) => (
                    <tr key={item.id}>
                      <td className="px-5 py-3 text-base">{item.descripcion}</td>
                      <td className="tabular px-3 py-3 text-right text-base">
                        {/* Sin unidad es por unidad, como en el PDF: «10» solo no decía qué. */}
                        {cantidadConUnidad(Number(item.cantidad), item.unidad || "unidad", item.descripcion)}
                      </td>
                      {/* Con los decimales que hagan falta para que
                          cantidad × unitario dé el subtotal (M3S2-063), los
                          mismos en toda la columna (M4-018). */}
                      <td className="tabular px-3 py-3 text-right text-base">
                        {unitarioConDecimales(Number(discrimina ? item.neto : item.subtotal), Number(item.cantidad), decimalesDelUnitario)}
                      </td>
                      {discrimina && (
                        <td className="tabular px-3 py-3 text-right text-base text-muted-foreground">
                          {Number(item.alicuotaIva)}%
                        </td>
                      )}
                      {/* En la A la fila va neta: cantidad × unitario neto
                          = subtotal neto, y el IVA abajo. Con el subtotal
                          con IVA la fila no se podía verificar (H080). */}
                      <td className="tabular px-5 py-3 text-right text-base font-medium">
                        {formatearMontoContable(discrimina ? item.neto : item.subtotal)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Totales: en la A el IVA se discrimina; en la B va incluido.
                Todos con sus centavos, como el papel: el total sin ellos al
                lado del neto y el IVA con ellos no se podía sumar (mes 23). */}
            <dl className="space-y-1.5 border-t bg-muted/40 px-5 py-4 text-base">
              {discrimina ? (
                <>
                  <Fila etiqueta="Neto gravado" valor={formatearMontoContable(comprobante.neto)} />
                  {Number(comprobante.iva21) > 0 && (
                    <Fila etiqueta="IVA 21%" valor={formatearMontoContable(comprobante.iva21)} />
                  )}
                  {Number(comprobante.iva105) > 0 && (
                    <Fila etiqueta="IVA 10,5%" valor={formatearMontoContable(comprobante.iva105)} />
                  )}
                  {Number(comprobante.iva27) > 0 && (
                    <Fila etiqueta="IVA 27%" valor={formatearMontoContable(comprobante.iva27)} />
                  )}
                  {Number(comprobante.exento) > 0 && (
                    <Fila etiqueta="Exento" valor={formatearMontoContable(comprobante.exento)} />
                  )}
                </>
              ) : (
                <Fila
                  etiqueta="Subtotal"
                  valor={formatearMontoContable(Number(comprobante.total) - Number(comprobante.tributosTotal))}
                />
              )}

              {comprobante.tributos.map((tributo) => (
                <Fila
                  key={tributo.id}
                  etiqueta={`${tributo.descripcion} (${Number(tributo.alicuota)}%)`}
                  valor={formatearMontoContable(tributo.importe)}
                />
              ))}

              <div className="flex items-baseline justify-between border-t pt-2.5">
                <dt className="font-semibold">Total</dt>
                <dd className="tabular text-2xl font-bold">
                  {formatearMontoContable(comprobante.total)}
                </dd>
              </div>

              {!discrimina && totalIva > 0 && (
                // Un par dt/dd como las otras filas: un <p> suelto dentro del
                // <dl> rompía la lista para el lector (22/12).
                <div className="flex gap-1 pt-1 text-sm text-muted-foreground">
                  {/* En esta factura no se discrimina, pero se informa a ARCA igual. */}
                  <dt>IVA contenido:</dt>
                  <dd className="tabular">{formatearMontoContable(totalIva)}</dd>
                </div>
              )}
            </dl>
          </section>

          {/* La nota de una devolución: cómo y cuándo salió la plata. Tenía
              «Cobros» vacío y el egreso no aparecía en ningún lado (M2S3-046). */}
          {comprobante.devolucion && (
            <section className="tarjeta overflow-hidden">
              <h2 className="flex items-baseline justify-between gap-3 border-b px-5 py-3.5 text-base font-medium">
                Devolución
                <span className="tabular text-base font-normal text-muted-foreground">
                  {fechaCorta.format(new Date(comprobante.devolucion.fecha))}
                </span>
              </h2>
              <ul className="divide-y">
                {(comprobante.devolucion.partes.length > 0
                  ? comprobante.devolucion.partes
                  : [{ medio: comprobante.devolucion.destino, importe: comprobante.devolucion.importe }]
                ).map((p) => (
                  <li key={p.medio} className="flex items-baseline justify-between gap-3 px-5 py-3">
                    <span className="text-base">{DEVUELTO_POR[p.medio] ?? MEDIOS[p.medio] ?? p.medio}</span>
                    <span className="tabular text-base font-medium">{formatearMonto(-p.importe)}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          {/* Cobros: una nota sin cobros no muestra la caja vacía. */}
          {(!comprobante.tipo.startsWith("nota_credito") || comprobante.cobros.length > 0) && (
          <section className="tarjeta overflow-hidden">
            <h2 className="flex items-baseline justify-between gap-3 border-b px-5 py-3.5 text-base font-medium">
              Cobros
              {!anulada && !comprobante.tipo.startsWith("nota_credito") && (
                // Las palabras en la letra del texto; solo el importe en la de
                // las cifras («cobrada» en mono parecía un código).
                <span
                  className={`text-base font-normal ${
                    comprobante.saldo > 0 ? "text-brand-orange-dark" : "text-saldo-favor"
                  }`}
                >
                  {comprobante.ventaAnulada ? (
                    "Venta anulada"
                  ) : comprobante.saldo > 0 ? (
                    <>
                      Saldo <span className="tabular">{formatearMonto(comprobante.saldo)}</span>
                      {comprobante.enCuenta ? " en cuenta corriente" : ""}
                    </>
                  ) : (
                    "Cobrada"
                  )}
                </span>
              )}
            </h2>

            {comprobante.cobrosDelPedido.length > 0 && (
              <ul className="divide-y border-b">
                {comprobante.cobrosDelPedido.map((cobro, i) => (
                  <li key={i} className="flex items-baseline justify-between gap-3 px-5 py-3">
                    <span className="text-base">
                      {MEDIOS[cobro.medio] ?? cobro.medio}
                      {/* La venta anulada trae la devolución en negativo. */}
                      {cobro.monto < 0 && <span className="ml-2 text-sm text-muted-foreground">devuelto</span>}
                      <span className="tabular ml-2 text-sm text-muted-foreground">
                        {fechaCorta.format(cobro.fecha)}
                      </span>
                      {cobro.reciboId && (
                        <a
                          href={`/api/recibos/${cobro.reciboId}/pdf`}
                          target="_blank"
                          rel="noopener"
                          className="codigo ml-2 text-sm text-muted-foreground underline underline-offset-2 hover:text-foreground"
                        >
                          {cobro.recibo}
                        </a>
                      )}
                    </span>
                    <span className="tabular text-base font-medium">{formatearMonto(cobro.monto)}</span>
                  </li>
                ))}
              </ul>
            )}

            {/* La nota de crédito que la acreditó, al lado del recibo: una
                factura «cobrada» con un solo cobro de la mitad parecía
                deuda (M4-104). */}
            {(comprobante.notasDeCredito ?? []).length > 0 && (
              <ul className="divide-y border-b">
                {(comprobante.notasDeCredito ?? []).map((nota) => (
                  <li key={nota.id} className="flex items-center justify-between gap-3 px-5 py-1.5">
                    <span className="text-base">
                      <Link
                        href={`/admin/facturacion/${nota.id}`}
                        className="inline-flex min-h-11 items-center underline decoration-current/30 underline-offset-4 hover:decoration-current"
                      >
                        {nota.etiqueta}
                      </Link>
                      <span className="tabular ml-2 text-sm text-muted-foreground">{fechaCorta.format(new Date(nota.fecha))}</span>
                    </span>
                    <span className="tabular text-base font-medium">{formatearMonto(nota.total)}</span>
                  </li>
                ))}
              </ul>
            )}

            {comprobante.cobros.length > 0 && (
              <ul className="divide-y border-b">
                {comprobante.cobros.map((cobro) => (
                  <li
                    key={cobro.id}
                    className="flex items-baseline justify-between gap-3 px-5 py-3"
                  >
                    <span className="text-base">
                      {MEDIOS[cobro.medio] ?? cobro.medio}
                      {cobro.referencia && (
                        <span className="ml-2 text-sm text-muted-foreground">
                          {cobro.referencia}
                        </span>
                      )}
                      <span className="tabular ml-2 text-sm text-muted-foreground">
                        {fechaCorta.format(cobro.fecha)}
                      </span>
                      {cobro.receiptId && (
                        <a
                          href={`/api/recibos/${cobro.receiptId}/pdf`}
                          target="_blank"
                          rel="noopener"
                          className="codigo ml-2 text-sm text-muted-foreground underline underline-offset-2 hover:text-foreground"
                        >
                          {cobro.recibo ?? "recibo"}
                        </a>
                      )}
                    </span>
                    <span className="flex shrink-0 items-center gap-1">
                      <span className="tabular text-base font-medium">
                        {formatearMonto(cobro.monto)}
                      </span>
                      {/* El recibo se anula desde acá: el de alguien sin
                          ficha no tenía desde dónde, y la baja quedaba
                          trabada (M4-097). */}
                      {editable && cobro.receiptId && !anulada && (
                        <AnularRecibo
                          id={cobro.receiptId}
                          numero={cobro.recibo ?? ""}
                          importe={Number(cobro.monto)}
                          cliente={comprobante.receptorNombre}
                          sinCuenta={!comprobante.customerId}
                        />
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            )}

            {editable && !anulada && !comprobante.ventaAnulada && comprobante.saldo > 0 && (
              <div className="p-5">
                {/* La clave cambia con cada cobro: el formulario vuelve a
                    nacer vacío, con el saldo nuevo propuesto. Quedaba con el
                    importe y el número de operación del cobro anterior y el
                    medio en Efectivo, listo para cobrar dos veces (M2S1-006). */}
                <FormularioCobro
                  key={`${comprobante.saldo}-${comprobante.enCuenta}-${comprobante.cobros.length}`}
                  id={comprobante.id}
                  saldo={comprobante.saldo}
                  // La que ya se debe en la cuenta no ofrece pasarla otra vez.
                  conCliente={Boolean(comprobante.customerId) && !comprobante.enCuenta}
                />
              </div>
            )}
          </section>
          )}
        </div>

        <div className="space-y-4">
          <section className="tarjeta p-5">
            <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
              Cliente
            </h2>
            <p className="text-base font-medium">{comprobante.receptorNombre}</p>
            <dl className="mt-2 space-y-1.5 text-base">
              <Dato
                etiqueta="CUIT"
                valor={formatearCuit(comprobante.receptorCuit)}
                tabular
              />
              <Dato
                etiqueta="Condición IVA"
                valor={
                  CONDICIONES[comprobante.receptorCondicionIva] ??
                  comprobante.receptorCondicionIva
                }
              />
              {comprobante.receptorDomicilio && (
                <Dato etiqueta="Domicilio" valor={comprobante.receptorDomicilio} />
              )}
            </dl>

            {veCliente && comprobante.customerId && (
              <Link
                href={`/admin/clientes/${comprobante.customerId}`}
                className="mt-3 inline-flex h-10 w-full items-center justify-center rounded-lg border text-base font-medium transition-colors hover:bg-muted"
              >
                Ver ficha del cliente
              </Link>
            )}
            {/* Casos, 41: la B que el cliente necesitaba A. Entera y con CAE:
                con una nota parcial encima va por Facturación › Nueva. */}
            {editable &&
              comprobante.tipo === "factura_b" &&
              comprobante.cae &&
              !anulada &&
              Number(comprobante.acreditado) === 0 && (
                <RehacerComoA id={comprobante.id} nombre={comprobante.receptorNombre} cuit={comprobante.receptorCuit} />
              )}
          </section>

          {comprobante.reemplazadaPor && (
            <Link
              href={`/admin/facturacion/${comprobante.reemplazadaPor.id}`}
              className="tarjeta flex items-center gap-3 p-5 transition-colors hover:bg-muted/50"
            >
              <RefreshCcw className="h-5 w-5 shrink-0 text-muted-foreground" />
              <span className="text-base">
                <span className="block font-medium">Rehecha como</span>
                <span className="tabular text-muted-foreground">{comprobante.reemplazadaPor.etiqueta}</span>
              </span>
            </Link>
          )}
          {comprobante.reemplaza && (
            <Link
              href={`/admin/facturacion/${comprobante.reemplaza.id}`}
              className="tarjeta flex items-center gap-3 p-5 transition-colors hover:bg-muted/50"
            >
              <RefreshCcw className="h-5 w-5 shrink-0 text-muted-foreground" />
              <span className="text-base">
                <span className="block font-medium">Reemplaza a la</span>
                <span className="tabular text-muted-foreground">{comprobante.reemplaza.etiqueta}</span>
              </span>
            </Link>
          )}

          {vePedido && comprobante.orderId && (
            <Link
              href={`/admin/pedidos/${comprobante.orderId}`}
              className="tarjeta flex items-center gap-3 p-5 transition-colors hover:bg-muted/50"
            >
              <Truck className="h-5 w-5 shrink-0 text-muted-foreground" />
              <span className="text-base">
                <span className="block font-medium">Pedido asociado</span>
                <span className="codigo text-muted-foreground">
                  {comprobante.pedido ?? comprobante.observaciones ?? "Ver el pedido"}
                </span>
              </span>
            </Link>
          )}

          {comprobante.comprobanteOrigenId && (
            <Link
              href={`/admin/facturacion/${comprobante.comprobanteOrigenId}`}
              className="tarjeta block p-5 transition-colors hover:bg-muted/50"
            >
              {/* «Anula parcialmente: Factura A 0015-00000105 del 27/11/26»,
                  lo mismo que el papel (M3S3-006). */}
              <p className="text-base font-medium">{comprobante.asociado ?? "Comprobante que corrige"}</p>
            </Link>
          )}

          {!comprobante.cae && devolucion && !anulada && (
            <section id="devolucion" className="tarjeta scroll-mt-24 p-5">
              <NotasSobreElComprobante
                invoiceId={comprobante.id}
                items={comprobante.items.map((i) => ({
                  id: i.id,
                  descripcion: i.descripcion,
                  cantidad: Number(i.cantidad),
                  subtotal: Number(i.subtotal),
                }))}
                total={Number(comprobante.total)}
                acreditado={Number(comprobante.acreditado)}
                devolucion={devolucion}
                soloDevolucion
              />
            </section>
          )}

          {/* Sin CAE no hay nada que anular ni que corregir con una nota:
              ARCA rechazaría la nota, y anularlo dejaba el número trabando la
              serie. Lo que no tiene CAE se da de baja, arriba. */}
          {editable && !anulada && comprobante.estado !== "borrador" && comprobante.cae && (
            <>
              {/* Las notas van antes que anular a propósito: acreditar dos
                  placas falladas es lo frecuente y anular la factura entera es
                  la excepción. El orden empuja hacia la corrección más chica. */}
              {!deLaVenta?.ventaAnulada && (
                <section id="devolucion" className="tarjeta scroll-mt-24 p-5">
                  <NotasSobreElComprobante
                    invoiceId={comprobante.id}
                    items={comprobante.items.map((i) => ({
                      id: i.id,
                      descripcion: i.descripcion,
                      cantidad: Number(i.cantidad),
                      subtotal: Number(i.subtotal),
                    }))}
                    total={Number(comprobante.total)}
                    acreditado={Number(comprobante.acreditado)}
                    revierteConDebito={comprobante.tipo.startsWith("nota_credito")}
                    devolucion={devolucion}
                  />
                </section>
              )}

              {(!devolucion || devueltaEntera) && (
                <section className="tarjeta p-5">
                  <AnularComprobante
                    id={comprobante.id}
                    revierteConDebito={comprobante.tipo.startsWith("nota_credito")}
                  />
                </section>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function Fila({ etiqueta, valor }: { etiqueta: string; valor: string }) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-muted-foreground">{etiqueta}</dt>
      <dd className="tabular">{valor}</dd>
    </div>
  );
}

function Dato({
  etiqueta,
  valor,
  tabular = false,
}: {
  etiqueta: string;
  valor: string;
  tabular?: boolean;
}) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="shrink-0 text-muted-foreground">{etiqueta}</dt>
      <dd className={`text-right ${tabular ? "tabular" : ""}`}>{valor}</dd>
    </div>
  );
}
