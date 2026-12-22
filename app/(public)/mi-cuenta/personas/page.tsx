import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { PERSONAS_CUENTA } from "@/lib/sitio/editables/cuenta";
import { clienteDeLaSesion, personasDeMiCuenta } from "@/lib/dal/cuenta";
import { Personas } from "./personas";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Personas con acceso" };

/**
 * Personas con acceso a la cuenta (casos del portal y el reparto, 6).
 *
 * Solo el titular: a cualquier otra sesión Go le contesta 403 y acá se dice
 * eso, sin la lista. Los permisos se controlan en Go en cada pedido; esta
 * pantalla solo los muestra y los cambia.
 */
export default async function PersonasPage() {
  const [cliente, personas, tx] = await Promise.all([clienteDeLaSesion(), personasDeMiCuenta(), textos()]);
  const t = resolver(tx.t, PERSONAS_CUENTA);

  if (!cliente || personas === null) {
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{t.titulo}</h1>
        <p className="rounded-xl superficie p-5 text-base text-texto-2">{t.sinPermiso}</p>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <header className="space-y-1">
        <h1 className="text-2xl font-bold tracking-tight">{t.titulo}</h1>
        <p className="text-base text-texto-2">{t.bajada}</p>
      </header>
      <Personas personas={personas} cuenta={cliente.nombre} textos={t} />
    </div>
  );
}
