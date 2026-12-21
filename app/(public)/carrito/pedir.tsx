"use client";

import { useActionState, useState } from "react";
import { AlertCircle, Check, Clock, Loader2, Send } from "lucide-react";
import { pedirPresupuesto, type EstadoPresupuesto } from "./actions";
import { MOTIVOS_DE_COTIZACION } from "./motivos";
import { CampoFecha } from "@/components/ui/campo-fecha";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { PEDIR_PRESUPUESTO } from "@/lib/sitio/editables/carrito";

const inicial: EstadoPresupuesto = {};

export interface SucursalElegible {
  id: string;
  nombre: string;
}

/**
 * Pedir el presupuesto armado.
 *
 * Antes el único camino era un link de WhatsApp con el detalle en el texto: si
 * nadie lo copiaba a algún lado, el pedido se perdía en el chat. Esto lo deja
 * registrado con número, y el de WhatsApp sigue estando para quien lo prefiera.
 *
 * El formulario está plegado hasta que se lo pide: en la pantalla del carrito lo
 * que manda es el botón de comprar, y cinco campos abiertos compiten con él.
 */
export function PedirPresupuesto({
  textos: tx,
  sucursales,
  nombre,
  email,
  telefono,
  esProfesional,
}: {
  /** Textos y fotos del sitio › Carrito › Pedir presupuesto por escrito. */
  textos: TextosDe<typeof PEDIR_PRESUPUESTO>;
  sucursales: SucursalElegible[];
  nombre?: string | null;
  email?: string | null;
  telefono?: string | null;
  esProfesional: boolean;
}) {
  const [estado, accion, enviando] = useActionState(pedirPresupuesto, inicial);
  const [abierto, setAbierto] = useState(false);

  if (estado.ok) {
    return (
      <div className="rounded-xl border border-brand-green/30 bg-brand-green/5 p-5">
        <p className="flex items-start gap-2 text-sm">
          <Check className="mt-0.5 h-5 w-5 shrink-0 text-brand-green" />
          {estado.ok}
        </p>
      </div>
    );
  }

  if (!abierto) {
    return (
      <button
        type="button"
        onClick={() => setAbierto(true)}
        className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg border text-base font-medium transition-colors hover:bg-muted"
      >
        <Send className="h-4 w-4" />
        {tx.abrir}
      </button>
    );
  }

  return (
    // Abierto, el WhatsApp flotante se va en el teléfono: montaba la esquina
    // de la tarjeta (M4-071; regla `data-sin-flotante-en-celular`).
    <form action={accion} data-sin-flotante-en-celular className="space-y-3 rounded-xl border p-4">
      <div>
        <p className="font-medium">{tx.titulo}</p>
        {!esProfesional && (
          <p className="text-sm text-muted-foreground">
            {tx.demora}
          </p>
        )}
        <p className="mt-1 text-sm text-muted-foreground">
          {tx.obligatorios}
        </p>
      </div>

      {esProfesional && (
        <p className="flex items-center gap-2 rounded-lg bg-naranja-claro px-3 py-2 text-sm text-acento-sobre-claro">
          <Clock className="h-4 w-4 shrink-0" />
          {tx.express}
        </p>
      )}

      <Campo
        nombre="nombre"
        etiqueta={tx.nombre}
        defecto={nombre}
        autoComplete="name"
        requerido
      />
      <Campo
        nombre="email"
        etiqueta={tx.correo}
        tipo="email"
        defecto={email}
        autoComplete="email"
        requerido
      />
      <Campo
        nombre="telefono"
        etiqueta={tx.telefono}
        defecto={telefono}
        autoComplete="tel"
        requerido
      />

      {sucursales.length > 0 && (
        <div>
          <label htmlFor="sucursalId" className="block text-sm font-medium">
            {tx.sucursal}
          </label>
          <select
            id="sucursalId"
            name="sucursalId"
            className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
          >
            <option value="">{tx.cualquiera}</option>
            {sucursales.map((s) => (
              <option key={s.id} value={s.id}>
                {s.nombre}
              </option>
            ))}
          </select>
        </div>
      )}

      <fieldset>
        <legend className="block text-sm font-medium">
          {tx.motivos}
        </legend>
        <div className="mt-2 grid gap-1.5 sm:grid-cols-2">
          {MOTIVOS_DE_COTIZACION.map((motivo) => (
            <label
              key={motivo.valor}
              className="flex items-start gap-2 text-sm leading-snug"
            >
              <input
                type="checkbox"
                name="motivos"
                value={motivo.valor}
                className="mt-0.5 h-4 w-4 accent-brand-orange"
              />
              {tx[motivo.texto]}
            </label>
          ))}
        </div>
      </fieldset>

      <div>
        <label htmlFor="necesitaPara" className="block text-sm font-medium">
          {tx.cuando}
        </label>
        <CampoFecha
          id="necesitaPara"
          name="necesitaPara"
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        />
      </div>

      <div>
        <label htmlFor="notas" className="block text-sm font-medium">
          {tx.notas}
        </label>
        <textarea
          id="notas"
          name="notas"
          rows={2}
          placeholder={tx.notasEjemplo}
          className="mt-1 w-full rounded-lg border bg-background px-3 py-2 text-base"
        />
      </div>

      {estado.error && (
        <p className="flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          {estado.error}
        </p>
      )}

      <div className="flex gap-2">
        <button
          type="submit"
          disabled={enviando}
          className="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-accion text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {enviando ? (
            <>
              <Loader2 className="h-4 w-4 animate-spin" />
              {tx.enviando}
            </>
          ) : (
            tx.enviar
          )}
        </button>
        <button
          type="button"
          onClick={() => setAbierto(false)}
          className="inline-flex h-11 items-center rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
        >
          {tx.cancelar}
        </button>
      </div>
    </form>
  );
}

function Campo({
  nombre,
  etiqueta,
  tipo = "text",
  defecto,
  autoComplete,
  requerido = false,
}: {
  nombre: string;
  etiqueta: string;
  tipo?: string;
  defecto?: string | null;
  autoComplete?: string;
  requerido?: boolean;
}) {
  return (
    <div>
      <label htmlFor={nombre} className="block text-sm font-medium">
        {etiqueta}
        {requerido && <span className="text-acento-texto" aria-hidden="true">
            {" *"}
          </span>}
      </label>
      <input
        id={nombre}
        name={nombre}
        type={tipo}
        required={requerido}
        defaultValue={defecto ?? undefined}
        autoComplete={autoComplete}
        className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
      />
    </div>
  );
}
