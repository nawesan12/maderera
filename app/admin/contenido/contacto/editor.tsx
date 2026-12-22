"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Clock, Loader2, MapPin, MessageCircle, Phone, type LucideIcon } from "lucide-react";
import { guardarContacto } from "./actions";

interface Sucursal {
  slug: string;
  nombre: string;
  direccion: string;
  telefono: string;
  /** Null en la que atiende el WhatsApp del sitio. */
  whatsapp: string | null;
  horario: string;
}

type Campo = "direccion" | "telefono" | "whatsapp" | "horario";

const CAMPOS: { campo: Campo; etiqueta: string; icono: LucideIcon; teclado?: "tel" }[] = [
  { campo: "telefono", etiqueta: "Teléfono", icono: Phone, teclado: "tel" },
  { campo: "whatsapp", etiqueta: "WhatsApp", icono: MessageCircle, teclado: "tel" },
  { campo: "horario", etiqueta: "Horario", icono: Clock },
  { campo: "direccion", etiqueta: "Dirección", icono: MapPin },
];

/**
 * Todo junto y un solo «Guardar»: se guarda solo lo que cambió, y el aviso
 * dice dónde ya se ve.
 */
export function EditorDeContacto({ whatsapp, sucursales }: { whatsapp: string; sucursales: Sucursal[] }) {
  const router = useRouter();
  const [wa, setWa] = useState(whatsapp);
  const [valores, setValores] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      sucursales.flatMap((s) =>
        CAMPOS.filter((c) => c.campo !== "whatsapp" || s.whatsapp !== null).map((c) => [
          `sucursal.${s.slug}.${c.campo}`,
          (s[c.campo] ?? "") as string,
        ]),
      ),
    ),
  );
  const [originales, setOriginales] = useState(valores);
  const [waOriginal, setWaOriginal] = useState(whatsapp);
  const [error, setError] = useState<{ texto: string; campo?: string } | null>(null);
  const [pendiente, empezar] = useTransition();

  const cambiados = Object.fromEntries(Object.entries(valores).filter(([k, v]) => v !== originales[k]));
  const cambioWa = wa !== waOriginal;
  const cuantos = Object.keys(cambiados).length + (cambioWa ? 1 : 0);

  function guardar() {
    setError(null);
    empezar(async () => {
      const r = await guardarContacto({ whatsapp: cambioWa ? wa : undefined, campos: cambiados });
      if (r.error) {
        setError({ texto: r.error, campo: r.campo });
        return;
      }
      setOriginales(valores);
      setWaOriginal(wa);
      toast.success("Guardado. Ya se ve en todo el sitio y lo dice el bot.");
      router.refresh();
    });
  }

  const caja = (invalido: boolean) =>
    `mt-1 h-12 w-full min-w-0 rounded-lg border bg-background px-3 text-[17px] ${invalido ? "border-destructive ring-3 ring-destructive/20" : ""}`;

  return (
    <div className="space-y-5">
      <section className="tarjeta space-y-3 p-5 sm:p-6">
        <h2 className="flex items-center gap-2 text-lg font-semibold">
          <MessageCircle className="h-5 w-5 text-acento-texto" aria-hidden />
          WhatsApp del sitio
        </h2>
        <label className="block max-w-sm">
          <span className="block text-base font-medium">Número</span>
          <input
            value={wa}
            onChange={(e) => setWa(e.target.value)}
            inputMode="tel"
            placeholder="223 590-3118"
            aria-invalid={error?.campo === "whatsapp" || undefined}
            className={caja(error?.campo === "whatsapp")}
          />
        </label>
        <p className="text-sm text-muted-foreground">Botón flotante · encabezado · {sucursales[0]?.nombre}</p>
      </section>

      {sucursales.map((s) => (
        <section key={s.slug} className="tarjeta space-y-4 p-5 sm:p-6">
          <h2 className="text-lg font-semibold">{s.nombre}</h2>
          <div className="grid gap-4 sm:grid-cols-2">
            {CAMPOS.filter((c) => c.campo !== "whatsapp" || s.whatsapp !== null).map((c) => {
              const clave = `sucursal.${s.slug}.${c.campo}`;
              return (
                <label key={clave} className={`block min-w-0 ${c.campo === "direccion" || c.campo === "horario" ? "sm:col-span-2" : ""}`}>
                  <span className="flex items-center gap-1.5 text-base font-medium">
                    <c.icono className="h-4 w-4 text-muted-foreground" aria-hidden />
                    {c.etiqueta}
                  </span>
                  {c.campo === "horario" ? (
                    // El horario no entraba en el ancho del teléfono («Sáb
                    // 8:00-12:0…»): en dos renglones se lee entero. Sigue
                    // siendo una sola línea (objeciones de la dueña, 21/12).
                    <textarea
                      value={valores[clave] ?? ""}
                      onChange={(e) => setValores((v) => ({ ...v, [clave]: e.target.value.replace(/\s*\n\s*/g, " ") }))}
                      rows={2}
                      aria-invalid={error?.campo === clave || undefined}
                      className={`${caja(error?.campo === clave).replace("h-12", "min-h-12")} resize-none py-2.5 leading-snug`}
                    />
                  ) : (
                    <input
                      value={valores[clave] ?? ""}
                      onChange={(e) => setValores((v) => ({ ...v, [clave]: e.target.value }))}
                      inputMode={c.teclado}
                      aria-invalid={error?.campo === clave || undefined}
                      className={caja(error?.campo === clave)}
                    />
                  )}
                </label>
              );
            })}
          </div>
        </section>
      ))}

      {error && (
        <p role="alert" className="rounded-lg bg-destructive/10 px-3 py-2.5 text-base text-destructive">
          {error.texto}
        </p>
      )}

      {/* Pegado abajo mientras haya algo sin guardar: en el teléfono el
          formulario es largo y el botón no puede quedar fuera de la vista. */}
      <div
        className={`sticky bottom-0 z-30 -mx-4 border-t border-linea bg-background/95 px-4 py-3 backdrop-blur sm:mx-0 sm:rounded-xl sm:border ${
          cuantos > 0 ? "" : "hidden"
        }`}
      >
        <div className="mx-auto flex max-w-3xl items-center justify-between gap-3">
          <span className="text-base text-muted-foreground">
            {cuantos} {cuantos === 1 ? "cambio" : "cambios"}
          </span>
          <button
            type="button"
            onClick={guardar}
            disabled={pendiente || cuantos === 0}
            className="inline-flex h-12 items-center gap-2 rounded-lg bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
          >
            {pendiente && <Loader2 className="h-5 w-5 animate-spin" />}
            Guardar
          </button>
        </div>
      </div>
    </div>
  );
}
