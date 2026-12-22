"use client";

import { useEffect, useId, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { ChevronRight, PencilLine, X } from "lucide-react";
import { useEstado } from "@/lib/estado-context";
import { EN_TODAS, edicionDe, enlaceATextos } from "@/lib/sitio/editar";

/**
 * «Editar esta página»: un botón fijo abajo a la izquierda que ve solo quien
 * edita el contenido del sitio (20/12/2026). Abre una hoja con la página de
 * Textos y fotos que corresponde y las otras pantallas del panel que también
 * la cambian (el carrusel, las sucursales, los productos).
 *
 * **No vuelve dinámica ninguna página.** Quién mira lo dice `useEstado`, que
 * ya resuelve el encabezado por streaming detrás de su `<Suspense>` (ver
 * `lib/dal/visitante.ts`): las páginas se siguen armando de antemano, iguales
 * para todos, y este botón llega aparte, solo si la sesión es de alguien que
 * puede entrar a Textos y fotos. Al público no le llega ni el HTML.
 *
 * Los enlaces van con `<a>` y no con `<Link>`: del sitio al panel es otra
 * aplicación (otro layout, otro `<main>`), como en `corte/c/[token]`.
 */
export function EditarEstaPagina() {
  const { sesion } = useEstado();
  if (!sesion?.editaElSitio) return null;
  return <Boton />;
}

function Boton() {
  const ruta = usePathname() ?? "/";
  // Abierta en qué ruta: al navegar a otra página se cierra sola.
  const [abiertaEn, setAbiertaEn] = useState<string | null>(null);
  const abierta = abiertaEn === ruta;
  const setAbierta = (si: boolean) => setAbiertaEn(si ? ruta : null);
  const hoja = useRef<HTMLDivElement>(null);
  const boton = useRef<HTMLButtonElement>(null);
  const id = useId();
  const { seccion, otras } = edicionDe(ruta);

  // Se cierra con Escape y tocando afuera.
  useEffect(() => {
    if (!abierta) return;
    const tecla = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setAbiertaEn(null);
        boton.current?.focus();
      }
    };
    const afuera = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!hoja.current?.contains(t) && !boton.current?.contains(t)) setAbiertaEn(null);
    };
    document.addEventListener("keydown", tecla);
    document.addEventListener("pointerdown", afuera);
    hoja.current?.querySelector<HTMLElement>("a")?.focus();
    return () => {
      document.removeEventListener("keydown", tecla);
      document.removeEventListener("pointerdown", afuera);
    };
  }, [abierta]);

  return (
    <div className="flotante-editar fixed bottom-4 left-4 z-50 sm:bottom-6 sm:left-6" data-editar-esta-pagina>
      {abierta && (
        <div
          ref={hoja}
          id={id}
          role="dialog"
          aria-label="Editar esta página"
          className="absolute bottom-[calc(100%+10px)] left-0 w-[min(20rem,calc(100vw-2rem))] overflow-hidden rounded-2xl superficie shadow-[0_24px_50px_-20px_rgb(60_50_40_/_0.5)]"
        >
          <div className="flex items-center justify-between gap-3 border-b border-linea px-4 py-3">
            <p className="text-[15px] font-semibold">Editar esta página</p>
            <button
              type="button"
              onClick={() => setAbierta(false)}
              aria-label="Cerrar"
              className="-mr-2 flex h-9 w-9 items-center justify-center rounded-full text-texto-3 hover:bg-hundida hover:text-foreground"
            >
              <X className="h-4 w-4" aria-hidden />
            </button>
          </div>
          <div className="max-h-[60vh] overflow-y-auto p-2">
            <a
              href={enlaceATextos(seccion, ruta)}
              className="flex items-center justify-between gap-3 rounded-xl bg-accion px-3.5 py-3 text-[15px] font-semibold text-white hover:bg-accion-hover"
            >
              Textos y fotos de esta página
              <PencilLine className="h-4 w-4 shrink-0" aria-hidden />
            </a>
            {otras.length > 0 && (
              <>
                <p className="px-3.5 pb-1 pt-3 text-xs font-semibold uppercase tracking-[0.08em] text-texto-3">
                  También se cambia en
                </p>
                <ul>
                  {otras.map((o) => (
                    <li key={o.href}>
                      <Enlace {...o} />
                    </li>
                  ))}
                </ul>
              </>
            )}
            <p className="px-3.5 pb-1 pt-3 text-xs font-semibold uppercase tracking-[0.08em] text-texto-3">
              En todas las páginas
            </p>
            <ul>
              {EN_TODAS.map((o) => (
                <li key={o.href}>
                  <Enlace {...o} />
                </li>
              ))}
            </ul>
          </div>
        </div>
      )}
      <button
        ref={boton}
        type="button"
        onClick={() => setAbierta(!abierta)}
        aria-expanded={abierta}
        aria-controls={abierta ? id : undefined}
        aria-label="Editar esta página"
        className="flex h-12 w-12 items-center justify-center gap-2 rounded-full bg-oscuro-marca text-[14.5px] font-semibold text-white shadow-[0_10px_30px_-8px_rgb(0_0_0_/_0.45)] ring-4 ring-white/70 transition-colors hover:bg-[#35302a] sm:h-11 sm:w-auto sm:pl-3.5 sm:pr-4 dark:ring-black/30"
      >
        <PencilLine className="h-5 w-5 sm:h-4 sm:w-4" aria-hidden />
        {/* En el teléfono, solo el lápiz: con el texto tapaba los botones
            del carrito junto con el WhatsApp. */}
        <span className="hidden sm:inline" aria-hidden>
          Editar esta página
        </span>
      </button>
    </div>
  );
}

function Enlace({ nombre, href }: { nombre: string; href: string }) {
  return (
    <a
      href={href}
      className="flex min-h-11 items-center justify-between gap-3 rounded-xl px-3.5 py-2 text-[15px] hover:bg-hundida"
    >
      {nombre}
      <ChevronRight className="h-4 w-4 shrink-0 text-texto-3" aria-hidden />
    </a>
  );
}
