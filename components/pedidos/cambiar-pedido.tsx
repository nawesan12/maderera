"use client";

import { useActionState, useState } from "react";
import { AlertCircle, Check, Clock, MapPin, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { pedirCambio, type EstadoCambio } from "@/app/(public)/pedido/cambios-actions";
import type { CAMBIOS, TextosDe } from "@/lib/sitio/editables/compra";
import { rellenar } from "@/lib/sitio/editables/rellenar";

export interface SolicitudVista {
  id: string;
  tipo: "direccion" | "cancelar";
  direccion: string | null;
  estado: "pendiente" | "hecha" | "descartada";
}

/**
 * «Cambiar la dirección» y «Cancelar el pedido» desde el seguimiento,
 * mientras el pedido no salió (casos, 30). No cambia el pedido: le avisa al
 * local, que lo resuelve desde la ficha. Lo ya pedido se ve con su estado.
 */
export function CambiarPedido({
  numero,
  token,
  envio,
  pagado,
  sePuede,
  solicitudes,
  textos: tx,
}: {
  numero: string;
  token?: string;
  envio: boolean;
  pagado: boolean;
  sePuede: boolean;
  solicitudes: SolicitudVista[];
  textos: TextosDe<typeof CAMBIOS>;
}) {
  const [abierto, setAbierto] = useState<"direccion" | "cancelar" | null>(null);
  const [estado, accion, enviando] = useActionState<EstadoCambio, FormData>(pedirCambio, {});
  // Lo último de cada tipo: la abierta, o la resuelta más reciente.
  // Con el pedido ya en camino o entregado, lo pendiente quedó viejo: se
  // muestra solo lo que el local contestó.
  const ultimas = (["cancelar", "direccion"] as const)
    .map((t) => solicitudes.find((s) => s.tipo === t))
    .filter((s): s is SolicitudVista => Boolean(s) && (sePuede || s!.estado !== "pendiente"));
  const abiertas = new Set(ultimas.filter((s) => s.estado === "pendiente").map((s) => s.tipo));
  const puedeDireccion = sePuede && envio && !abiertas.has("direccion") && !abiertas.has("cancelar");
  const puedeCancelar = sePuede && !abiertas.has("cancelar");

  if (ultimas.length === 0 && !puedeDireccion && !puedeCancelar) return null;

  return (
    <section className="mt-4 rounded-xl bg-card p-5 shadow-sm" aria-labelledby="cambios-titulo">
      <h2 id="cambios-titulo" className="text-lg font-semibold">
        {tx.titulo}
      </h2>

      {ultimas.length > 0 && (
        <ul className="mt-3 space-y-2">
          {ultimas.map((s) => (
            <li key={s.id} className="flex items-start gap-3 rounded-lg bg-hundida p-3.5 text-[15px]">
              {s.estado === "pendiente" ? (
                <Clock className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" aria-hidden />
              ) : s.estado === "hecha" ? (
                <Check className="mt-0.5 h-5 w-5 shrink-0 text-brand-green" aria-hidden />
              ) : (
                <XCircle className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
              )}
              <span>
                <span className="block font-medium">
                  {s.tipo === "cancelar"
                    ? tx.pedisteCancelar
                    : rellenar(tx.pedisteDireccion, { direccion: `«${s.direccion ?? ""}»` })}
                </span>
                <span className="text-muted-foreground">
                  {s.estado === "pendiente" ? tx.esperando : s.estado === "hecha" ? tx.hecha : tx.descartada}
                </span>
              </span>
            </li>
          ))}
        </ul>
      )}

      {estado.ok ? (
        <p role="status" className="mt-3 flex items-start gap-2 rounded-lg bg-brand-green/10 p-3.5 text-[15px]">
          <Check className="mt-0.5 h-5 w-5 shrink-0 text-brand-green" aria-hidden />
          {estado.ok}
        </p>
      ) : abierto ? (
        <form action={accion} className="mt-4 space-y-4">
          <input type="hidden" name="numero" value={numero} />
          {token && <input type="hidden" name="token" value={token} />}
          <input type="hidden" name="tipo" value={abierto} />
          {abierto === "direccion" && (
            <div>
              <Label htmlFor="cambio-direccion" className="text-[15px]">
                {tx.direccionCampo}
              </Label>
              <Input
                id="cambio-direccion"
                name="direccion"
                required
                minLength={6}
                maxLength={200}
                autoComplete="street-address"
                className="mt-1.5 h-12 text-base"
              />
            </div>
          )}
          <div>
            <Label htmlFor="cambio-motivo" className="text-[15px]">
              {tx.motivoCampo}
            </Label>
            <Textarea id="cambio-motivo" name="motivo" maxLength={300} rows={2} className="mt-1.5 text-base" />
          </div>
          {abierto === "cancelar" && pagado && <p className="text-[15px] text-muted-foreground">{tx.pagado}</p>}
          {estado.error && (
            <p role="alert" className="flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-[15px] text-destructive">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              {estado.error}
            </p>
          )}
          <div className="flex flex-wrap gap-3">
            <Button
              type="submit"
              disabled={enviando}
              className={`h-12 flex-1 px-5 text-base text-white ${abierto === "cancelar" ? "bg-destructive hover:bg-destructive/90" : "bg-accion hover:bg-brand-orange-dark"}`}
            >
              {abierto === "cancelar" ? tx.pedirCancelar : tx.pedirDireccion}
            </Button>
            <Button type="button" variant="outline" onClick={() => setAbierto(null)} className="h-12 px-5 text-base">
              {tx.volver}
            </Button>
          </div>
        </form>
      ) : (
        (puedeDireccion || puedeCancelar) && (
          <div className="mt-4 flex flex-wrap gap-3">
            {puedeDireccion && (
              <Button type="button" variant="outline" onClick={() => setAbierto("direccion")} className="h-12 flex-1 px-5 text-base">
                <MapPin className="mr-2 h-4 w-4" aria-hidden />
                {tx.direccion}
              </Button>
            )}
            {puedeCancelar && (
              <Button type="button" variant="outline" onClick={() => setAbierto("cancelar")} className="h-12 flex-1 px-5 text-base">
                <XCircle className="mr-2 h-4 w-4" aria-hidden />
                {tx.cancelar}
              </Button>
            )}
          </div>
        )
      )}
    </section>
  );
}
