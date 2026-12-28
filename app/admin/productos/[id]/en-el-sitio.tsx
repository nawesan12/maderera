"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { EyeOff, Loader2, MessageCircle, ShoppingCart, type LucideIcon } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { cambiarEnElSitio, type EnElSitio } from "../actions";

const MODOS: { valor: EnElSitio; texto: string; detalle: string; icono: LucideIcon }[] = [
  { valor: "vende", texto: "Se vende", detalle: "Con precio", icono: ShoppingCart },
  { valor: "consulta", texto: "Consultar", detalle: "Sin precio", icono: MessageCircle },
  { valor: "oculto", texto: "Oculto", detalle: "Fuera del sitio", icono: EyeOff },
];

const HECHO: Record<EnElSitio, string> = {
  vende: "Se vende en el sitio.",
  consulta: "Queda a la vista, para consultar por WhatsApp.",
  oculto: "Ya no está en el sitio ni en el mostrador.",
};

/**
 * Cómo sale el producto en el sitio, desde la ficha y de un toque (casos de
 * la dueña, 2: «este no lo tenemos más / no hay stock»). Se guarda solo, con
 * «Deshacer» en el aviso; ocultarlo pregunta antes, porque además lo saca del
 * mostrador.
 */
export function EnElSitioDeLaFicha({ id, nombre, inicial }: { id: string; nombre: string; inicial: EnElSitio }) {
  const router = useRouter();
  const [modo, setModo] = useState<EnElSitio>(inicial);
  const [preguntar, setPreguntar] = useState(false);
  const [pendiente, empezar] = useTransition();

  function poner(nuevo: EnElSitio, anterior: EnElSitio, conDeshacer = true) {
    setModo(nuevo);
    empezar(async () => {
      const r = await cambiarEnElSitio(id, nuevo);
      setPreguntar(false);
      if (r.error) {
        setModo(anterior);
        toast.error(r.error);
        return;
      }
      toast.success(HECHO[nuevo], conDeshacer ? { action: { label: "Deshacer", onClick: () => poner(anterior, nuevo, false) } } : undefined);
      router.refresh();
    });
  }

  return (
    <div className="space-y-2">
      <p className="flex items-center gap-2 text-base font-semibold">
        En el sitio
        {pendiente && <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" aria-hidden />}
      </p>
      <div role="radiogroup" aria-label="Cómo sale en el sitio" className="grid grid-cols-3 gap-2">
        {MODOS.map((m) => {
          const elegido = modo === m.valor;
          return (
            <button
              key={m.valor}
              type="button"
              role="radio"
              aria-checked={elegido}
              disabled={pendiente}
              onClick={() => {
                if (elegido) return;
                if (m.valor === "oculto") setPreguntar(true);
                else poner(m.valor, modo);
              }}
              className={`flex min-h-[76px] min-w-0 flex-col items-start justify-center gap-1 rounded-xl border px-2.5 py-2.5 text-left transition-colors disabled:opacity-70 sm:px-3.5 ${
                elegido
                  ? m.valor === "oculto"
                    ? "border-transparent bg-foreground text-background"
                    : "border-transparent bg-accion text-white"
                  : "border-linea bg-card hover:bg-muted"
              }`}
            >
              <m.icono className="h-5 w-5 shrink-0" aria-hidden />
              <span className="text-[15px] font-semibold leading-tight">{m.texto}</span>
              <span className={`text-sm leading-tight ${elegido ? "opacity-85" : "text-muted-foreground"}`}>{m.detalle}</span>
            </button>
          );
        })}
      </div>
      <Confirmar
        abierto={preguntar}
        alCerrar={() => setPreguntar(false)}
        titulo={`¿Ocultar «${nombre}»?`}
        detalle="Sale del sitio y del mostrador. Se vuelve a mostrar desde acá."
        confirmar="Ocultar"
        pendiente={pendiente}
        alConfirmar={() => poner("oculto", modo)}
      />
    </div>
  );
}
