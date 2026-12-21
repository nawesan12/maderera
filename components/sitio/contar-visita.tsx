"use client";

import { useEffect } from "react";
import { usePathname } from "next/navigation";

/**
 * Cuenta la página vista y guarda de dónde vino quien entra (casos de la
 * cuarta tanda, 63 y 64).
 *
 * **Se cuenta, no se rastrea.** Después de que la página cargó —cuando el
 * navegador está libre— sale un aviso chico a la API propia con la ruta, si
 * es la primera página de la pestaña y, si llegó por un link con origen
 * (`?o=instagram`), cuál. No viaja nada que identifique a la persona, no hay
 * herramientas de terceros y nada de esto demora la página: `sendBeacon` no
 * espera respuesta.
 *
 * El origen queda en una cookie del propio sitio (`mjbj_origen`, 30 días, la
 * primera que llegó): es lo que lee Go cuando esa persona después consulta,
 * pide un presupuesto o compra. No sirve para nada más ni sale del sitio.
 */
export const COOKIE_ORIGEN = "mjbj_origen";
const DIAS_DEL_ORIGEN = 30;
const MARCA_DE_LA_VISITA = "mjbj_visita";

/** Un origen como se guarda: minúsculas, letras, números y guiones (lo mismo que Go). */
export function limpiarOrigen(valor: string | null | undefined): string | null {
  const v = (valor ?? "").trim().toLowerCase();
  return /^[a-z0-9][a-z0-9-]{0,29}$/.test(v) ? v : null;
}

function guardarOrigen(origen: string) {
  if (document.cookie.split("; ").some((c) => c.startsWith(`${COOKIE_ORIGEN}=`))) return;
  const seguro = location.protocol === "https:" ? "; Secure" : "";
  document.cookie = `${COOKIE_ORIGEN}=${origen}; Max-Age=${DIAS_DEL_ORIGEN * 86400}; Path=/; SameSite=Lax${seguro}`;
}

/** La primera página de la pestaña: la visita. */
function esNueva(): boolean {
  try {
    if (sessionStorage.getItem(MARCA_DE_LA_VISITA)) return false;
    sessionStorage.setItem(MARCA_DE_LA_VISITA, "1");
    return true;
  } catch {
    return false;
  }
}

export interface Aviso {
  ruta: string;
  nueva?: boolean;
  origen?: string;
  busqueda?: string;
  resultados?: number;
}

let ultimo = { clave: "", cuando: 0 };

/** Manda el aviso cuando el navegador está libre; si algo falla, no pasa nada. */
export function avisarVisita(aviso: Aviso) {
  // La misma página dos veces seguidas (un segundo dibujo de React) es una sola vista.
  const clave = `${aviso.ruta}|${aviso.busqueda ?? ""}`;
  if (clave === ultimo.clave && Date.now() - ultimo.cuando < 2000) return;
  ultimo = { clave, cuando: Date.now() };
  const mandar = () => {
    try {
      const cuerpo = new Blob([JSON.stringify(aviso)], { type: "application/json" });
      if (!navigator.sendBeacon?.("/api/v1/sitio/visita", cuerpo)) {
        void fetch("/api/v1/sitio/visita", { method: "POST", body: cuerpo, keepalive: true }).catch(() => {});
      }
    } catch {
      // Contar una visita nunca puede molestar a quien navega.
    }
  };
  if ("requestIdleCallback" in window) window.requestIdleCallback(mandar, { timeout: 4000 });
  else setTimeout(mandar, 1500);
}

/** Lo que tiene que saber la visita al cargar: si es nueva y por qué link llegó. */
export function datosDeLaVisita(): { nueva: boolean; origen?: string } {
  const origen = limpiarOrigen(new URLSearchParams(location.search).get("o"));
  if (origen) guardarOrigen(origen);
  const nueva = esNueva();
  return { nueva, ...(origen && nueva ? { origen } : {}) };
}

export function ContarVisita() {
  const ruta = usePathname();
  useEffect(() => {
    // Una búsqueda del catálogo la cuenta el catálogo, con cuántos
    // resultados dio (`ContarBusqueda`).
    if (ruta === "/catalogo" && new URLSearchParams(location.search).get("buscar")?.trim()) return;
    avisarVisita({ ruta, ...datosDeLaVisita() });
  }, [ruta]);
  return null;
}

/** La búsqueda del catálogo: la página vista, lo buscado y si dio algo. */
export function ContarBusqueda({ busqueda, resultados }: { busqueda: string; resultados: number }) {
  useEffect(() => {
    avisarVisita({ ruta: "/catalogo", ...datosDeLaVisita(), busqueda: busqueda.slice(0, 120), resultados });
  }, [busqueda, resultados]);
  return null;
}
