import type { Metadata } from "next";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { ConectarClaude, ConexionesConClaude } from "@/components/admin/conexiones-claude";
import { requireStaffRole } from "@/lib/dal/session";
import { conexionesConClaude } from "@/lib/dal/admin/claude";
import { desconectarDeClaude } from "../claude-actions";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Claude" };

/**
 * El conector de Claude (29/12/2026): la dirección para conectarlo y quién
 * lo tiene conectado, con «Desconectar». Solo el admin ve las de todos; cada
 * uno ve y corta las suyas en Mi cuenta.
 */
export default async function ClaudePage() {
  await requireStaffRole("admin");
  const { direccion, conexiones } = await conexionesConClaude();
  const activas = conexiones.filter((c) => c.vigente).length;

  return (
    <div className="space-y-8">
      <EncabezadoPanel
        titulo="Claude"
        resumen={activas === 0 ? "Nadie conectado" : activas === 1 ? "1 conexión" : `${activas} conexiones`}
      />
      <ConectarClaude direccion={direccion} conClaudeCode />
      <section aria-labelledby="titulo-conexiones" className="space-y-3">
        <h2 id="titulo-conexiones" className="titulo-seccion">
          Quién lo tiene conectado
        </h2>
        <ConexionesConClaude
          conexiones={conexiones}
          desconectar={desconectarDeClaude}
          conPersona
          vacio="Nadie conectó Claude todavía."
        />
      </section>
    </div>
  );
}
