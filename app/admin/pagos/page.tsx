import type { Metadata } from "next";
import { connection } from "next/server";
import Link from "next/link";
import { FlaskConical, Landmark, Wallet } from "lucide-react";
import { CifraGrande } from "@/components/admin/cifra-grande";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { FiltroPeriodo } from "@/components/admin/filtro-periodo";
import { leerPeriodo, resolverPeriodo } from "@/lib/periodos";
import {
  AcentoEstado,
  EtiquetaEstado, pastilla } from "@/components/admin/etiqueta-estado";
import { fechaHora, formatearImporte, formatearMonto, plural } from "@/lib/formato";
import {
  cobranzasDelPeriodo,
  panelDePagos,
  type PagoListado,
} from "@/lib/dal/admin/pagos";
import { leerPagina, Paginador, POR_PAGINA } from "@/components/admin/paginador";
import { AccionesCobro } from "./acciones";
import { RefrescarEnVivo } from "@/components/vivo/refrescar-en-vivo";
import { DatosBancarios } from "./banco";
import { ConexionMercadoPago, RESULTADOS_MP } from "./mercadopago";
import { staffOrNull } from "@/lib/dal/session";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cobranzas" };

const PROVEEDORES: Record<string, string> = {
  mercado_pago: "Mercado Pago",
  transferencia: "Transferencia",
  demo: "Simulado",
};

const TIPOS: Record<string, string> = {
  pedido: "Pedido",
  deuda: "Cuenta corriente",
  inscripcion: "Inscripción",
};

/** Cómo se lee cada medio de cobro. */
const MEDIOS: Record<string, string> = {
  efectivo: "Efectivo",
  transferencia: "Transferencia",
  deposito: "Depósito bancario",
  cheque: "Cheque",
  echeq: "e-Cheq",
  tarjeta_debito: "Débito",
  tarjeta_credito: "Crédito",
  mercado_pago: "Mercado Pago",
  retencion: "Retención",
};

/**
 * El medio de un cobro de Mercado Pago: Go guarda el `payment_method_id` (o
 * el `payment_type_id`) tal cual, y el renglón decía «Mercado Pago ·
 * account_money» (recorrido del 29/12). Lo mismo que lee el cliente en el
 * aviso (notificaciones.medioLegible).
 */
const MEDIOS_MP: Record<string, string> = {
  account_money: "dinero en cuenta",
  digital_wallet: "dinero en cuenta",
  credit_card: "Crédito",
  debit_card: "Débito",
  prepaid_card: "Débito",
  debvisa: "Débito Visa",
  debmaster: "Débito Mastercard",
  debcabal: "Débito Cabal",
  maestro: "Débito Maestro",
  master: "Crédito Mastercard",
  visa: "Crédito Visa",
  amex: "Crédito American Express",
  naranja: "Crédito Naranja",
  cabal: "Crédito Cabal",
  ticket: "Efectivo",
  atm: "Efectivo",
  rapipago: "Efectivo en Rapipago",
  pagofacil: "Efectivo en Pago Fácil",
  bank_transfer: "Transferencia",
};

function medioLegible(medio: string): string {
  const m = MEDIOS[medio] ?? MEDIOS_MP[medio];
  if (m) return m;
  const suelto = medio.replace(/_/g, " ").trim();
  return suelto.charAt(0).toUpperCase() + suelto.slice(1);
}

const ORIGENES: Record<string, string> = {
  panel: "Cuenta corriente",
  mostrador: "Mostrador",
  portal: "Mi cuenta",
  mercado_pago: "En línea",
  factura: "Factura",
  transferencia: "En línea",
};

/**
 * Las cobranzas: toda la plata que entró de clientes en el período.
 *
 * Se llamaba «Cobros» y mostraba solo los cobros en línea: lo cobrado en el
 * mostrador, desde la ficha de un cliente o con un cheque no aparecía, y el
 * «acreditado este mes» no era el de nadie. Ahora el listado son todos los
 * recibos del período, de cualquier origen y medio, más los pedidos pagados
 * en el sitio (que no emiten recibo), con el total por medio sumado en el
 * servidor (backend/internal/reportes/cobranzas.go).
 *
 * Arriba, lo que espera una decisión: las transferencias a verificar contra
 * el extracto. Después los rechazos del período, que son clientes que
 * quisieron pagar y no pudieron. Los datos bancarios se tocan una vez:
 * están detrás de un botón del encabezado.
 *
 * Fuera quedaron la variable de entorno de Mercado Pago y los avisos crudos
 * del webhook: son cosas de quien mantiene el sistema, no de quien cobra.
 */
export default async function PagosPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string; pagina?: string; mp?: string }>;
}) {
  const params = await searchParams;
  // El período sale de la hora: sin esto, `next dev` marcaba «new Date()
  // while prerendering» en cada visita.
  await connection();
  const periodo = resolverPeriodo(leerPeriodo(params.periodo));
  const pagina = leerPagina(params.pagina);

  const [{ pagos, resumen, datosBancarios: banco, mercadoPago, cuentaMercadoPago }, cobranzas, sesion] = await Promise.all([
    panelDePagos(periodo.clave),
    cobranzasDelPeriodo(periodo.clave, pagina, POR_PAGINA),
    staffOrNull(),
  ]);
  const esAdmin = sesion?.staffRole === "admin";
  const resultadoMP = params.mp ? RESULTADOS_MP[params.mp] : undefined;
  // El botón «Conectar» ya dice que falta Mercado Pago.
  const ofreceConectar = esAdmin && cuentaMercadoPago.origen === "ninguno" && cuentaMercadoPago.conectable;

  const aVerificar = pagos.filter((p) => p.estado === "en_revision");
  const rechazados = pagos.filter((p) => p.estado === "rechazado");
  const sinConfirmar = pagos.filter(
    (p) =>
      p.proveedor === "mercado_pago" &&
      (p.estado === "iniciado" || p.estado === "pendiente"),
  );

  return (
    <div className="space-y-6">
      {/* Se factura, se cobra o se cancela en otra pantalla, o se acredita
          un cobro en otra pestaña: esta se refresca sola (canales «ventas» y
          «cobros», M2S2-099, M3S1-034 y M3S3-045). */}
      <RefrescarEnVivo canales={["ventas", "cobros"]} />
      {/* El mismo nombre que el menú (mes simulado, H137). */}
      <EncabezadoPanel titulo="Cobranzas" resumen={periodo.etiqueta}>
        <FiltroPeriodo actual={periodo.clave} />
        {/* Sin token, o con token y sin el secreto del webhook (los avisos se
            descartarían): el checkout no se ofrece. */}
        {(mercadoPago === "apagado" || mercadoPago === "sin_secreto") && !ofreceConectar && (
          <span className="estado-problema inline-flex h-11 items-center rounded-full bg-[var(--estado-fondo)] px-4 text-base font-medium text-[var(--estado-tinta)]">
            Mercado Pago apagado
          </span>
        )}
        {/* Sin CBU ni alias la tienda no ofrece transferencia ni Mi cuenta
            deja pagar por transferencia (mes simulado, M3S1-016). */}
        {!banco?.cbu && !banco?.alias && (
          <span className="estado-problema inline-flex h-11 items-center rounded-full bg-[var(--estado-fondo)] px-4 text-base font-medium text-[var(--estado-tinta)]">
            Faltan los datos para transferir
          </span>
        )}
        <ConexionMercadoPago cuenta={cuentaMercadoPago} esAdmin={esAdmin} />
        <DatosBancarios datos={banco} />
        <Link
          href="/admin/facturacion"
          className="tarjeta inline-flex h-11 items-center gap-2 px-3.5 text-base font-medium transition-colors hover:text-acento-texto"
        >
          <Landmark className="h-5 w-5" />
          Facturación
        </Link>
      </EncabezadoPanel>

      {resultadoMP && (
        <p
          role="status"
          className={`${resultadoMP.problema ? "estado-problema" : "estado-ok"} rounded-xl bg-[var(--estado-fondo)] px-4 py-3 text-base font-medium text-[var(--estado-tinta)]`}
        >
          {resultadoMP.texto}
        </p>
      )}

      {mercadoPago === "demo" && !resumen.enVivo && (
        <section className="tarjeta-atencion flex items-center gap-3 p-4">
          <FlaskConical className="h-5 w-5 shrink-0 text-acento-texto" />
          <h2 className="text-base font-semibold">
            Mercado Pago en modo de prueba
          </h2>
        </section>
      )}

      {aVerificar.length > 0 && (
        <Grupo titulo="A verificar" pagos={aVerificar} atencion />
      )}

      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <div className="tarjeta p-5">
          <p className="text-base font-semibold text-texto-2">Cobrado</p>
          <p className="mt-1">
            <CifraGrande className="font-bold tracking-[-0.03em]">{formatearImporte(cobranzas.cobrado)}</CifraGrande>
          </p>
          {/* Lo cobrado de verdad: los recibos, lo cobrado en línea y el
              mostrador, sin los cheques que rebotaron (H137/H349). */}
          <p className="mt-2 text-base text-texto-2">
            {/* Las devoluciones se listan abajo pero no son cobros ni restan:
                «7 cobros» eran 6 y una devolución (cuadre, 22/12/2026). */}
            {[
              cobranzas.total - cobranzas.devoluciones > 0 ? plural(cobranzas.total - cobranzas.devoluciones, "cobro") : null,
              cobranzas.ventas > 0 ? plural(cobranzas.ventas, "venta del mostrador", "ventas del mostrador") : null,
              cobranzas.devoluciones > 0
                ? `${plural(cobranzas.devoluciones, "devolución", "devoluciones")} por ${formatearImporte(cobranzas.devuelto)}, aparte`
                : null,
            ]
              .filter(Boolean)
              .join(" · ") || "Sin cobros"}
          </p>
        </div>
        <div className="tarjeta-hundida grid grid-cols-2 gap-x-6 gap-y-3 p-5 sm:grid-cols-3">
          {cobranzas.porMedio.length === 0 ? (
            <p className="text-base text-texto-2">Sin cobros en el período.</p>
          ) : (
            cobranzas.porMedio.map((m) => (
              <div key={m.medio} className="min-w-0">
                <p className="text-base text-texto-2">
                  {MEDIOS[m.medio] ?? m.medio}
                </p>
                {/* «$ 399.662.467,60» no entraba en media columna a 375. */}
                <p>
                  <CifraGrande tope={20} className="font-semibold">
                    {formatearImporte(m.total)}
                  </CifraGrande>
                </p>
              </div>
            ))
          )}
        </div>
      </div>

      {rechazados.length > 0 && (
        <Grupo titulo="Rechazados" pagos={rechazados} />
      )}
      {sinConfirmar.length > 0 && (
        <Grupo titulo="En línea sin confirmar" pagos={sinConfirmar} />
      )}

      <section className="tarjeta overflow-hidden">
        <header className="tarjeta-cabecera flex items-baseline justify-between gap-3 px-5 py-3.5">
          <h2 className="text-base font-semibold">Recibos y cobros</h2>
          <span className="tabular text-base text-muted-foreground">
            {cobranzas.total}
          </span>
        </header>
        {cobranzas.filas.length === 0 ? (
          <div className="px-6 py-14 text-center">
            <Wallet className="mx-auto h-10 w-10 text-muted-foreground/60" />
            <p className="mt-3 text-base text-muted-foreground">
              Sin cobros en el período.
            </p>
          </div>
        ) : (
          <div className="@container">
            <table className="hidden w-full text-base @4xl:table" data-tabla="fija">
              <thead>
                <tr className="text-left text-sm uppercase tracking-wide text-muted-foreground">
                  <th className="px-5 py-2.5 font-semibold">Cuándo</th>
                  <th className="px-5 py-2.5 font-semibold">De quién</th>
                  <th className="px-5 py-2.5 font-semibold">Comprobante</th>
                  <th className="px-5 py-2.5 font-semibold">Medios</th>
                  <th className="px-5 py-2.5 text-right font-semibold">Total</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-linea-suave">
                {cobranzas.filas.map((c) => (
                  <tr key={c.id} className={c.anulado ? "opacity-60" : ""}>
                    <td className="tabular px-5 py-3 text-muted-foreground">{fechaHora.format(c.fecha)}</td>
                    <td className="px-5 py-3">
                      <Quien c={c} />
                      <span className="block text-sm text-muted-foreground">
                        <Origen c={c} />
                      </span>
                    </td>
                    <td className="px-5 py-3">
                      <Comprobante c={c} />
                    </td>
                    <td className="px-5 py-3">
                      <Medios c={c} />
                    </td>
                    <td className="tabular px-5 py-3 text-right font-semibold">{formatearMonto(c.total)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {/* En el teléfono, sin columna de rótulos (se cortaban en «De q…»,
                «Me…»): la fecha con el origen y el total arriba, quién a todo
                el ancho, y el comprobante con los medios como chips. */}
            <ul className="divide-y divide-linea-suave @4xl:hidden">
              {cobranzas.filas.map((c) => (
                <li key={c.id} className={`space-y-1.5 px-4 py-3 ${c.anulado ? "opacity-60" : ""}`}>
                  <div className="flex items-baseline justify-between gap-3">
                    <span className="tabular whitespace-nowrap text-sm text-muted-foreground">{fechaHora.format(c.fecha)}</span>
                    <span className="tabular shrink-0 text-lg font-semibold">{formatearMonto(c.total)}</span>
                  </div>
                  <p className="break-words text-base font-semibold">
                    <Quien c={c} />
                  </p>
                  {/* El origen baja con el comprobante: arriba, al lado de la
                      fecha, se cortaba en «Pedido P…» (mes simulado, H338). */}
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
                    <span className="whitespace-nowrap text-sm text-muted-foreground">
                      <Origen c={c} />
                    </span>
                    <Comprobante c={c} />
                    <Medios c={c} />
                  </div>
                </li>
              ))}
            </ul>
          </div>
        )}
        <div className="px-4">
          <Paginador
            pagina={pagina}
            total={cobranzas.total}
            params={{ periodo: params.periodo }}
          />
        </div>
      </section>
    </div>
  );
}

type Cobranza = Awaited<ReturnType<typeof cobranzasDelPeriodo>>["filas"][number];

/**
 * Lo que hay que mirar antes de acreditar uno a verificar: el mismo aviso
 * dos veces o el cliente sin deuda. Lo de más de una transferencia lo dice
 * el campo «Lo que entró al banco» (AccionesCobro), con lo que se escribe.
 */
function revisarAntesDeAcreditar(pago: PagoListado): string | undefined {
  if (pago.estado !== "en_revision") return undefined;
  // El pedido ya está cobrado entero: con cliente, toda la transferencia le
  // queda a favor; sin cliente, no se acredita y hay que devolverla. Va
  // antes que «el mismo importe que otro aviso»: el aviso repetido de un
  // pedido ya cobrado decía solo eso, y acreditarlo dejaba todo a favor.
  if (
    pago.tipo === "pedido" &&
    pago.proveedor === "transferencia" &&
    pago.saldoCliente !== null &&
    pago.saldoCliente <= 0.005
  ) {
    return pago.customerId
      ? `${pago.numeroPedido} ya está cobrado. Si es la misma transferencia con la que se cobró, rechazala. Si es otra, acreditarla le deja ${formatearImporte(pago.monto)} a favor en la cuenta corriente.`
      : `${pago.numeroPedido} ya está cobrado y no tiene cliente: si es la misma transferencia, rechazala; si es otra, hay que devolverla.`;
  }
  if (pago.duplicado) return "Es el mismo importe que otro aviso del mismo cliente, de minutos antes.";
  if (pago.saldoCliente === null) return undefined;
  if (pago.saldoCliente <= 0.005) {
    return `${pago.cliente ?? "El cliente"} no tiene deuda: acreditarlo le deja saldo a favor.`;
  }
  // Lo de más de una transferencia (o lo que queda debiendo) lo dice el
  // campo «Lo que entró al banco», con lo que escribe quien concilia.
  return undefined;
}

function Quien({ c }: { c: Cobranza }) {
  return c.customerId ? (
    <Link href={`/admin/clientes/${c.customerId}`} className="inline-flex min-h-11 items-center hover:text-acento-texto hover:underline sm:min-h-0">
      {c.cliente}
    </Link>
  ) : (
    <>{c.cliente}</>
  );
}

/** De dónde vino: un recibo de un pedido puntual no es «Cuenta corriente» (H268). */
function Origen({ c }: { c: Cobranza }) {
  // La plata que salió con una devolución (M2S3-046).
  if (c.tipo === "devolucion") return <>Devolución{c.pedido ? ` · ${c.pedido}` : ""}</>;
  if (c.tipo === "recibo" && c.pedido) return <>Pedido {c.pedido}</>;
  return <>{ORIGENES[c.origen] ?? c.origen}</>;
}

function Comprobante({ c }: { c: Cobranza }) {
  return (
    <span className="inline-flex flex-wrap items-baseline gap-x-2">
      {c.tipo === "recibo" ? (
        <a
          href={`/api/recibos/${c.id}/pdf`}
          target="_blank"
          rel="noopener"
          className="codigo whitespace-nowrap font-medium hover:text-acento-texto hover:underline"
        >
          Recibo {c.numero}
        </a>
      ) : c.tipo === "devolucion" ? (
        c.numero ? (
          <Link href={`/admin/facturacion/${c.id}`} className="codigo whitespace-nowrap font-medium hover:text-acento-texto hover:underline">
            Nota de crédito {c.numero}
          </Link>
        ) : (
          "Devolución"
        )
      ) : c.orderId ? (
        <Link href={`/admin/pedidos/${c.orderId}`} className="whitespace-nowrap font-medium hover:text-acento-texto hover:underline">
          {/* Con el número: «Pedido en línea» no decía cuál, y al lado del
              recibo de lo de más de la misma transferencia no se sabía de qué. */}
          {c.pedido ? `Pedido ${c.pedido}` : "Pedido en línea"}
        </Link>
      ) : (
        "En línea"
      )}
      {c.anulado && <span className="estado-cerrado text-sm font-medium">Anulado</span>}
    </span>
  );
}

function Medios({ c }: { c: Cobranza }) {
  return (
    <span className="flex flex-wrap gap-1.5">
      {c.partes.map((p, i) =>
        p.chequeId ? (
          <Link
            key={i}
            href="/admin/cheques"
            className="tabular rounded-full bg-chip px-2.5 py-0.5 text-sm hover:text-acento-texto hover:underline"
          >
            {MEDIOS[p.medio] ?? p.medio} {formatearMonto(p.importe)}
          </Link>
        ) : (
          <span key={i} className="tabular rounded-full bg-chip px-2.5 py-0.5 text-sm">
            {MEDIOS[p.medio] ?? p.medio} {formatearMonto(p.importe)}
          </span>
        ),
      )}
    </span>
  );
}

function Grupo({
  titulo,
  pagos,
  atencion = false,
}: {
  titulo: string;
  pagos: PagoListado[];
  atencion?: boolean;
}) {
  return (
    <section className={atencion ? "tarjeta-atencion" : "tarjeta"}>
      <div className="tarjeta-cabecera flex flex-wrap items-baseline justify-between gap-2 px-5 py-4">
        <h2 className="text-base font-semibold">{titulo}</h2>
        <span className="tabular text-base text-muted-foreground">
          {pagos.length}
        </span>
      </div>

      <ul className="divide-y">
        {pagos.map((pago) => (
          <li
            key={pago.id}
            className="relative flex flex-wrap items-center gap-x-4 gap-y-2 overflow-hidden px-5 py-4"
          >
            <AcentoEstado estado={pago.estado} />

            <div className="min-w-[14rem] flex-1 pl-2">
              <p className="text-base font-medium">
                {pago.numeroPedido ? (
                  <Link
                    href={`/admin/pedidos/${pago.orderId}`}
                    className="hover:text-brand-orange-dark hover:underline"
                  >
                    Pedido {pago.numeroPedido}
                  </Link>
                ) : (
                  (TIPOS[pago.tipo] ?? pago.tipo)
                )}
              </p>
              <p className="text-base text-muted-foreground">
                {pago.cliente ?? "Sin ficha de cliente"} ·{" "}
                {PROVEEDORES[pago.proveedor] ?? pago.proveedor}
                {/* «Transferencia · transferencia» decía dos veces lo mismo. */}
                {pago.medio && pago.medio !== pago.proveedor && medioLegible(pago.medio) !== PROVEEDORES[pago.proveedor]
                  ? ` · ${medioLegible(pago.medio)}`
                  : ""}
              </p>
              {/* El comprobante que mandó por WhatsApp y cargó alguien de la
                  bandeja: de dónde vino y quién lo cargó. */}
              {pago.conversacionWhatsapp && (
                <p className="text-base text-muted-foreground">
                  <Link
                    href={`/admin/whatsapp?chat=${pago.conversacionWhatsapp}`}
                    className="font-medium text-foreground hover:text-brand-orange-dark hover:underline"
                  >
                    Llegó por WhatsApp
                  </Link>
                  {pago.cargadoPor ? ` · lo cargó ${pago.cargadoPor}` : ""}
                </p>
              )}
              {/* Lo que hace falta para decidir sin abrir la ficha (H375):
                  cuánto debe hoy y si es el mismo aviso que otro. */}
              {pago.estado === "en_revision" && (pago.saldoCliente !== null || pago.duplicado) && (
                <p className="mt-1 flex flex-wrap gap-1.5">
                  {pago.duplicado && (
                    <span className={pastilla("problema")}>
                      Repetido
                    </span>
                  )}
                  {pago.saldoCliente !== null && (
                    <span
                      className={`tabular rounded-full px-2.5 py-0.5 text-sm font-medium ${
                        pago.saldoCliente <= 0.005 ? "estado-problema bg-[var(--estado-fondo)]" : "bg-chip"
                      }`}
                    >
                      {pago.saldoCliente <= 0.005 ? "Sin deuda" : `Debe ${formatearMonto(pago.saldoCliente)}`}
                    </span>
                  )}
                </p>
              )}
              {pago.motivoRechazo && (
                <p className="mt-0.5 text-base text-brand-orange-dark">
                  {pago.motivoRechazo}
                </p>
              )}
            </div>

            <span className="tabular text-lg font-semibold">
              {formatearImporte(pago.monto)}
            </span>

            <EtiquetaEstado estado={pago.estado} />

            <span className="tabular w-36 text-right text-base text-muted-foreground">
              {fechaHora.format(pago.acreditadoAt ?? pago.createdAt)}
            </span>

            <AccionesCobro
              pagoId={pago.id}
              estado={pago.estado}
              proveedor={pago.proveedor}
              comprobanteUrl={pago.comprobanteUrl}
              cliente={pago.cliente}
              monto={formatearImporte(pago.monto)}
              pedidoCancelado={pago.pedidoCancelado}
              revisar={revisarAntesDeAcreditar(pago)}
              informado={pago.monto}
              falta={pago.saldoCliente}
              pedido={pago.numeroPedido ?? null}
              conCliente={Boolean(pago.customerId)}
              whatsapp={
                pago.conversacionWhatsapp ? { conversacionId: pago.conversacionWhatsapp, pedido: pago.numeroPedido ?? null } : undefined
              }
            />
          </li>
        ))}
      </ul>
    </section>
  );
}
