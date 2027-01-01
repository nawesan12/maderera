import Link from "next/link";
import { Bot, ChevronRight, FileText, ShoppingCart } from "lucide-react";
import { api } from "@/lib/api/servidor";
import {
  armadoDelDia,
  conMayuscula,
  fraseDeLaSemana,
  partesDelDia,
  titularDelDia,
  ventasDelDia,
  type ResumenDelBot,
} from "@/lib/whatsapp/resumen-del-bot";

/**
 * «¿Qué hizo el bot hoy?» (la tarde de la dueña, tarea 10). Los números los
 * arma Go (backend/internal/whatsapp/resumen_del_bot.go) en hora argentina.
 *
 * Dos formas: la tarjeta del inicio de administración (lo esencial en
 * grande y un botón a las que esperan) y la franja de arriba de la bandeja,
 * con el detalle —de qué preguntaron, qué vendió— para abrir.
 */

/** Adonde lleva «esperan»: las que esperan a una persona, la que más esperó primero. */
export const ENLACE_ESPERAN = "/admin/whatsapp?filtro=para-contestar";

/** La tarjeta del inicio. Con el bot apagado no hay nada que contar: no se muestra. */
export async function ResumenDelBotDelInicio() {
  const r = await (await api()).GET("/api/v1/admin/whatsapp/resumen-del-bot");
  // El inicio no se cae si la API no contesta: la tarjeta no aparece.
  if (!r.data || !r.data.botPrendido) return null;
  return <TarjetaDelBot resumen={r.data} />;
}

function TarjetaDelBot({ resumen: r }: { resumen: ResumenDelBot }) {
  const hoy = r.hoy;
  const partes = partesDelDia(hoy);
  const detalle = [ventasDelDia(hoy), armadoDelDia(hoy)].filter((x): x is string => x !== null);
  const semana = fraseDeLaSemana(r.semana);
  return (
    <section className="tarjeta flex flex-col gap-5 p-5 sm:p-6" aria-label="El bot de WhatsApp hoy" data-resumen-del-bot>
      <p className="flex items-start gap-3 text-[24px] font-bold leading-tight tracking-tight sm:text-[28px]">
        <Bot className="mt-0.5 h-8 w-8 shrink-0 text-acento-texto" aria-hidden="true" />
        <span>{titularDelDia(hoy)}</span>
      </p>

      {partes.length > 0 && (
        <ul className="grid gap-3 sm:grid-cols-3">
          {partes.map((p) => (
            <li key={p.clave}>
              <Cifra parte={p} />
            </li>
          ))}
        </ul>
      )}

      {(detalle.length > 0 || semana) && (
        <div className="space-y-1.5 text-base leading-snug text-texto-2">
          {detalle.map((d) => (
            <p key={d} className="text-lg text-foreground">
              {d}
            </p>
          ))}
          {semana && <p>{semana}</p>}
        </div>
      )}

      <div className="flex flex-wrap gap-3">
        {hoy.esperan > 0 ? (
          <Link
            href={ENLACE_ESPERAN}
            className="inline-flex min-h-12 items-center gap-2 rounded-xl bg-accion px-5 text-lg font-semibold text-white transition-colors hover:bg-[var(--accion-hover)]"
          >
            {hoy.esperan === 1 ? "Contestar al que espera" : `Contestar a los ${hoy.esperan} que esperan`}
            <ChevronRight className="h-5 w-5" aria-hidden="true" />
          </Link>
        ) : null}
        <Link
          href="/admin/whatsapp"
          className="inline-flex min-h-12 items-center gap-2 rounded-xl border bg-card px-5 text-lg font-semibold transition-colors hover:bg-hundida/60"
        >
          {hoy.esperan > 0 ? "Ver todo WhatsApp" : "Abrir WhatsApp"}
          <ChevronRight className="h-5 w-5 text-texto-3" aria-hidden="true" />
        </Link>
      </div>
    </section>
  );
}

/** Una de las tres cifras: el número grande y qué es. Las que esperan, en rojo si hay. */
function Cifra({ parte: p, chica = false }: { parte: ReturnType<typeof partesDelDia>[number]; chica?: boolean }) {
  const urgente = p.clave === "esperan" && p.cantidad > 0;
  return (
    <span
      className={`flex h-full items-baseline gap-2.5 rounded-xl ${chica ? "px-3 py-2" : "px-4 py-3.5"} ${
        urgente ? "estado-problema bg-[var(--estado-fondo)] text-[var(--estado-tinta)]" : "bg-hundida"
      }`}
    >
      <span
        className={`tabular shrink-0 font-extrabold leading-none tracking-[-0.03em] ${chica ? "text-[26px]" : "text-[40px]"} ${
          urgente ? "" : p.clave === "solo" ? "text-acento-texto" : "text-foreground"
        }`}
      >
        {p.cantidad}
      </span>
      <span className={`${chica ? "text-base" : "text-lg"} font-medium leading-tight`}>{p.texto}</span>
    </span>
  );
}

/**
 * La franja de arriba de la bandeja: el titular y las tres cifras siempre a
 * la vista; de qué preguntaron y qué vendió, al abrirla.
 */
export function FranjaDelBot({ resumen: r }: { resumen: ResumenDelBot }) {
  const hoy = r.hoy;
  const partes = partesDelDia(hoy);
  const ventas = [ventasDelDia(hoy), armadoDelDia(hoy)].filter((x): x is string => x !== null);
  const semana = fraseDeLaSemana(r.semana);
  const masPreguntado = r.temas[0]?.personas ?? 0;
  const motivos = r.motivos ?? [];
  const hayDetalle = r.temas.length > 0 || motivos.length > 0 || ventas.length > 0 || semana !== null;
  return (
    <section className="tarjeta p-3.5 sm:p-4" aria-label="Qué hizo el bot hoy" data-franja-del-bot>
      <div className="flex flex-col gap-3 xl:flex-row xl:items-center xl:gap-5">
        <p className="flex items-center gap-2.5 text-xl font-bold leading-tight tracking-tight xl:shrink-0">
          <Bot className="h-6 w-6 shrink-0 text-acento-texto" aria-hidden="true" />
          <span>{titularDelDia(hoy)}</span>
        </p>
        {partes.length > 0 && (
          <ul className="flex flex-wrap gap-2">
            {partes.map((p) => (
              <li key={p.clave}>
                {p.clave === "esperan" && p.cantidad > 0 ? (
                  <Link href={ENLACE_ESPERAN} className="block rounded-xl hover:underline" aria-label={`${p.cantidad} ${p.texto}: verlas`}>
                    <Cifra parte={p} chica />
                  </Link>
                ) : (
                  <Cifra parte={p} chica />
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

      {hayDetalle && (
        <details className="group/bot mt-2">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 rounded-lg text-base font-semibold text-acento-texto [&::-webkit-details-marker]:hidden">
            <ChevronRight className="h-5 w-5 transition-transform group-open/bot:rotate-90" aria-hidden="true" />
            <span className="group-open/bot:hidden">Qué preguntaron y qué vendió</span>
            <span className="hidden group-open/bot:inline">Cerrar</span>
          </summary>
          <div className="mt-2 grid gap-5 md:grid-cols-2">
            {r.temas.length > 0 && (
              <div>
                <h3 className="mb-2 text-base font-semibold text-texto-2">Lo que más preguntaron hoy</h3>
                <ul className="space-y-2">
                  {r.temas.map((t) => (
                    <li key={t.tema} className="grid grid-cols-[minmax(0,10rem)_1fr_auto] items-center gap-3 text-base">
                      {/* En el teléfono «Hablar con una persona» se cortaba: baja de renglón. */}
                      <span className="leading-tight break-words">{t.titulo}</span>
                      <span className="h-2.5 rounded-full bg-hundida" aria-hidden="true">
                        <span
                          className="block h-full rounded-full bg-acento-texto"
                          style={{ width: `${Math.max(6, Math.round((t.personas / masPreguntado) * 100))}%` }}
                        />
                      </span>
                      <span className="tabular text-right font-semibold">{t.personas}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {motivos.length > 0 && (
              <div data-motivos-del-dia>
                <h3 className="mb-2 text-base font-semibold text-texto-2">Por qué pidieron una persona</h3>
                <ul className="space-y-1.5 text-base leading-snug">
                  {motivos.map((m) => (
                    <li key={m.razon} className="flex items-baseline justify-between gap-3">
                      <span className="min-w-0">{conMayuscula(m.razon)}</span>
                      <span className="tabular shrink-0 font-semibold">{m.personas}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {(ventas.length > 0 || semana) && (
              <div className="space-y-2 text-base leading-snug">
                {ventas.length > 0 && <h3 className="font-semibold text-texto-2">Lo que vendió</h3>}
                {ventasDelDia(hoy) && (
                  <p className="flex items-start gap-2">
                    <ShoppingCart className="mt-0.5 h-5 w-5 shrink-0 text-acento-texto" aria-hidden="true" />
                    <span>{ventasDelDia(hoy)}</span>
                  </p>
                )}
                {armadoDelDia(hoy) && (
                  <p className="flex items-start gap-2">
                    <FileText className="mt-0.5 h-5 w-5 shrink-0 text-acento-texto" aria-hidden="true" />
                    <span>{armadoDelDia(hoy)}</span>
                  </p>
                )}
                {semana && <p className="pt-1 text-texto-2">{semana}</p>}
              </div>
            )}
          </div>
        </details>
      )}
    </section>
  );
}
