"use client";

import { useState, useTransition } from "react";
import { Check, Copy } from "lucide-react";
import { toast } from "sonner";
import { boton } from "@/components/ui/boton";
import { Interruptor } from "@/components/admin/formulario";
import { cambiarBandeja } from "./acciones";

/** «Copiar» para una dirección: el error típico es pegarla mal. */
export function Copiar({ texto, etiqueta = "Copiar", grande = false }: { texto: string; etiqueta?: string; grande?: boolean }) {
  const [copiado, setCopiado] = useState(false);
  async function copiar() {
    try {
      await navigator.clipboard.writeText(texto);
      setCopiado(true);
      setTimeout(() => setCopiado(false), 2500);
    } catch {
      toast.error("No se pudo copiar. Mantené apretada la dirección y elegí «Copiar».");
    }
  }
  return (
    <button
      type="button"
      onClick={copiar}
      aria-label={`${etiqueta}: ${texto}`}
      className={boton(grande ? { tono: "principal", tamano: "grande" } : { tono: "secundario" }, grande ? "@md:w-36" : "")}
    >
      {copiado ? <Check className="h-5 w-5" aria-hidden="true" /> : <Copy className="h-5 w-5" aria-hidden="true" />}
      {copiado ? "Copiado" : etiqueta}
    </button>
  );
}

/** El interruptor de la bandeja de WhatsApp en el menú. */
export function InterruptorDeBandeja({ mostrar }: { mostrar: boolean }) {
  const [prendido, setPrendido] = useState(mostrar);
  const [, empezar] = useTransition();
  function cambiar(v: boolean) {
    setPrendido(v);
    empezar(async () => {
      const r = await cambiarBandeja(v);
      if (r.error) {
        setPrendido(!v);
        toast.error(r.error);
      } else toast.success(v ? "La bandeja de WhatsApp volvió al menú." : "La bandeja de WhatsApp salió del menú.");
    });
  }
  return <Interruptor etiqueta="Bandeja de WhatsApp en el menú" marcado={prendido} alCambiar={cambiar} />;
}
