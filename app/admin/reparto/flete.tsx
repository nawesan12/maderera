"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Check, Loader2, Receipt } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { CampoImporte } from "@/components/admin/campo-importe";
import { formatearMonto, importeDelCampo, importeIlegible, importeParaElCampo } from "@/lib/formato";
import { cargarGasto } from "@/app/admin/compras/gastos/actions";

export interface FleteDelViaje {
  flete: "propio" | "tercerizado";
  fletero: string;
  costoFlete: number | null;
  gastoId: string | null;
}

/**
 * El flete del viaje (casos de la cuarta tanda, 80): camión propio o un
 * fletero de afuera con lo que se le paga. Lo que se le paga va a Gastos
 * (la carga de siempre, una sola vez por viaje); lo que se le cobra al
 * cliente es el envío de cada pedido.
 */
export function FleteDelViaje({
  viajeId,
  fecha,
  valor,
  guardando,
  alCambiar,
  anotaGastos,
  sucursales,
}: {
  viajeId: string;
  /** «2026-12-01»: el día del gasto. */
  fecha: string;
  valor: FleteDelViaje;
  guardando: boolean;
  alCambiar: (cambio: Partial<FleteDelViaje>) => void;
  anotaGastos: boolean;
  sucursales: { id: string; nombre: string }[];
}) {
  const [costo, setCosto] = useState(valor.costoFlete != null ? importeParaElCampo(valor.costoFlete) : "");
  const [anotando, setAnotando] = useState(false);
  const anotado = Boolean(valor.gastoId);
  const opcion = (activo: boolean) =>
    `inline-flex h-11 flex-1 items-center justify-center rounded-lg px-3 text-base font-medium transition-colors ${
      activo ? "boton-accion" : "border border-linea hover:bg-hundida"
    }`;
  const campo = "h-11 w-full rounded-xl border border-linea bg-background px-3 text-base";

  return (
    <div className="space-y-3">
      <div role="group" aria-label="Flete" className="flex gap-2">
        <button
          type="button"
          aria-pressed={valor.flete === "propio"}
          disabled={guardando || anotado}
          onClick={() => valor.flete !== "propio" && alCambiar({ flete: "propio", costoFlete: null })}
          className={opcion(valor.flete === "propio")}
        >
          Camión propio
        </button>
        <button
          type="button"
          aria-pressed={valor.flete === "tercerizado"}
          disabled={guardando || anotado}
          onClick={() => valor.flete !== "tercerizado" && alCambiar({ flete: "tercerizado" })}
          className={opcion(valor.flete === "tercerizado")}
        >
          Flete de afuera
        </button>
      </div>

      {valor.flete === "tercerizado" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block">
            <span className="text-sm font-medium text-muted-foreground">Fletero</span>
            <input
              defaultValue={valor.fletero}
              placeholder="Quién lo lleva"
              maxLength={120}
              onBlur={(e) => e.target.value.trim() !== valor.fletero && alCambiar({ fletero: e.target.value.trim() })}
              className={`${campo} mt-1`}
            />
          </label>
          <label className="block">
            <span className="text-sm font-medium text-muted-foreground">Le pagamos</span>
            <CampoImporte
              valor={costo}
              alCambiar={setCosto}
              disabled={anotado}
              placeholder="0"
              onBlur={() => {
                if (importeIlegible(costo) || costo.trim() === "") return;
                const n = importeDelCampo(costo);
                if (n !== valor.costoFlete) alCambiar({ costoFlete: n });
              }}
              className={`${campo} tabular mt-1 text-right`}
            />
          </label>
        </div>
      )}

      {valor.flete === "tercerizado" && (valor.costoFlete ?? 0) > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          {anotado ? (
            <Link
              href="/admin/compras/gastos"
              className="estado-ok inline-flex min-h-11 items-center gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 text-base font-medium"
            >
              <Check className="h-5 w-5" aria-hidden />
              Gasto anotado: {formatearMonto(valor.costoFlete ?? 0)}
            </Link>
          ) : anotaGastos ? (
            <button
              type="button"
              disabled={guardando}
              onClick={() => setAnotando(true)}
              className="tarjeta-hundida inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-semibold disabled:opacity-50"
            >
              <Receipt className="h-5 w-5" aria-hidden />
              Anotar el gasto de {formatearMonto(valor.costoFlete ?? 0)}
            </button>
          ) : (
            <span className="estado-espera inline-flex min-h-11 items-center rounded-lg bg-[var(--estado-fondo)] px-3 text-base font-medium">
              Gasto sin anotar
            </span>
          )}
        </div>
      )}

      {anotando && (
        <AnotarGasto
          viajeId={viajeId}
          fecha={fecha}
          fletero={valor.fletero}
          importe={valor.costoFlete ?? 0}
          sucursales={sucursales}
          alCerrar={() => setAnotando(false)}
        />
      )}
    </div>
  );
}

const MEDIOS = [
  { valor: "transferencia", texto: "Transferencia" },
  { valor: "efectivo", texto: "Efectivo" },
] as const;

function AnotarGasto({
  viajeId,
  fecha,
  fletero,
  importe,
  sucursales,
  alCerrar,
}: {
  viajeId: string;
  fecha: string;
  fletero: string;
  importe: number;
  sucursales: { id: string; nombre: string }[];
  alCerrar: () => void;
}) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const [medio, setMedio] = useState<(typeof MEDIOS)[number]["valor"]>("transferencia");
  const [sucursal, setSucursal] = useState(sucursales[0]?.id ?? "");
  const [error, setError] = useState<string | null>(null);
  const dia = new Date(`${fecha}T00:00:00Z`).toLocaleDateString("es-AR", { day: "numeric", month: "numeric", timeZone: "UTC" });

  function anotar() {
    empezar(async () => {
      const r = await cargarGasto({
        fecha,
        categoria: "flete",
        descripcion: `Flete del viaje del ${dia}${fletero ? ` — ${fletero}` : ""}`,
        importe,
        medio,
        ...(sucursal ? { branchId: sucursal } : {}),
        viajeId,
      });
      if (r.error) {
        setError(r.error);
        return;
      }
      toast.success(r.ok);
      alCerrar();
      router.refresh();
    });
  }

  return (
    <Dialog open onOpenChange={(a) => !a && alCerrar()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-xl font-bold">Gasto del flete</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            anotar();
          }}
        >
          <p className="text-lg">
            <span className="tabular text-2xl font-bold">{formatearMonto(importe)}</span>
            <span className="block text-base text-muted-foreground">
              {fletero || "Flete de afuera"} · viaje del {dia}
            </span>
          </p>
          <div role="group" aria-label="Cómo se pagó" className="flex gap-2">
            {MEDIOS.map((m) => (
              <button
                key={m.valor}
                type="button"
                aria-pressed={medio === m.valor}
                onClick={() => setMedio(m.valor)}
                className={`inline-flex h-11 flex-1 items-center justify-center rounded-lg text-base font-medium ${
                  medio === m.valor ? "boton-accion" : "border border-linea hover:bg-hundida"
                }`}
              >
                {m.texto}
              </button>
            ))}
          </div>
          <label className="block">
            <span className="text-sm font-semibold uppercase tracking-wide text-muted-foreground">
              {medio === "efectivo" ? "De qué caja" : "Sucursal"}
            </span>
            <select
              value={sucursal}
              onChange={(e) => setSucursal(e.target.value)}
              className="mt-1.5 h-12 w-full rounded-lg border border-linea bg-background px-3 text-base"
            >
              {sucursales.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.nombre}
                </option>
              ))}
            </select>
          </label>
          {error && (
            <p role="alert" className="text-base font-medium text-destructive">
              {error}
            </p>
          )}
          <button
            type="submit"
            disabled={pendiente}
            className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl text-lg font-semibold disabled:opacity-50"
          >
            {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden />}
            Anotar en Gastos
          </button>
        </form>
      </DialogContent>
    </Dialog>
  );
}
