import type { Metadata } from "next";
import { misDirecciones } from "@/lib/dal/cuenta";
import { GestorDirecciones } from "./gestor";

/**
 * Depende de la sesión antes de dibujar nada. Con Cache Components, `next dev`
 * valida cada página por su cuenta (el `instant = false` de un layout no
 * alcanza a la página) y tapaba la pantalla con «encountered uncached data».
 * No cambia producción: la validación corre solo en desarrollo.
 */
export const instant = false;

export const metadata: Metadata = { title: "Direcciones" };

export default async function DireccionesPage() {
  const direcciones = await misDirecciones();

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-bold tracking-tight">Mis direcciones</h1>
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
