import { CalendarX2 } from "lucide-react";
import type { CierreDelLocal } from "@/lib/dal/contenido";
import { textoDelCierre, type PlantillasDeCierre } from "@/lib/sitio/cierres";

/**
 * La franja de arriba de todo cuando el local cierra (vacaciones, feriado):
 * una semana antes y mientras dura. Se carga en el panel, en Cierres y
 * feriados; pasado el último día no aparece más (casos de la dueña, 5).
 *
 * Franja y no diálogo, al revés que el aviso de promoción: es un dato que
 * tiene que estar a la vista en cada página, no algo que se cierra y se
 * olvida.
 */
export function AvisoDeCierre({ cierres, plantillas }: { cierres: CierreDelLocal[]; plantillas: PlantillasDeCierre }) {
  const vigentes = cierres.filter((c) => c.fase !== "pasado");
  if (vigentes.length === 0) return null;
  return (
    <div role="status" className="estado-espera bg-[var(--estado-fondo)] text-[var(--estado-tinta)]">
      <ul className="mx-auto flex max-w-7xl flex-col gap-1 px-4 py-2.5 sm:px-6">
        {vigentes.map((c) => (
          <li key={c.id} className="flex items-start justify-center gap-2 text-center text-[15px] font-semibold leading-snug">
            <CalendarX2 className="mt-0.5 h-[18px] w-[18px] shrink-0" aria-hidden />
            <span>{textoDelCierre(c, plantillas)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
