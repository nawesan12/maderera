"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Loader2, Minus, PackageX, Plus, Truck } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { anotarFaltante } from "@/app/admin/ventas-actions";
import { MOTIVOS_DE_FALTANTE, propuestaDeFaltante, type MotivoDeFaltante } from "@/lib/pedidos/faltantes";
import { crearTraslado } from "@/app/admin/stock/actions";
import { cantidadConUnidad } from "@/lib/formato";
import { formatearCantidad } from "@/lib/unidades";

/** Lee «2,5» o «2.5»; NaN si no es un número. */
function leer(t: string): number {
  const n = Number(t.trim().replace(",", "."));
  return t.trim() === "" ? NaN : n;
}

/**
 * «Falta algo»: el depósito, preparando el pedido, anota que algo de un
 * renglón no está (roto, no aparece, se contó mal). Es antes de que salga:
 * lo que el cliente reclama después de llevarse es «Le faltó algo».
 *
 * Grande, para el celular o la tablet del depósito, y sin plata: qué,
 * cuánto y por qué.
 */
export function FaltaAlgo({
  pedidoId,
  orderItemId,
  descripcion,
  unidad,
  pendiente,
  enElGalpon,
}: {
  pedidoId: string;
  orderItemId: string;
  descripcion: string;
  unidad: string;
  /** Lo que queda por preparar del renglón (sin lo que ya se anotó que falta). */
  pendiente: number;
  enElGalpon?: number | null;
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [cantidad, setCantidad] = useState("");
  const [motivo, setMotivo] = useState<MotivoDeFaltante | null>(null);
  const [aviso, setAviso] = useState<string | null>(null);
  const [enCurso, empezar] = useTransition();

  function abrir() {
    const p = propuestaDeFaltante(pendiente, enElGalpon);
    setCantidad(formatearCantidad(p.cantidad));
    setMotivo(p.motivo);
    setAviso(null);
    setAbierto(true);
  }

  const n = leer(cantidad);
  const valida = Number.isFinite(n) && n > 0 && n <= pendiente + 0.0005;
  const paso = (d: number) => {
    const base = Number.isFinite(n) ? n : 0;
    const otro = Math.min(pendiente, Math.max(1, Math.round((base + d) * 1000) / 1000));
    setCantidad(formatearCantidad(otro));
  };

  function anotar() {
    if (!valida || !motivo) return;
    setAviso(null);
    empezar(async () => {
      const r = await anotarFaltante(pedidoId, { orderItemId, cantidad: n, motivo });
      if (r.error) {
        setAviso(r.error);
        return;
      }
      toast.success(r.ok ?? "Anotado.");
      setAbierto(false);
      router.refresh();
    });
  }

  if (!(pendiente > 0.0005)) return null;

  return (
    <>
      <button
        type="button"
        onClick={abrir}
        data-falta-algo
        className="inline-flex h-11 items-center gap-1.5 rounded-lg border border-linea px-3 text-base font-medium transition-colors hover:bg-hundida"
      >
        <PackageX className="h-5 w-5" aria-hidden="true" />
        Falta algo
      </button>
      {abierto && (
        <Dialog open onOpenChange={(v) => !v && !enCurso && setAbierto(false)}>
          <DialogContent className="max-h-[92vh] overflow-y-auto sm:max-w-md" aria-describedby={undefined}>
            <DialogHeader>
              <DialogTitle className="text-xl font-bold tracking-tight">Falta de {descripcion}</DialogTitle>
            </DialogHeader>
            <p className="text-base text-texto-2">
              Lleva <span className="tabular font-semibold">{cantidadConUnidad(pendiente, unidad, descripcion)}</span>
              {enElGalpon != null && (
                <>
                  {" · en el galpón "}
                  <span className="tabular font-semibold">{formatearCantidad(Math.max(enElGalpon, 0))}</span>
                </>
              )}
            </p>

            <fieldset className="min-w-0 space-y-2">
              <legend className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Cuántas faltan</legend>
              <div className="flex items-stretch gap-2">
                <button
                  type="button"
                  onClick={() => paso(-1)}
                  aria-label="Una menos"
                  className="inline-flex h-14 w-14 shrink-0 items-center justify-center rounded-xl border border-linea hover:bg-hundida"
                >
                  <Minus className="h-6 w-6" aria-hidden="true" />
                </button>
                <input
                  type="text"
                  inputMode="decimal"
                  value={cantidad}
                  onChange={(e) => setCantidad(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      anotar();
                    }
                  }}
                  aria-label={`Cuánto falta de ${descripcion}`}
                  aria-invalid={cantidad !== "" && !valida}
                  className="tabular h-14 w-full min-w-0 flex-1 rounded-xl border border-linea bg-hundida px-3 text-center text-2xl font-bold aria-[invalid=true]:border-[var(--estado-tinta)]"
                />
                <button
                  type="button"
                  onClick={() => paso(1)}
                  aria-label="Una más"
                  className="inline-flex h-14 w-14 shrink-0 items-center justify-center rounded-xl border border-linea hover:bg-hundida"
                >
                  <Plus className="h-6 w-6" aria-hidden="true" />
                </button>
              </div>
            </fieldset>

            <fieldset className="min-w-0">
              <legend className="mb-2 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Por qué</legend>
              <div className="grid grid-cols-2 gap-2" role="group" aria-label="Por qué falta">
                {MOTIVOS_DE_FALTANTE.map((m) => (
                  <button
                    key={m.valor}
                    type="button"
                    aria-pressed={motivo === m.valor}
                    onClick={() => setMotivo(m.valor)}
                    className={`min-h-14 rounded-xl border px-3 text-base font-semibold transition-colors ${
                      motivo === m.valor ? "border-accion bg-accion text-white" : "border-linea hover:bg-hundida"
                    }`}
                  >
                    {m.texto}
                  </button>
                ))}
              </div>
            </fieldset>

            {aviso && (
              <p role="alert" className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3.5 py-2.5 text-base text-[var(--estado-tinta)]">
                {aviso}
              </p>
            )}
            <button
              type="button"
              disabled={enCurso || !valida || !motivo}
              onClick={anotar}
              className="boton-accion inline-flex h-14 w-full items-center justify-center gap-2 rounded-xl text-lg font-semibold disabled:opacity-50"
            >
              {enCurso && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
              {valida ? `Anotar que faltan ${formatearCantidad(n)}` : "Anotar que falta"}
            </button>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}

/**
 * «Traer de …»: lo libre de esa medida en otra sucursal sale en un traslado
 * hacia la sucursal del pedido, a nombre del pedido: al recibirlo, va primero
 * a él (aunque otro espere esa medida desde antes).
 */
export function TraerDeOtraSucursal({
  pedidoId,
  numero,
  variantId,
  destinoId,
  origenId,
  sucursal,
  cantidad,
  enStock,
  unidad,
  descripcion,
}: {
  pedidoId: string;
  numero: string;
  variantId: string;
  destinoId: string;
  origenId: string;
  sucursal: string;
  /** En la unidad del renglón (lo que se lee). */
  cantidad: number;
  /** Lo mismo en la unidad de stock (lo que mueve el traslado). */
  enStock: number;
  unidad: string;
  descripcion: string;
}) {
  const router = useRouter();
  const [enCurso, empezar] = useTransition();
  const [clave] = useState(() => (typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : String(Date.now())));

  function traer() {
    empezar(async () => {
      const r = await crearTraslado({
        clave,
        origenId,
        destinoId,
        nota: `Para ${numero}`,
        pedidoId,
        renglones: [{ variantId, cantidad: String(enStock) }],
      });
      if (r.error) {
        toast.error(r.error);
        return;
      }
      toast.success(`${r.codigo} salió de ${sucursal}: cuando lo reciban, queda para ${numero}.`);
      router.refresh();
    });
  }

  return (
    <button
      type="button"
      onClick={traer}
      disabled={enCurso}
      className="inline-flex h-11 items-center gap-2 rounded-lg border border-linea px-4 text-base font-medium transition-colors hover:bg-hundida disabled:opacity-50"
    >
      {enCurso ? <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" /> : <Truck className="h-5 w-5" aria-hidden="true" />}
      Traer {cantidadConUnidad(cantidad, unidad, descripcion)} de {sucursal}
    </button>
  );
}
