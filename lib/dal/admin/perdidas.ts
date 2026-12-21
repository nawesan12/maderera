import "server-only";

import { api, datos } from "@/lib/api/servidor";

/**
 * Roturas, robos y faltantes del año, al costo del día de cada baja (casos,
 * quinta tanda, 95 y 96). Lo suma Go (backend/internal/stock/perdidas.go) del
 * libro de movimientos.
 */
export async function perdidasDelAnio(anio: number, sucursal?: string) {
  const r = datos(
    await (await api()).GET("/api/v1/admin/stock/perdidas", {
      params: { query: { anio, ...(sucursal ? { sucursal } : {}) } },
    }),
  );
  return { ...r, renglones: r.renglones.map((x) => ({ ...x, fecha: new Date(x.fecha) })) };
}
