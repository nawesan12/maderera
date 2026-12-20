import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import { misDirecciones } from "@/lib/dal/cuenta";
import { GestorDirecciones } from "./gestor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Direcciones" };

export default async function DireccionesPage() {
  const [direcciones, tx] = await Promise.all([misDirecciones(), textos()]);

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-bold tracking-tight">{tx.t("cuenta.direcciones.titulo")}</h1>
      </header>

      <GestorDirecciones
        direcciones={direcciones.map((d) => ({
          id: d.id,
          etiqueta: d.etiqueta,
          calle: d.calle,
          localidad: d.localidad,
          codigoPostal: d.codigoPostal,
          notas: d.notas,
          predeterminada: d.predeterminada,
        }))}
      />
    </div>
  );
}
