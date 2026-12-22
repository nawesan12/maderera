"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { RotateCcw, TriangleAlert, WifiOff } from "lucide-react";
import { esVersionVieja, recargarUnaVez, reintentar } from "@/lib/version-nueva";
import { TEXTOS_DEL_ERROR } from "@/lib/sitio/editables/error";
import { ConSaltos } from "@/components/sitio/con-saltos";

/**
 * Algo se rompió en una página pública.
 *
 * No dice qué falló: a quien está comprando no le sirve un stack trace, y el
 * mensaje de un error de base de datos puede filtrar nombres de tablas. El
 * detalle va a la consola del servidor, que es donde se mira.
 *
 * El `digest` sí se muestra: es el identificador que Next le pone al error, y
 * es lo único que permite encontrar *este* error en los registros cuando
 * alguien llama para contarlo.
 *
 * Los textos se editan en el panel (Textos y fotos del sitio › Error). Esta
 * pantalla es de cliente y no recibe nada del servidor, así que sale con los
 * de siempre y los cambiados se piden aparte: si lo que falló es la API, se
 * queda con los de siempre.
 */
export default function ErrorPublico({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error("Error en una página pública:", error);
  }, [error]);
  // Una pestaña de antes del último despliegue: no es la pantalla, es la
  // versión. Se recarga sola una vez (lib/version-nueva.ts).
  useEffect(() => {
    if (esVersionVieja(error)) recargarUnaVez();
  }, [error]);
  // Sin señal (casos del cliente web, 16): en una obra o en la ruta la página
  // no se rompió, se cortó la conexión. Se dice eso y, cuando vuelve, se
  // prueba de nuevo sola.
  const sinSenal = useSyncExternalStore(escucharLaConexion, () => !navigator.onLine, () => false);
  useEffect(() => {
    const volvio = () => reintentar(error, reset);
    window.addEventListener("online", volvio);
    return () => window.removeEventListener("online", volvio);
  }, [error, reset]);
  const [tx, setTx] = useState(TEXTOS_DEL_ERROR);
  useEffect(() => {
    let vigente = true;
    fetch("/api/v1/contenido/textos")
      .then((r) => (r.ok ? r.json() : {}))
      .then((guardados: Record<string, string>) => {
        if (!vigente) return;
        // Solo las claves de esta pantalla: el resto no le sirve.
        const propios = Object.entries(guardados).filter(([clave]) => clave in TEXTOS_DEL_ERROR);
        if (propios.length > 0) setTx({ ...TEXTOS_DEL_ERROR, ...Object.fromEntries(propios) });
      })
      .catch(() => {});
    return () => {
      vigente = false;
    };
  }, []);

  return (
    <div className="contenedor flex min-h-[60vh] flex-col items-center justify-center py-16 text-center">
      {/* Una pantalla de error se sirve con 200: el documento ya empezó a
          salir cuando aparece la falla, así que el límite de error se pinta del
          lado del cliente sobre la silueta de carga. Sin esto, un buscador que
          pase durante una caída se queda con esta página como buena.

          React sube la etiqueta al `head` al pintarse, y ante dos `robots`
          gana la más restrictiva, así que este `noindex` le gana al `index,
          follow` de la página. Comprobado en el navegador.

          El alcance es ese y no más: quien no ejecute JavaScript recibe el HTML
          con la silueta de carga y el `index, follow`. Google sí lo ejecuta. */}
      <meta name="robots" content="noindex, nofollow" />

      <span className="flex h-16 w-16 items-center justify-center rounded-[18px] bg-naranja-claro text-acento-sobre-claro">
        {sinSenal ? <WifiOff className="h-8 w-8" /> : <TriangleAlert className="h-8 w-8" />}
      </span>

      <h1 className="mt-6 text-[28px] font-bold tracking-[-0.03em]">
        {sinSenal ? tx["error.sin-senal.titulo"] : tx["error.titulo"]}
      </h1>
      <p className="mt-2 max-w-md text-base text-texto-2">
        <ConSaltos texto={sinSenal ? tx["error.sin-senal.texto.parrafo"] : tx["error.texto.parrafo"]} />
      </p>

      <div className="mt-7 flex flex-wrap justify-center gap-3">
        <button
          onClick={() => reintentar(error, reset)}
          className="flex h-12 items-center gap-2 rounded-[10px] bg-accion px-6 text-[15px] font-semibold text-white transition-colors hover:bg-accion-hover"
        >
          <RotateCcw className="h-4 w-4" />
          {tx["error.reintentar"]}
        </button>
        <Link
          href="/"
          className="flex h-12 items-center rounded-[10px] border border-linea px-6 text-[15px] font-semibold transition-colors hover:bg-sitio-alt"
        >
          {tx["error.inicio"]}
        </Link>
      </div>

      {error.digest && (
        <p className="tabular mt-8 text-xs text-texto-3">
          {tx["error.codigo"]} {error.digest}
        </p>
      )}
    </div>
  );
}

function escucharLaConexion(avisar: () => void) {
  window.addEventListener("online", avisar);
  window.addEventListener("offline", avisar);
  return () => {
    window.removeEventListener("online", avisar);
    window.removeEventListener("offline", avisar);
  };
}
