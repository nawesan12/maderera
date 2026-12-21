import type { Metadata } from "next";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaffRole } from "@/lib/dal/session";
import { estadoDeLasConexiones } from "@/lib/dal/admin/conexiones";
import { BotonDeConexion, ESTADO_DE_CONEXION, ICONO_DE_CONEXION } from "@/components/admin/aviso-de-conexion";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Conexiones" };


/**
 * Las conexiones con afuera, cada una con su estado, en un solo lugar
 * (casos de la cuarta tanda, 74). Lo que se cortó o está por vencer también
 * aparece en el inicio con su botón.
 */
export default async function ConexionesPage() {
  await requireStaffRole("admin");
  const conexiones = await estadoDeLasConexiones();
  const problemas = conexiones.filter((c) => c.estado === "desconectada" || c.estado === "por_vencer").length;

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Conexiones"
        resumen={problemas === 0 ? "Todo conectado" : problemas === 1 ? "1 para arreglar" : `${problemas} para arreglar`}
      />
      <ul className="grid gap-3 lg:grid-cols-2">
        {conexiones.map((c) => {
          const Icono = ICONO_DE_CONEXION[c.clave];
          const estado = ESTADO_DE_CONEXION[c.estado];
          const mal = c.estado === "desconectada" || c.estado === "por_vencer";
          return (
            <li key={c.clave} className={`${mal ? "tarjeta-atencion" : "tarjeta"} flex flex-col gap-4 p-5`}>
              <div className="flex items-start gap-4">
                <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-hundida">
                  <Icono className="h-6 w-6 text-texto-2" aria-hidden="true" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <h2 className="text-xl font-bold">{c.nombre}</h2>
                    <span className={`${estado.clase} rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-semibold`}>
                      {estado.texto}
                    </span>
                  </div>
                  <p className="mt-1 text-base text-texto-2">{c.detalle}</p>
                </div>
              </div>
              {c.accion && (
                <div className="flex justify-end">
                  <BotonDeConexion accion={c.accion} fuerte={mal} />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
