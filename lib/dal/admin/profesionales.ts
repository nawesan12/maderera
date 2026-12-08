import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * Solicitudes de acceso profesional, para el panel (el ACCESO de
 * /admin/profesionales). Las sirve la API de Go
 * (backend/internal/profesionales), con la ficha que ya existe con ese CUIT.
 */

export type SolicitudListada = Omit<Esquemas["SolicitudProfesional"], "createdAt" | "resueltoAt"> & {
  createdAt: Date;
  resueltoAt: Date | null;
};

export async function listarSolicitudes(): Promise<SolicitudListada[]> {
  const filas = datos(await (await api()).GET("/api/v1/admin/profesionales/solicitudes"));
  return filas.map((f) => ({
    ...f,
    createdAt: new Date(f.createdAt),
    resueltoAt: f.resueltoAt ? new Date(f.resueltoAt) : null,
  }));
}

export interface ListaAsignable {
  id: string;
  nombre: string;
  esGeneral: boolean;
}

export async function listasAsignables(): Promise<ListaAsignable[]> {
  return datos(await (await api()).GET("/api/v1/admin/profesionales/listas"));
}

export interface ResumenProfesionales {
  pendientes: number;
  aprobadosMes: number;
  clientesProfesionales: number;
}

export async function resumenProfesionales(): Promise<ResumenProfesionales> {
  return datos(await (await api()).GET("/api/v1/admin/profesionales/resumen"));
}

/** Quien bajó el catálogo de Moldava (backend/internal/contenido/catalogo.go). */
export type PedidoDelCatalogo = Omit<Esquemas["PedidoDelCatalogo"], "createdAt" | "atendidoAt"> & {
  createdAt: Date;
  atendidoAt: Date | null;
};

export async function pedidosDelCatalogo(): Promise<PedidoDelCatalogo[]> {
  const filas = datos(await (await api()).GET("/api/v1/admin/contenido/catalogo-moldava"));
  return filas.map((f) => ({
    ...f,
    createdAt: new Date(f.createdAt),
    atendidoAt: f.atendidoAt ? new Date(f.atendidoAt) : null,
  }));
}

/**
 * Todos los que bajaron el catálogo entre dos días (los dos incluidos, hora
 * de acá), para /admin/catalogo-moldava. Sin días, la API da los últimos 30.
 */
export async function listadoDelCatalogo(dias: { desde?: string; hasta?: string }): Promise<{
  filas: PedidoDelCatalogo[];
  total: number;
  desde: string;
  hasta: string;
}> {
  const r = datos(await (await api()).GET("/api/v1/admin/catalogo-moldava", { params: { query: dias } }));
  return {
    ...r,
    filas: r.filas.map((f) => ({
      ...f,
      createdAt: new Date(f.createdAt),
      atendidoAt: f.atendidoAt ? new Date(f.atendidoAt) : null,
    })),
  };
}
