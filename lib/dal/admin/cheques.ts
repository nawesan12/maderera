import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * La cartera de cheques. La sirve la API de Go
 * (backend/internal/cobros/lecturas.go).
 */

export interface ChequeListado extends Omit<Esquemas["ChequeListado"], "fechaPago"> {
  fechaPago: Date;
}

export async function listarCheques(filtros: { estado?: string; sentido?: string } = {}): Promise<ChequeListado[]> {
  const query = {
    ...(filtros.estado ? { estado: filtros.estado } : {}),
    ...(filtros.sentido ? { sentido: filtros.sentido } : {}),
  };
  const filas = datos(await (await api()).GET("/api/v1/admin/cheques", { params: { query } }));
  return filas.map((f) => ({ ...f, fechaPago: new Date(f.fechaPago) }));
}

/**
 * La cartera de a páginas, con el total y la suma de lo que coincide: los
 * terminados (lo último que cambió primero), los quietos (depositados o
 * entregados con la fecha de pago de hace más de 90 días) o todos; por mes
 * de pago (`aaaa-mm`) y por texto. Busca en la base, no en lo cargado.
 */
export async function buscarCheques(
  filtros: { grupo?: "todos" | "terminados" | "quietos"; busqueda?: string; mes?: string },
  pagina = 1,
  porPagina = 30,
) {
  const r = datos(
    await (await api()).GET("/api/v1/admin/cheques/buscar", {
      params: {
        query: {
          grupo: filtros.grupo ?? "todos",
          ...(filtros.busqueda ? { busqueda: filtros.busqueda.slice(0, 200) } : {}),
          ...(filtros.mes ? { mes: filtros.mes } : {}),
          limite: porPagina,
          desplazamiento: (pagina - 1) * porPagina,
        },
      },
    }),
  );
  return {
    total: r.total,
    suma: r.suma,
    filas: r.filas.map((f): ChequeListado => ({ ...f, fechaPago: new Date(f.fechaPago) })),
  };
}

/** Los recibidos que siguen en la cartera, para entregarlos a un proveedor. */
export async function chequesEnCartera() {
  const filas = datos(await (await api()).GET("/api/v1/admin/cheques/cartera"));
  return filas.map((f) => ({ ...f, fechaPago: new Date(f.fechaPago) }));
}
