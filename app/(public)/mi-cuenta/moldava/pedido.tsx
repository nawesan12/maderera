"use client";

import { useMemo, useState, useTransition } from "react";
import Link from "next/link";
import { CheckCircle2, Loader2, Minus, Plus, Search, Store, Truck } from "lucide-react";
import { formatearMonto } from "@/lib/formato";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { PEDIDO_MAYORISTA } from "@/lib/sitio/editables/cuenta";
import type { CatalogoMayorista } from "@/lib/dal/mayorista";
import { mandarPedidoMayorista } from "./actions";

type Textos = TextosDe<typeof PEDIDO_MAYORISTA>;
type Producto = CatalogoMayorista["productos"][number];

const sinTildes = (s: string) =>
  s
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase();

/** Redondea a centavos como Go (ventas.ACentavos). */
const centavos = (n: number) => Math.round(n * 100) / 100;

/**
 * El pedido mayorista: la lista de Moldava con los precios del revendedor,
 * las cantidades a mano y la barra de abajo con el total contra el mínimo.
 * Después, la entrega (la gira del camión o el retiro) y listo.
 */
export function PedidoMayorista({ catalogo, textos: tx }: { catalogo: CatalogoMayorista; textos: Textos }) {
  const [cantidades, setCantidades] = useState<Record<string, number>>({});
  const [busqueda, setBusqueda] = useState("");
  const [paso, setPaso] = useState<"lista" | "entrega">("lista");
  const [entrega, setEntrega] = useState<"envio" | "retiro">("envio");
  const [direccion, setDireccion] = useState(catalogo.direccion ?? "");
  const [notas, setNotas] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [listo, setListo] = useState<{ numero: string; total: number } | null>(null);
  const [mandando, empezar] = useTransition();

  const porId = useMemo(() => new Map(catalogo.productos.map((p) => [p.varianteId, p])), [catalogo.productos]);
  const elegidos = Object.entries(cantidades)
    .filter(([, n]) => n > 0)
    .map(([id, n]) => ({ producto: porId.get(id)!, cantidad: n }))
    .filter((x) => x.producto && x.producto.precio != null);
  const total = centavos(elegidos.reduce((t, x) => t + centavos(x.cantidad * (x.producto.precio ?? 0)), 0));
  const faltan = centavos(Math.max(catalogo.pedidoMinimo - total, 0));
  const unidades = elegidos.reduce((t, x) => t + x.cantidad, 0);

  const grupos = useMemo(() => {
    const q = sinTildes(busqueda.trim());
    const visibles = q
      ? catalogo.productos.filter((p) => sinTildes(`${p.producto} ${p.medida} ${p.sku} ${p.rubro}`).includes(q))
      : catalogo.productos;
    const m = new Map<string, Producto[]>();
    for (const p of visibles) m.set(p.rubro, [...(m.get(p.rubro) ?? []), p]);
    return [...m.entries()];
  }, [busqueda, catalogo.productos]);

  const fijar = (id: string, n: number) =>
    setCantidades((c) => ({ ...c, [id]: Math.max(0, Math.min(100000, Math.trunc(Number.isFinite(n) ? n : 0))) }));

  function mandar() {
    setError(null);
    empezar(async () => {
      const r = await mandarPedidoMayorista({
        renglones: elegidos.map((x) => ({ varianteId: x.producto.varianteId, cantidad: x.cantidad })),
        entrega,
        direccion,
        notas,
      });
      if (r.error) setError(r.error);
      else if (r.numero) {
        setListo({ numero: r.numero, total: r.total ?? total });
        setCantidades({});
      }
    });
  }

  if (listo) {
    return (
      <div className="rounded-2xl superficie px-6 py-12 text-center">
        <CheckCircle2 className="mx-auto h-12 w-12 text-saldo-favor" aria-hidden="true" />
        <h1 className="mt-4 text-2xl font-bold tracking-tight">{tx.listo}</h1>
        <p className="tabular mt-2 text-lg font-semibold">
          {listo.numero} · {formatearMonto(listo.total)}
        </p>
        <p className="mx-auto mt-1 max-w-sm text-base text-texto-2">{tx.listoTexto}</p>
        <Link
          href="/mi-cuenta/pedidos"
          className="mt-6 inline-flex h-12 items-center rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
        >
          {tx.verPedidos}
        </Link>
      </div>
    );
  }

  const cabecera = (
    <header className="space-y-1">
      <h1 className="text-2xl font-bold tracking-tight">{tx.titulo}</h1>
      {catalogo.pedidoMinimo > 0 && (
        <p className="text-base text-texto-2">
          {tx.minimo} <span className="tabular font-semibold text-foreground">{formatearMonto(catalogo.pedidoMinimo)}</span>
        </p>
      )}
    </header>
  );

  if (paso === "entrega") {
    return (
      <div className="space-y-6">
        {cabecera}
        <section className="space-y-4 rounded-2xl superficie p-5">
          <fieldset className="grid gap-3 sm:grid-cols-2">
            <legend className="sr-only">Entrega</legend>
            {(
              [
                { valor: "envio", texto: tx.envio, icono: Truck },
                { valor: "retiro", texto: tx.retiro, icono: Store },
              ] as const
            ).map((o) => (
              <label
                key={o.valor}
                className={`flex min-h-14 cursor-pointer items-center gap-3 rounded-[12px] px-4 py-3 text-base font-semibold transition-colors ${
                  entrega === o.valor ? "bg-card shadow-[inset_0_0_0_2px_var(--color-accion)]" : "bg-hundida text-texto-2"
                }`}
              >
                <input
                  type="radio"
                  name="entrega"
                  value={o.valor}
                  checked={entrega === o.valor}
                  onChange={() => setEntrega(o.valor)}
                  className="sr-only"
                />
                <o.icono className="h-5 w-5 shrink-0" aria-hidden="true" />
                {o.texto}
              </label>
            ))}
          </fieldset>
          {entrega === "envio" && (
            <label className="block">
              <span className="text-base font-medium">{tx.direccion}</span>
              <input
                value={direccion}
                onChange={(e) => setDireccion(e.target.value)}
                maxLength={300}
                autoComplete="street-address"
                className="mt-1.5 h-12 w-full rounded-[10px] bg-hundida px-3.5 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion"
              />
            </label>
          )}
          <label className="block">
            <span className="text-base font-medium">{tx.notas}</span>
            <textarea
              value={notas}
              onChange={(e) => setNotas(e.target.value)}
              maxLength={1000}
              rows={3}
              className="mt-1.5 w-full rounded-[10px] bg-hundida px-3.5 py-3 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion"
            />
          </label>
        </section>

        <section className="rounded-2xl superficie">
          <ul className="divide-y divide-[var(--linea-suave)]">
            {elegidos.map((x) => (
              <li key={x.producto.varianteId} className="flex items-baseline justify-between gap-4 px-5 py-3 text-base">
                <span className="min-w-0">
                  <span className="tabular font-semibold">{x.cantidad} ×</span> {x.producto.producto}{" "}
                  <span className="text-texto-2">{x.producto.medida}</span>
                </span>
                <span className="tabular shrink-0 font-semibold">
                  {formatearMonto(centavos(x.cantidad * (x.producto.precio ?? 0)))}
                </span>
              </li>
            ))}
          </ul>
          <p className="flex items-baseline justify-between border-t border-[var(--linea-suave)] px-5 py-4 text-lg font-bold">
            <span>Total</span>
            <span className="tabular">{formatearMonto(total)}</span>
          </p>
        </section>

        {error && (
          <p role="alert" className="text-base font-medium text-destructive">
            {error}
          </p>
        )}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <button
            type="button"
            onClick={() => {
              setPaso("lista");
              window.scrollTo({ top: 0 });
            }}
            className="inline-flex h-12 items-center justify-center rounded-[10px] px-5 text-base font-semibold text-texto-2 transition-colors hover:bg-hundida hover:text-foreground"
          >
            {tx.volver}
          </button>
          <button
            type="button"
            onClick={mandar}
            disabled={mandando || (entrega === "envio" && direccion.trim() === "")}
            className="inline-flex h-12 items-center justify-center gap-2 rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
          >
            {mandando && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
            {tx.mandar}
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-5 pb-28">
      {cabecera}

      <label className="relative block">
        <span className="sr-only">{tx.buscar}</span>
        <Search className="pointer-events-none absolute left-3.5 top-1/2 h-5 w-5 -translate-y-1/2 text-texto-3" aria-hidden="true" />
        <input
          type="search"
          value={busqueda}
          onChange={(e) => setBusqueda(e.target.value)}
          placeholder={tx.buscar}
          className="h-12 w-full rounded-[10px] bg-hundida pl-11 pr-3.5 text-base shadow-[inset_0_2px_4px_rgb(60_50_40_/_0.08)] outline-none focus-visible:ring-2 focus-visible:ring-accion"
        />
      </label>

      {grupos.map(([rubro, productos]) => (
        <section key={rubro} aria-labelledby={`rubro-${rubro}`}>
          <h2 id={`rubro-${rubro}`} className="mb-2 text-lg font-bold">
            {rubro}
          </h2>
          <ul className="divide-y divide-[var(--linea-suave)] rounded-2xl superficie">
            {productos.map((p) => {
              const n = cantidades[p.varianteId] ?? 0;
              return (
                <li key={p.varianteId} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3">
                  <div className="min-w-0 flex-1 basis-48">
                    <p className="text-base font-semibold leading-snug">{p.producto}</p>
                    <p className="text-[15px] text-texto-2">
                      {p.medida}
                      {p.sku ? <span className="tabular text-texto-3"> · {p.sku}</span> : null}
                    </p>
                  </div>
                  {p.precio == null ? (
                    <p className="text-base text-texto-3">{tx.consultar}</p>
                  ) : (
                    <div className="flex items-center gap-3">
                      <p className="tabular min-w-[6.5rem] text-right text-base font-semibold">{formatearMonto(p.precio)}</p>
                      <div className="flex items-center rounded-[10px] bg-hundida">
                        <button
                          type="button"
                          onClick={() => fijar(p.varianteId, n - 1)}
                          disabled={n === 0}
                          aria-label={`Uno menos de ${p.producto} ${p.medida}`}
                          className="inline-flex h-11 w-11 items-center justify-center rounded-[10px] text-foreground disabled:opacity-35"
                        >
                          <Minus className="h-5 w-5" aria-hidden="true" />
                        </button>
                        <input
                          inputMode="numeric"
                          aria-label={`Cantidad de ${p.producto} ${p.medida}`}
                          value={n === 0 ? "" : String(n)}
                          placeholder="0"
                          onChange={(e) => fijar(p.varianteId, Number(e.target.value.replace(/\D/g, "")))}
                          className="tabular h-11 w-14 bg-transparent text-center text-base font-semibold outline-none focus-visible:ring-2 focus-visible:ring-accion"
                        />
                        <button
                          type="button"
                          onClick={() => fijar(p.varianteId, n + 1)}
                          aria-label={`Uno más de ${p.producto} ${p.medida}`}
                          className="inline-flex h-11 w-11 items-center justify-center rounded-[10px] text-foreground"
                        >
                          <Plus className="h-5 w-5" aria-hidden="true" />
                        </button>
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      ))}

      {/* La barra de abajo: el total contra el mínimo, siempre a la vista. */}
      <div className="fixed inset-x-0 bottom-0 z-30 border-t border-[var(--linea-suave)] bg-card/95 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3 sm:px-6">
          <div className="min-w-0">
            <p className="tabular text-xl font-bold leading-tight">{formatearMonto(total)}</p>
            <p className="text-[15px] text-texto-2">
              {faltan > 0 ? (
                <>
                  {tx.faltan} <span className="tabular font-semibold">{formatearMonto(faltan)}</span>
                </>
              ) : (
                `${unidades} ${unidades === 1 ? "unidad" : "unidades"}`
              )}
            </p>
          </div>
          <button
            type="button"
            onClick={() => {
              setPaso("entrega");
              window.scrollTo({ top: 0 });
            }}
            disabled={elegidos.length === 0 || faltan > 0}
            className="inline-flex h-12 items-center rounded-[10px] bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-50"
          >
            {tx.seguir}
          </button>
        </div>
      </div>
    </div>
  );
}
