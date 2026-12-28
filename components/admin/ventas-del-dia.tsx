import Link from "next/link";
import { ArrowDownRight, ArrowUpRight, ChevronRight, Minus } from "lucide-react";
import { api, datos } from "@/lib/api/servidor";
import { formatearImporte } from "@/lib/formato";
import { plural } from "@/components/admin/formato";
import { CifraGrande } from "@/components/admin/cifra-grande";
import type { components } from "@/lib/api/tipos/reportes";

import { Skeleton } from "@/components/ui/skeleton";
/**
 * «¿Cuánto vendimos hoy? ¿Y contra el mes pasado?» (casos de la dueña, 8).
 *
 * Hoy, la semana y el mes, cada uno contra el mismo lapso anterior hasta el
 * mismo momento, con lo de cada sucursal. Los números los arma Go con el
 * reporte de ventas (backend/internal/reportes/ventas_del_dueno.go): cada
 * tarjeta lleva a Reportes con ese período, cortado por sucursal o por
 * vendedor, y ahí dice la misma cifra.
 *
 * Reemplaza a «Vendido con IVA · este mes», que comparaba el mes en curso con
 * el mes pasado entero: a principio de mes siempre daba −80 %.
 */
export async function VentasDelDia() {
  const { tramos } = datos(await (await api()).GET("/api/v1/admin/inicio/ventas"));
  return (
    <div className="grid items-start gap-4 lg:grid-cols-3">
      {tramos.map((t) => (
        <TarjetaDeTramo key={t.tramo} tramo={t} />
      ))}
    </div>
  );
}

type Tramo = components["schemas"]["TramoDeVentas"];

const TITULO: Record<string, string> = { hoy: "Hoy", semana: "Esta semana", mes: "Este mes" };

const diaMes = new Intl.DateTimeFormat("es-AR", {
  timeZone: "America/Argentina/Buenos_Aires",
  day: "numeric",
  month: "numeric",
});

const diaDeLaSemana = new Intl.DateTimeFormat("es-AR", {
  timeZone: "America/Argentina/Buenos_Aires",
  weekday: "long",
});

/** Contra qué se compara, dicho corto. */
function contraQue(t: Tramo): string {
  const hasta = new Date(t.anteriorHasta);
  // Hoy va contra el mismo día de la semana pasada («el lunes pasado»).
  if (t.tramo === "hoy") return `el ${diaDeLaSemana.format(new Date(t.anteriorDesde))} pasado a esta hora`;
  if (t.tramo === "semana") return "la semana pasada a esta altura";
  // El hasta es exclusivo: «hasta el 19/11» es el último día que entra.
  return `el mes pasado hasta el ${diaMes.format(new Date(hasta.getTime() - 1))}`;
}

function TarjetaDeTramo({ tramo: t }: { tramo: Tramo }) {
  const Flecha = t.variacion == null || t.variacion === 0 ? Minus : t.variacion > 0 ? ArrowUpRight : ArrowDownRight;
  const enlace = (corte: string) => `/admin/reportes?periodo=${t.tramo}&corte=${corte}`;
  const sucursales = t.porSucursal.filter((s) => Math.abs(s.total) >= 0.005);
  return (
    <section className="tarjeta flex flex-col gap-3 p-5" aria-label={`Vendido ${TITULO[t.tramo].toLowerCase()}`}>
      <h3 className="flex items-baseline justify-between gap-3 text-base font-semibold text-texto-2">
        {TITULO[t.tramo]}
        {t.operaciones > 0 && (
          <span className="text-sm font-normal [font-variant-numeric:tabular-nums]">{plural(t.operaciones, "venta")}</span>
        )}
      </h3>
      {/* Con un año de datos, «$ 1.126.876.650» en 34 px se salía de la
          tarjeta del mes a 1280 (la tarde de la dueña): va con CifraGrande. */}
      <p>
        <CifraGrande
          tope={t.total === 0 ? 28 : 34}
          className={`font-bold tracking-[-0.03em] ${t.total === 0 ? "text-texto-3" : "text-foreground"}`}
        >
          {formatearImporte(t.total)}
        </CifraGrande>
      </p>
      <p className="flex items-start gap-1.5 text-base text-texto-2">
        <Flecha
          className={`mt-0.5 h-5 w-5 shrink-0 ${
            t.variacion == null || t.variacion === 0 ? "" : t.variacion > 0 ? "text-saldo-favor" : "text-saldo-debe"
          }`}
          aria-hidden="true"
        />
        <span>
          {t.variacion == null ? (
            <>Sin ventas {contraQue(t)}</>
          ) : (
            <>
              <span className="tabular font-semibold text-foreground">
                {t.variacion > 0 ? "+" : ""}
                {t.variacion.toLocaleString("es-AR")}%
              </span>{" "}
              contra {contraQue(t)} <span className="tabular">({formatearImporte(t.anterior)})</span>
            </>
          )}
        </span>
      </p>
      {t.anioPasado != null && t.anioPasadoDesde && <ContraElAnioPasado tramo={t} />}
      {sucursales.length > 0 && (
        <ul className="space-y-1 border-t border-linea-suave pt-3 text-base [font-variant-numeric:tabular-nums]">
          {sucursales.map((s) => (
            <li key={s.clave} className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 truncate text-texto-2">{s.nombre}</span>
              <span>{formatearImporte(s.total)}</span>
            </li>
          ))}
        </ul>
      )}
      <div className="mt-auto grid grid-cols-2 gap-2 pt-1 lg:grid-cols-1 2xl:grid-cols-2">
        <Link
          href={enlace("sucursal")}
          className="inline-flex min-h-11 items-center justify-center gap-1 whitespace-nowrap rounded-lg border px-2 text-sm font-medium transition-colors hover:bg-hundida/60"
        >
          Por sucursal
          <ChevronRight className="h-4 w-4 text-texto-3" aria-hidden="true" />
        </Link>
        <Link
          href={enlace("vendedor")}
          className="inline-flex min-h-11 items-center justify-center gap-1 whitespace-nowrap rounded-lg border px-2 text-sm font-medium transition-colors hover:bg-hundida/60"
        >
          Por vendedor
          <ChevronRight className="h-4 w-4 text-texto-3" aria-hidden="true" />
        </Link>
      </div>
    </section>
  );
}

const mesYAnio = new Intl.DateTimeFormat("es-AR", {
  timeZone: "America/Argentina/Buenos_Aires",
  month: "long",
  year: "numeric",
});

/**
 * «Este diciembre contra el anterior» (casos, quinta tanda, 81): el mismo mes
 * del año pasado hasta el mismo día y hora, como la comparación de arriba.
 */
function ContraElAnioPasado({ tramo: t }: { tramo: Tramo }) {
  const v = t.variacionAnual;
  return (
    <p className="text-base text-texto-2">
      {mesYAnio.format(new Date(t.anioPasadoDesde!)).replace(/^./, (l) => l.toUpperCase())} a esta altura:{" "}
      <span className="tabular">{formatearImporte(t.anioPasado ?? 0)}</span>
      {v != null && (
        <span className={`tabular ml-1.5 font-semibold ${v > 0 ? "text-saldo-favor" : v < 0 ? "text-saldo-debe" : ""}`}>
          {v > 0 ? "+" : ""}
          {v.toLocaleString("es-AR")}%
        </span>
      )}
    </p>
  );
}

export function VentasDelDiaCargando() {
  return (
    <div className="grid gap-4 lg:grid-cols-3" aria-busy="true">
      <span className="sr-only">Trayendo las ventas…</span>
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className="h-[230px] rounded-xl" />
      ))}
    </div>
  );
}
