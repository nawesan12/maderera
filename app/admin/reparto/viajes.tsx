"use client";

import { CampoFecha } from "@/components/ui/campo-fecha";
import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Loader2, Map as Mapa, Plus, Printer, Trash2, Truck, X } from "lucide-react";
import { toast } from "sonner";
import { borrarViaje, guardarViaje, type ViajeParaGuardar } from "./actions";

export interface ViajeDeLaPantalla {
  id: string;
  /** «2026-12-01». */
  fecha: string;
  chofer: string;
  vehiculo: string;
  pedidos: string[];
}

export interface ParadaPosible {
  id: string;
  numero: string;
  cliente: string;
  direccion: string | null;
  zona: string;
  /** «2026-12-01» o null. */
  entregarEl: string | null;
}

const diaCorto = new Intl.DateTimeFormat("es-AR", { weekday: "long", day: "numeric", month: "numeric", timeZone: "UTC" });
const dia = (f: string) => diaCorto.format(new Date(`${f}T00:00:00Z`));

/**
 * La hoja de ruta (manual, 28/11/2026): la pantalla agrupaba los envíos por
 * zona y día, pero no armaba el viaje. Acá cada viaje tiene día, chofer y
 * camión, y sus paradas en orden; cada cambio se guarda al momento. Se
 * imprime para el chofer y se abre en el mapa.
 */
export function Viajes({ viajes, pedidos, hoy }: { viajes: ViajeDeLaPantalla[]; pedidos: ParadaPosible[]; hoy: string }) {
  const router = useRouter();
  const [creando, empezar] = useTransition();
  const enAlgunViaje = new Set(viajes.flatMap((v) => v.pedidos));
  const sueltos = pedidos.filter((p) => !enAlgunViaje.has(p.id));
  // El viaje nuevo, para el día más cercano que tiene envíos sin viaje.
  const proximo = sueltos.map((p) => p.entregarEl).filter((f): f is string => Boolean(f) && f! >= hoy).sort()[0] ?? hoy;

  return (
    <section className="mb-8 space-y-4" aria-labelledby="viajes">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="viajes" className="flex items-center gap-2 text-xl font-semibold">
          <Truck className="h-6 w-6 text-acento-texto" aria-hidden />
          Viajes
        </h2>
        <button
          type="button"
          disabled={creando}
          onClick={() =>
            empezar(async () => {
              const r = await guardarViaje({ fecha: proximo, chofer: "", vehiculo: "", pedidos: [] });
              if (r.error) toast.error(r.error);
              router.refresh();
            })
          }
          className="boton-accion inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-semibold"
        >
          {creando ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden /> : <Plus className="h-5 w-5" aria-hidden />}
          Armar un viaje
        </button>
      </div>

      {viajes.length === 0 ? (
        <p className="tarjeta-hundida rounded-xl px-5 py-6 text-base text-muted-foreground">
          Todavía no hay viajes. Armá uno y sumale los pedidos en el orden en que los va a entregar.
        </p>
      ) : (
        <div className="grid gap-4 xl:grid-cols-2">
          {viajes.map((v) => (
            <Viaje key={v.id} viaje={v} pedidos={pedidos} sueltos={sueltos} />
          ))}
        </div>
      )}
    </section>
  );
}

function Viaje({ viaje, pedidos, sueltos }: { viaje: ViajeDeLaPantalla; pedidos: ParadaPosible[]; sueltos: ParadaPosible[] }) {
  const router = useRouter();
  const [actual, setActual] = useState(viaje);
  const [guardando, empezar] = useTransition();
  const [borrando, setBorrando] = useState(false);
  // Lo que vino del servidor manda cuando cambia (otro lo editó, o se guardó).
  const [visto, setVisto] = useState(viaje);
  if (viaje !== visto) {
    setVisto(viaje);
    setActual(viaje);
  }

  const porId = new Map(pedidos.map((p) => [p.id, p]));
  const paradas = actual.pedidos.map((id) => porId.get(id)).filter((p): p is ParadaPosible => Boolean(p));

  function guardar(cambio: Partial<ViajeParaGuardar>) {
    const nuevo = { ...actual, ...cambio };
    setActual(nuevo);
    empezar(async () => {
      const r = await guardarViaje(nuevo);
      if (r.error) {
        toast.error(r.error);
        setActual(viaje);
      }
      router.refresh();
    });
  }

  function mover(i: number, salto: number) {
    const lista = [...actual.pedidos];
    const [p] = lista.splice(i, 1);
    lista.splice(i + salto, 0, p);
    guardar({ pedidos: lista });
  }

  const direcciones = paradas.map((p) => p.direccion).filter((d): d is string => Boolean(d));
  const mapa =
    direcciones.length > 0
      ? `https://www.google.com/maps/dir/?api=1&travelmode=driving&destination=${encodeURIComponent(direcciones[direcciones.length - 1])}${
          direcciones.length > 1 ? `&waypoints=${encodeURIComponent(direcciones.slice(0, -1).join("|"))}` : ""
        }`
      : null;

  const campo = "h-11 w-full rounded-xl border border-linea bg-background px-3 text-base";

  return (
    <article className="tarjeta space-y-4 p-5" aria-label={`Viaje del ${dia(actual.fecha)}`}>
      <div className="grid gap-3 sm:grid-cols-3">
        <label className="block">
          <span className="text-sm font-medium text-muted-foreground">Día</span>
          {/* El campo de fecha del panel (dd/mm/aaaa): el nativo salía en el
              formato del navegador, «12/17/2026» en una PC en inglés. */}
          <CampoFecha
            value={actual.fecha}
            soloCompleta
            onChange={(e) => e.target.value && guardar({ fecha: e.target.value })}
            className={`${campo} tabular mt-1`}
          />
        </label>
        <label className="block">
          <span className="text-sm font-medium text-muted-foreground">Chofer</span>
          <input
            defaultValue={actual.chofer}
            placeholder="Quién maneja"
            maxLength={80}
            onBlur={(e) => e.target.value.trim() !== actual.chofer && guardar({ chofer: e.target.value.trim() })}
            className={`${campo} mt-1`}
          />
        </label>
        <label className="block">
          <span className="text-sm font-medium text-muted-foreground">Camión</span>
          <input
            defaultValue={actual.vehiculo}
            placeholder="Cuál sale"
            maxLength={80}
            onBlur={(e) => e.target.value.trim() !== actual.vehiculo && guardar({ vehiculo: e.target.value.trim() })}
            className={`${campo} mt-1`}
          />
        </label>
      </div>

      {paradas.length === 0 ? (
        <p className="text-base text-muted-foreground">Sin paradas todavía.</p>
      ) : (
        <ol className="divide-y divide-linea rounded-xl border border-linea">
          {paradas.map((p, i) => (
            <li key={p.id} className="flex items-center gap-3 px-3 py-2.5">
              <span className="boton-accion flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-base font-bold" aria-hidden>
                {i + 1}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-base font-medium">{p.cliente}</span>
                <span className="block truncate text-sm text-muted-foreground">
                  {p.direccion ?? "Sin dirección"} · <span className="codigo">{p.numero}</span>
                </span>
              </span>
              <button
                type="button"
                disabled={i === 0 || guardando}
                onClick={() => mover(i, -1)}
                aria-label={`Subir ${p.numero}`}
                className="rounded-lg p-2 text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
              >
                <ArrowUp className="h-5 w-5" />
              </button>
              <button
                type="button"
                disabled={i === paradas.length - 1 || guardando}
                onClick={() => mover(i, 1)}
                aria-label={`Bajar ${p.numero}`}
                className="rounded-lg p-2 text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
              >
                <ArrowDown className="h-5 w-5" />
              </button>
              <button
                type="button"
                disabled={guardando}
                onClick={() => guardar({ pedidos: actual.pedidos.filter((x) => x !== p.id) })}
                aria-label={`Sacar ${p.numero} del viaje`}
                className="rounded-lg p-2 text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
              >
                <X className="h-5 w-5" />
              </button>
            </li>
          ))}
        </ol>
      )}

      {sueltos.length > 0 && (
        <label className="block">
          <span className="sr-only">Sumar un pedido al viaje</span>
          <select
            value=""
            disabled={guardando}
            onChange={(e) => e.target.value && guardar({ pedidos: [...actual.pedidos, e.target.value] })}
            className={campo}
          >
            <option value="">+ Sumar un pedido…</option>
            {sueltos.map((p) => (
              <option key={p.id} value={p.id}>
                {p.numero} · {p.cliente} · {p.zona}
                {p.entregarEl ? ` · ${dia(p.entregarEl)}` : ""}
              </option>
            ))}
          </select>
        </label>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <a
          href={`/hoja-de-ruta/${actual.id}`}
          target="_blank"
          aria-disabled={paradas.length === 0 || undefined}
          className="tarjeta-hundida inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-medium aria-disabled:pointer-events-none aria-disabled:opacity-40"
        >
          <Printer className="h-5 w-5" aria-hidden />
          Imprimir la hoja de ruta
        </a>
        {mapa && (
          <a
            href={mapa}
            target="_blank"
            rel="noopener noreferrer"
            className="tarjeta-hundida inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-medium"
          >
            <Mapa className="h-5 w-5" aria-hidden />
            Ver el recorrido
          </a>
        )}
        <span className="flex-1" />
        {guardando && <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" aria-label="Guardando" />}
        {borrando ? (
          <span className="flex items-center gap-2">
            <span className="text-base">¿Borrar el viaje?</span>
            <button type="button" onClick={() => setBorrando(false)} className="h-11 rounded-lg px-3 text-base font-medium hover:bg-hundida">
              No
            </button>
            <button
              type="button"
              onClick={() =>
                empezar(async () => {
                  const r = await borrarViaje(actual.id);
                  if (r.error) toast.error(r.error);
                  router.refresh();
                })
              }
              className="h-11 rounded-lg bg-destructive px-4 text-base font-semibold text-white"
            >
              Sí, borrar
            </button>
          </span>
        ) : (
          <button
            type="button"
            onClick={() => setBorrando(true)}
            aria-label="Borrar el viaje"
            className="rounded-lg p-2.5 text-muted-foreground hover:bg-hundida hover:text-foreground"
          >
            <Trash2 className="h-5 w-5" />
          </button>
        )}
      </div>
    </article>
  );
}
