import "server-only";

import { api, datos } from "@/lib/api/servidor";

/**
 * El inventario anual por sectores (casos de la tercera tanda, 57). Lo sirve
 * la API de Go (backend/internal/stock/inventario.go): se abre por sucursal,
 * cada uno cuenta su sector en el teléfono y al cerrar se ajusta el stock de
 * una sola vez.
 */

function conFechas<T extends { createdAt: string; cerradoAt?: string | null }>(i: T) {
  return { ...i, createdAt: new Date(i.createdAt), cerradoAt: i.cerradoAt ? new Date(i.cerradoAt) : null };
}

export async function listarInventarios() {
  return datos(await (await api()).GET("/api/v1/admin/stock/inventarios")).map(conFechas);
}

/** Uno con sus sectores, o null si no existe. */
export async function verInventario(id: string) {
  const r = await (await api()).GET("/api/v1/admin/stock/inventarios/{id}", { params: { path: { id } } });
  if (r.response.status === 404) return null;
  return conFechas(datos(r));
}

/** Lo contado en un sector, lo último primero. */
export async function conteosDelSector(id: string, sector: string) {
  const r = await (await api()).GET("/api/v1/admin/stock/inventarios/{id}/sectores/{sector}", {
    params: { path: { id, sector } },
  });
  if (r.response.status === 404) return null;
  return datos(r).map((c) => ({ ...c, updatedAt: new Date(c.updatedAt) }));
}

/** Lo contado contra el galpón, para cerrar. */
export async function diferenciasDelInventario(id: string) {
  return datos(await (await api()).GET("/api/v1/admin/stock/inventarios/{id}/diferencias", { params: { path: { id } } }));
}

export type Inventario = NonNullable<Awaited<ReturnType<typeof verInventario>>>;
export type ConteoDelSector = NonNullable<Awaited<ReturnType<typeof conteosDelSector>>>[number];
export type DiferenciasDelInventario = Awaited<ReturnType<typeof diferenciasDelInventario>>;
