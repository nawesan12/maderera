import type { Metadata } from "next";
import { api, datos } from "@/lib/api/servidor";
import { requireStaff } from "@/lib/dal/session";
import { SesionesAbiertas } from "@/components/admin/sesiones-abiertas";
import { cerrarMiSesion, cerrarMisOtrasSesiones } from "../sesiones-actions";
import { CambiarContrasena } from "./formulario";
import { ElegirLetra } from "./letra";
import { miTamanoDeLetra } from "@/lib/dal/admin/letra";
import { misConexionesConClaude } from "@/lib/dal/admin/claude";
import { ConectarClaude, ConexionesConClaude } from "@/components/admin/conexiones-claude";
import { desconectarMiClaude } from "../claude-actions";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Mi cuenta" };

/**
 * La cuenta de quien está en el panel: dónde la tiene abierta y la
 * contraseña. Se llegaba solo escribiendo /mi-cuenta/datos, que es la vista
 * del cliente (manual, 28/11/2026).
 *
 * Las sesiones van primero (casos de la tercera tanda, 51: «perdí el
 * celular»): con el teléfono perdido, lo urgente es cerrar el panel en él.
 * Cambiar la contraseña también cierra las otras.
 */
export default async function MiContrasenaPage() {
  await requireStaff();
  const cliente = await api();
  const [clave, sesiones, letra, claude] = await Promise.all([
    cliente.GET("/api/v1/sesion/clave").then(datos),
    cliente.GET("/api/v1/sesion/sesiones").then(datos),
    miTamanoDeLetra(),
    misConexionesConClaude(),
  ]);
  return (
    <div className="mx-auto max-w-xl space-y-8">
      <h1 className="text-[28px] font-bold tracking-tight">Mi cuenta</h1>
      {/* Lo primero que se hace el primer día es cambiar la contraseña:
          quedaba abajo de todo (objeciones de la dueña, 21/12). */}
      <section aria-labelledby="titulo-clave" className="space-y-3">
        <h2 id="titulo-clave" className="titulo-seccion">
          Cambiar la contraseña
        </h2>
        <CambiarContrasena pideLaActual={clave.tieneClave && !clave.sinLaActual} />
      </section>
      <section aria-labelledby="titulo-letra" id="letra" className="scroll-mt-24 space-y-3">
        <h2 id="titulo-letra" className="titulo-seccion">
          Tamaño de letra
        </h2>
        <ElegirLetra actual={letra} />
      </section>
      <section aria-labelledby="titulo-sesiones" className="space-y-3">
        <h2 id="titulo-sesiones" className="titulo-seccion">
          Dónde está abierta
        </h2>
        <SesionesAbiertas sesiones={sesiones} cerrar={cerrarMiSesion} cerrarTodas={cerrarMisOtrasSesiones} />
      </section>
      {/* El conector de Claude (29/12): cada uno conecta el suyo y lo corta
          acá; las de todos las ve el admin en /admin/claude. */}
      <section aria-labelledby="titulo-claude" id="claude" className="scroll-mt-24 space-y-3">
        <h2 id="titulo-claude" className="titulo-seccion">
          Claude
        </h2>
        <ConexionesConClaude
          conexiones={claude.conexiones}
          desconectar={desconectarMiClaude}
          vacio="Todavía no conectaste Claude."
        />
        <ConectarClaude direccion={claude.direccion} />
      </section>
    </div>
  );
}
