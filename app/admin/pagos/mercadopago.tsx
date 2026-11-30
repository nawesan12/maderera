"use client";

import { useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { CreditCard, FlaskConical, Link2, Unlink } from "lucide-react";
import { fechaCorta } from "@/lib/formato";
import type { CuentaMercadoPago } from "@/lib/dal/admin/pagos";

/*
 * La cuenta de Mercado Pago con la que cobra la tienda (backend/internal/pagos
 * conexion.go). Conectar es un enlace y no una acción: termina en la pantalla
 * de Mercado Pago y vuelve por /api/v1/admin/mercadopago/vuelta. Solo el rol
 * admin conecta o desconecta: decide a qué cuenta va la plata.
 */
export function ConexionMercadoPago({
  cuenta,
  esAdmin,
}: {
  cuenta: CuentaMercadoPago;
  esAdmin: boolean;
}) {
  const [abierto, setAbierto] = useState(false);
  const [confirmar, setConfirmar] = useState(false);

  // Cobra con la clave del servidor (MP_ACCESS_TOKEN): no hay nada que tocar
  // desde acá.
  if (cuenta.origen === "entorno") return null;

  if (cuenta.origen === "ninguno") {
    if (!esAdmin || !cuenta.conectable) return null;
    return (
      <a
        href="/api/v1/admin/mercadopago/conectar"
        className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-medium"
      >
        <Link2 className="h-5 w-5" />
        Conectar Mercado Pago
      </a>
    );
  }

  return (
    <Dialog
      open={abierto}
      onOpenChange={(v) => {
        setAbierto(v);
        if (!v) setConfirmar(false);
      }}
    >
      <DialogTrigger className="tarjeta inline-flex h-11 items-center gap-2 px-3.5 text-base font-medium transition-colors hover:text-acento-texto">
        <CreditCard className="h-5 w-5" />
        Mercado Pago
        {cuenta.vencida && (
          <span className="estado-problema rounded-full bg-[var(--estado-fondo)] px-2 text-sm text-[var(--estado-tinta)]">
            vencida
          </span>
        )}
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Cuenta de Mercado Pago</DialogTitle>
        </DialogHeader>
        <div className="space-y-5">
          <div className="space-y-1">
            <p className="text-lg font-medium break-words">{cuenta.cuenta}</p>
            {cuenta.dePrueba && (
              <p className="inline-flex items-center gap-1.5 text-base text-brand-orange">
                <FlaskConical className="h-4 w-4" />
                De prueba
              </p>
            )}
          </div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-base">
            {cuenta.conectadaAt && (
              <>
                <dt className="text-muted-foreground">Conectada</dt>
                <dd>{fechaCorta.format(new Date(cuenta.conectadaAt))}</dd>
              </>
            )}
            {cuenta.vence && (
              <>
                <dt className="text-muted-foreground">
                  {cuenta.vencida ? "Venció" : "Se renueva antes del"}
                </dt>
                <dd>{fechaCorta.format(new Date(cuenta.vence))}</dd>
              </>
            )}
          </dl>

          {esAdmin && cuenta.vencida && cuenta.conectable && (
            <a
              href="/api/v1/admin/mercadopago/conectar"
              className="boton-accion inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-4 text-base font-medium"
            >
              <Link2 className="h-5 w-5" />
              Volver a conectar
            </a>
          )}

          {esAdmin &&
            (confirmar ? (
              <form
                method="post"
                action="/api/v1/admin/mercadopago/desconectar"
                className="space-y-3"
              >
                <p className="text-base">
                  La tienda deja de cobrar con Mercado Pago.
                </p>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => setConfirmar(false)}
                    className="tarjeta inline-flex h-11 flex-1 items-center justify-center px-4 text-base font-medium"
                  >
                    Cancelar
                  </button>
                  <button
                    type="submit"
                    className="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-destructive/10 px-4 text-destructive hover:bg-destructive/20 text-base font-medium"
                  >
                    <Unlink className="h-5 w-5" />
                    Desconectar
                  </button>
                </div>
              </form>
            ) : (
              <button
                type="button"
                onClick={() => setConfirmar(true)}
                className="inline-flex h-11 items-center gap-2 text-base font-medium text-muted-foreground hover:text-foreground"
              >
                <Unlink className="h-5 w-5" />
                Desconectar
              </button>
            ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}

/** El resultado de volver de Mercado Pago (?mp=…). */
export const RESULTADOS_MP: Record<string, { texto: string; problema: boolean }> = {
  conectado: { texto: "Mercado Pago conectado", problema: false },
  desconectado: { texto: "Mercado Pago desconectado", problema: false },
  cancelado: { texto: "Se canceló la conexión con Mercado Pago", problema: true },
  vencido: { texto: "La conexión tardó demasiado. Probá de nuevo.", problema: true },
  "sin-permiso": { texto: "Solo un administrador puede conectar Mercado Pago", problema: true },
  "sin-configurar": { texto: "Falta configurar la aplicación de Mercado Pago en el servidor", problema: true },
  "sin-renovacion": { texto: "Mercado Pago no dio permiso para renovar la conexión", problema: true },
  error: { texto: "Mercado Pago no respondió. Probá de nuevo.", problema: true },
};
