"use client";

import { useEffect, useRef, useState } from "react";
import type { ADistancia, Autorizacion } from "@/components/autorizacion/campo-pin";
import { estadoDeAutorizacionADistancia, pedirAutorizacionADistancia } from "./actions";

/** Lo que se puede pedir a distancia: lo de la venta y anularla (casos del mostrador, 5, 9 y 10). */
export const MOTIVOS_A_DISTANCIA = ["precio", "credito", "costo", "anular"] as const;
type MotivoADistancia = (typeof MOTIVOS_A_DISTANCIA)[number];

function esADistancia(m: Autorizacion["motivo"]): m is MotivoADistancia {
  return (MOTIVOS_A_DISTANCIA as readonly string[]).includes(m);
}

/**
 * La autorización pedida al celular de un admin, para el campo del PIN.
 *
 * Pide con lo que Go pidió (motivo, cifra, la clave de la operación), pregunta
 * cada dos segundos y, autorizada, llama a `onFicha` con la ficha que devolvió
 * Go: quien usa esto reenvía la operación con ella. Rechazada o vencida, lo
 * dice y deja pedir de nuevo. `cancelar` lo olvida (la venta cambió, o se
 * cerró el campo).
 */
export function useADistancia({
  pidePin,
  clave,
  branchId,
  detalle,
  enLinea,
  onFicha,
  onError,
}: {
  pidePin: Autorizacion | null;
  clave: string;
  branchId: string;
  detalle: () => string;
  enLinea: boolean;
  onFicha: (ficha: string) => void;
  onError: (texto: string) => void;
}): { aDistancia: ADistancia | undefined; activo: boolean; cancelar: () => void } {
  const [pedido, setPedido] = useState<{ id: string | null; estado: "esperando" | "rechazada" | "vencida" } | null>(null);

  // Lo último de quien llama: el intervalo de cuando se pidió vería una
  // operación vieja.
  const alAutorizar = useRef(onFicha);
  useEffect(() => {
    alAutorizar.current = onFicha;
  });

  useEffect(() => {
    if (!pedido?.id || pedido.estado !== "esperando") return;
    const id = pedido.id;
    let vivo = true;
    const t = window.setInterval(async () => {
      const r = await estadoDeAutorizacionADistancia(id).catch(() => null);
      if (!vivo || !r || r.error) return;
      if (r.estado === "autorizada" && r.ficha) {
        vivo = false;
        window.clearInterval(t);
        setPedido(null);
        alAutorizar.current(r.ficha);
      } else if (r.estado === "rechazada" || r.estado === "vencida") {
        vivo = false;
        window.clearInterval(t);
        setPedido({ id: null, estado: r.estado });
      }
    }, 2000);
    return () => {
      vivo = false;
      window.clearInterval(t);
    };
  }, [pedido]);

  async function pedir() {
    if (!pidePin || !esADistancia(pidePin.motivo)) return;
    setPedido({ id: null, estado: "esperando" });
    const r = await pedirAutorizacionADistancia({
      motivo: pidePin.motivo,
      monto: pidePin.monto,
      ...(pidePin.credito ? { credito: pidePin.credito } : {}),
      clave,
      branchId,
      detalle: detalle(),
    }).catch((): { id?: string; error?: string } => ({ error: "No se pudo pedir: probá de nuevo o usá el PIN." }));
    if (!r.id) {
      setPedido(null);
      onError(r.error ?? "No se pudo pedir.");
      return;
    }
    setPedido({ id: r.id, estado: "esperando" });
  }

  return {
    aDistancia:
      pidePin && esADistancia(pidePin.motivo) && enLinea
        ? { estado: pedido?.estado ?? "nada", onPedir: () => void pedir() }
        : undefined,
    activo: pedido !== null,
    cancelar: () => setPedido(null),
  };
}
