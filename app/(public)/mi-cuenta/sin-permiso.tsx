import { Lock } from "lucide-react";
import { clienteDeLaSesion, permisosDe, type PermisosDeLaCuenta } from "@/lib/dal/cuenta";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { PERSONAS_CUENTA } from "@/lib/sitio/editables/cuenta";

/**
 * Si la sesión puede ver una pantalla de la cuenta (casos del portal y el
 * reparto, 6). Go ya no le manda los datos a quien no tiene el permiso; esto
 * es para que la pantalla lo diga en vez de quedar vacía.
 */
export async function puede(permiso: keyof PermisosDeLaCuenta): Promise<boolean> {
  return permisosDe(await clienteDeLaSesion())[permiso];
}

/** Lo que ve la persona invitada que entra a una pantalla que no le dejaron. */
export async function SinPermiso({ titulo }: { titulo: string }) {
  const tx = await textos();
  const t = resolver(tx.t, PERSONAS_CUENTA);
  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold tracking-tight">{titulo}</h1>
      <p className="flex items-start gap-3 rounded-xl superficie p-5 text-base text-texto-2">
        <Lock className="mt-0.5 h-5 w-5 shrink-0 text-texto-3" />
        {t.sinPermiso}
      </p>
    </div>
  );
}
