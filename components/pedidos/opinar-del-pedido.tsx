"use client";

import { useActionState, useState } from "react";
import { AlertCircle, Check, Loader2, Star } from "lucide-react";
import { opinarDelPedido, type EstadoOpinion } from "@/app/(public)/pedido/opinar-actions";
import type { OPINAR, TextosDe } from "@/lib/sitio/editables/compra";

export interface ProductoParaOpinar {
  productId: string;
  nombre: string;
  medida: string;
  yaOpino: boolean;
}

/**
 * «¿Qué te pareció?» en el enlace del pedido entregado (casos, 34): a donde
 * lleva el correo que se manda una sola vez después de la entrega. Un
 * producto por renglón; tocar una estrella abre el texto.
 */
export function OpinarDelPedido({
  numero,
  token,
  productos,
  textos: tx,
}: {
  numero: string;
  token?: string;
  productos: ProductoParaOpinar[];
  textos: TextosDe<typeof OPINAR>;
}) {
  if (productos.length === 0) return null;
  return (
    <section id="opinar" className="mt-4 scroll-mt-24 rounded-xl bg-card p-5 shadow-sm" aria-labelledby="opinar-titulo">
      <h2 id="opinar-titulo" className="text-lg font-semibold">
        {tx.titulo}
      </h2>
      <ul className="mt-3 space-y-2.5">
        {productos.map((p) => (
          <li key={p.productId}>
            <Renglon numero={numero} token={token} producto={p} tx={tx} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function Renglon({
  numero,
  token,
  producto: p,
  tx,
}: {
  numero: string;
  token?: string;
  producto: ProductoParaOpinar;
  tx: TextosDe<typeof OPINAR>;
}) {
  const [estado, enviar, enviando] = useActionState<EstadoOpinion, FormData>(opinarDelPedido, {});
  const [estrellas, setEstrellas] = useState(0);
  const [encima, setEncima] = useState(0);

  if (p.yaOpino || estado.ok) {
    return (
      <p className="flex items-center justify-between gap-3 rounded-[12px] bg-hundida px-4 py-3 text-[15px] text-texto-2">
        <span className="min-w-0">
          {p.nombre}
          {p.medida && <span> · {p.medida}</span>}
        </span>
        <span className="estado-espera inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]">
          <Check className="h-3.5 w-3.5" aria-hidden />
          {tx.enviada}
        </span>
      </p>
    );
  }

  return (
    <form action={enviar} className="rounded-[12px] bg-hundida px-4 py-3.5">
      <input type="hidden" name="numero" value={numero} />
      {token && <input type="hidden" name="token" value={token} />}
      <input type="hidden" name="productId" value={p.productId} />
      <input type="hidden" name="estrellas" value={estrellas} />
      <p className="text-[15px] font-semibold">
        {p.nombre}
        {p.medida && <span className="font-normal text-texto-2"> · {p.medida}</span>}
      </p>
      <div className="mt-1 -ml-2 flex items-center" role="group" aria-label="Cuántas estrellas" onMouseLeave={() => setEncima(0)}>
        {[1, 2, 3, 4, 5].map((n) => (
          <button
            key={n}
            type="button"
            onClick={() => setEstrellas(n)}
            onMouseEnter={() => setEncima(n)}
            aria-label={`${n} ${n === 1 ? "estrella" : "estrellas"}`}
            aria-pressed={estrellas === n}
            className="inline-flex h-11 w-11 items-center justify-center"
          >
            <Star
              className={`h-7 w-7 transition-colors ${n <= (encima || estrellas) ? "fill-brand-orange text-brand-orange" : "text-texto-3"}`}
            />
          </button>
        ))}
      </div>
      {estrellas > 0 && (
        <>
          <label htmlFor={`opinion-${p.productId}`} className="sr-only">
            {tx.titulo}
          </label>
          <textarea
            id={`opinion-${p.productId}`}
            name="texto"
            rows={3}
            maxLength={1000}
            placeholder={tx.placeholder}
            className="mt-3 w-full rounded-[10px] border border-linea bg-background px-3 py-2 text-base"
          />
          {estado.error && (
            <p role="alert" className="mt-2 flex items-start gap-2 text-[15px] text-destructive">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden />
              {estado.error}
            </p>
          )}
          <button
            type="submit"
            disabled={enviando}
            className="mt-3 inline-flex h-11 items-center gap-2 rounded-[10px] bg-accion px-5 text-[15px] font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
          >
            {enviando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden />}
            {tx.boton}
          </button>
        </>
      )}
    </form>
  );
}
