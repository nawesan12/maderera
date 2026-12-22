"use client";

import { useState } from "react";
import { MapPin } from "lucide-react";

/**
 * El mapa de Google se monta recién al tocarlo. Insertado de entrada bajaba
 * unos 600 KB de JS de Google en cada ficha de sucursal aunque nadie bajara
 * hasta él (el `loading="lazy"` no alcanza: Chrome lo pide igual). Para
 * llegar está el botón «Cómo llegar», que abre Google Maps.
 */
export function MapaDiferido({ src, titulo, texto }: { src: string; titulo: string; texto: string }) {
  const [abierto, setAbierto] = useState(false);
  if (abierto) {
    return (
      <iframe
        title={titulo}
        src={src}
        referrerPolicy="no-referrer-when-downgrade"
        className="block h-[320px] w-full border-0"
      />
    );
  }
  return (
    <button
      type="button"
      onClick={() => setAbierto(true)}
      className="flex h-[320px] w-full flex-col items-center justify-center gap-3 bg-sitio-alt text-[16px] font-semibold text-foreground transition-colors hover:bg-muted"
    >
      <MapPin aria-hidden className="h-8 w-8 text-acento-texto" />
      {texto}
    </button>
  );
}
