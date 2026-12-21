import "server-only";

import { cache } from "react";
import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * Moldava al por mayor (casos de la cuarta tanda, 66 y 68). Los precios los
 * decide Go con la lista de la ficha de quien pide: acá no se elige nada.
 */

export type CatalogoMayorista = Esquemas["CatalogoMayorista"];
export type PanelDeMayoristas = Esquemas["PanelDeMayoristas"];

/** El catálogo del revendedor, o null si su cuenta no tiene lista mayorista. */
export const catalogoMayorista = cache(async (): Promise<CatalogoMayorista | null> => {
  const r = await (await api()).GET("/api/v1/mayorista/catalogo");
  if (r.response.status === 404 || r.response.status === 401) return null;
  return datos(r);
});

/** Las listas mayoristas con sus revendedores y los últimos pedidos (panel). */
export async function panelDeMayoristas(): Promise<PanelDeMayoristas> {
  return datos(await (await api()).GET("/api/v1/admin/mayoristas"));
}
