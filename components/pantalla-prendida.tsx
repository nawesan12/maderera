"use client";

import { useEffect } from "react";

/**
 * Que la pantalla no se apague sola (objeciones de los empleados, E-09).
 *
 * La tablet del taller se apagaba al minuto y, con guantes, desbloquearla
 * era sacarse uno; el repartidor, entre parada y parada, volvía a una
 * pantalla negra. Mientras esta pantalla está abierta y a la vista, se le
 * pide al navegador que no la apague (Wake Lock). El navegador la suelta
 * solo cuando se cambia de pestaña o se bloquea el teléfono, así que al
 * volver se pide de nuevo. Donde no existe (algún navegador viejo), no pasa
 * nada: queda como antes.
 */
export function PantallaPrendida() {
  useEffect(() => {
    if (!("wakeLock" in navigator)) return;
    const wl: WakeLock = navigator.wakeLock;
    let candado: WakeLockSentinel | null = null;
    let vivo = true;

    async function pedir() {
      if (document.visibilityState !== "visible") return;
      try {
        const c = await wl.request("screen");
        if (vivo) candado = c;
        else void c.release();
      } catch {
        // Sin batería o sin permiso: el navegador dice que no y listo.
      }
    }

    void pedir();
    document.addEventListener("visibilitychange", pedir);
    return () => {
      vivo = false;
      document.removeEventListener("visibilitychange", pedir);
      void candado?.release().catch(() => {});
    };
  }, []);

  return null;
}
