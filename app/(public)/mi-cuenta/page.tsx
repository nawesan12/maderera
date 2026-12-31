import Link from "next/link";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import {
  ArrowRight,
  MessageCircle,
  PackageOpen,
  Receipt,
  Scissors,
  ScrollText,
} from "lucide-react";
import { TarjetaPedido } from "@/components/cuenta/tarjeta-pedido";
import { misMovimientos } from "@/lib/dal/historial-cliente";
import {
  clienteDeLaSesion,
  type PermisosDeLaCuenta,
  miCuentaCorriente,
  misPedidos,
  misPresupuestos,
  permisosDe,
  resumenCuenta,
  type MovimientoConSaldo,
} from "@/lib/dal/cuenta";
import { pedidosEnCurso, saludoDelCliente } from "@/lib/cuenta/portal";
import { estiloDeEstado } from "@/components/admin/etiqueta-estado";
import { diasHasta, fechaCorta, formatearMonto, plural } from "@/lib/formato";
import { RespuestaPresupuesto } from "./presupuestos/respuesta";
import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { tienda } from "@/lib/dal/contenido";
import { textos } from "@/lib/sitio/textos";
import { resolver, type TextosDe } from "@/lib/sitio/editables/catalogo";
import { BIENVENIDA, ENCABEZADO_CUENTA, INICIO_CUENTA } from "@/lib/sitio/editables/cuenta";
import { partes, rellenar } from "@/lib/sitio/editables/rellenar";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export default async function ResumenCuentaPage() {
  const [cliente, resumen, pedidos, presupuestos, tx] = await Promise.all([
    clienteDeLaSesion(),
    resumenCuenta(),
    misPedidos(),
    misPresupuestos(),
    textos(),
  ]);
  const ti = resolver(tx.t, INICIO_CUENTA);
  const te = resolver(tx.t, ENCABEZADO_CUENTA);

  const enCurso = pedidos.filter(
    (p) => p.estado !== "entregado" && p.estado !== "cancelado",
  );
  const aResponder = presupuestos.filter((p) => p.aResponder);
  const operaACuenta = resumen.limiteCredito > 0 || resumen.saldo !== 0;

  // Cuenta recién creada y sin actividad: en vez de tres tarjetas vacías, se
  // muestra por dónde empezar.
  if (pedidos.length === 0 && presupuestos.length === 0 && !operaACuenta) {
    return (
      <Bienvenida
        nombre={cliente ? saludoDelCliente(cliente.nombre, cliente.cuit) : ""}
        vinculada={cliente?.vinculada ?? false}
        textos={resolver(tx.t, BIENVENIDA)}
      />
    );
  }

  // Lo último que movió el saldo y cuánto es de pedidos sin entregar: sin
  // eso el saldo subía o bajaba sin decir por qué (H303, H082).
  const [cuenta, recientes] = operaACuenta
    ? await Promise.all([miCuentaCorriente(), misMovimientos({ periodo: "3m", filtro: "todo" })])
    : [null, null];
  const ultimo = cuenta?.movimientos[0];
  // Lo informado que se está verificando, como en la cuenta corriente: el
  // resumen decía «Pendiente de pago» sin mencionarlo (M2S2-117).
  const enRevision = (recientes?.movimientos ?? [])
    .filter((m) => m.clase === "pago_en_revision" || m.clase === "cheque_por_recibir")
    .reduce((t, m) => t + Math.abs(m.importeInformativo ?? 0), 0);

  return (
    <div className="space-y-8">
      {/* El título de la pantalla, para quien la lee con un lector: a la
          vista ya está el saludo del encabezado. */}
      <h1 className="sr-only">Mi cuenta</h1>
      {/* Lo que espera una decisión va primero y con borde de acento. */}
      {aResponder.length > 0 && (
        <section>
          <EncabezadoSeccion
            titulo={ti.esperan}
            detalle={plural(aResponder.length, "presupuesto")}
            destacado
          />
          <div className="mt-3 space-y-3">
            {aResponder.map((presupuesto) => {
              const dias = diasHasta(presupuesto.validoHasta);

              return (
                <article
                  key={presupuesto.id}
                  className="rounded-xl border-2 border-brand-orange/35 bg-card p-5"
                >
                  <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
                    <div>
                      <Link
                        href={`/mi-cuenta/presupuestos/${presupuesto.numero}`}
                        className="tabular font-semibold hover:text-brand-orange"
                      >
                        {presupuesto.numero}
                      </Link>
                      <p className="mt-0.5 text-sm text-muted-foreground">
                        {plural(presupuesto.items, "producto")} ·{" "}
                        {fechaCorta.format(presupuesto.createdAt)}
                        {dias !== null && (
                          <>
                            {" · "}
                            <span
                              className={
                                dias <= 3 ? "text-brand-orange-dark" : undefined
                              }
                            >
                              {dias > 0
                                ? `vale ${plural(dias, "día")} más`
                                : "vencido"}
                            </span>
                          </>
                        )}
                      </p>
                    </div>
                    <span className="tabular text-2xl font-semibold">
                      {formatearMonto(presupuesto.total)}
                    </span>
                  </div>

                  <div className="mt-4">
                    <RespuestaPresupuesto numero={presupuesto.numero} desde="resumen" />
                  </div>
                </article>
              );
            })}
          </div>
        </section>
      )}

      {/* Cuenta corriente, con el crédito disponible medido */}
      {operaACuenta && (
        <section className="overflow-hidden rounded-xl border bg-card">
          <div className="flex flex-wrap items-end justify-between gap-4 p-5">
            <div>
              <p className="text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground">
                {ti.cuentaCorriente}
              </p>
              <p
                className={`tabular mt-1 text-3xl font-semibold ${
                  resumen.saldo > 0
                    ? "text-saldo-debe"
                    : resumen.saldo < 0
                      ? "text-saldo-favor"
                      : "text-saldo-cero"
                }`}
              >
                {formatearMonto(Math.abs(resumen.saldo))}
              </p>
              <p className="mt-0.5 text-sm text-muted-foreground">
                {resumen.saldo > 0 ? te.debe : resumen.saldo < 0 ? te.aFavor : te.alDia}
                {cuenta && cuenta.sinEntregar > 0 && (
                  <>
                    {" · "}
                    {rellenar(ti.sinEntregar, { monto: formatearMonto(cuenta.sinEntregar) })}
                  </>
                )}
                {resumen.saldo > 0 && enRevision > 0 && (
                  <>
                    {" · "}
                    {rellenar(ti.enRevision, { monto: formatearMonto(enRevision) })}
                  </>
                )}
              </p>
              {ultimo && <UltimoMovimiento movimiento={ultimo} />}
            </div>

            <Link
              href="/mi-cuenta/cuenta-corriente"
              className="-my-2.5 inline-flex min-h-11 items-center gap-1.5 text-sm font-medium text-acento-texto hover:underline"
            >
              {ti.verMovimientos}
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>

          {/* Bloqueada, no se ofrece lo disponible (M3S1-017). */}
          {resumen.limiteCredito > 0 && resumen.cuentaPausada && (
            <p className="border-t bg-sitio-alt px-5 py-4 text-sm font-medium text-saldo-debe">{ti.pausada}</p>
          )}
          {resumen.limiteCredito > 0 && !resumen.cuentaPausada && (
            <MedidorCredito
              saldo={resumen.saldo}
              limite={resumen.limiteCredito}
              tx={ti}
            />
          )}
        </section>
      )}

      {/* Pedidos en curso */}
      <section>
        <EncabezadoSeccion
          titulo={enCurso.length > 0 ? ti.enCurso : ti.tusPedidos}
          detalle={
            enCurso.length > 0 ? pedidosEnCurso(enCurso.length) : undefined
          }
          verMas={pedidos.length > 0 ? "/mi-cuenta/pedidos" : undefined}
          verTodos={ti.verTodos}
        />

        <div className="mt-3 space-y-3">
          {enCurso.length > 0 ? (
            enCurso
              .slice(0, 3)
              .map((pedido) => (
                <TarjetaPedido key={pedido.id} pedido={pedido} sinPrecios={!permisosDe(cliente).precios} />
              ))
          ) : pedidos.length > 0 ? (
            <p className="rounded-xl border border-dashed bg-card/60 px-5 py-6 text-center text-muted-foreground">
              {partes(ti.ultimo).map((p, i) =>
                typeof p === "string" ? (
                  p
                ) : p.marcador === "numero" ? (
                  <Link
                    key={i}
                    href={`/mi-cuenta/pedidos/${pedidos[0].numero}`}
                    className="tabular font-medium text-acento-texto hover:underline"
                  >
                    {pedidos[0].numero}
                  </Link>
                ) : (
                  `{${p.marcador}}`
                ),
              )}
            </p>
          ) : (
            <p className="rounded-xl border border-dashed bg-card/60 px-5 py-6 text-center text-muted-foreground">
              {ti.ninguno}
            </p>
          )}
        </div>
      </section>

      {ti.accesosMostrar !== "no" && <AccesosRapidos tx={ti} permisos={permisosDe(cliente)} />}
    </div>
  );
}

function EncabezadoSeccion({
  titulo,
  detalle,
  verMas,
  verTodos,
  destacado = false,
}: {
  verTodos?: string;
  titulo: string;
  detalle?: string;
  verMas?: string;
  destacado?: boolean;
}) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <h2 className="flex items-baseline gap-2.5 text-lg font-semibold">
        {titulo}
        {detalle && (
          <span
            className={`text-sm font-normal ${
              destacado ? "text-brand-orange-dark" : "text-muted-foreground"
            }`}
          >
            {detalle}
          </span>
        )}
      </h2>
      {verMas && (
        <Link
          href={verMas}
          className="-my-2.5 inline-flex min-h-11 shrink-0 items-center text-sm font-medium text-acento-texto hover:underline"
        >
          {verTodos}
        </Link>
      )}
    </div>
  );
}

/**
 * Cuánto del crédito está usado.
 *
 * El número solo no dice si queda margen para el próximo pedido; la barra
 * contra el límite sí, y sin hacer la resta.
 */
function MedidorCredito({
  saldo,
  limite,
  tx,
}: {
  saldo: number;
  limite: number;
  tx: TextosDe<typeof INICIO_CUENTA>;
}) {
  const usado = Math.max(saldo, 0);
  const porcentaje = Math.min((usado / limite) * 100, 100);
  const excedido = usado > limite;

  return (
    <div className="border-t bg-sitio-alt px-5 py-4">
      <div className="mb-1.5 flex items-baseline justify-between text-sm">
        <span className="text-muted-foreground">
          {excedido ? tx.excedido : tx.disponible}
        </span>
        <span className="tabular font-medium">
          {formatearMonto(Math.max(limite - usado, 0))}
          <span className="text-muted-foreground">
            {" "}
            de {formatearMonto(limite)}
          </span>
        </span>
      </div>
      <div
        className="h-2 overflow-hidden rounded-full bg-black/10"
        role="img"
        aria-label={`Usás el ${Math.floor(porcentaje)} por ciento de tu límite de crédito`}
      >
        <div
          className={`h-full rounded-full ${
            excedido
              ? "bg-destructive"
              : porcentaje > 80
                ? "estado-espera bg-[var(--estado-acento)]"
                : "bg-brand-orange"
          }`}
          style={{ width: `${Math.max(porcentaje, usado > 0 ? 3 : 0)}%` }}
        />
      </div>
    </div>
  );
}

function AccesosRapidos({ tx, permisos }: { tx: TextosDe<typeof INICIO_CUENTA>; permisos: PermisosDeLaCuenta }) {
  // Comprar y pedir un corte son pedidos; los presupuestos, precios. A una
  // persona invitada sin esos permisos la llevaban a pantallas que no le
  // dejaban usar.
  const accesos = [
    { href: tx.acceso1Enlace, icono: PackageOpen, titulo: tx.acceso1, texto: tx.acceso1Texto, puede: permisos.pedidos },
    {
      href: tx.acceso2Enlace,
      icono: Scissors,
      titulo: tx.acceso2,
      texto: rellenar(tx.acceso2Texto, { donde: DONDE_SE_CORTA.frase }),
      puede: permisos.pedidos,
    },
    { href: tx.acceso3Enlace, icono: ScrollText, titulo: tx.acceso3, texto: tx.acceso3Texto, puede: permisos.precios },
  ].filter((a) => a.puede && a.titulo.trim());
  if (accesos.length === 0) return null;

  return (
    <section className="grid gap-3 sm:grid-cols-3">
      {accesos.map((a) => (
        <Link
          key={a.href}
          href={a.href}
          className="group rounded-xl border bg-card p-4 transition-colors hover:border-brand-orange/40 hover:bg-brand-orange/[0.03]"
        >
          <a.icono className="h-5 w-5 text-brand-orange" />
          <p className="mt-2.5 font-medium">{a.titulo}</p>
          <p className="mt-0.5 text-sm text-muted-foreground">{a.texto}</p>
        </Link>
      ))}
    </section>
  );
}

/** Lo último que movió la cuenta, en un renglón. */
function UltimoMovimiento({
  movimiento: m,
}: {
  movimiento: MovimientoConSaldo;
}) {
  const cheque =
    m.tipo !== "nota_debito"
      ? null
      : /devuelto al cliente/i.test(m.detalle ?? "")
        ? "Cheque devuelto"
        : /rechazado/i.test(m.detalle ?? "")
          ? "Cheque rechazado"
          : null;
  return (
    <p className="mt-2 flex flex-wrap items-baseline gap-x-2 text-sm">
      <span className="text-muted-foreground">
        {fechaCorta.format(m.createdAt)}
      </span>
      {/* El ajuste dice qué fue («Anulación del recibo REC-0006»): solo
          «Ajuste +$ 1.000» no decía nada (M2S1-153). */}
      <span className="font-medium">
        {cheque
          ? cheque
          : m.tipo === "ajuste" && m.detalle
            ? m.detalle
            : estiloDeEstado(m.tipo).etiqueta}
      </span>
      <span className={`tabular ${m.monto < 0 ? "text-saldo-favor" : ""}`}>
        {m.monto > 0 ? "+" : "−"}
        {formatearMonto(Math.abs(m.monto))}
      </span>
    </p>
  );
}

/** Primera visita: qué hacer, no un vacío con un ícono gris. */
async function Bienvenida({
  nombre,
  vinculada,
  textos: tx,
}: {
  nombre: string;
  vinculada: boolean;
  textos: TextosDe<typeof BIENVENIDA>;
}) {
  const [whatsapp, laTienda] = await Promise.all([enlaceWhatsapp(), tienda()]);
  // Con la tienda apagada no hay carrito (redirige al catálogo): los pasos son
  // los de verdad, y la consulta por WhatsApp es lo principal (comité del 25/11).
  const vende = laTienda.activa;
  return (
    <div className="space-y-6">
      <section className="overflow-hidden rounded-2xl border bg-card">
        <div className="bg-brand-gray p-8 text-white">
          <h1 className="text-2xl font-bold">
            {nombre ? rellenar(tx.titulo, { nombre }) : tx.tituloSinNombre}
          </h1>
        </div>

        {vende ? (
          <div className="grid gap-4 p-6 sm:grid-cols-3">
            <Paso
              numero={1}
              titulo={tx.paso1}
              texto={tx.paso1Texto}
            />
            <Paso
              numero={2}
              titulo={tx.paso2}
              texto={tx.paso2Texto}
            />
            <Paso
              numero={3}
              titulo={tx.paso3}
              texto={tx.paso3Texto}
            />
          </div>
        ) : (
          <div className="grid gap-4 p-6 sm:grid-cols-3">
            <Paso
              numero={1}
              titulo={tx.sinTienda1}
              texto={tx.sinTienda1Texto}
            />
            <Paso
              numero={2}
              titulo={tx.sinTienda2}
              texto={tx.sinTienda2Texto}
            />
            <Paso
              numero={3}
              titulo={tx.sinTienda3}
              texto={tx.sinTienda3Texto}
            />
          </div>
        )}

        <div className="flex flex-wrap gap-3 border-t bg-sitio-alt px-6 py-5">
          {!vende && (
            <a
              href={whatsapp}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-11 items-center gap-2 rounded-lg bg-whatsapp-boton px-5 font-medium text-white transition-colors hover:bg-whatsapp-boton-hover"
            >
              <MessageCircle className="h-4 w-4" />
              {tx.whatsapp}
            </a>
          )}
          <Link
            href="/catalogo"
            className={
              vende
                ? "inline-flex h-11 items-center gap-2 rounded-lg bg-accion px-5 font-medium text-white transition-colors hover:bg-brand-orange-dark"
                : "inline-flex h-11 items-center gap-2 rounded-lg border border-linea bg-card px-5 font-medium transition-colors hover:bg-sitio-alt"
            }
          >
            {tx.catalogo}
            <ArrowRight className="h-4 w-4" />
          </Link>
          {vende && (
            <Link
              href="/corte"
              className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea bg-card px-5 font-medium transition-colors hover:bg-sitio-alt"
            >
              <Scissors className="h-4 w-4" />
              {tx.corte}
            </Link>
          )}
        </div>
      </section>

      {/* A quien ya tiene la ficha del mostrador vinculada no se le ofrece
          vincularla (H090). */}
      {!vinculada && (
        <section className="rounded-xl border border-dashed p-5">
          <h3 className="flex items-center gap-2 font-medium">
            <Receipt className="h-4 w-4 text-muted-foreground" />
            {tx.mostrador}
          </h3>
          <p className="mt-1.5 text-sm text-muted-foreground">
            {tx.mostradorTexto}
          </p>
          <a
            href={whatsapp}
            target="_blank"
            rel="noopener noreferrer"
            className="mt-3 inline-flex items-center gap-2 text-sm font-medium text-verde-texto hover:underline"
          >
            <MessageCircle className="h-4 w-4" />
            {tx.mostradorBoton}
          </a>
        </section>
      )}
    </div>
  );
}

function Paso({
  numero,
  titulo,
  texto,
}: {
  numero: number;
  titulo: string;
  texto: string;
}) {
  return (
    <div>
      <span className="tabular flex h-8 w-8 items-center justify-center rounded-full bg-brand-orange/12 text-sm font-semibold text-brand-orange-dark">
        {numero}
      </span>
      <p className="mt-2.5 font-medium">{titulo}</p>
      <p className="mt-0.5 text-sm text-muted-foreground">{texto}</p>
    </div>
  );
}
