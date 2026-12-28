"use client";

import { useId, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { CalendarX2, Loader2, Trash2 } from "lucide-react";
import { Confirmar } from "@/components/admin/confirmar";
import { textoDelCierre, diaDicho, horaDicha, type PlantillasDeCierre } from "@/lib/sitio/cierres";
import type { CierreDelLocal } from "@/lib/dal/contenido";
import { borrarCierre, crearCierre } from "./actions";

const MOTIVOS = ["por vacaciones", "por el feriado", "por inventario", "por fin de año"];
const MOTIVOS_REDUCIDO = ["por Nochebuena", "por fin de año", "por el feriado"];

/** «13» o «13:30», como lo acepta Go (entre las 8 y las 22). */
function horaValida(t: string): string | null {
  const g = /^(\d{1,2})(?:[:.](\d{2}))?$/.exec(t.trim());
  if (!g) return null;
  const h = Number(g[1]);
  const m = Number(g[2] ?? 0);
  if (h < 8 || h > 22 || m > 59) return null;
  return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
}

/** «2026-12-24» de hoy más n días, en el día de acá. */
function diaMas(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toLocaleDateString("en-CA", { timeZone: "America/Argentina/Buenos_Aires" });
}

const opcion = (elegido: boolean) =>
  `inline-flex min-h-11 items-center rounded-full border px-4 text-base font-medium transition-colors ${
    elegido ? "border-transparent bg-foreground text-background" : "border-linea bg-card hover:bg-muted"
  }`;

/**
 * Cargar un cierre: desde, hasta, qué local y por qué. Abajo se ve cómo lo
 * dice el sitio, con las mismas palabras de la franja.
 */
export function CargarCierre({
  sucursales,
  plantillas,
}: {
  sucursales: { slug: string; nombre: string }[];
  plantillas: PlantillasDeCierre;
}) {
  const router = useRouter();
  const id = useId();
  const [desde, setDesde] = useState("");
  const [hasta, setHasta] = useState("");
  const [sucursal, setSucursal] = useState<string | null>(null);
  const [motivo, setMotivo] = useState("");
  // Cerrado todo el día o un horario reducido (casos, quinta tanda, 83).
  const [reducido, setReducido] = useState(false);
  const [hora, setHora] = useState("13");
  const [error, setError] = useState<{ texto: string; campo?: string } | null>(null);
  const [pendiente, empezar] = useTransition();

  const hastaEfectivo = hasta || desde;
  const cierraA = reducido ? horaValida(hora) : null;
  const listo = desde !== "" && hastaEfectivo >= desde && (!reducido || cierraA !== null);
  const hoy = diaMas(0);
  const vuelta = (() => {
    if (!hastaEfectivo) return "";
    const [a, m, d] = hastaEfectivo.split("-").map(Number);
    return new Date(Date.UTC(a, m - 1, d + 1)).toISOString().slice(0, 10);
  })();
  const vista = listo
    ? textoDelCierre(
        {
          desde,
          hasta: hastaEfectivo,
          vuelta,
          motivo,
          sucursalNombre: sucursales.find((s) => s.slug === sucursal)?.nombre ?? null,
          fase: desde <= hoy ? "durante" : "antes",
          cierraA,
        },
        plantillas,
      )
    : null;

  function guardar() {
    setError(null);
    empezar(async () => {
      const r = await crearCierre({ desde, hasta: hastaEfectivo, sucursal, motivo, ...(cierraA ? { cierraA } : {}) });
      if (r.error) {
        setError({ texto: r.error, campo: r.campo });
        return;
      }
      toast.success(reducido ? "Horario cargado. El sitio y el bot ya lo dicen." : "Cierre cargado. El sitio y el bot ya lo dicen.");
      setDesde("");
      setHasta("");
      setMotivo("");
      router.refresh();
    });
  }

  return (
    <section className="tarjeta space-y-5 p-5 sm:p-6">
      <h2 className="flex items-center gap-2 text-lg font-semibold">
        <CalendarX2 className="h-5 w-5 text-acento-texto" aria-hidden />
        Cargar un cierre
      </h2>

      <div className="flex flex-wrap gap-2" role="radiogroup" aria-label="Qué pasa esos días">
        <button type="button" role="radio" aria-checked={!reducido} onClick={() => setReducido(false)} className={opcion(!reducido)}>
          Cerrado todo el día
        </button>
        <button type="button" role="radio" aria-checked={reducido} onClick={() => setReducido(true)} className={opcion(reducido)}>
          Abre hasta más temprano
        </button>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:max-w-md">
        <div className="min-w-0">
          <label htmlFor={`${id}-desde`} className="block text-base font-medium">
            {reducido ? "Desde el día" : "Cerramos desde"}
          </label>
          <input
            id={`${id}-desde`}
            type="date"
            value={desde}
            min={hoy}
            onChange={(e) => setDesde(e.target.value)}
            aria-invalid={error?.campo === "desde" || undefined}
            className="mt-1 h-11 w-full min-w-0 rounded-lg border bg-background px-3 text-base"
          />
        </div>
        <div className="min-w-0">
          <label htmlFor={`${id}-hasta`} className="block text-base font-medium">
            Hasta
          </label>
          <input
            id={`${id}-hasta`}
            type="date"
            value={hasta}
            min={desde || hoy}
            onChange={(e) => setHasta(e.target.value)}
            placeholder="El mismo día"
            aria-invalid={error?.campo === "hasta" || undefined}
            className="mt-1 h-11 w-full min-w-0 rounded-lg border bg-background px-3 text-base"
          />
        </div>
      </div>

      {reducido && (
        <div className="sm:max-w-md">
          <label htmlFor={`${id}-hora`} className="block text-base font-medium">
            Cierra a las
          </label>
          <input
            id={`${id}-hora`}
            value={hora}
            onChange={(e) => setHora(e.target.value)}
            inputMode="decimal"
            placeholder="13"
            maxLength={5}
            aria-invalid={(hora !== "" && cierraA === null) || error?.campo === "cierraA" || undefined}
            className="mt-1 h-11 w-28 rounded-lg border bg-background px-3 text-lg tabular"
          />
          {hora !== "" && cierraA === null && <p className="mt-1 text-base text-destructive">Así: 13 o 13:30, entre las 8 y las 22.</p>}
        </div>
      )}

      <div className="space-y-2">
        <p className="text-base font-medium">Qué sucursal</p>
        <div className="flex flex-wrap gap-2" role="radiogroup" aria-label="Qué sucursal cierra">
          <button type="button" role="radio" aria-checked={sucursal === null} onClick={() => setSucursal(null)} className={opcion(sucursal === null)}>
            Las dos
          </button>
          {sucursales.map((s) => (
            <button
              key={s.slug}
              type="button"
              role="radio"
              aria-checked={sucursal === s.slug}
              onClick={() => setSucursal(s.slug)}
              className={opcion(sucursal === s.slug)}
            >
              {s.nombre}
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-2">
        <label htmlFor={`${id}-motivo`} className="block text-base font-medium">
          Por qué
        </label>
        <div className="flex flex-wrap gap-2">
          {(reducido ? MOTIVOS_REDUCIDO : MOTIVOS).map((m) => (
            <button key={m} type="button" aria-pressed={motivo === m} onClick={() => setMotivo(motivo === m ? "" : m)} className={opcion(motivo === m)}>
              {m.replace(/^por (el |la )?/, "").replace(/^./, (c) => c.toUpperCase())}
            </button>
          ))}
        </div>
        <input
          id={`${id}-motivo`}
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          placeholder="por vacaciones"
          maxLength={80}
          className="h-11 w-full rounded-lg border bg-background px-3 text-base sm:max-w-md"
        />
      </div>

      {vista && (
        <div className="estado-espera flex items-start gap-2 rounded-xl bg-[var(--estado-fondo)] px-4 py-3 text-[15px] font-semibold text-[var(--estado-tinta)]">
          <CalendarX2 className="mt-0.5 h-[18px] w-[18px] shrink-0" aria-hidden />
          <span>{vista}</span>
        </div>
      )}

      {error && (
        <p role="alert" className="rounded-lg bg-destructive/10 px-3 py-2.5 text-base text-destructive">
          {error.texto}
        </p>
      )}

      <button
        type="button"
        onClick={guardar}
        disabled={!listo || pendiente}
        className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-lg bg-accion px-5 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-50 sm:w-auto"
      >
        {pendiente && <Loader2 className="h-5 w-5 animate-spin" />}
        {!listo ? (desde === "" ? "Elegí las fechas" : "Revisá la hora") : reducido ? "Guardar el horario" : "Guardar el cierre"}
      </button>
    </section>
  );
}

/** Los cierres cargados: los que vienen primero, los pasados abajo. */
export function ListaDeCierres({ cierres }: { cierres: CierreDelLocal[] }) {
  const router = useRouter();
  const [borrar, setBorrar] = useState<CierreDelLocal | null>(null);
  const [pendiente, empezar] = useTransition();
  if (cierres.length === 0) return null;
  const orden = [...cierres].sort((a, b) => (a.fase === "pasado" ? 1 : 0) - (b.fase === "pasado" ? 1 : 0));

  return (
    <section className="tarjeta divide-y overflow-hidden">
      {orden.map((c) => (
        <div key={c.id} className={`flex items-center gap-3 px-5 py-4 ${c.fase === "pasado" ? "opacity-60" : ""}`}>
          <div className="min-w-0 flex-1">
            <p className="text-base font-semibold">
              {c.desde === c.hasta ? diaDicho(c.desde) : `${diaDicho(c.desde)} al ${diaDicho(c.hasta)}`}
            </p>
            <p className="text-base text-muted-foreground">
              {[c.cierraA ? `Hasta las ${horaDicha(c.cierraA)}` : null, c.sucursalNombre ?? "Las dos sucursales", c.motivo]
                .filter(Boolean)
                .join(" · ")}
            </p>
          </div>
          <span
            className={`shrink-0 rounded-full bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-medium text-[var(--estado-tinta)] ${
              c.fase === "durante" ? "estado-espera" : c.fase === "antes" ? "estado-info" : "estado-cerrado"
            }`}
          >
            {c.fase === "durante" ? (c.cierraA ? "Hoy" : "Cerrado hoy") : c.fase === "antes" ? "Programado" : "Pasó"}
          </span>
          {c.fase !== "pasado" && (
            <button
              type="button"
              onClick={() => setBorrar(c)}
              aria-label={`Borrar el cierre del ${diaDicho(c.desde)}`}
              className="inline-flex size-11 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-destructive"
            >
              <Trash2 className="h-5 w-5" />
            </button>
          )}
        </div>
      ))}
      <Confirmar
        abierto={borrar !== null}
        alCerrar={() => setBorrar(null)}
        titulo={borrar ? `¿Borrar el cierre del ${diaDicho(borrar.desde)}?` : ""}
        detalle="El sitio y el bot vuelven al horario de siempre para esos días."
        confirmar="Borrar"
        peligro
        pendiente={pendiente}
        alConfirmar={() =>
          empezar(async () => {
            if (!borrar) return;
            const r = await borrarCierre(borrar.id);
            setBorrar(null);
            if (r.error) toast.error(r.error);
            else toast.success("Cierre borrado.");
            router.refresh();
          })
        }
      />
    </section>
  );
}
