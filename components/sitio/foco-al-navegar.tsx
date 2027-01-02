"use client";

import { useEffect, useRef } from "react";
import { usePathname, useSearchParams } from "next/navigation";

/**
 * Dónde queda el foco del teclado después de cambiar de página.
 *
 * Al navegar sin recargar, el elemento enfocado desaparece y el navegador
 * sigue el Tab desde la posición vieja: quien buscó desde la portada con el
 * teclado caía en el pie (Facebook, Instagram…) y tardaba cien teclas en
 * llegar al primer resultado (clientes del sitio, 2/1/2027). Si el foco se
 * perdió, va a lo que la página marque con `data-foco-al-llegar` (el
 * contador de resultados del catálogo) o al contenido principal.
 *
 * En la primera carga no hace nada: ahí el primer Tab tiene que seguir
 * siendo «Saltar al contenido».
 */
export function FocoAlNavegar() {
  const ruta = usePathname();
  const busqueda = useSearchParams().toString();
  const primera = useRef(true);
  useEffect(() => {
    if (primera.current) {
      primera.current = false;
      return;
    }
    const activo = document.activeElement;
    if (activo && activo !== document.body && activo.isConnected) return;
    const destino =
      document.querySelector<HTMLElement>("[data-foco-al-llegar]") ?? document.getElementById("contenido");
    if (!destino) return;
    if (!destino.hasAttribute("tabindex")) destino.setAttribute("tabindex", "-1");
    destino.classList.add("outline-none");
    destino.focus({ preventScroll: true });
  }, [ruta, busqueda]);
  return null;
}
