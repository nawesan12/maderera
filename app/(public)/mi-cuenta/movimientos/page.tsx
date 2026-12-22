import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import { puede, SinPermiso } from "../sin-permiso";
import Link from "next/link";
import { redirect } from "next/navigation";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { misMovimientos } from "@/lib/dal/historial-cliente";
import { LineaDeTiempo } from "@/components/cuenta/linea-de-tiempo";
import {
  FiltrosDeMovimientos,
  esFiltro,
} from "@/components/cuenta/filtros-de-movimientos";
import { formatearMonto } from "@/lib/formato";
import { avisoDePagosEnVerificacion } from "@/lib/cuenta/portal";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Movimientos" };

/**
 * Todo lo que pasó con la plata del cliente.
 *
 * De la clienta (30/9/2026): «agregar movimientos normales al usuario». Lo ve
 * **todo cliente**, opere a crédito o no: quien compra de contado también
 * quiere saber qué compró, y quien informó una transferencia quiere saber si
 * llegó sin preguntar por WhatsApp. Es la misma línea de tiempo que mira quien
 * lo atiende en el panel.
 */
export default async function MovimientosPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string; ver?: string }>;
}) {
  const tx = await textos();
  const cliente = await clienteDeLaSesion();
  if (!cliente) redirect("/ingresar?volver=/mi-cuenta/movimientos");
  if (!(await puede("cuenta"))) return <SinPermiso titulo={tx.t("cuenta.movimientos.titulo")} />;

  const { periodo = "12m", ver } = await searchParams;
  const filtro = esFiltro(ver) ? ver : "todo";

  const historial = await misMovimientos({ periodo, filtro });
  const saldo = historial.saldo;
  // Sin nada en todo el historial no hay qué filtrar: ni los filtros de
  // cheques ni «en este período», que invitaba a cambiar el período en vano.
  const sinHistoria =
    historial.movimientos.length === 0 &&
    saldo === 0 &&
    (periodo === "todo" && filtro === "todo"
      ? true
      : (await misMovimientos({ periodo: "todo", filtro: "todo" })).movimientos
          .length === 0);

  const pendientes = historial.movimientos.filter(
    (m) => m.clase === "pago_en_revision" || m.clase === "cheque_por_recibir",
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">{tx.t("cuenta.movimientos.titulo")}</h1>
        </div>
        {saldo !== 0 && (
          <Link
            href="/mi-cuenta/cuenta-corriente"
            className="rounded-xl superficie px-4 py-2.5 text-right transition-colors hover:bg-chip"
          >
            <span className="block text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground">
              {saldo > 0 ? tx.t("cuenta.saldo") : tx.t("cuenta.saldo.a-favor")}
            </span>
            <span
              className={`tabular text-xl font-semibold ${saldo > 0 ? "text-saldo-debe" : "text-saldo-favor"}`}
            >
              {formatearMonto(Math.abs(saldo))}
            </span>
          </Link>
        )}
      </div>

      {/* Lo que está en camino, arriba y aparte: es lo que el cliente viene a
          mirar después de mandar un comprobante o un cheque. */}
      {pendientes.length > 0 && (
        <p className="estado-espera rounded-xl bg-[var(--estado-fondo)] px-4 py-3 text-[15px]">
          {avisoDePagosEnVerificacion(pendientes.length)}
        </p>
      )}

      {sinHistoria ? (
        <div className="rounded-2xl border border-dashed bg-card/60 px-6 py-14 text-center">
          <h2 className="text-xl font-semibold">{tx.t("cuenta.movimientos.vacio")}</h2>
          <p className="mx-auto mt-1.5 max-w-sm text-muted-foreground">
            {tx.t("cuenta.movimientos.vacio-texto")}
          </p>
          <Link
            href="/catalogo"
            className="mt-5 inline-flex h-11 items-center rounded-lg border bg-card px-5 font-medium transition-colors hover:bg-muted"
          >
            {tx.t("cuenta.ver-catalogo")}
          </Link>
        </div>
      ) : (
        <section className="overflow-hidden rounded-xl border bg-card" aria-labelledby="movimientos-por-mes">
          {/* Los meses de la línea de tiempo son h3: sin este h2 el lector
              saltaba del título a los meses (orden de títulos, WCAG 1.3.1). */}
          <h2 id="movimientos-por-mes" className="sr-only">
            Movimientos por mes
          </h2>
          <FiltrosDeMovimientos
            base="/mi-cuenta/movimientos"
            periodo={periodo}
            filtro={filtro}
          />
          <LineaDeTiempo
            movimientos={historial.movimientos}
            enlacePedido={(p) => `/mi-cuenta/pedidos/${p.numero}`}
            sinCuenta={
              cliente.limiteCredito <= 0 &&
              saldo === 0 &&
              !historial.movimientos.some((m) => m.importe !== null)
            }
            vacio="No hay movimientos en este período."
          />
        </section>
      )}

      {/* Sin pie que nombre medios: el saldo de arriba lleva a pagar, y
          allá están los que de verdad hay (M4-064: prometía transferencia y
          depósito sin datos bancarios cargados). */}
    </div>
  );
}
