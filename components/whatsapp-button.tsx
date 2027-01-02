"use client";

import { useEffect, useRef } from "react";
import { MessageCircle } from "lucide-react";

/**
 * El único botón flotante del sitio (hallazgo 27, 18/11/2026): el asistente
 * dejó de flotar a su lado —ver `lib/asistente/abrir.ts`—. Es del mismo verde
 * que todo botón de WhatsApp (`--whatsapp-boton`); el #25D366 de antes daba
 * 1,9:1 con el ícono blanco.
 *
 * El enlace baja por prop porque el número es editable desde el panel y esto
 * es un componente de cliente: leerlo acá significaría volver a escribirlo a
 * mano, que es exactamente lo que lo dejaba desactualizado.
 *
 * Entra con un segundo de retraso, para no competir con el contenido mientras
 * la página termina de cargar. La animación es de CSS —`tw-animate-css`, que
 * ya está en el proyecto— y `fill-mode-backwards` es lo que lo mantiene
 * invisible durante esa espera; sin eso aparece, desaparece y vuelve a
 * aparecer. Con `prefers-reduced-motion` no se anima nada.
 *
 * **Está en todas las páginas y es grande** (la clienta, 8/12/2026): antes se
 * escondía en /corte, en la ficha y en Mi cuenta en el teléfono. Ahora solo
 * sube donde la página tiene una barra fija abajo (`data-sin-flotantes`,
 * globals.css), para no taparla. En el teléfono es un círculo de 60 px; en la
 * computadora, una píldora que dice «WhatsApp».
 *
 * **Y se corre mientras tapa lo que no se puede tapar** (clientes del sitio,
 * 2/1/2027): en la ficha, a 1440 × 900, la píldora tapaba la mitad de
 * «Agregar al carrito»; en el teléfono, el total del carrito y los precios de
 * las tarjetas. Lo marcado con `data-no-tapar` (el botón de comprar, un
 * total, un precio) lo aparta mientras se superponen, y vuelve al desplazar.
 */
export function WhatsAppButton({
  enlace,
  etiqueta,
  descripcion,
}: {
  enlace: string;
  /** Lo que dice la píldora en la computadora (editable desde el panel). */
  etiqueta: string;
  /** Lo que lee el lector de pantalla. */
  descripcion: string;
}) {
  const ref = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    const boton = ref.current;
    if (!boton) return;
    let cuadro = 0;
    const revisar = () => {
      cuadro = 0;
      // La posición de reposo, sin el corrimiento ni su transición: offset*
      // no ve los transform (con getBoundingClientRect, a mitad de la
      // transición creía que ya no tapaba y el botón iba y venía).
      const izq = boton.offsetLeft;
      const der = izq + boton.offsetWidth;
      const arriba = boton.offsetTop;
      const abajo = arriba + boton.offsetHeight;
      const tapa = [...document.querySelectorAll<HTMLElement>("[data-no-tapar]")].some((el) => {
        const b = el.getBoundingClientRect();
        return b.width > 0 && b.left < der && b.right > izq && b.top < abajo && b.bottom > arriba;
      });
      if (tapa) boton.dataset.apartado = "";
      else delete boton.dataset.apartado;
    };
    const pedir = () => {
      if (!cuadro) cuadro = requestAnimationFrame(revisar);
    };
    pedir();
    window.addEventListener("scroll", pedir, { passive: true });
    window.addEventListener("resize", pedir);
    // Lo que aparece después (el precio que llega por streaming, un cambio
    // de medida) también cuenta.
    const mirar = new MutationObserver(pedir);
    mirar.observe(document.body, { childList: true, subtree: true });
    return () => {
      cancelAnimationFrame(cuadro);
      window.removeEventListener("scroll", pedir);
      window.removeEventListener("resize", pedir);
      mirar.disconnect();
    };
  }, []);
  return (
    <a
      ref={ref}
      href={enlace}
      aria-label={descripcion}
      target="_blank"
      rel="noopener noreferrer"
      className="flotante-whatsapp fixed bottom-4 right-4 z-50 flex h-[60px] min-w-[60px] animate-in items-center justify-center gap-2.5 rounded-full bg-whatsapp-boton text-white shadow-[0_10px_30px_-8px_rgb(0_0_0_/_0.45)] ring-4 ring-white/70 transition-all zoom-in fill-mode-backwards duration-300 [animation-delay:1s] hover:scale-105 hover:bg-whatsapp-boton-hover active:scale-95 motion-reduce:animate-none data-[apartado]:pointer-events-none data-[apartado]:translate-y-[120%] data-[apartado]:opacity-0 sm:bottom-6 sm:right-6 lg:h-16 lg:px-6 dark:ring-black/30"
    >
      <MessageCircle className="h-8 w-8 shrink-0" />
      <span className="hidden text-[17px] font-bold tracking-[-0.01em] lg:inline">{etiqueta}</span>
    </a>
  );
}
