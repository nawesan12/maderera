"use client";

import { useCallback, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { Download, FileSpreadsheet, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { bajarArchivo } from "@/lib/descarga";

/** Lo que dice el botón mientras Go arma el archivo. */
export const ARMANDO_EL_ARCHIVO = "Armando el archivo…";

/**
 * Una descarga que dice que está trabajando y no se toca dos veces (la
 * jornada del contador, 29/12/2026): con un año de datos, «Todo el mes para el
 * contador» tardaba y el botón seguía igual. Lo que falla vuelve con el aviso
 * de la ruta (el cierre con `?archivo=fallo`) o con el texto de la ruta.
 *
 * Sigue siendo un `<a href>`: con la rueda o Ctrl, el navegador lo abre como
 * siempre.
 */
export function useDescarga() {
  const router = useRouter();
  const [bajando, setBajando] = useState<string | null>(null);
  // El estado tarda un render: el doble toque rápido pasaba igual.
  const ocupado = useRef(false);

  const bajar = useCallback(
    async (href: string) => {
      if (ocupado.current) return;
      ocupado.current = true;
      setBajando(href);
      try {
        const r = await bajarArchivo(href);
        if (r.ok) return;
        if ("irA" in r) router.push(r.irA);
        else toast.error(r.error);
      } finally {
        ocupado.current = false;
        setBajando(null);
      }
    },
    [router],
  );

  /** El `onClick` de un enlace de descarga. */
  const alTocar = useCallback(
    (href: string) => (e: MouseEvent<HTMLAnchorElement>) => {
      // Ctrl, Cmd, Shift o la rueda: lo que el navegador hace con un enlace.
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      e.preventDefault();
      void bajar(href);
    },
    [bajar],
  );

  return { bajando, ocupado: bajando !== null, bajar, alTocar };
}

/** Lo que lleva un enlace de descarga mientras trabaja. */
function mientras(ocupado: boolean) {
  return {
    "aria-disabled": ocupado || undefined,
    "aria-busy": ocupado || undefined,
  };
}

/** Las clases que lo apagan mientras trabaja (un `<a>` no tiene `disabled`). */
export const APAGADO_MIENTRAS = "aria-disabled:pointer-events-none aria-disabled:opacity-60";

/**
 * Una descarga para el estudio en sus dos formas, pegadas: el CSV de siempre
 * y el mismo en Excel (repasada contable, entrega A). El Excel es la misma
 * dirección con ?formato=xlsx.
 */
export function Descarga({ href, texto, clase = "tarjeta-hundida" }: { href: string; texto: string; clase?: string }) {
  const excel = `${href}${href.includes("?") ? "&" : "?"}formato=xlsx`;
  const { bajando, ocupado, alTocar } = useDescarga();
  return (
    <span className="inline-flex">
      <a
        href={href}
        onClick={alTocar(href)}
        {...mientras(ocupado)}
        className={`${clase} ${APAGADO_MIENTRAS} inline-flex h-11 items-center gap-1.5 rounded-l-xl px-4 text-base font-medium`}
      >
        {bajando === href ? (
          <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
        ) : (
          <Download className="h-4 w-4" aria-hidden="true" />
        )}
        <span aria-live="polite">{ocupado ? ARMANDO_EL_ARCHIVO : texto}</span>
      </a>
      <a
        href={excel}
        onClick={alTocar(excel)}
        {...mientras(ocupado)}
        aria-label={`${texto} en Excel`}
        className={`${clase} ${APAGADO_MIENTRAS} -ml-px inline-flex h-11 items-center gap-1.5 rounded-r-xl border-l border-linea px-3 text-base font-medium`}
      >
        {bajando === excel ? (
          <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
        ) : (
          <FileSpreadsheet className="h-4 w-4" aria-hidden="true" />
        )}
        Excel
      </a>
    </span>
  );
}

/**
 * Un solo archivo (el .zip del mes, los asientos B, las retenciones): el
 * aspecto lo pone quien lo usa con `className` (`boton()` casi siempre).
 */
export function BotonDeDescarga({
  href,
  texto,
  className,
  icono = <Download className="h-4 w-4" aria-hidden="true" />,
  iconoAlFinal = false,
  ...resto
}: {
  href: string;
  texto: ReactNode;
  className: string;
  icono?: ReactNode;
  /** El renglón de las retenciones lleva el ícono después del texto. */
  iconoAlFinal?: boolean;
  [dato: `data-${string}`]: string | boolean | undefined;
}) {
  const { ocupado, alTocar } = useDescarga();
  const marca = ocupado ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : icono;
  return (
    <a href={href} onClick={alTocar(href)} {...mientras(ocupado)} {...resto} className={`${className} ${APAGADO_MIENTRAS}`}>
      {!iconoAlFinal && marca}
      <span aria-live="polite">{ocupado ? ARMANDO_EL_ARCHIVO : texto}</span>
      {iconoAlFinal && marca}
    </a>
  );
}
