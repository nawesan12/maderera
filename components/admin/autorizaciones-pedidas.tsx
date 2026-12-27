"use client";

import { useEffect, useState, useTransition } from "react";
import { Check, Loader2, Smartphone, X } from "lucide-react";
import {
  autorizacionesPedidas,
  resolverAutorizacion,
  type AutorizacionPedida,
} from "@/app/admin/autorizaciones-actions";

function hace(iso: string): string {
  const min = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 60000));
  return min < 1 ? "recién" : `hace ${min} min`;
}

/**
 * Lo que el mostrador pide autorizar a distancia (casos del mostrador, 9 y
 * 10), arriba de todo en el inicio de la dueña: hay un cliente esperando
 * enfrente. Cada pedido dice quién, dónde, la cifra y el detalle de la
 * venta, con «Autorizar» y «No» grandes para el pulgar. Se pregunta cada
 * cuatro segundos mientras la pantalla está abierta; sin pedidos no ocupa
 * lugar.
 */
export function AutorizacionesPedidas() {
  const [pedidas, setPedidas] = useState<AutorizacionPedida[]>([]);
  const [aviso, setAviso] = useState<string | null>(null);
  const [resolviendo, setResolviendo] = useState<string | null>(null);
  const [, empezar] = useTransition();

  useEffect(() => {
    let vivo = true;
    const leer = () =>
      autorizacionesPedidas()
        .then((l) => vivo && setPedidas(l))
        .catch(() => {});
    void leer();
    const t = window.setInterval(() => {
      if (document.visibilityState === "visible") void leer();
    }, 4000);
    const alVolver = () => document.visibilityState === "visible" && void leer();
    document.addEventListener("visibilitychange", alVolver);
    return () => {
      vivo = false;
      window.clearInterval(t);
      document.removeEventListener("visibilitychange", alVolver);
    };
  }, []);

  function resolver(id: string, autorizar: boolean) {
    const pedida = pedidas.find((p) => p.id === id);
    setResolviendo(id);
    empezar(async () => {
      const r = await resolverAutorizacion(id, autorizar);
      setResolviendo(null);
      // Qué se autorizó y a quién, no solo «Autorizado.»: con dos pedidos
      // seguidos no se sabía cuál era (la tarde de la dueña). Se va solo.
      setAviso(
        r.error ??
          (pedida ? `${autorizar ? "Autorizado" : "No autorizado"}: ${pedida.queSeAutoriza} · ${pedida.quien}` : (r.ok ?? null)),
      );
      setPedidas((l) => l.filter((p) => p.id !== id));
      if (!r.error) window.setTimeout(() => setAviso(null), 8000);
    });
  }

  if (pedidas.length === 0 && !aviso) return null;

  return (
    <section aria-label="Autorizaciones pedidas" className="space-y-3">
      {aviso && (
        <p role="status" className="text-base font-medium text-texto-2">
          {aviso}
        </p>
      )}
      {pedidas.map((p) => (
        <article key={p.id} className="tarjeta-atencion rounded-2xl p-4 sm:p-5">
          <p className="flex items-center gap-2 text-sm font-semibold uppercase tracking-wide text-muted-foreground">
            <Smartphone className="h-4 w-4" aria-hidden="true" />
            Pide autorización
          </p>
          <p className="mt-1.5 text-xl font-bold leading-snug">{p.queSeAutoriza}</p>
          <p className="mt-1 text-base text-texto-2">
            {p.quien}
            {p.sucursal && ` · ${p.sucursal}`} · {hace(p.pedidaAt)}
          </p>
          {p.detalle && <p className="mt-0.5 text-base text-texto-2 [overflow-wrap:anywhere]">{p.detalle}</p>}
          <div className="mt-4 grid grid-cols-2 gap-2.5">
            <button
              type="button"
              disabled={resolviendo !== null}
              onClick={() => resolver(p.id, false)}
              className="inline-flex h-12 items-center justify-center gap-2 rounded-xl border border-linea bg-card text-base font-semibold transition-colors hover:bg-hundida disabled:opacity-50"
            >
              <X className="h-5 w-5" aria-hidden="true" />
              No
            </button>
            <button
              type="button"
              disabled={resolviendo !== null}
              onClick={() => resolver(p.id, true)}
              className="boton-accion inline-flex h-12 items-center justify-center gap-2 rounded-xl text-base font-semibold disabled:opacity-50"
            >
              {resolviendo === p.id ? (
                <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
              ) : (
                <Check className="h-5 w-5" aria-hidden="true" />
              )}
              Autorizar
            </button>
          </div>
        </article>
      ))}
    </section>
  );
}
