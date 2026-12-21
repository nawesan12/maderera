import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";
import type { Periodo } from "@/lib/periodos";

/**
 * El sitio visto desde el panel (casos de la cuarta tanda, 63 a 65): las
 * visitas contadas por día, las consultas que llegan desde el sitio y de
 * dónde viene la gente. Lo arma Go (backend/internal/presencia).
 */

export type TableroDeVisitas = Esquemas["TableroDeVisitas"];
export type FilaDeOrigen = Esquemas["FilaDeOrigen"];
export type ConsultaWeb = Esquemas["ConsultaWeb"];
export type EstadoDeConsulta = "nueva" | "contestada" | "descartada" | "todas";

/** Las visitas de los últimos `dias` días, hoy incluido. */
export async function visitasDelSitio(dias: number): Promise<TableroDeVisitas> {
  return datos(await (await api()).GET("/api/v1/admin/sitio/visitas", { params: { query: { dias } } }));
}

/** Un día argentino como lo pide la API. */
function diaAR(fecha: Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "America/Argentina/Buenos_Aires" }).format(fecha);
}

/** Visitas, consultas, presupuestos, pedidos y ventas por origen, en el período de Reportes. */
export async function ventasPorOrigen(periodo: Periodo): Promise<FilaDeOrigen[]> {
  const desde = diaAR(periodo.desde ?? new Date("2020-01-01T12:00:00Z"));
  // `hasta` es exclusivo: el último día que cuenta es el anterior.
  const hasta = diaAR(periodo.hasta ? new Date(periodo.hasta.getTime() - 1) : new Date());
  return datos(await (await api()).GET("/api/v1/admin/sitio/origenes", { params: { query: { desde, hasta } } }));
}

/** La bandeja de Consultas del sitio. */
export async function consultasDelSitio(estado: EstadoDeConsulta): Promise<{ consultas: ConsultaWeb[]; nuevas: number }> {
  return datos(await (await api()).GET("/api/v1/admin/consultas", { params: { query: { estado } } }));
}
