"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Ban, Check, Loader2 } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { CampoPin, type Autorizacion } from "@/components/autorizacion/campo-pin";
import { formatearImporte, plural } from "@/lib/formato";
import {
  anularVentaDesdeElPedido,
  preverAnulacion,
  type Prevista,
  type ResultadoAnulacion,
} from "./anular-actions";

import { boton } from "@/components/ui/boton";
/**
 * «Anular» en la ficha de una venta del mostrador (casos de la dueña, 13).
 *
 * Antes de confirmar dice qué va a pasar, con los números de Go
 * (`PreverAnulacion`): lo que vuelve al stock, la plata que sale de la caja
 * abierta, la deuda que se cancela, lo que hay que devolver por el posnet o
 * el banco, los cheques y la nota de crédito. Pide el motivo, que queda en
 * el historial del pedido y en la bitácora.
 */
export function AnularVenta({ id, numero }: { id: string; numero: string }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [prevista, setPrevista] = useState<Prevista | null>(null);
  const [motivo, setMotivo] = useState("");
  const [volvio, setVolvio] = useState(true);
  const [conNota, setConNota] = useState(true);
  const [pin, setPin] = useState<Autorizacion | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [hecho, setHecho] = useState<ResultadoAnulacion | null>(null);
  const [trabajando, empezar] = useTransition();

  function abrir() {
    setAbierto(true);
    setHecho(null);
    setError(null);
    setPin(null);
    empezar(async () => {
      const p = await preverAnulacion(id);
      if ("error" in p) setError(p.error);
      else setPrevista(p);
    });
  }

  function anular(clave?: string) {
    if (!motivo.trim()) return;
    setError(null);
    empezar(async () => {
      const r = await anularVentaDesdeElPedido(id, motivo.trim(), volvio, conNota, clave);
      if (r.autorizacion) {
        setPin(r.autorizacion);
        return;
      }
      setPin(null);
      if (r.error) {
        setError(r.error);
        return;
      }
      setHecho(r);
      router.refresh();
    });
  }

  const p = prevista;
  const consecuencias: string[] = p
    ? [
        p.renglones > 0 &&
          (volvio
            ? `Vuelve al stock ${plural(p.renglones, "producto")}.`
            : "El stock no vuelve: se la llevó."),
        p.efectivo > 0 && `Salen ${formatearImporte(p.efectivo)} de la caja abierta de ${p.sucursal}.`,
        p.cuenta > 0 && `Se cancelan ${formatearImporte(p.cuenta)} de su cuenta corriente.`,
        p.porAfuera > 0 && `Hay que devolverle ${formatearImporte(p.porAfuera)} por el posnet o el banco.`,
        p.cheques.length > 0 &&
          `${p.cheques.length === 1 ? "Vuelve el cheque" : "Vuelven los cheques"} N° ${p.cheques.join(", ")}.`,
        p.cortes > 0 && `Se cancela${p.cortes === 1 ? "" : "n"} ${plural(p.cortes, "corte")} del taller.`,
        // El pedido aparte que cobra un corte: el corte sigue y lo suyo
        // vuelve a quedar sin cobrar (recorrido del 29/12: el diálogo
        // decía «Qué va a pasar» y nada abajo).
        p.cobraCortes.length > 0 &&
          `Lo del corte ${p.cobraCortes.join(", ")} queda otra vez sin cobrar; el corte sigue en el taller.`,
      ].filter((x): x is string => Boolean(x))
    : [];
  // Una venta que no movió stock ni plata (sin cobrar, solo servicios):
  // también se dice, para que el título no quede solo.
  if (p && consecuencias.length === 0 && !p.factura) consecuencias.push("No vuelve nada al stock ni sale plata: la venta queda anulada.");

  return (
    <>
      <button
        type="button"
        onClick={abrir}
        className={boton({ tono: "secundario" }, "max-sm:h-11")}
      >
        <Ban className="h-5 w-5" aria-hidden="true" />
        Anular venta
      </button>
      <Dialog open={abierto} onOpenChange={(v) => !trabajando && setAbierto(v)}>
        <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-lg" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle className="text-xl font-bold tracking-tight">
              {hecho ? "Venta anulada" : "¿Anular"} <span className="tabular whitespace-nowrap">{numero}</span>
              {p && !hecho && <span className="tabular whitespace-nowrap"> · {formatearImporte(p.total)}</span>}
              {!hecho && "?"}
            </DialogTitle>
          </DialogHeader>

          {hecho ? (
            <div className="space-y-4">
              <p className="flex items-start gap-2 text-base">
                <Check className="mt-0.5 h-5 w-5 shrink-0 text-saldo-favor" aria-hidden="true" />
                {hecho.ok}
              </p>
              {(hecho.porAfuera ?? 0) > 0 && (
                <p className="estado-problema rounded-lg bg-[var(--estado-fondo)] p-3 text-base font-semibold text-[var(--estado-tinta)]">
                  Devolvele {formatearImporte(hecho.porAfuera ?? 0)} por el posnet o el banco.
                </p>
              )}
              {hecho.nota && "id" in hecho.nota && (
                <Link
                  href={`/admin/facturacion/${hecho.nota.id}`}
                  className="boton-accion inline-flex h-12 w-full items-center justify-center rounded-xl text-base font-semibold"
                >
                  Ver la nota de crédito
                </Link>
              )}
              {hecho.nota && "pendiente" in hecho.nota && (
                <>
                  <p className="estado-problema text-base font-semibold">{hecho.nota.pendiente}</p>
                  <Link
                    href={`/admin/facturacion/${hecho.nota.facturaId}`}
                    className="boton-accion inline-flex h-12 w-full items-center justify-center rounded-xl text-base font-semibold"
                  >
                    Ir a la factura
                  </Link>
                </>
              )}
              <button
                type="button"
                onClick={() => setAbierto(false)}
                className="h-12 w-full rounded-xl border text-base font-medium hover:bg-hundida"
              >
                Cerrar
              </button>
            </div>
          ) : !p ? (
            <p className="flex items-center gap-2 py-4 text-base text-texto-2">
              {trabajando ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" /> : null}
              {error ?? "Calculando qué pasa si se anula…"}
            </p>
          ) : p.noSePuede ? (
            <p className="estado-problema rounded-lg bg-[var(--estado-fondo)] p-3 text-base text-[var(--estado-tinta)]">
              {p.noSePuede}
            </p>
          ) : (
            <div className="space-y-4">
              <section aria-label="Qué va a pasar">
                <p className="mb-1.5 text-sm font-semibold uppercase tracking-wide text-muted-foreground">Qué va a pasar</p>
                <ul className="space-y-1.5 text-base [font-variant-numeric:tabular-nums]">
                  {consecuencias.map((c) => (
                    <li key={c} className="flex gap-2">
                      <span aria-hidden="true" className="text-texto-3">·</span>
                      {c}
                    </li>
                  ))}
                  {p.factura && !p.facturaSinCae && (
                    <li>
                      <label className="flex min-h-11 cursor-pointer items-center gap-3">
                        <input
                          type="checkbox"
                          checked={conNota}
                          onChange={(e) => setConNota(e.target.checked)}
                          className="h-5 w-5 accent-[var(--accion)]"
                        />
                        Hacer la nota de crédito de la {p.factura}
                      </label>
                    </li>
                  )}
                  {p.factura && p.facturaSinCae && (
                    <li className="flex gap-2">
                      <span aria-hidden="true" className="text-texto-3">·</span>
                      Se da de baja la {p.factura}: no tiene CAE.
                    </li>
                  )}
                </ul>
              </section>

              <label className="block">
                <span className="text-base font-medium">Por qué</span>
                <input
                  autoFocus
                  value={motivo}
                  onChange={(e) => setMotivo(e.target.value)}
                  placeholder="Se cargó la medida equivocada"
                  className="mt-1.5 h-12 w-full rounded-lg border border-linea bg-background px-3 text-base"
                />
              </label>

              {p.renglones > 0 && (
                <div>
                  {/* Sin el rótulo, «Se la llevó» no decía qué: ¿la plata, la
                      mercadería, el cliente? (objeciones de la dueña, 21/12). */}
                  <p id="anular-mercaderia" className="mb-1.5 text-base font-medium">¿Y la mercadería?</p>
                  <div role="radiogroup" aria-labelledby="anular-mercaderia" className="grid grid-cols-2 gap-2">
                    {[
                      { valor: true, texto: "Volvió" },
                      { valor: false, texto: "Se la llevó" },
                    ].map((o) => (
                      <button
                        key={o.texto}
                        type="button"
                        role="radio"
                        aria-checked={volvio === o.valor}
                        onClick={() => {
                          setVolvio(o.valor);
                          setPin(null);
                        }}
                        className={`h-12 rounded-xl border text-base font-semibold transition-colors ${
                          volvio === o.valor ? "border-accion bg-accion text-white" : "border-linea hover:bg-hundida"
                        }`}
                      >
                        {o.texto}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {error && <p role="alert" className="estado-problema text-base font-semibold">{error}</p>}

              {pin ? (
                <CampoPin autorizacion={pin} enviando={trabajando} onEnviar={(c) => anular(c)} onCancelar={() => setPin(null)} />
              ) : (
                <div className="grid grid-cols-2 gap-2 pt-1">
                  <button
                    type="button"
                    onClick={() => setAbierto(false)}
                    className="h-12 rounded-xl border text-base font-medium hover:bg-hundida"
                  >
                    Volver
                  </button>
                  <button
                    type="button"
                    disabled={trabajando || !motivo.trim()}
                    onClick={() => anular()}
                    className="inline-flex h-12 items-center justify-center gap-2 rounded-xl bg-destructive text-base font-bold text-white disabled:opacity-40"
                  >
                    {trabajando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
                    Anular la venta
                  </button>
                </div>
              )}
            </div>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
