"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { CalendarDays, LayoutGrid } from "lucide-react";
import { CalendarioDeEventos, type EventoDelCalendario } from "./calendario";

/**
 * «Lista» o «Calendario» en /eventos. La vista va en la dirección
 * (`?vista=calendario`): se comparte, se recuerda al volver atrás y la lista
 * —lo que indexan los buscadores— sigue siendo la página sin parámetros.
 */
export function VistaDeEventos({ lista, eventos }: { lista: React.ReactNode; eventos: EventoDelCalendario[] }) {
  const params = useSearchParams();
  const calendario = params.get("vista") === "calendario";
  return (
    <>
      <SelectorDeVista calendario={calendario} />
      <div className="mt-8">{calendario ? <CalendarioDeEventos eventos={eventos} /> : lista}</div>
    </>
  );
}

export function SelectorDeVista({ calendario }: { calendario: boolean }) {
  const ruta = usePathname() ?? "/eventos";
  const opciones = [
    { nombre: "Lista", href: ruta, activa: !calendario, icono: LayoutGrid },
    { nombre: "Calendario", href: `${ruta}?vista=calendario`, activa: calendario, icono: CalendarDays },
  ];
  return (
    <nav aria-label="Cómo ver los eventos" className="inline-flex rounded-full bg-card p-1 shadow-sm ring-1 ring-black/5 dark:ring-white/10">
      {opciones.map(({ nombre, href, activa, icono: Icono }) => (
        <Link
          key={nombre}
          href={href}
          scroll={false}
          replace
          aria-current={activa ? "page" : undefined}
          className={`inline-flex h-10 items-center gap-2 rounded-full px-4 text-base font-medium transition-colors ${
            activa ? "bg-foreground text-background" : "text-muted-foreground hover:text-foreground"
          }`}
        >
          <Icono className="h-4 w-4" aria-hidden />
          {nombre}
        </Link>
      ))}
    </nav>
  );
}
