"use client";

import Image from "next/image";
import Link from "next/link";
import { useMemo, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight, MapPin } from "lucide-react";
import type { TextosDelCalendario } from "./vista-de-eventos";
import { rellenar } from "@/lib/sitio/editables/rellenar";

/** Un evento en el calendario: con su fecha como texto (viene del servidor). */
export interface EventoDelCalendario {
  slug: string;
  titulo: string;
  inicia: string;
  lugar: string | null;
  imagenUrl: string | null;
  pasado: boolean;
}

const ZONA = "America/Argentina/Buenos_Aires";
const DIAS = ["lunes", "martes", "miércoles", "jueves", "viernes", "sábado", "domingo"];
const INICIALES = ["L", "M", "M", "J", "V", "S", "D"];

/** «2026-12-15»: el día en Buenos Aires, que es donde pasan los eventos. */
function claveDelDia(fecha: Date): string {
  const p = new Intl.DateTimeFormat("en-CA", { timeZone: ZONA, year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(fecha);
  const v = (t: string) => p.find((x) => x.type === t)?.value ?? "";
  return `${v("year")}-${v("month")}-${v("day")}`;
}

const nombreDelMes = new Intl.DateTimeFormat("es-AR", { month: "long", year: "numeric", timeZone: "UTC" });
const diaLargo = new Intl.DateTimeFormat("es-AR", { weekday: "long", day: "numeric", month: "long", timeZone: "UTC" });
const horaAR = new Intl.DateTimeFormat("es-AR", { hour: "2-digit", minute: "2-digit", timeZone: ZONA, hourCycle: "h23" });

function mesValido(v: string | null): string | null {
  return v && /^\d{4}-(0[1-9]|1[0-2])$/.test(v) ? v : null;
}

function sumarMes(mes: string, paso: number): string {
  const [a, m] = mes.split("-").map(Number);
  const d = new Date(Date.UTC(a, m - 1 + paso, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

/**
 * El calendario de /eventos: un mes, con los días que tienen eventos
 * marcados (los próximos en naranja, los que ya pasaron en gris) y la agenda
 * del mes o del día elegido debajo.
 *
 * Es una grilla de verdad para el lector de pantalla (`role="grid"`): cada
 * día dice su fecha y cuántos eventos tiene, y se recorre con las flechas
 * (Inicio y Fin van al principio y al final de la semana; Re Pág y Av Pág,
 * al mes anterior y al siguiente). A 375 px las siete columnas entran con
 * celdas de 44 px; lo que se lee —el título, la hora, el lugar— va en la
 * agenda de abajo, que en el teléfono es lo que se usa.
 *
 * El mes viaja en la dirección (`?mes=2026-12`): se puede compartir y el
 * botón «atrás» lo respeta.
 */
export function CalendarioDeEventos({
  eventos,
  textos,
}: {
  eventos: EventoDelCalendario[];
  /** Textos y fotos del sitio › Eventos › Lista y calendario. */
  textos: TextosDelCalendario;
}) {
  const router = useRouter();
  const ruta = usePathname();
  const params = useSearchParams();
  const hoy = claveDelDia(new Date());

  const porDia = useMemo(() => {
    const m = new Map<string, EventoDelCalendario[]>();
    for (const e of [...eventos].sort((a, b) => a.inicia.localeCompare(b.inicia))) {
      const k = claveDelDia(new Date(e.inicia));
      m.set(k, [...(m.get(k) ?? []), e]);
    }
    return m;
  }, [eventos]);

  // Sin mes en la dirección: el del próximo evento; si no hay, el actual.
  const proximo = eventos.filter((e) => !e.pasado).sort((a, b) => a.inicia.localeCompare(b.inicia))[0];
  const mes = mesValido(params.get("mes")) ?? (proximo ? claveDelDia(new Date(proximo.inicia)) : hoy).slice(0, 7);
  const [elegido, setElegido] = useState<string | null>(null);
  const [foco, setFoco] = useState<string | null>(null);
  const grilla = useRef<HTMLDivElement>(null);

  function irAlMes(nuevo: string, dia?: string) {
    const p = new URLSearchParams(params.toString());
    p.set("mes", nuevo);
    router.replace(`${ruta}?${p.toString()}`, { scroll: false });
    setElegido(null);
    setFoco(dia ?? null);
  }

  const [anio, numMes] = mes.split("-").map(Number);
  const primero = new Date(Date.UTC(anio, numMes - 1, 1));
  const diasDelMes = new Date(Date.UTC(anio, numMes, 0)).getUTCDate();
  // La semana empieza el lunes.
  const corrimiento = (primero.getUTCDay() + 6) % 7;
  const celdas: (string | null)[] = [
    ...Array.from({ length: corrimiento }, () => null),
    ...Array.from({ length: diasDelMes }, (_, i) => `${mes}-${String(i + 1).padStart(2, "0")}`),
  ];
  while (celdas.length % 7 !== 0) celdas.push(null);
  const semanas = Array.from({ length: celdas.length / 7 }, (_, i) => celdas.slice(i * 7, i * 7 + 7));

  const delMes = [...porDia.entries()].filter(([k]) => k.startsWith(mes));
  const conEventos = delMes.map(([k]) => k);
  // El día que recibe el foco del teclado: el elegido, el de hoy o el primero con eventos.
  const tabulable =
    (foco && foco.startsWith(mes) && foco) ||
    (elegido && elegido.startsWith(mes) && elegido) ||
    (hoy.startsWith(mes) ? hoy : conEventos[0]) ||
    `${mes}-01`;

  function enfocarDia(dia: string) {
    if (!dia.startsWith(mes)) {
      irAlMes(dia.slice(0, 7), dia);
      return;
    }
    setFoco(dia);
    requestAnimationFrame(() => grilla.current?.querySelector<HTMLElement>(`[data-dia="${dia}"]`)?.focus());
  }

  function tecla(e: React.KeyboardEvent, dia: string) {
    const [a, m, d] = dia.split("-").map(Number);
    const fecha = new Date(Date.UTC(a, m - 1, d));
    const desplazar = (dias: number) => {
      const n = new Date(fecha.getTime() + dias * 86_400_000);
      return n.toISOString().slice(0, 10);
    };
    const semana = (fecha.getUTCDay() + 6) % 7;
    const mapa: Record<string, () => string> = {
      ArrowRight: () => desplazar(1),
      ArrowLeft: () => desplazar(-1),
      ArrowDown: () => desplazar(7),
      ArrowUp: () => desplazar(-7),
      Home: () => desplazar(-semana),
      End: () => desplazar(6 - semana),
      PageDown: () => `${sumarMes(mes, 1)}-01`,
      PageUp: () => `${sumarMes(mes, -1)}-01`,
    };
    const destino = mapa[e.key];
    if (!destino) return;
    e.preventDefault();
    enfocarDia(destino());
  }

  const lista = elegido ? (porDia.get(elegido) ?? []).map((e) => [elegido, e] as const) : delMes.flatMap(([k, l]) => l.map((e) => [k, e] as const));
  const tituloDelMes = nombreDelMes.format(primero);

  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,26rem)_1fr] lg:items-start">
      <div className="rounded-2xl bg-card p-3 shadow-sm ring-1 ring-black/5 sm:p-5 dark:ring-white/10">
        <div className="mb-3 flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => irAlMes(sumarMes(mes, -1))}
            className="grid h-11 w-11 place-items-center rounded-full transition-colors hover:bg-muted"
            aria-label={textos.mesAnterior}
          >
            <ChevronLeft className="h-5 w-5" />
          </button>
          <h2 id="titulo-mes" className="text-lg font-semibold first-letter:uppercase" aria-live="polite">
            {tituloDelMes}
          </h2>
          <button
            type="button"
            onClick={() => irAlMes(sumarMes(mes, 1))}
            className="grid h-11 w-11 place-items-center rounded-full transition-colors hover:bg-muted"
            aria-label={textos.mesSiguiente}
          >
            <ChevronRight className="h-5 w-5" />
          </button>
        </div>

        <div ref={grilla} role="grid" aria-labelledby="titulo-mes" className="w-full">
          <div role="row" className="grid grid-cols-7">
            {INICIALES.map((l, i) => (
              <div key={i} role="columnheader" aria-label={DIAS[i]} className="py-1.5 text-center text-xs font-medium uppercase text-muted-foreground">
                {l}
              </div>
            ))}
          </div>
          {semanas.map((semana, i) => (
            <div key={i} role="row" className="grid grid-cols-7">
              {semana.map((dia, j) => {
                if (!dia) return <div key={j} role="gridcell" aria-hidden className="h-12 sm:h-14" />;
                const delDia = porDia.get(dia) ?? [];
                const proximos = delDia.filter((e) => !e.pasado).length;
                const pasados = delDia.length - proximos;
                const esHoy = dia === hoy;
                const seleccionado = dia === elegido;
                const [, , d] = dia.split("-").map(Number);
                const etiqueta = `${diaLargo.format(new Date(`${dia}T12:00:00Z`))}${esHoy ? ", hoy" : ""}${
                  delDia.length === 0 ? ", sin eventos" : delDia.length === 1 ? ", 1 evento" : `, ${delDia.length} eventos`
                }`;
                return (
                  <div key={j} role="gridcell" aria-selected={seleccionado} className="p-0.5">
                    <button
                      type="button"
                      data-dia={dia}
                      tabIndex={dia === tabulable ? 0 : -1}
                      onKeyDown={(e) => tecla(e, dia)}
                      onFocus={() => setFoco(dia)}
                      onClick={() => setElegido(seleccionado ? null : dia)}
                      aria-label={etiqueta}
                      aria-pressed={seleccionado}
                      className={`relative flex h-11 w-full flex-col items-center justify-center rounded-xl text-base tabular-nums transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand-orange sm:h-13 ${
                        seleccionado
                          ? "bg-brand-orange font-semibold text-white"
                          : proximos > 0
                            ? "bg-naranja-claro font-semibold text-acento-sobre-claro hover:bg-naranja-tenue"
                            : pasados > 0
                              ? "bg-muted font-medium hover:bg-muted/70"
                              : "text-foreground/70 hover:bg-muted/60"
                      } ${esHoy && !seleccionado ? "ring-2 ring-inset ring-foreground/30" : ""}`}
                    >
                      {d}
                      {delDia.length > 0 && (
                        <span className="absolute bottom-1 flex gap-0.5" aria-hidden>
                          {delDia.slice(0, 3).map((e, k) => (
                            <span
                              key={k}
                              className={`h-1 w-1 rounded-full ${seleccionado ? "bg-white" : e.pasado ? "bg-muted-foreground/60" : "bg-brand-orange"}`}
                            />
                          ))}
                        </span>
                      )}
                    </button>
                  </div>
                );
              })}
            </div>
          ))}
        </div>

        <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 px-1 text-sm text-muted-foreground">
          <span className="flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-brand-orange" aria-hidden /> {textos.proximos}
          </span>
          <span className="flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-muted-foreground/60" aria-hidden /> {textos.pasaron}
          </span>
        </div>
      </div>

      <section aria-live="polite" aria-labelledby="titulo-agenda">
        <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
          <h3 id="titulo-agenda" className="text-lg font-semibold first-letter:uppercase">
            {elegido ? diaLargo.format(new Date(`${elegido}T12:00:00Z`)) : rellenar(textos.enElMes, { mes: tituloDelMes })}
          </h3>
          {elegido && (
            <button type="button" onClick={() => setElegido(null)} className="h-10 text-sm font-medium underline underline-offset-2">
              {textos.verTodoElMes}
            </button>
          )}
        </div>
        {lista.length === 0 ? (
          <div className="rounded-2xl border border-dashed px-5 py-10 text-center text-muted-foreground">
            {elegido ? textos.sinEventosDia : textos.sinEventosMes}
            {!elegido && (
              <div className="mt-3 flex flex-wrap justify-center gap-2">
                <button type="button" onClick={() => irAlMes(sumarMes(mes, -1))} className="h-10 rounded-full border px-4 text-sm font-medium hover:bg-muted">
                  {textos.mesAnterior}
                </button>
                <button type="button" onClick={() => irAlMes(sumarMes(mes, 1))} className="h-10 rounded-full border px-4 text-sm font-medium hover:bg-muted">
                  {textos.mesSiguiente}
                </button>
              </div>
            )}
          </div>
        ) : (
          <ul className="space-y-2">
            {lista.map(([dia, e]) => {
              const [, , d] = dia.split("-").map(Number);
              const fecha = new Date(`${dia}T12:00:00Z`);
              return (
                <li key={e.slug}>
                  <Link
                    href={`/eventos/${e.slug}`}
                    className="flex items-center gap-3 rounded-2xl bg-card p-2.5 shadow-sm ring-1 ring-black/5 transition-shadow hover:shadow-md dark:ring-white/10"
                  >
                    <span
                      className={`flex h-14 w-14 shrink-0 flex-col items-center justify-center rounded-xl leading-none ${
                        e.pasado ? "bg-muted text-muted-foreground" : "bg-naranja-claro text-acento-sobre-claro"
                      }`}
                      aria-hidden
                    >
                      <span className="text-xl font-bold tabular-nums">{d}</span>
                      <span className="mt-0.5 text-[0.7rem] font-medium uppercase">
                        {new Intl.DateTimeFormat("es-AR", { weekday: "short", timeZone: "UTC" }).format(fecha).replace(".", "")}
                      </span>
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-semibold">{e.titulo}</span>
                      <span className="mt-0.5 flex flex-wrap items-center gap-x-2 text-sm text-muted-foreground">
                        <span className="tabular-nums">{horaAR.format(new Date(e.inicia))}</span>
                        {e.lugar && (
                          <span className="flex min-w-0 items-center gap-1">
                            <MapPin className="h-3.5 w-3.5 shrink-0" aria-hidden />
                            <span className="truncate">{e.lugar}</span>
                          </span>
                        )}
                        {e.pasado && <span>· {textos.yaPaso}</span>}
                      </span>
                    </span>
                    {e.imagenUrl && (
                      <span className="relative hidden h-14 w-20 shrink-0 overflow-hidden rounded-lg bg-muted sm:block">
                        <Image src={e.imagenUrl} alt="" fill sizes="80px" className="object-cover" />
                      </span>
                    )}
                  </Link>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
