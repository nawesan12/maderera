"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { CircleHelp } from "lucide-react";
import { preguntaVisible } from "@/lib/manual-indice";
import { pantallaDelManual } from "@/lib/manual-rutas";
import type { RolStaff } from "@/lib/roles";

/**
 * «Ayuda» en el encabezado de cada pantalla del panel (casos de la cuarta
 * tanda, 69): abre la página del manual de la pantalla en la que se está
 * —qué es, qué tiene y las preguntas que la usan—. Si esa pantalla no tiene
 * página (o es de otro puesto), el manual entero.
 *
 * Es de cliente porque el encabezado vive en el layout, que no se vuelve a
 * armar al pasar de una pantalla a otra: la dirección la sabe el navegador.
 */
export function BotonAyuda({ rol }: { rol: RolStaff | null }) {
  const ruta = usePathname();
  if (ruta.startsWith("/admin/ayuda")) return null;
  const slug = pantallaDelManual(ruta);
  const destino = slug && preguntaVisible(slug, rol) ? `/admin/ayuda/${slug}` : "/admin/ayuda";
  return (
    <Link
      href={destino}
      aria-label="Ayuda de esta pantalla"
      title="Ayuda de esta pantalla"
      className="inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-lg px-2 text-base font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
    >
      <CircleHelp className="h-[22px] w-[22px]" aria-hidden />
      <span className="hidden md:inline">Ayuda</span>
    </Link>
  );
}
