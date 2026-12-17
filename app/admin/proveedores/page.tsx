import type { Metadata } from "next";
import Link from "next/link";
import { Truck } from "lucide-react";
import { requireStaffRole } from "@/lib/dal/session";
import { listarProveedores } from "@/lib/dal/admin/proveedores";
import { formatearMonto, haceCuanto } from "@/lib/formato";
import { BuscadorDeProveedores } from "./buscador";
import { DialogoProveedor } from "./dialogo";
import { Vacio } from "@/components/admin/vacio";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Proveedores" };

/**
 * Los proveedores y lo que se les debe.
 *
 * **El signo va al revés que en clientes**: acá el rojo es lo que la maderera
 * debe, no lo que le deben. Se usan los mismos tokens de color a propósito —el
 * rojo siempre significa "plata que falta de este lado"— porque inventar una
 * segunda gramática de color para la misma idea es lo que hace que nadie
 * confíe en ninguna de las dos.
 */
export default async function ProveedoresPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string; estado?: string }>;
}) {
  await requireStaffRole("admin");

  const { q, estado } = await searchParams;
  const proveedores = await listarProveedores({ busqueda: q, estado });

  const deuda = proveedores.reduce((t, p) => t + Math.max(0, p.saldo), 0);

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-[26px] font-bold tracking-tight">Proveedores</h1>
        </div>
        <DialogoProveedor />
      </header>

      {/* Las dos cifras en una fila también en el teléfono (M2S1-116). */}
      {/* A 375 px la deuda se cortaba («$ 2.529.433»): en el teléfono la
          tarjeta de la plata va más ancha y la cifra un punto más chica. */}
      <section className="grid grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)] gap-3 sm:grid-cols-2">
        <article className="tarjeta min-w-0 p-4">
          <p className="text-sm text-muted-foreground">Deuda total</p>
          <p className="tabular mt-0.5 break-words text-lg font-bold text-saldo-debe sm:text-2xl">
            {formatearMonto(deuda)}
          </p>
        </article>
        {/* El filtro por estado ya existía en el buscador; la tarjeta era el
            único lugar donde el número no llevaba a la lista. */}
        <Link
          href="/admin/proveedores?estado=activo"
          className="tarjeta block p-4 transition-colors hover:border-brand-orange/40 hover:bg-hundida"
        >
          <p className="text-sm text-muted-foreground">Proveedores activos</p>
          <p className="tabular mt-0.5 text-lg font-bold sm:text-2xl">
            {proveedores.filter((p) => p.estado === "activo").length}
          </p>
        </Link>
      </section>

      <BuscadorDeProveedores />

      <section className="tarjeta overflow-hidden">
        {proveedores.length === 0 ? (
          <Vacio
            icono={Truck}
            titulo={
              q
                ? "Ningún proveedor coincide con esa búsqueda"
                : "Todavía no hay proveedores cargados"
            }
            // La ficha del proveedor guarda sus condiciones de pago, sus facturas y su cuenta corriente.
            accion={q ? undefined : <DialogoProveedor />}
          />
        ) : (
          <div className="@container">
            <table className="hidden w-full text-base @4xl:table" data-tabla="fija">
              <thead>
                <tr className="border-b border-linea text-left text-sm uppercase tracking-wide text-muted-foreground">
                  <th className="px-5 py-2.5 font-semibold">Proveedor</th>
                  <th className="px-5 py-2.5 font-semibold">Contacto</th>
                  <th className="px-5 py-2.5 font-semibold">Rubro</th>
                  <th className="px-5 py-2.5 text-right font-semibold">Pago</th>
                  <th className="px-5 py-2.5 text-right font-semibold">Se le debe</th>
                  <th className="px-5 py-2.5 font-semibold">Último movimiento</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-linea">
                {proveedores.map((p) => (
                  <tr key={p.id} className="hover:bg-hundida">
                    <td className="px-5 py-3">
                      <Link href={`/admin/proveedores/${p.id}`} className="font-semibold hover:underline">
                        {p.nombre}
                      </Link>
                      {p.estado === "inactivo" && <span className="ml-2 text-sm text-muted-foreground">(inactivo)</span>}
                      {p.cuit && <p className="tabular text-sm text-muted-foreground">{p.cuit}</p>}
                    </td>
                    <td className="px-5 py-3 text-muted-foreground">
                      {p.contacto ?? "—"}
                      {p.telefono && <p className="tabular text-sm">{p.telefono}</p>}
                    </td>
                    <td className="px-5 py-3 text-muted-foreground">{p.rubro ?? "—"}</td>
                    <td className="tabular px-5 py-3 text-right text-muted-foreground">
                      {p.diasPago === 0 ? "contado" : `${p.diasPago} días`}
                    </td>
                    <td className="px-5 py-3 text-right">
                      <Saldo saldo={p.saldo} />
                    </td>
                    <td className="px-5 py-3 text-muted-foreground">
                      {p.ultimoMovimiento ? haceCuanto(new Date(p.ultimoMovimiento)) : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {/* En el teléfono: el nombre entero y lo que se le debe arriba, el
                CUIT y el plazo abajo, en su renglón (se cortaba contra el borde). */}
            <ul className="divide-y divide-linea @4xl:hidden">
              {proveedores.map((p) => (
                <li key={p.id}>
                  <Link href={`/admin/proveedores/${p.id}`} className="block space-y-1 px-4 py-3 hover:bg-hundida">
                    <span className="flex items-baseline justify-between gap-3">
                      <span className="min-w-0 text-[17px] font-semibold">
                        {p.nombre}
                        {p.estado === "inactivo" && <span className="ml-2 text-sm font-normal text-muted-foreground">(inactivo)</span>}
                      </span>
                      <Saldo saldo={p.saldo} />
                    </span>
                    {/* Monoespaciada solo el CUIT; el plazo y el rubro, en la
                        letra del texto (M2S1-116). */}
                    <span className="block text-base text-muted-foreground">
                      {p.cuit && <span className="tabular whitespace-nowrap">{p.cuit}</span>}
                      {[p.cuit ? "" : null, p.diasPago === 0 ? "contado" : `a ${p.diasPago} días`, p.rubro]
                        .filter((x) => x !== null && x !== undefined)
                        .join(" · ")}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
    </div>
  );
}

/** Positivo es lo que le debemos: el mismo rojo que «plata que falta» en clientes. */
function Saldo({ saldo }: { saldo: number }) {
  return (
    <span
      className={`tabular shrink-0 font-semibold ${
        saldo > 0.005 ? "text-saldo-debe" : saldo < -0.005 ? "text-saldo-favor" : "text-saldo-cero"
      }`}
    >
      {formatearMonto(saldo)}
    </span>
  );
}
