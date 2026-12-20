import "server-only";

import { api, datos } from "@/lib/api/servidor";
import { sucursalPublicada } from "@/lib/sucursales";
import { textos } from "@/lib/sitio/textos";

/*
 * Los números de cada sucursal los da la API de Go (backend/internal/stock/
 * sucursales.go); la dirección, el teléfono y el horario son datos fijos del
 * sitio (lib/sucursales.ts) y se suman acá.
 */

export interface SucursalConMetricas {
  id: string;
  slug: string;
  nombre: string;
  direccion: string;
  telefono: string | null;
  horario: string | null;
  sortOrder: number;
  active: boolean;
  /** Vendido hoy con la regla «venta_reconocida», la misma de Reportes. */
  ventasHoy: number;
  pedidosHoy: number;
  /** Pedidos abiertos, sin importar la fecha: es la cola de trabajo real. */
  pedidosAbiertos: number;
  cortesEnCola: number;
  /** Personas distintas atendidas hoy, no pedidos: dos pedidos de la misma persona son una. */
  clientesAtendidos: number;
  /** Stock valorizado a la lista general. Es una estimación, no un balance. */
  stockValor: number;
  productosStockBajo: number;
}

/**
 * Las sucursales con sus números, calculados de la base.
 *
 * La pantalla era la última maqueta del panel: leía `lib/dashboard-data.ts`,
 * con las direcciones y las métricas escritas a mano. El problema no era que
 * los números fueran inventados —eso se nota— sino que la dirección y el
 * teléfono estaban ahí duplicados: cuando el aserradero cambió de teléfono,
 * el panel siguió mostrando el viejo sin que nadie lo notara.
 *
 * Las seis consultas van en paralelo y se cruzan por `branchId` en memoria: son
 * dos sucursales, y hacer un `join` de todo contra `branches` obligaría a un
 * `group by` por cada métrica igual.
 */
export async function sucursalesConMetricas(): Promise<SucursalConMetricas[]> {
  const [filas, tx] = await Promise.all([
    (async () => datos(await (await api()).GET("/api/v1/admin/sucursales/metricas")))(),
    textos(),
  ]);
  // Con lo editado en Teléfonos y horarios: la constante es el de siempre.
  const t = (slug: string, campo: string) =>
    sucursalPublicada(slug) ? tx.t(`sucursal.${slug}.${campo}`) : null;
  return filas.map((f) => ({
    ...f,
    direccion: t(f.slug, "direccion") ?? "",
    telefono: t(f.slug, "telefono") || null,
    horario: t(f.slug, "horario") || null,
  }));
}

/** Pedidos abiertos y cortes en cola que no tienen sucursal asignada. */
export async function sinSucursalAsignada() {
  return datos(await (await api()).GET("/api/v1/admin/sucursales/sin-asignar"));
}
