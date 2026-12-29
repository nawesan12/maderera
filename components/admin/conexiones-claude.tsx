"use client";

import { useState, useTransition } from "react";
import { Check, Copy, Loader2, Plug, Unplug } from "lucide-react";
import { toast } from "sonner";
import { boton } from "@/components/ui/boton";
import { pastilla } from "@/components/admin/etiqueta-estado";
import { Confirmar } from "@/components/admin/confirmar";
import { fechaLarga, haceCuanto } from "@/lib/formato";
import { pregunta } from "@/lib/confirmacion";
import type { EstadoDesconectar } from "@/app/admin/claude-actions";

/** Una conexión como la manda Go (api/claude.yaml). */
export interface ConexionDeClaude {
  id: string;
  app: string;
  persona: string;
  correo: string;
  rol?: string | null;
  creada: string;
  usada?: string | null;
  llamadas: number;
  vigente: boolean;
  cortada?: string | null;
  cortadaPor?: string | null;
}

/**
 * La dirección del conector con «Copiar» y los tres pasos para conectarlo
 * en claude.ai. Va arriba de /admin/claude y en Mi cuenta: es lo único que
 * hace falta para empezar, y la dirección mal pegada es el error típico.
 */
export function ConectarClaude({ direccion, conClaudeCode = false }: { direccion: string; conClaudeCode?: boolean }) {
  const [copiado, setCopiado] = useState<string | null>(null);

  async function copiar(texto: string) {
    try {
      await navigator.clipboard.writeText(texto);
      setCopiado(texto);
      setTimeout(() => setCopiado(null), 2500);
    } catch {
      toast.error("No se pudo copiar. Mantené apretada la dirección y elegí «Copiar».");
    }
  }

  const comando = `claude mcp add --transport http mjbj ${direccion}`;
  return (
    // Medidas por el ancho de la tarjeta y no de la pantalla: en Mi cuenta
    // la columna es angosta aunque la pantalla sea grande.
    <div className="tarjeta @container space-y-5 p-5">
      <div className="space-y-2">
        <p className="text-sm font-semibold uppercase tracking-wide text-texto-2" id="titulo-direccion">
          La dirección
        </p>
        <div className="flex flex-col gap-2 @md:flex-row @md:items-stretch">
          <output
            aria-labelledby="titulo-direccion"
            className="tarjeta-hundida min-w-0 flex-1 select-all break-all rounded-lg px-4 py-3 font-mono text-lg"
          >
            {direccion}
          </output>
          <button
            type="button"
            onClick={() => copiar(direccion)}
            className={boton({ tono: "principal", tamano: "grande" }, "@md:w-36")}
          >
            {copiado === direccion ? <Check className="h-5 w-5" /> : <Copy className="h-5 w-5" />}
            {copiado === direccion ? "Copiada" : "Copiar"}
          </button>
        </div>
      </div>
      <ol className="grid gap-3 @2xl:grid-cols-3">
        {[
          ["En claude.ai", "Configuración → Conectores → Agregar conector personalizado"],
          ["Pegá la dirección", "Ponele de nombre Maderera y tocá Agregar"],
          ["Tocá Conectar", "Entrá con tu correo y contraseña del panel y tocá Permitir"],
        ].map(([titulo, detalle], i) => (
          <li key={titulo} className="flex gap-3 rounded-xl bg-hundida/60 p-4">
            <span
              aria-hidden="true"
              className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-accion text-lg font-bold text-white"
            >
              {i + 1}
            </span>
            <div className="min-w-0">
              <p className="text-base font-bold">{titulo}</p>
              <p className="text-base text-texto-2">{detalle}</p>
            </div>
          </li>
        ))}
      </ol>
      {conClaudeCode && (
        <div className="flex flex-col gap-2 border-t border-linea-suave pt-4 @2xl:flex-row @2xl:items-center">
          <p className="shrink-0 text-base font-semibold">En Claude Code</p>
          <code className="min-w-0 flex-1 break-all rounded-lg bg-hundida px-3 py-2 font-mono text-sm">{comando}</code>
          <button type="button" onClick={() => copiar(comando)} className={boton({ tono: "secundario", tamano: "normal" })}>
            {copiado === comando ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copiado === comando ? "Copiado" : "Copiar"}
          </button>
        </div>
      )}
    </div>
  );
}

/**
 * Las conexiones, con «Desconectar» en cada una. Desconectar corta el
 * acceso y la renovación al instante: Claude deja de ver el panel en el
 * pedido siguiente y hay que volver a conectarlo.
 */
export function ConexionesConClaude({
  conexiones,
  desconectar,
  conPersona = false,
  vacio,
}: {
  conexiones: ConexionDeClaude[];
  desconectar: (id: string) => Promise<EstadoDesconectar>;
  /** En la pantalla del admin: de quién es cada una. */
  conPersona?: boolean;
  vacio: string;
}) {
  const [cual, setCual] = useState<ConexionDeClaude | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pendiente, empezar] = useTransition();
  const activas = conexiones.filter((c) => c.vigente);
  const cortadas = conexiones.filter((c) => !c.vigente).slice(0, 10);

  function confirmar() {
    if (!cual) return;
    const c = cual;
    empezar(async () => {
      const r = await desconectar(c.id);
      if (r.error) {
        setError(r.error);
        return;
      }
      toast.success(r.ok ?? `${c.app} quedó desconectado.`);
      setCual(null);
      setError(null);
    });
  }

  return (
    <div className="@container space-y-6">
      {activas.length === 0 ? (
        <div className="tarjeta flex items-center gap-4 p-5">
          <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-hundida">
            <Plug className="h-6 w-6 text-texto-2" aria-hidden="true" />
          </span>
          <p className="text-lg text-texto-2">{vacio}</p>
        </div>
      ) : (
        <ul className="grid gap-3 @3xl:grid-cols-2">
          {activas.map((c) => (
            <li key={c.id} className="tarjeta flex flex-col gap-4 p-5">
              <div className="flex items-start gap-4">
                <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-hundida">
                  <Plug className="h-6 w-6 text-accion" aria-hidden="true" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <h3 className="text-xl font-bold">{conPersona ? c.persona : c.app}</h3>
                    <span className={pastilla("ok")}>Conectado</span>
                  </div>
                  {conPersona && <p className="text-base text-texto-2">{c.app}</p>}
                  <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-base">
                    <dt className="text-texto-2">Desde</dt>
                    <dd>{fechaLarga.format(new Date(c.creada))}</dd>
                    <dt className="text-texto-2">Último uso</dt>
                    <dd>{c.usada ? haceCuanto(new Date(c.usada)) : "Todavía no"}</dd>
                  </dl>
                </div>
              </div>
              <div className="flex justify-end">
                <button
                  type="button"
                  onClick={() => {
                    setError(null);
                    setCual(c);
                  }}
                  className={boton({ tono: "secundario", tamano: "grande" }, "w-full @md:w-auto")}
                >
                  <Unplug className="h-5 w-5" />
                  Desconectar
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {cortadas.length > 0 && (
        <section aria-labelledby="titulo-cortadas" className="space-y-2">
          <h3 id="titulo-cortadas" className="text-base font-semibold text-texto-2">
            Desconectadas
          </h3>
          <ul className="tarjeta divide-y divide-linea-suave overflow-hidden">
            {cortadas.map((c) => (
              <li key={c.id} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3 text-base">
                <span className="font-medium">
                  {conPersona ? `${c.persona} · ${c.app}` : c.app}
                </span>
                <span className="text-texto-2">
                  {c.cortada ? `Cortada ${haceCuanto(new Date(c.cortada))}` : "Venció"}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      <Confirmar
        abierto={cual !== null}
        alCerrar={() => setCual(null)}
        titulo={cual ? pregunta("desconectar", conPersona ? `${cual.app} de ${cual.persona}` : cual.app) : ""}
        detalle="Deja de ver el panel en el acto. Para volver a usarlo, hay que conectarlo de nuevo."
        confirmar={
          pendiente ? (
            <>
              <Loader2 className="h-5 w-5 animate-spin" /> Desconectando…
            </>
          ) : (
            "Desconectar"
          )
        }
        peligro
        pendiente={pendiente}
        error={error}
        alConfirmar={confirmar}
      />
    </div>
  );
}
