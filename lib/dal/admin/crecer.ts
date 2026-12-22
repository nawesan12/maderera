import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";
import type { paths } from "@/lib/api/tipos/reportes";
import type { Periodo } from "@/lib/periodos";

/**
 * Los números para crecer (casos de la dueña, 46, 49 y 50): lo que se vende y
 * lo quieto, los clientes que dejaron de comprar y las sucursales lado a
 * lado. Los arma Go (backend/internal/reportes/crecer.go) de los mismos
 * hechos de venta que Reportes: lo más vendido es el «Por producto» de los
 * últimos 90 días, y cada sucursal suma lo mismo que su fila de «Por
 * sucursal».
 */

export type ProductosQueSeMueven = Esquemas["ProductosQueSeMueven"];
export type ClienteSinComprar = Esquemas["ClienteSinComprar"];
export type ComparacionDeSucursales = Esquemas["ComparacionDeSucursales"];

/** Lo más vendido de los últimos 90 días y lo quieto, de una sucursal (su id) o de todas. */
export async function productosQueSeMueven(sucursal?: string): Promise<ProductosQueSeMueven> {
  return datos(
    await (await api()).GET("/api/v1/admin/reportes/productos", {
      params: { query: sucursal ? { sucursal } : {} },
    }),
  );
}

/** Los que compraban seguido y no compran hace más de `dias` días (60, 90 o 180). */
export async function clientesSinComprar(dias: number): Promise<ClienteSinComprar[]> {
  return datos(
    await (await api()).GET("/api/v1/admin/reportes/clientes-sin-comprar", { params: { query: { dias } } }),
  );
}

/** Las sucursales lado a lado en el período (al contador, solo lo facturado entero). */
export async function compararSucursales(periodo: Periodo): Promise<ComparacionDeSucursales> {
  return datos(
    await (await api()).GET("/api/v1/admin/reportes/sucursales", { params: { query: { periodo: periodo.clave } } }),
  );
}

export type CompradoYVendido =
  paths["/api/v1/admin/reportes/compras-y-ventas"]["get"]["responses"]["200"]["content"]["application/json"];

/**
 * Lo comprado contra lo vendido de cada medida en un mes (casos de compras,
 * proveedores y precios, 22). `periodo` es «aaaa-mm»; sin él, el mes en curso.
 */
export async function compradoYVendido(periodo?: string, buscar?: string): Promise<CompradoYVendido> {
  return datos(
    await (await api()).GET("/api/v1/admin/reportes/compras-y-ventas", {
      params: { query: { ...(periodo ? { periodo } : {}), ...(buscar ? { buscar: buscar.slice(0, 200) } : {}) } },
    }),
  );
}
