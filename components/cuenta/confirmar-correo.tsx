"use client";

import { useActionState } from "react";
import { useSearchParams } from "next/navigation";
import { CheckCircle2, Loader2, MailCheck } from "lucide-react";
import { reenviarVerificacion, type EstadoReenvio } from "@/app/(public)/mi-cuenta/actions";

export interface TextosConfirmarCorreo {
  titulo: string;
  texto: string;
  reenviar: string;
  reenviado: string;
  confirmado: string;
}

/**
 * «Confirmá tu correo», arriba de Mi cuenta mientras la cuenta no lo
 * confirmó (17/12/2026). Lo que se compró sin cuenta con ese correo pasa a la
 * cuenta recién al abrir el link: sin este aviso nadie sabía que había que
 * abrirlo, ni cómo pedirlo otra vez.
 */
export function ConfirmarCorreo({ textos }: { textos: TextosConfirmarCorreo }) {
  const [estado, reenviar, enviando] = useActionState<EstadoReenvio, FormData>(reenviarVerificacion, {});

  return (
    <section
      aria-labelledby="confirmar-correo"
      className="mb-6 flex flex-wrap items-start gap-x-4 gap-y-3 rounded-xl border border-brand-orange/30 bg-brand-orange/[0.07] px-4 py-3.5 sm:items-center"
    >
      <MailCheck className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange-dark sm:mt-0" aria-hidden="true" />
      <div className="min-w-0 flex-1 basis-[240px]">
        <h2 id="confirmar-correo" className="text-[15px] font-semibold">
          {textos.titulo}
        </h2>
        <p className="mt-0.5 text-sm text-texto-2 [overflow-wrap:anywhere]">{textos.texto}</p>
        {(estado.ok || estado.error) && (
          <p role="status" className={`mt-1.5 text-sm font-medium ${estado.error ? "estado-problema" : "text-foreground"}`}>
            {estado.error ?? textos.reenviado}
          </p>
        )}
      </div>
      {!estado.ok && (
        <form action={reenviar}>
          <button
            type="submit"
            disabled={enviando}
            className="inline-flex min-h-11 items-center gap-2 rounded-lg border border-linea bg-card px-4 text-[15px] font-medium transition-colors hover:bg-hundida disabled:opacity-60"
          >
            {enviando && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
            {textos.reenviar}
          </button>
        </form>
      )}
    </section>
  );
}

/** «Confirmaste tu correo», al volver del link (`/mi-cuenta?correo=confirmado`). */
export function CorreoConfirmado({ texto }: { texto: string }) {
  const params = useSearchParams();
  if (params.get("correo") !== "confirmado") return null;
  return (
    <p role="status" className="mb-6 flex items-center gap-2 rounded-xl superficie px-4 py-3 text-[15px] font-medium">
      <CheckCircle2 className="h-5 w-5 shrink-0 text-saldo-favor" aria-hidden="true" />
      {texto}
    </p>
  );
}
