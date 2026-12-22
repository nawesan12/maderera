import "server-only";

import { api, datos } from "@/lib/api/servidor";
import type { Esquemas } from "@/lib/api/tipos";

/**
 * Lo que vence o se corta (casos de la cuarta tanda, 72 a 75). Todo lo
 * decide Go (backend/internal/conexiones), con los permisos de cada pantalla.
 */

export type Conexion = Esquemas["Conexion"];
export type CorreosEnviados = Esquemas["CorreosEnviados"];
export type Exportacion = Esquemas["Exportacion"];

export async function estadoDeLasConexiones(): Promise<Conexion[]> {
  return datos(await (await api()).GET("/api/v1/admin/conexiones")).conexiones;
}

/** Las conexiones que piden algo, para el inicio del admin. */
export async function avisosDeConexion(): Promise<Conexion[]> {
  return datos(await (await api()).GET("/api/v1/admin/conexiones/avisos")).avisos;
}

/** Los últimos correos a una dirección, o de todos sin dirección. Null si la dirección no es válida. */
export async function correosEnviados(para: string): Promise<CorreosEnviados | null> {
  const r = await (await api()).GET("/api/v1/admin/correos", { params: { query: para ? { para } : {} } });
  if (r.response.status === 422) return null;
  return datos(r);
}

export async function exportaciones(): Promise<Exportacion[]> {
  return datos(await (await api()).GET("/api/v1/admin/exportaciones")).exportaciones;
}

/**
 * Cómo está cada servicio según la vigía del worker (casos de operación y
 * fallas): el inicio muestra lo que no anda. Solo el admin.
 */
export async function serviciosDelSistema(): Promise<Esquemas["EstadoDelSistema"]["servicios"]> {
  return datos(await (await api()).GET("/api/v1/admin/sistema")).servicios;
}
