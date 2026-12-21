"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Check } from "lucide-react";
import { TAMANOS_DE_LETRA, type TamanoDeLetra } from "@/lib/letra";
import { cambiarMiLetra } from "./letra-actions";

/**
 * El tamaño de letra del panel (casos de la cuarta tanda, 70): tres botones
 * grandes con la letra de cada uno. Se guarda en el usuario y se ve al
 * instante en todo el panel.
 */
export function ElegirLetra({ actual }: { actual: TamanoDeLetra }) {
  const [elegida, setElegida] = useState(actual);
  const [guardando, empezar] = useTransition();
  const router = useRouter();

  const elegir = (valor: TamanoDeLetra) => {
    if (valor === elegida) return;
    const antes = elegida;
    setElegida(valor);
    // Se ve enseguida, mientras se guarda.
    document.querySelector<HTMLElement>(".panel")?.setAttribute("data-letra", valor);
    empezar(async () => {
      const r = await cambiarMiLetra(valor);
      if (r.error) {
        setElegida(antes);
        document.querySelector<HTMLElement>(".panel")?.setAttribute("data-letra", antes);
        toast.error(r.error);
        return;
      }
      toast.success("Listo: queda así en todos tus aparatos");
      router.refresh();
    });
  };

  return (
    <div role="radiogroup" aria-label="Tamaño de letra" className="grid gap-2 sm:grid-cols-3">
      {TAMANOS_DE_LETRA.map((t) => {
        const activa = elegida === t.valor;
        return (
          <button
            key={t.valor}
            type="button"
            role="radio"
            aria-checked={activa}
            disabled={guardando}
            onClick={() => elegir(t.valor)}
            className={`flex min-h-16 items-center justify-between gap-3 rounded-xl border-2 px-4 py-3 text-left transition-colors ${
              activa ? "border-brand-orange bg-naranja-claro text-acento-sobre-claro" : "border-linea bg-card hover:bg-hundida"
            }`}
          >
            <span className="flex items-baseline gap-3">
              <span aria-hidden className="font-bold leading-none" style={{ fontSize: `${22 * t.escala}px` }}>
                Aa
              </span>
              <span className="text-base font-semibold">{t.etiqueta}</span>
            </span>
            {activa && <Check className="h-5 w-5 shrink-0" aria-hidden />}
          </button>
        );
      })}
    </div>
  );
}
