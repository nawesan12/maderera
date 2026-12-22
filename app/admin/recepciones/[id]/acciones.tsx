"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Check, Loader2, Plus, Search, X } from "lucide-react";
import { formatearMonto, importeDelCampo, importeIlegible, importeParaElCampo, unidadConcordada } from "@/lib/formato";
import { CampoImporte } from "@/components/admin/campo-importe";
import { anularRecepcion, buscarMercaderia, confirmarRecepcion, editarRecepcion, type EstadoRecepcion } from "../actions";

interface Renglon {
  id: string;
  descripcion: string;
  sku: string | null;
  cantidad: number;
  costoUnitario: number;
  /** Lo que faltaba de la orden en este renglón; null sin orden. */
  pendiente?: number | null;
  unidad?: string | null;
}

/** Lo que llegó y no estaba en la orden: otra medida, otro espesor. */
interface Nueva {
  variantId: string;
  descripcion: string;
  unidad: string | null;
  cantidad: string;
}

const texto = (n: number) => (n ? String(n).replace(".", ",") : "0");
const leerCantidad = (t: string) => {
  const n = Number(t.replace(/\./g, "").replace(",", "."));
  return Number.isFinite(n) ? n : NaN;
};

/**
 * El borrador: lo que vino de cada renglón, su costo y el flete, y la
 * confirmación.
 *
 * Quien recibe corrige lo que vino de menos (o en cero, si no vino) y la
 * orden queda parcial sola. Confirmar pide un segundo toque porque mueve el
 * costo promedio y eso no se puede deshacer; el aviso va a todo el ancho y
 * los botones debajo (en el teléfono se leía una palabra por renglón, con el
 * botón encima del texto). Si hay cambios sin guardar, confirmar los guarda
 * primero.
 *
 * Los renglones a $0 se marcan: un cero deja el costo promedio en cero.
 */
export function BorradorDeRecepcion({
  id,
  items,
  gastos,
  veCostos,
  remito: remitoGuardado = "",
  notas: notasGuardadas = "",
}: {
  id: string;
  items: Renglon[];
  gastos: number;
  veCostos: boolean;
  /** El número del remito, si ya está: llega a la tarde o por correo. */
  remito?: string;
  /** Qué pasó con el camión: lo roto, lo que volvió con el chofer. */
  notas?: string;
}) {
  const router = useRouter();
  const [resultado, setResultado] = useState<EstadoRecepcion>({});
  const [enCurso, empezar] = useTransition();
  const [seguro, setSeguro] = useState(false);
  const [cantidades, setCantidades] = useState(() => Object.fromEntries(items.map((i) => [i.id, texto(i.cantidad)])));
  const [costos, setCostos] = useState(() => Object.fromEntries(items.map((i) => [i.id, importeParaElCampo(i.costoUnitario)])));
  const [flete, setFlete] = useState(gastos ? importeParaElCampo(gastos) : "");
  const [nuevas, setNuevas] = useState<Nueva[]>([]);
  const [remito, setRemito] = useState(remitoGuardado);
  const [notas, setNotas] = useState(notasGuardadas);
  const papelesCambiados = remito.trim() !== remitoGuardado.trim() || notas.trim() !== notasGuardadas.trim();

  const cant = (r: Renglon) => leerCantidad(cantidades[r.id] ?? "");
  const costo = (r: Renglon) => importeDelCampo(costos[r.id] ?? "");
  const cambiado =
    papelesCambiados ||
    nuevas.length > 0 ||
    items.some((r) => cant(r) !== r.cantidad || (veCostos && costo(r) !== r.costoUnitario)) ||
    (veCostos && importeDelCampo(flete) !== gastos);
  const ilegible =
    nuevas.some((n) => !(leerCantidad(n.cantidad) > 0)) ||
    items.some((r) => !(cant(r) >= 0)) ||
    (veCostos && (items.some((r) => importeIlegible(costos[r.id] ?? "")) || importeIlegible(flete)));
  const vienen = [...items.filter((r) => cant(r) > 0), ...nuevas];
  const enCero = veCostos ? items.filter((r) => cant(r) > 0 && costo(r) === 0).length : 0;
  /*
   * La diferencia con la orden, a la vista antes de confirmar: el camión
   * trajo 100 de 120 y la pantalla seguía diciendo «de 120» sin más; quien
   * recibe no sabía si lo que faltaba quedaba pedido (objeciones, D-02).
   */
  const diferencia = (r: Renglon) => (r.pendiente != null && cant(r) >= 0 ? cant(r) - r.pendiente : 0);
  const conDiferencia = items.filter((r) => Math.abs(diferencia(r)) > 1e-9);
  const mercaderia = items.reduce((t, r) => t + (cant(r) > 0 ? cant(r) * costo(r) : 0), 0);

  const datos = () => ({
    ...(veCostos ? { gastos: importeDelCampo(flete) } : {}),
    lineas: items.map((r) => ({ id: r.id, cantidad: cant(r), ...(veCostos ? { costoUnitario: costo(r) } : {}) })),
    ...(nuevas.length > 0 ? { nuevas: nuevas.map((n) => ({ variantId: n.variantId, cantidad: leerCantidad(n.cantidad) })) } : {}),
    // Solo si cambiaron: el remito vacío es «sin remito» (casos del depósito, 2 y 3).
    ...(papelesCambiados ? { numeroRemito: remito.trim(), notas: notas.trim() } : {}),
  });

  function guardar(): Promise<boolean> {
    return editarRecepcion(id, datos()).then((r) => {
      setResultado(r);
      if (r.ok) setNuevas([]);
      return Boolean(r.ok);
    });
  }

  return (
    <>
      <section className="tarjeta overflow-hidden">
        <ul className="divide-y divide-linea">
          {items.map((r) => {
            const sale = cant(r) === 0;
            return (
              <li key={r.id} className={`grid gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center ${sale ? "opacity-60" : ""}`}>
                <div className="min-w-0">
                  <p className="text-base font-medium">{r.descripcion}</p>
                  {r.sku ? (
                    <p className="codigo text-sm text-muted-foreground">{r.sku}</p>
                  ) : (
                    // Se borró del catálogo: Go no la deja confirmar, y se
                    // dice antes de contar el camión (objeciones, D-01).
                    <p className="text-sm font-medium text-saldo-debe">Ya no está en el catálogo</p>
                  )}
                </div>
                <div className="flex flex-wrap items-end gap-2">
                  {/* «Vino» arriba del campo y lo que se pidió al lado: se
                      leía «Vino [30]» pegado al borde, sin saber de cuánto
                      (M2S1-077, M2S2-123). */}
                  <label className="block">
                    <span className="block text-sm text-muted-foreground">Vino</span>
                    <span className="mt-0.5 flex items-baseline gap-2">
                      <input
                        inputMode="decimal"
                        value={cantidades[r.id]}
                        aria-label={`Cuánto vino de ${r.descripcion}`}
                        aria-invalid={!(cant(r) >= 0) || undefined}
                        onChange={(e) => setCantidades((p) => ({ ...p, [r.id]: e.target.value }))}
                        className="tabular h-11 w-24 rounded-lg border border-linea bg-background px-2 text-right text-base"
                      />
                      {r.pendiente != null && (
                        // Con ancho mínimo, para que los campos de un renglón
                        // y el de abajo queden en la misma columna aunque uno
                        // diga «de 10 placas» y el otro «de 5 placas».
                        <span className="tabular min-w-[8.5rem] whitespace-nowrap text-base text-muted-foreground">
                          de {texto(r.pendiente)} {unidadConcordada(r.pendiente, r.unidad ?? null, r.descripcion)}
                          {diferencia(r) < 0 && (
                            <span className="estado-espera block text-sm font-semibold">faltan {texto(-diferencia(r))}</span>
                          )}
                          {diferencia(r) > 0 && (
                            <span className="estado-info block text-sm font-semibold">{texto(diferencia(r))} de más</span>
                          )}
                        </span>
                      )}
                    </span>
                  </label>
                  {veCostos && (
                    <label className="block">
                      <span className="block text-sm text-muted-foreground">Costo neto</span>
                      <CampoImporte
                        valor={costos[r.id]}
                        alCambiar={(v) => setCostos((p) => ({ ...p, [r.id]: v }))}
                        aria-label={`Costo de ${r.descripcion}`}
                        className={`tabular mt-0.5 h-11 w-32 rounded-lg border border-linea bg-background px-2 text-right text-base ${
                          !sale && costo(r) === 0 ? "ring-2 ring-saldo-debe" : ""
                        }`}
                      />
                    </label>
                  )}
                </div>
              </li>
            );
          })}
          {nuevas.map((n, i) => (
            <li key={n.variantId} className="grid gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
              <div className="min-w-0">
                <p className="text-base font-medium">{n.descripcion}</p>
                <p className="estado-info text-sm font-medium text-[var(--estado-tinta)]">No estaba en la orden</p>
              </div>
              <div className="flex items-end gap-2">
                <label className="block">
                  <span className="block text-sm text-muted-foreground">Vino</span>
                  <input
                    inputMode="decimal"
                    autoFocus
                    value={n.cantidad}
                    aria-label={`Cuánto vino de ${n.descripcion}`}
                    aria-invalid={(n.cantidad !== "" && !(leerCantidad(n.cantidad) > 0)) || undefined}
                    onChange={(e) => setNuevas((p) => p.map((x, j) => (j === i ? { ...x, cantidad: e.target.value } : x)))}
                    className="tabular mt-0.5 h-11 w-24 rounded-lg border border-linea bg-background px-2 text-right text-base"
                  />
                </label>
                <button
                  type="button"
                  onClick={() => setNuevas((p) => p.filter((_, j) => j !== i))}
                  aria-label={`Sacar ${n.descripcion}`}
                  className="inline-flex h-11 w-11 items-center justify-center rounded-lg text-muted-foreground hover:bg-hundida"
                >
                  <X className="h-5 w-5" aria-hidden="true" />
                </button>
              </div>
            </li>
          ))}
        </ul>
        <OtraMercaderia
          yaEstan={[...nuevas.map((n) => n.variantId)]}
          alElegir={(m) => setNuevas((p) => [...p, { ...m, cantidad: "" }])}
        />
        {veCostos && (
          <div className="grid gap-3 border-t border-linea px-4 py-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end">
            <label className="block">
              <span className="block text-sm text-muted-foreground">Flete y gastos</span>
              <CampoImporte
                valor={flete}
                alCambiar={setFlete}
                className="tabular mt-0.5 h-11 w-full rounded-lg border border-linea bg-background px-2 text-right text-base sm:w-40"
              />
            </label>
            <p className="text-right">
              <span className="block text-sm text-muted-foreground">Neto total</span>
              <span className="tabular text-xl font-bold">{formatearMonto(mercaderia + importeDelCampo(flete))}</span>
            </p>
          </div>
        )}
      </section>

      {/* El remito que llega después y lo que pasó con el camión (casos del
          depósito, 2 y 3): sin remito se recibe igual, y lo roto se deja
          fuera de «Vino» y se anota acá. */}
      <section className="tarjeta grid gap-3 p-5 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)]">
        <label className="block">
          <span className="block text-sm text-muted-foreground">N.º de remito</span>
          <input
            value={remito}
            onChange={(e) => setRemito(e.target.value)}
            maxLength={60}
            placeholder="Sin remito"
            className="codigo mt-0.5 h-11 w-full rounded-lg border border-linea bg-background px-3 text-base placeholder:font-sans"
          />
        </label>
        <label className="block">
          <span className="block text-sm text-muted-foreground">Qué pasó</span>
          <input
            value={notas}
            onChange={(e) => setNotas(e.target.value)}
            maxLength={1000}
            placeholder="Ej.: 2 placas rotas, volvieron con el chofer"
            className="mt-0.5 h-11 w-full rounded-lg border border-linea bg-background px-3 text-base"
          />
        </label>
      </section>

      <section className="tarjeta space-y-3 p-5">
        <p className="estado-espera text-base font-medium">Todavía no entró al stock.</p>
        {(resultado.error || resultado.ok) && (
          <p className={`text-base ${resultado.error ? "text-saldo-debe" : "text-saldo-favor"}`} role="status">
            {resultado.error ?? resultado.ok}
          </p>
        )}

        {seguro ? (
          <div className="space-y-3">
            <p className="text-base">
              {/* Al depósito, que no ve precios, no se le habla de costo ni
                  de deuda (M4-083). */}
              {veCostos ? (
                <>
                  Entra el stock, se mezcla el costo promedio y sube la deuda. <strong>El costo no se puede revertir.</strong>
                </>
              ) : (
                <>
                  Entra al stock. <strong>No se puede deshacer.</strong>
                </>
              )}
              {conDiferencia.some((r) => diferencia(r) < 0) && (
                <span className="mt-1 block">
                  Lo que falta queda pendiente en la orden:{" "}
                  {conDiferencia
                    .filter((r) => diferencia(r) < 0)
                    .map((r) => `${texto(-diferencia(r))} de ${r.descripcion}`)
                    .join(", ")}
                  .
                </span>
              )}
              {enCero > 0 && (
                <strong className="estado-problema mt-1 block">
                  {enCero === 1 ? "1 renglón a $0" : `${enCero} renglones a $0`}
                </strong>
              )}
            </p>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() =>
                  empezar(async () => {
                    // Una sola acción: guarda y confirma, y trae la pantalla
                    // confirmada en la misma respuesta.
                    const r = await confirmarRecepcion(id, cambiado ? datos() : undefined);
                    setResultado(r);
                    setSeguro(false);
                    if (r.ok) router.refresh();
                  })
                }
                disabled={enCurso}
                className="boton-accion inline-flex h-12 flex-1 items-center justify-center gap-2 rounded-xl px-5 text-base font-semibold disabled:opacity-60 sm:flex-none"
              >
                {enCurso ? <Loader2 className="h-4 w-4 animate-spin" /> : <Check className="h-4 w-4" />}
                Sí, confirmar
              </button>
              <button
                type="button"
                onClick={() => setSeguro(false)}
                className="h-12 flex-1 rounded-xl border border-linea px-4 text-base sm:flex-none"
              >
                Volver
              </button>
            </div>
          </div>
        ) : (
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setSeguro(true)}
              disabled={ilegible || vienen.length === 0}
              className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl px-5 text-base font-semibold disabled:opacity-50 sm:w-auto"
            >
              <Check className="h-4 w-4" />
              Confirmar la recepción
            </button>
            {cambiado && (
              <button
                type="button"
                disabled={enCurso || ilegible || vienen.length === 0}
                onClick={() =>
                  empezar(async () => {
                    if (await guardar()) router.refresh();
                  })
                }
                className="tarjeta-hundida inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl px-5 text-base font-medium disabled:opacity-50 sm:w-auto"
              >
                {enCurso && <Loader2 className="h-4 w-4 animate-spin" />}
                Guardar los cambios
              </button>
            )}
          </div>
        )}
      </section>
    </>
  );
}

/**
 * «Vino otra cosa»: el proveedor mandó otra medida u otro espesor que el de
 * la orden (casos del equipo, 23). Se busca y se suma con lo que vino; el
 * renglón de la orden se deja en lo que llegó de verdad (o en cero), y lo
 * que falta queda esperando en la orden.
 */
function OtraMercaderia({
  yaEstan,
  alElegir,
}: {
  yaEstan: string[];
  alElegir: (m: { variantId: string; descripcion: string; unidad: string | null }) => void;
}) {
  const [abierto, setAbierto] = useState(false);
  const [consulta, setConsulta] = useState("");
  const [resultados, setResultados] = useState<Awaited<ReturnType<typeof buscarMercaderia>>>([]);
  const [buscando, empezar] = useTransition();

  function buscar(t: string) {
    setConsulta(t);
    if (t.trim().length < 2) {
      setResultados([]);
      return;
    }
    empezar(async () => setResultados(await buscarMercaderia(t)));
  }

  if (!abierto) {
    return (
      <div className="border-t border-linea px-4 py-3">
        <button
          type="button"
          onClick={() => setAbierto(true)}
          className="inline-flex h-11 items-center gap-2 rounded-lg bg-hundida px-3.5 text-base font-medium hover:bg-muted"
        >
          <Plus className="h-5 w-5" aria-hidden="true" />
          Vino otra cosa
        </button>
      </div>
    );
  }
  return (
    <div className="space-y-2 border-t border-linea px-4 py-3">
      <div className="flex gap-2">
        <label className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <input
            autoFocus
            value={consulta}
            onChange={(e) => buscar(e.target.value)}
            aria-label="Qué llegó"
            placeholder="Qué llegó: nombre o medida"
            className="h-11 w-full rounded-lg border border-linea bg-background pl-10 pr-3 text-base"
          />
        </label>
        <button
          type="button"
          onClick={() => {
            setAbierto(false);
            setConsulta("");
            setResultados([]);
          }}
          className="h-11 shrink-0 rounded-lg px-3 text-base font-medium text-muted-foreground hover:bg-hundida"
        >
          Listo
        </button>
      </div>
      {buscando && <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" aria-hidden="true" />}
      {resultados.length > 0 && (
        <ul className="divide-y divide-linea overflow-hidden rounded-lg border border-linea">
          {resultados
            .filter((m) => !yaEstan.includes(m.variantId))
            .slice(0, 8)
            .map((m) => (
              <li key={m.variantId}>
                <button
                  type="button"
                  onClick={() => {
                    alElegir({
                      variantId: m.variantId,
                      descripcion: [m.producto, m.variante].filter(Boolean).join(" "),
                      unidad: m.unidad ?? null,
                    });
                    setConsulta("");
                    setResultados([]);
                    setAbierto(false);
                  }}
                  className="flex min-h-11 w-full items-center gap-3 px-3 py-2 text-left text-base hover:bg-hundida"
                >
                  <Plus className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <span className="min-w-0 flex-1">
                    {m.producto} <span className="text-muted-foreground">{m.variante}</span>
                  </span>
                </button>
              </li>
            ))}
        </ul>
      )}
      {consulta.trim().length >= 2 && !buscando && resultados.length === 0 && (
        <p className="text-base text-muted-foreground">Sin resultados</p>
      )}
    </div>
  );
}

/** Anular: el stock vuelve atrás y la deuda se acredita; el costo promedio queda. */
export function AnularRecepcion({ id }: { id: string }) {
  const router = useRouter();
  const [resultado, setResultado] = useState<EstadoRecepcion>({});
  const [enCurso, empezar] = useTransition();
  const [motivo, setMotivo] = useState("");
  return (
    <details className="tarjeta p-5">
      <summary className="cursor-pointer text-base text-muted-foreground">Anular esta recepción</summary>
      <div className="mt-3 flex flex-wrap gap-2">
        <input
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          placeholder="Motivo"
          className="h-11 min-w-0 flex-1 rounded-lg border border-linea bg-background px-3 text-base"
        />
        <button
          type="button"
          onClick={() =>
            empezar(async () => {
              const r = await anularRecepcion(id, motivo);
              setResultado(r);
              if (r.ok) router.refresh();
            })
          }
          disabled={enCurso || !motivo.trim()}
          className="h-11 shrink-0 rounded-lg border border-linea px-4 text-base font-medium disabled:opacity-50"
        >
          Anular
        </button>
      </div>
      {(resultado.error || resultado.ok) && (
        <p className={`mt-2 text-base ${resultado.error ? "text-saldo-debe" : "text-saldo-favor"}`}>{resultado.error ?? resultado.ok}</p>
      )}
      {/* El costo promedio queda como quedó: revertir la mezcla exigiría
          recalcular todas las recepciones posteriores de esa mercadería. */}
      <p className="mt-2 text-sm text-muted-foreground">El stock vuelve atrás y la deuda se acredita. El costo promedio no se toca.</p>
    </details>
  );
}
