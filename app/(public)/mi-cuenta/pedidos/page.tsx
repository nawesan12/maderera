import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import Link from "next/link";
import { PackageOpen } from "lucide-react";
import { TarjetaPedido } from "@/components/cuenta/tarjeta-pedido";
import { misPedidos } from "@/lib/dal/cuenta";
import { formatearMonto, plural } from "@/lib/formato";
import { resumenDeMisPedidos } from "@/lib/cuenta/portal";
import { puede } from "../sin-permiso";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Pedidos" };

export default async function MisPedidosPage({ searchParams }: { searchParams: Promise<{ obra?: string }> }) {
  const [todos, tx, { obra }, verPrecios] = await Promise.all([misPedidos(), textos(), searchParams, puede("precios")]);

  // Dos obras (casos del portal y el reparto, 5): con envíos a más de una
  // dirección, se filtra por dirección con un toque.
  const direcciones = [...new Set(todos.flatMap((p) => (p.direccionEntrega ? [p.direccionEntrega] : [])))];
  const filtro = obra && direcciones.includes(obra) ? obra : null;
  const pedidos = filtro ? todos.filter((p) => p.direccionEntrega === filtro) : todos;

  const enCurso = pedidos.filter(
    (p) => p.estado !== "entregado" && p.estado !== "cancelado",
  );
  const cerrados = pedidos.filter(
    (p) => p.estado === "entregado" || p.estado === "cancelado",
  );

  const { cantidad: comprados, total: totalComprado } = resumenDeMisPedidos(pedidos);

  if (todos.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed bg-card/60 px-6 py-16 text-center">
        <PackageOpen className="mx-auto h-10 w-10 text-muted-foreground/60" />
        <h1 className="mt-4 text-xl font-semibold">{tx.t("cuenta.pedidos.vacio")}</h1>
        <p className="mx-auto mt-1.5 max-w-sm text-muted-foreground">
          {tx.t("cuenta.pedidos.vacio-texto")}
        </p>
        <Link
          href="/catalogo"
          className="mt-5 inline-flex h-11 items-center rounded-lg bg-accion px-5 font-medium text-white transition-colors hover:bg-brand-orange-dark"
        >
          {tx.t("cuenta.ver-catalogo")}
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <header className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h1 className="text-2xl font-bold tracking-tight">{tx.t("cuenta.pedidos.titulo")}</h1>
        <p className="text-sm text-muted-foreground">
          {plural(comprados, "pedido")}
          {verPrecios && (
            <>
              {" "}· <span className="tabular">{formatearMonto(totalComprado)}</span> en total
            </>
          )}
        </p>
      </header>

      {direcciones.length > 1 && (
        <nav aria-label="Filtrar por dirección" className="-mx-1 flex flex-wrap gap-2">
          {[null, ...direcciones].map((d) => {
            const activa = d === filtro;
            return (
              <Link
                key={d ?? "todas"}
                href={d ? `/mi-cuenta/pedidos?obra=${encodeURIComponent(d)}` : "/mi-cuenta/pedidos"}
                aria-current={activa ? "page" : undefined}
                className={`inline-flex min-h-11 max-w-full items-center rounded-full border px-4 text-base font-medium transition-colors ${
                  activa ? "border-foreground bg-foreground text-background" : "border-linea bg-card hover:bg-muted"
                }`}
              >
                <span className="truncate">{d ?? "Todas las direcciones"}</span>
              </Link>
            );
          })}
        </nav>
      )}

      {/* Lo abierto arriba y separado de lo cerrado: la pregunta del cliente
          siempre es por lo que todavía no llegó. */}
      {enCurso.length > 0 && (
        <section>
          <h2 className="mb-3 flex items-baseline gap-2.5 text-lg font-semibold">
            {tx.t("cuenta.pedidos.en-curso")}
            <span className="text-sm font-normal text-muted-foreground">
              {plural(enCurso.length, "pedido")}
            </span>
          </h2>
          <div className="space-y-3">
            {enCurso.map((pedido) => (
              <TarjetaPedido key={pedido.id} pedido={pedido} sinPrecios={!verPrecios} />
            ))}
          </div>
        </section>
      )}

      {cerrados.length > 0 && (
        <section>
          <h2 className="mb-3 flex items-baseline gap-2.5 text-lg font-semibold">
            Anteriores
            <span className="text-sm font-normal text-muted-foreground">
              {plural(cerrados.length, "pedido")}
            </span>
          </h2>
          <div className="space-y-2">
            {cerrados.map((pedido) => (
              <TarjetaPedido key={pedido.id} pedido={pedido} compacta sinPrecios={!verPrecios} />
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
