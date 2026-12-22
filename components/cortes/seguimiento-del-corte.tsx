"use client";

import { useActionState, useState, useTransition } from "react";
import { AlertCircle, Check, Download } from "lucide-react";
import { Pasos } from "@/components/admin/pasos";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { aceptarCorte, cotizarCorte, type EstadoSeguimiento } from "@/app/(public)/corte/c/[token]/actions";
import { formatearPrecio } from "@/lib/formato";
import type { SEGUIMIENTO_CORTE, TextosDe } from "@/lib/sitio/editables/catalogo";
import { rellenar } from "@/lib/sitio/editables/rellenar";

export interface SeguimientoVista {
  etapa: "recibido" | "cotizado" | "aceptado" | "taller" | "listo" | "retirado" | "cancelado";
  cotizacion: number | null;
  retiraEl: string | null;
}

/**
 * En qué está un corte pedido desde el sitio, arriba del enlace que viajó por
 * WhatsApp (casos, 29): recibido, cotizado, en el taller, listo. Con precio
 * y sin aceptar, el cliente lo acepta acá; quien atiende, con sesión del
 * panel, le pone el precio.
 */
export function SeguimientoDelCorte({
  token,
  seguimiento: s,
  staff,
  avisarle,
  textos: tx,
}: {
  token: string;
  seguimiento: SeguimientoVista;
  staff: boolean;
  /** El wa.me al cliente, si se sabe su teléfono (solo para quien atiende). */
  avisarle: string | null;
  textos: TextosDe<typeof SEGUIMIENTO_CORTE>;
}) {
  const [aceptado, setAceptado] = useState<EstadoSeguimiento>({});
  const [aceptando, empezar] = useTransition();
  const [cotizado, cotizar, cotizando] = useActionState(cotizarCorte, {});

  const etapas = [
    { clave: "recibido", titulo: tx.recibido },
    { clave: "cotizado", titulo: tx.cotizado },
    { clave: "taller", titulo: tx.taller },
    { clave: "listo", titulo: tx.listo },
  ];
  const actual = s.etapa === "aceptado" ? "cotizado" : s.etapa === "retirado" ? "listo" : s.etapa;
  const dia = s.retiraEl
    ? new Intl.DateTimeFormat("es-AR", { weekday: "long", day: "numeric", month: "numeric", timeZone: "UTC" }).format(
        new Date(`${s.retiraEl}T12:00:00Z`),
      )
    : null;
  const pdf = `/api/v1/cortes/consulta/${encodeURIComponent(token)}/pdf`;
  const sinAceptar = s.etapa === "cotizado" && !aceptado.ok;

  return (
    <section className="space-y-4 rounded-xl superficie p-5" aria-label="En qué está tu corte">
      <Pasos etapas={etapas} actual={actual} cancelado={s.etapa === "cancelado"} />

      {s.etapa === "recibido" && <p className="text-base">{tx.recibidoTexto}</p>}

      {(s.etapa === "cotizado" || s.etapa === "aceptado") && s.cotizacion !== null && (
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-base text-texto-2">{tx.cotizadoTitulo}</p>
            <p className="tabular text-[32px] font-bold leading-tight">{formatearPrecio(s.cotizacion)}</p>
          </div>
          <a
            href={pdf}
            className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea bg-card px-4 text-[15px] font-medium"
          >
            <Download className="h-4 w-4" aria-hidden />
            {tx.pdf}
          </a>
        </div>
      )}

      {sinAceptar && !staff && (
        <Button
          type="button"
          disabled={aceptando}
          onClick={() => empezar(async () => setAceptado(await aceptarCorte(token)))}
          className="h-12 w-full bg-accion text-base font-semibold text-white hover:bg-accion-hover sm:w-auto sm:px-6"
        >
          {tx.aceptar}
        </Button>
      )}

      {(s.etapa === "aceptado" || aceptado.ok) && (
        <p role="status" className="flex items-start gap-2 text-base">
          <Check className="mt-0.5 h-5 w-5 shrink-0 text-brand-green" aria-hidden />
          {aceptado.ok ?? tx.aceptado}
        </p>
      )}
      {aceptado.error && (
        <p role="alert" className="flex items-start gap-2 text-base text-destructive">
          <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" aria-hidden />
          {aceptado.error}
        </p>
      )}

      {s.etapa === "taller" && <p className="text-base">{dia ? rellenar(tx.tallerTexto, { dia }) : tx.tallerSinDia}</p>}
      {s.etapa === "listo" && <p className="text-base font-semibold">{tx.listoTexto}</p>}
      {s.etapa === "retirado" && <p className="text-base">{tx.retirado}</p>}

      {/* Quien atiende: el precio, y avisarle al cliente con el enlace. */}
      {staff && (s.etapa === "recibido" || s.etapa === "cotizado") && (
        <form action={cotizar} className="flex flex-wrap items-end gap-3 border-t border-linea pt-4">
          <input type="hidden" name="token" value={token} />
          <div className="min-w-[10rem] flex-1 sm:max-w-xs">
            <Label htmlFor="cotizar-total" className="text-[15px]">
              Precio (vacío: el del presupuesto)
            </Label>
            <Input id="cotizar-total" name="total" inputMode="decimal" className="mt-1.5 h-11 text-base" />
          </div>
          <Button type="submit" disabled={cotizando} className="h-11 px-4 text-[15px]">
            {s.etapa === "cotizado" ? "Cambiar el precio" : "Poner el precio"}
          </Button>
          {cotizado.error && <p role="alert" className="w-full text-[15px] text-destructive">{cotizado.error}</p>}
          {cotizado.ok && <p className="w-full text-[15px]">{cotizado.ok}</p>}
        </form>
      )}
      {staff && avisarle && s.etapa !== "recibido" && (
        <a
          href={avisarle}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-11 items-center rounded-lg bg-whatsapp-boton px-4 text-[15px] font-semibold text-white"
        >
          Avisarle por WhatsApp
        </a>
      )}
    </section>
  );
}
