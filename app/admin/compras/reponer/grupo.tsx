"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import type { paths } from "@/lib/api/tipos/compras";
import { cantidadConUnidad, formatearMonto } from "@/lib/formato";

type Grupo =
  paths["/api/v1/admin/compras/para-reponer"]["get"]["responses"]["200"]["content"]["application/json"][number];

/** Lo que entra en la URL de la orden nueva: el formulario toma hasta 40. */
const TOPE = 40;

const leer = (t: string) => {
  const n = Number(t.trim().replace(/\./g, "").replace(",", "."));
  return Number.isFinite(n) && n > 0 ? Math.ceil(n) : 0;
};

/**
 * Una orden posible: un proveedor y una sucursal, cada medida con lo que hay,
 * el mínimo, lo que ya viene y cuánto pedir (editable). «Armar la orden»
 * abre la orden nueva con esas cantidades.
 */
export function GrupoParaReponer({ grupo }: { grupo: Grupo }) {
  const [cantidades, setCantidades] = useState(() =>
    Object.fromEntries(grupo.renglones.map((r) => [r.variantId, r.propuesta > 0 ? String(r.propuesta) : ""])),
  );
  const pedidos = grupo.renglones
    .map((r) => ({ id: r.variantId, cantidad: leer(cantidades[r.variantId] ?? "") }))
    .filter((p) => p.cantidad > 0)
    .slice(0, TOPE);
  const q = new URLSearchParams({ sugeridos: pedidos.map((p) => `${p.id}:${p.cantidad}`).join(","), sucursal: grupo.branchId });
  if (grupo.proveedorId) q.set("proveedor", grupo.proveedorId);
  const destino = grupo.proveedor ?? "otro proveedor";

  return (
    <section className="tarjeta overflow-hidden" aria-label={`${destino}, ${grupo.sucursal}`}>
      <header className="border-b border-linea px-5 py-4">
        <h2 className="text-xl font-semibold">{grupo.proveedor ?? "Sin proveedor habitual"}</h2>
        <p className="text-base text-muted-foreground">Para {grupo.sucursal}</p>
      </header>
      <ul className="divide-y divide-linea">
        {grupo.renglones.map((r) => (
          <li key={r.variantId} className="flex items-center gap-3 px-5 py-3">
            <div className="min-w-0 flex-1">
              <p className="text-base font-medium leading-snug">{r.descripcion}</p>
              <p className="text-sm text-muted-foreground">
                Hay {cantidadConUnidad(r.disponible, r.unidad, r.descripcion)}
                {r.minimo > 0 ? ` · mínimo ${cantidadConUnidad(r.minimo, r.unidad, r.descripcion)}` : ""}
                {r.porLlegar > 0 ? ` · ya vienen ${cantidadConUnidad(r.porLlegar, r.unidad, r.descripcion)}` : ""}
              </p>
              {/* Lo que el depósito anotó que falta en pedidos ya vendidos
                  (faltantes): va sumado en lo que se propone pedir. */}
              {(r.esperan ?? 0) > 0 && (
                <p className="estado-problema mt-1 text-sm font-semibold">
                  {r.esperan === 1 ? "Lo espera 1 pedido" : `Lo esperan ${r.esperan} pedidos`} ·{" "}
                  {cantidadConUnidad(r.esperado ?? 0, r.unidad, r.descripcion)}
                </p>
              )}
              {/* El habitual es el de la última compra, no el más barato
                  (casos de compras, 5): si otro lo trae más barato en su
                  última lista, se dice acá, con la diferencia. */}
              {r.masBarato && r.costo != null && (
                <p className="estado-espera mt-1 text-sm font-medium">
                  {r.masBarato.proveedor} lo tiene a {formatearMonto(r.masBarato.costo)}
                  <span className="font-normal">
                    {" "}
                    ({Math.round((1 - r.masBarato.costo / r.costo) * 100)} % menos que {formatearMonto(r.costo)})
                  </span>{" "}
                  <Link
                    href={`/admin/compras/ordenes/nueva?${new URLSearchParams({
                      sugeridos: `${r.variantId}:${leer(cantidades[r.variantId] ?? "") || Math.max(1, r.propuesta)}`,
                      sucursal: grupo.branchId,
                      proveedor: r.masBarato.proveedorId,
                    })}`}
                    className="inline-flex min-h-11 items-center underline underline-offset-2"
                  >
                    Pedírselo a {r.masBarato.proveedor}
                  </Link>
                </p>
              )}
            </div>
            <label className="shrink-0">
              <span className="sr-only">Cuánto pedir de {r.descripcion}</span>
              <input
                inputMode="decimal"
                value={cantidades[r.variantId] ?? ""}
                onChange={(e) => setCantidades((c) => ({ ...c, [r.variantId]: e.target.value }))}
                placeholder="0"
                className="tabular h-12 w-20 rounded-lg border border-linea bg-background px-2 text-right text-lg font-semibold"
              />
            </label>
          </li>
        ))}
      </ul>
      <footer className="px-5 py-4">
        {pedidos.length > 0 ? (
          <Link
            href={`/admin/compras/ordenes/nueva?${q}`}
            className="boton-accion inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl px-4 text-base font-semibold sm:w-auto"
          >
            Armar la orden a {destino}
            <ArrowRight className="h-5 w-5" aria-hidden />
          </Link>
        ) : (
          <p className="text-base text-muted-foreground">Nada para pedir: ya viene lo que falta.</p>
        )}
      </footer>
    </section>
  );
}
