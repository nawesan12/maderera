"use client";

import { BotonEscanear } from "@/components/escanear-codigo";
import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { conSenal, SIN_SENAL } from "@/lib/sin-senal";
import { Check, Loader2, Search, X } from "lucide-react";
import { buscarMedidas, type MedidaEncontrada } from "@/app/admin/stock/actions";
import { unidadConcordada } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";
import { contar, terminarSector } from "../../actions";

interface Contado {
  variantId: string;
  producto: string;
  medida: string;
  sku: string;
  unidad: string;
  cantidad: number;
  quien: string | null;
}

interface Elegida {
  id: string;
  producto: string;
  medida: string;
  sku: string;
  unidad: string;
}

/**
 * La pantalla de contar (casos, 57): un buscador arriba (el lector de código
 * escribe en él), un toque elige la medida, se escribe cuánto hay y se anota.
 * Volver a anotar una medida corrige lo de este sector.
 */
export function ContarSector({
  id,
  sector,
  abierto,
  terminado,
  conteos,
}: {
  id: string;
  sector: string;
  abierto: boolean;
  terminado: boolean;
  conteos: Contado[];
}) {
  const router = useRouter();
  const [busqueda, setBusqueda] = useState("");
  const [encontradas, setEncontradas] = useState<MedidaEncontrada[]>([]);
  const [buscando, setBuscando] = useState(false);
  const [elegida, setElegida] = useState<Elegida | null>(null);
  const [cantidad, setCantidad] = useState("");
  const [pendiente, empezar] = useTransition();
  const buscador = useRef<HTMLInputElement>(null);
  const campo = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const t = busqueda.trim();
    if (t.length < 2) return;
    let vigente = true;
    const espera = setTimeout(async () => {
      setBuscando(true);
      const r = await buscarMedidas(t);
      if (!vigente) return;
      setBuscando(false);
      setEncontradas(r);
      // El lector de código trae una sola: se elige sola.
      if (r.length === 1 && (r[0].codigo === t || r[0].sku === t)) elegir(r[0]);
    }, 250);
    return () => {
      vigente = false;
      clearTimeout(espera);
    };
  }, [busqueda]);

  function elegir(m: Elegida, ya?: number) {
    setElegida({ id: m.id, producto: m.producto, medida: m.medida, sku: m.sku, unidad: m.unidad });
    setCantidad(ya !== undefined ? String(ya).replace(".", ",") : "");
    setTimeout(() => campo.current?.focus(), 0);
  }

  function anotar(valor: string | null) {
    if (!elegida) return;
    empezar(async () => {
      // En el fondo del galpón se corta el wifi: lo contado queda escrito
      // para volver a tocar (E-19).
      const r = await conSenal(() => contar(id, sector, elegida.id, valor));
      if (r.error) {
        toast.error(r.error);
        return;
      }
      toast.success(r.ok ?? "Anotado.");
      setElegida(null);
      setCantidad("");
      setBusqueda("");
      setEncontradas([]);
      router.refresh();
      buscador.current?.focus();
    });
  }

  function marcar(valor: boolean) {
    empezar(async () => {
      const r = await conSenal(() => terminarSector(id, sector, valor));
      if (r.error) toast.error(r.error);
      else toast.success(r.ok ?? "Listo.");
      if (r.error !== SIN_SENAL) router.refresh();
    });
  }

  const yaContada = (variante: string) => conteos.find((c) => c.variantId === variante);
  const cuanto = (c: { cantidad: number; unidad: string; producto: string; medida: string }) =>
    `${formatearCantidad(c.cantidad)} ${unidadConcordada(c.cantidad, c.unidad, `${c.producto} ${c.medida}`)}`;

  return (
    <div className="space-y-6">
      {abierto && (
        <>
          {elegida ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                anotar(cantidad.trim());
              }}
              className="tarjeta-atencion space-y-4 rounded-xl p-5"
            >
              <div className="flex items-start justify-between gap-3">
                <p className="min-w-0">
                  <span className="block text-lg font-semibold">
                    {elegida.producto} {elegida.medida}
                  </span>
                  <span className="codigo text-sm text-muted-foreground">{elegida.sku}</span>
                </p>
                <button
                  type="button"
                  onClick={() => setElegida(null)}
                  aria-label="Elegir otra"
                  className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg hover:bg-muted"
                >
                  <X className="h-5 w-5" aria-hidden="true" />
                </button>
              </div>
              <label className="block">
                <span className="mb-1 block text-base font-medium">Cuántas hay en este sector</span>
                <input
                  ref={campo}
                  value={cantidad}
                  onChange={(e) => setCantidad(e.target.value)}
                  inputMode="decimal"
                  enterKeyHint="done"
                  autoComplete="off"
                  className="tabular h-14 w-full rounded-lg border bg-background px-4 text-2xl font-semibold"
                />
              </label>
              <div className="flex flex-wrap gap-2">
                <button
                  type="submit"
                  disabled={pendiente || cantidad.trim() === ""}
                  className="boton-accion inline-flex h-12 flex-1 items-center justify-center gap-2 rounded-lg px-5 text-base font-semibold disabled:opacity-50"
                >
                  {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
                  Anotar
                </button>
                {yaContada(elegida.id) && (
                  <button
                    type="button"
                    disabled={pendiente}
                    onClick={() => anotar(null)}
                    className="inline-flex h-12 items-center justify-center rounded-lg border px-4 text-base font-medium hover:bg-muted"
                  >
                    Sacar de este sector
                  </button>
                )}
              </div>
            </form>
          ) : (
            <div>
              <label htmlFor="contar-buscar" className="sr-only">
                Buscar producto o escanear el código
              </label>
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
                <input
                  id="contar-buscar"
                  ref={buscador}
                  value={busqueda}
                  onChange={(e) => {
                    setBusqueda(e.target.value);
                    if (e.target.value.trim().length < 2) setEncontradas([]);
                  }}
                  placeholder="Buscar o escanear"
                  autoComplete="off"
                  enterKeyHint="search"
                  className="h-14 w-full rounded-xl border bg-background pl-11 pr-24 text-lg"
                />
                {buscando && (
                  <Loader2 className="absolute right-14 top-1/2 h-5 w-5 -translate-y-1/2 animate-spin text-muted-foreground" aria-hidden="true" />
                )}
                {/* La cámara del teléfono como lector (casos de la cuarta tanda, 76). */}
                <BotonEscanear className="absolute right-1.5 top-1/2 -translate-y-1/2" alLeer={(codigo) => setBusqueda(codigo)} />
              </div>
              {encontradas.length > 0 && (
                <ul className="tarjeta mt-2 divide-y overflow-hidden rounded-xl">
                  {encontradas.map((m) => {
                    const ya = yaContada(m.id);
                    return (
                      <li key={m.id}>
                        <button
                          type="button"
                          onClick={() => elegir(m, ya?.cantidad)}
                          className="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted"
                        >
                          <span className="min-w-0 flex-1">
                            <span className="block text-base">
                              {m.producto} {m.medida}
                            </span>
                            <span className="codigo block text-sm text-muted-foreground">{m.sku}</span>
                          </span>
                          {ya && <span className="tabular shrink-0 text-base font-semibold">{cuanto({ ...ya })}</span>}
                        </button>
                      </li>
                    );
                  })}
                </ul>
              )}
              {busqueda.trim().length >= 2 && !buscando && encontradas.length === 0 && (
                <p className="mt-2 px-1 text-base text-muted-foreground">Nada con «{busqueda.trim()}».</p>
              )}
            </div>
          )}
        </>
      )}

      <section aria-labelledby="contado">
        <h2 id="contado" className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
          Contado acá · {conteos.length}
        </h2>
        {conteos.length === 0 ? (
          <p className="tarjeta-hundida rounded-xl px-4 py-4 text-base text-muted-foreground">Todavía nada.</p>
        ) : (
          <ul className="tarjeta divide-y overflow-hidden rounded-xl">
            {conteos.map((c) => (
              <li key={c.variantId}>
                <button
                  type="button"
                  disabled={!abierto}
                  onClick={() => elegir({ id: c.variantId, producto: c.producto, medida: c.medida, sku: c.sku, unidad: c.unidad }, c.cantidad)}
                  className="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left enabled:hover:bg-muted"
                >
                  <span className="min-w-0 flex-1">
                    <span className="block text-base">
                      {c.producto} {c.medida}
                    </span>
                    {c.quien && <span className="block text-sm text-muted-foreground">{c.quien}</span>}
                  </span>
                  <span className="tabular shrink-0 text-lg font-semibold">{cuanto(c)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      {abierto && (
        <button
          type="button"
          disabled={pendiente}
          onClick={() => marcar(!terminado)}
          className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-lg border px-5 text-base font-semibold hover:bg-muted"
        >
          {!terminado && <Check className="h-5 w-5 text-brand-green" aria-hidden="true" />}
          {terminado ? "Volver a abrir este sector" : "Terminé este sector"}
        </button>
      )}
    </div>
  );
}
