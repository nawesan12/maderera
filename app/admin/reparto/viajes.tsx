"use client";

import { CampoFecha } from "@/components/ui/campo-fecha";
import { useRef, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Check, Loader2, Map as Mapa, MapPin, Plus, Printer, Trash2, Truck, X } from "lucide-react";
import { toast } from "sonner";
import { borrarViaje, guardarViaje, type ViajeParaGuardar } from "./actions";
import { comoLlegar, recorridoEnMaps } from "@/lib/recorrido";
import { FleteDelViaje, type FleteDelViaje as Flete } from "./flete";
import { agruparSueltos } from "@/lib/reparto/sueltos";
import { diaConSemana } from "@/lib/formato";

import { Confirmar } from "@/components/admin/confirmar";
export interface ViajeDeLaPantalla extends Flete {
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
  /** El estado del pedido: la parada entregada se ve tildada, no desaparece. */
  estado: string;
}

/** Lo que dice cada parada de dónde va el pedido. */
const ESTADO_DE_LA_PARADA: Record<string, string> = {
  pendiente: "Sin preparar",
  preparando: "Preparando",
  listo: "Listo para cargar",
  "en-camino": "En camino",
  entregado: "Entregado",
};

// «mié 30/12», como el resto del panel: con Intl propio salía «miércoles 30-12».
const dia = (f: string) => diaConSemana.format(new Date(`${f}T00:00:00Z`));

/**
 * La hoja de ruta (manual, 28/11/2026): la pantalla agrupaba los envíos por
 * zona y día, pero no armaba el viaje. Acá cada viaje tiene día, chofer y
 * camión, y sus paradas en orden; cada cambio se guarda al momento. Se
 * imprime para el chofer y se abre en el mapa.
 */
export function Viajes({
  viajes,
  pedidos,
  hoy,
  anotaGastos,
  sucursales,
}: {
  viajes: ViajeDeLaPantalla[];
  pedidos: ParadaPosible[];
  hoy: string;
  anotaGastos: boolean;
  sucursales: { id: string; nombre: string }[];
}) {
  const router = useRouter();
  const [creando, empezar] = useTransition();
  const enAlgunViaje = new Set(viajes.flatMap((v) => v.pedidos));
  // Un entregado sin viaje ya no se suma a ninguno.
  const sueltos = pedidos.filter((p) => !enAlgunViaje.has(p.id) && p.estado !== "entregado");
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
            <Viaje key={v.id} viaje={v} pedidos={pedidos} sueltos={sueltos} anotaGastos={anotaGastos} sucursales={sucursales} />
          ))}
        </div>
      )}
    </section>
  );
}

function Viaje({
  viaje,
  pedidos,
  sueltos,
  anotaGastos,
  sucursales,
}: {
  viaje: ViajeDeLaPantalla;
  pedidos: ParadaPosible[];
  sueltos: ParadaPosible[];
  anotaGastos: boolean;
  sucursales: { id: string; nombre: string }[];
}) {
  const router = useRouter();
  const [actual, setActual] = useState(viaje);
  const [guardando, empezar] = useTransition();
  const [borrando, setBorrando] = useState(false);
  // Lo que vino del servidor manda cuando cambia (otro lo editó, o se guardó).
  const [visto, setVisto] = useState(viaje);
  // Las paradas que el servidor tiene según lo último que se supo: van como
  // `antes` y, si otro cambió el viaje (el chofer devolvió un pedido, otra
  // persona sumó uno), Go contesta 409 en vez de pisarlo.
  const confirmadas = useRef(viaje.pedidos);
  if (viaje !== visto) {
    setVisto(viaje);
    setActual(viaje);
    confirmadas.current = viaje.pedidos;
  }

  const porId = new Map(pedidos.map((p) => [p.id, p]));
  const paradas = actual.pedidos.map((id) => porId.get(id)).filter((p): p is ParadaPosible => Boolean(p));
  const grupos = agruparSueltos(sueltos);

  function guardar(cambio: Partial<ViajeParaGuardar>) {
    const nuevo = { ...actual, ...cambio };
    setActual(nuevo);
    empezar(async () => {
      const r = await guardarViaje({ ...nuevo, antes: confirmadas.current });
      if (r.error) {
        toast.error(r.error);
        setActual(viaje);
      } else {
        confirmadas.current = nuevo.pedidos;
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

  // El recorrido, con lo que falta entregar.
  const direcciones = paradas
    .filter((p) => p.estado !== "entregado")
    .map((p) => p.direccion)
    .filter((d): d is string => Boolean(d));
  const mapa = recorridoEnMaps(direcciones);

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

      <FleteDelViaje
        viajeId={actual.id}
        fecha={actual.fecha}
        valor={actual}
        guardando={guardando}
        alCambiar={guardar}
        anotaGastos={anotaGastos}
        sucursales={sucursales}
      />

      {paradas.length === 0 ? (
        <p className="text-base text-muted-foreground">Sin paradas todavía.</p>
      ) : (
        <ol className="divide-y divide-linea rounded-xl border border-linea">
          {paradas.map((p, i) => (
            <li key={p.id} className={`flex flex-wrap items-center gap-x-2 px-3 py-2 ${p.estado === "entregado" ? "bg-hundida" : ""}`}>
              {p.estado === "entregado" ? (
                <span className="estado-ok flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--estado-fondo)] text-[var(--estado-tinta)]">
                  <Check className="h-5 w-5" aria-label="Entregado" />
                </span>
              ) : (
                <span className="boton-accion flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-base font-bold" aria-hidden>
                  {i + 1}
                </span>
              )}
              {/* El chofer abre el pedido desde la parada: ahí lo marca
                  entregado y hace firmar el remito (casos del equipo, 27). */}
              <Link href={`/admin/pedidos/${p.id}`} className="min-h-11 min-w-[11rem] flex-1 py-0.5 hover:text-acento-texto">
                <span className="block truncate text-base font-medium">{p.cliente}</span>
                {/* Entera, sin «…»: a 375 px se cortaba la dirección y no se
                    veía el número del pedido. */}
                <span className="block break-words text-sm text-muted-foreground">
                  {p.direccion ?? "Sin dirección"} · <span className="codigo whitespace-nowrap">{p.numero}</span>
                </span>
                <span className={`block text-sm font-medium ${p.estado === "entregado" ? "estado-ok text-[var(--estado-tinta)]" : "text-muted-foreground"}`}>
                  {ESTADO_DE_LA_PARADA[p.estado] ?? p.estado}
                </span>
              </Link>
              {/* Las acciones de la parada: en el teléfono, abajo a la derecha. */}
              <span className="ml-auto flex">
                {p.direccion && p.estado !== "entregado" && (
                  <a
                    href={comoLlegar(p.direccion)}
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-label={`Cómo llegar a ${p.direccion}`}
                    className="flex h-11 w-11 items-center justify-center rounded-lg text-acento-texto hover:bg-hundida"
                  >
                    <MapPin className="h-5 w-5" aria-hidden />
                  </a>
                )}
                {p.estado !== "entregado" && (
                  <>
                  <button
                    type="button"
                    disabled={i === 0 || guardando}
                    onClick={() => mover(i, -1)}
                    aria-label={`Subir ${p.numero}`}
                    className="flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
                  >
                    <ArrowUp className="h-5 w-5" />
                  </button>
                  <button
                    type="button"
                    disabled={i === paradas.length - 1 || guardando}
                    onClick={() => mover(i, 1)}
                    aria-label={`Bajar ${p.numero}`}
                    className="flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
                  >
                    <ArrowDown className="h-5 w-5" />
                  </button>
                  </>
                )}
                {/* En camino no se saca con la cruz: el remito seguía en la
                    calle y el pedido «en camino» sin viaje. Lo que vuelve va
                    por «No se entregó» en la gira. */}
                {p.estado !== "entregado" && p.estado !== "en-camino" && (
                  <button
                    type="button"
                    disabled={guardando}
                    onClick={() => guardar({ pedidos: actual.pedidos.filter((x) => x !== p.id) })}
                    aria-label={`Sacar ${p.numero} del viaje`}
                    className="flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground disabled:opacity-30"
                  >
                    <X className="h-5 w-5" />
                  </button>
                )}
              </span>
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
            <option value="">
              + Sumar un pedido…{grupos.listos.length > 0 ? ` (${grupos.listos.length} listos para cargar)` : ""}
            </option>
            {/* Los listos primero y marcados: el depósito arma el viaje con
                lo que ya se puede cargar (jornada del depósito, 4). */}
            {grupos.listos.length > 0 && (
              <optgroup label="Listos para cargar">
                {grupos.listos.map((p) => (
                  <option key={p.id} value={p.id}>
                    ✓ {p.numero} · {p.cliente} · {p.zona}
                    {p.entregarEl ? ` · ${dia(p.entregarEl)}` : ""}
                  </option>
                ))}
              </optgroup>
            )}
            {grupos.resto.length > 0 && (
              <optgroup label="Todavía no están listos">
                {grupos.resto.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.numero} · {p.cliente} · {p.zona}
                    {p.entregarEl ? ` · ${dia(p.entregarEl)}` : ""} · {ESTADO_DE_LA_PARADA[p.estado] ?? p.estado}
                  </option>
                ))}
              </optgroup>
            )}
          </select>
        </label>
      )}

      <div className="flex flex-wrap items-center gap-2">
        {/* La gira en el teléfono: la carga sumada y cada parada con
            entregado y cobrado (casos de la cuarta tanda, 67). */}
        <Link
          href={`/admin/reparto/viaje/${actual.id}`}
          aria-disabled={paradas.length === 0 || undefined}
          className="boton-accion inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-semibold aria-disabled:pointer-events-none aria-disabled:opacity-40"
        >
          <Truck className="h-5 w-5" aria-hidden />
          Abrir la gira
        </Link>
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
        {/* El «¿Seguro?» de todo el panel (lib/confirmacion.ts): acá era
            un «¿Borrar el viaje? No / Sí, borrar» suelto. */}
        <button
          type="button"
          onClick={() => setBorrando(true)}
          aria-label={`Borrar el viaje del ${dia(actual.fecha)}`}
          className="flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida hover:text-foreground"
        >
          <Trash2 className="h-5 w-5" aria-hidden />
        </button>
      </div>
      <Confirmar
        abierto={borrando}
        alCerrar={() => setBorrando(false)}
        titulo={`¿Borrar el viaje del ${dia(actual.fecha)}?`}
        detalle={paradas.length > 0 ? "Sus pedidos quedan sin viaje." : "No tiene paradas."}
        confirmar="Borrar el viaje"
        irreversible
        pendiente={guardando}
        alConfirmar={() =>
          empezar(async () => {
            const r = await borrarViaje(actual.id);
            if (r.error) toast.error(r.error);
            setBorrando(false);
            router.refresh();
          })
        }
      />
    </article>
  );
}
