import type { Metadata } from "next";
import { api, datos } from "@/lib/api/servidor";
import { requireStaff } from "@/lib/dal/session";
import { CambiarContrasena } from "./formulario";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cambiar la contraseña" };

/**
 * La contraseña de quien está en el panel. Se llegaba solo escribiendo
 * /mi-cuenta/datos, que es la vista del cliente (manual, 28/11/2026). La
 * acción es la misma: cierra las otras sesiones.
 */
export default async function MiContrasenaPage() {
  await requireStaff();
  const clave = await (await api()).GET("/api/v1/sesion/clave").then(datos);
  return (
    <div className="mx-auto max-w-xl space-y-6">
      <h1 className="text-[28px] font-bold tracking-tight">Cambiar la contraseña</h1>
      <CambiarContrasena pideLaActual={clave.tieneClave && !clave.sinLaActual} />
    </div>
  );
}
