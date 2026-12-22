import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { FileDown, Store, Truck, Users } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { panelDeMayoristas } from "@/lib/dal/mayorista";
import { formatearMonto, plural, telefonoLegible } from "@/lib/formato";
import { MandarPorWhatsapp } from "../whatsapp/mandar-por-whatsapp";
import { CambiarLista, FormularioLista, MandarPorCorreo } from "./formularios";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Mayoristas de Moldava" };

const ESTADO: Record<string, string> = {
  pendiente: "Sin preparar",
  preparando: "Preparando",
  listo: "Listo",
  "en-camino": "En camino",
  entregado: "Entregado",
  cancelado: "Cancelado",
};

function sobreLaGeneral(pct: number | null | undefined): string {
  if (pct == null || pct === 0) return "Precio de la general";
  return pct < 0 ? `${Math.abs(pct)} % menos que la general` : `${pct} % más que la general`;
}

/**
 * Moldava al por mayor (casos de la cuarta tanda, 66 y 68).
 *
 * Las listas mayoristas con su pedido mínimo; cada revendedor que la tiene
 * en su ficha pide desde su cuenta (Mi cuenta › Pedido mayorista). Desde acá
 * se baja el PDF de precios de Moldava de cada lista, con la fecha de hoy, y
 * se le manda a cada revendedor por WhatsApp o por correo.
 */
export default async function MayoristasPage() {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/mayoristas", usuario.staffRole)) notFound();
  const esAdmin = usuario.staffRole === "admin";
  const { listas, pedidos } = await panelDeMayoristas();
  const revendedores = listas.reduce((n, l) => n + l.revendedores.length, 0);

  return (
    <div className="space-y-8">
      <EncabezadoPanel
        titulo="Mayoristas de Moldava"
        resumen={
          listas.length > 0
            ? `${plural(listas.length, "lista", "listas")} · ${plural(revendedores, "revendedor", "revendedores")}`
            : undefined
        }
      >
        {puedeEntrar("/admin/reparto", usuario.staffRole) && (
          <Link
            href="/admin/reparto"
            className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea px-4 text-base font-medium transition-colors hover:bg-muted"
          >
            <Truck className="h-5 w-5" aria-hidden="true" />
            Armar la gira del camión
          </Link>
        )}
      </EncabezadoPanel>

      {listas.length === 0 && !esAdmin && (
        <section className="tarjeta">
          <Vacio icono={Store} titulo="Todavía no hay listas mayoristas" />
        </section>
      )}

      {listas.map((l) => (
        <section key={l.id} className="tarjeta" aria-labelledby={`lista-${l.id}`}>
          <div className="tarjeta-cabecera flex flex-wrap items-center justify-between gap-x-4 gap-y-3 px-5 py-4">
            <div className="min-w-0">
              <h2 id={`lista-${l.id}`} className="text-xl font-bold">
                {l.nombre}
              </h2>
              <p className="text-base text-muted-foreground">
                {sobreLaGeneral(l.porcentaje)} · Mínimo{" "}
                <span className="tabular font-semibold text-foreground">{formatearMonto(l.pedidoMinimo)}</span>
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              <a
                href={`/admin/mayoristas/pdf/${l.id}`}
                target="_blank"
                rel="noopener"
                className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea px-4 text-base font-medium transition-colors hover:bg-muted"
              >
                <FileDown className="h-5 w-5" aria-hidden="true" />
                Bajar el PDF de precios
              </a>
              {esAdmin && <CambiarLista lista={l} />}
            </div>
          </div>
          {l.revendedores.length === 0 ? (
            <Vacio
              icono={Users}
              titulo="Ningún revendedor con esta lista"
              accion={{ texto: "Asignarla desde la ficha del cliente", href: "/admin/clientes" }}
            />
          ) : (
            <ul className="divide-y">
              {l.revendedores.map((c) => (
                <li key={c.id} className="flex flex-wrap items-center gap-x-5 gap-y-3 px-5 py-4">
                  <div className="min-w-0 flex-1 basis-56">
                    <Link
                      href={`/admin/clientes/${c.id}`}
                      className="-my-2 inline-flex min-h-11 items-center text-lg font-semibold hover:text-acento-texto"
                    >
                      {c.nombre}
                    </Link>
                    <p className="text-base text-muted-foreground">
                      {[c.direccion, c.telefono ? telefonoLegible(c.telefono) : null].filter(Boolean).join(" · ") || "Sin datos de contacto"}
                      {!c.conCuenta && " · Sin cuenta en el sitio"}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <a
                      href={`/admin/mayoristas/cliente/${c.id}`}
                      target="_blank"
                      rel="noopener"
                      className="inline-flex h-11 items-center gap-1.5 rounded-[10px] border border-linea px-3.5 text-base font-medium transition-colors hover:bg-muted"
                    >
                      <FileDown className="h-4 w-4" aria-hidden="true" />
                      PDF
                    </a>
                    <MandarPorWhatsapp tipo="moldava" id={c.id} />
                    <MandarPorCorreo clienteId={c.id} email={c.email} />
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}

      {esAdmin && (
        <section className="tarjeta p-5" aria-labelledby="nueva-lista">
          <h2 id="nueva-lista" className="mb-3 text-lg font-bold">
            Nueva lista mayorista
          </h2>
          <FormularioLista />
        </section>
      )}

      <section aria-labelledby="pedidos-mayoristas">
        <h2 id="pedidos-mayoristas" className="mb-3 text-lg font-bold">
          Últimos pedidos mayoristas
        </h2>
        {pedidos.length === 0 ? (
          <section className="tarjeta">
            <Vacio icono={Store} titulo="Todavía no llegaron pedidos de revendedores" />
          </section>
        ) : (
          <ul className="tarjeta divide-y">
            {pedidos.map((p) => (
              <li key={p.id}>
                <Link
                  href={`/admin/pedidos/${p.id}`}
                  className="flex min-h-14 flex-wrap items-center justify-between gap-x-4 gap-y-1 px-5 py-3 transition-colors hover:bg-muted/50"
                >
                  <span className="min-w-0">
                    <span className="tabular font-semibold">{p.numero}</span>{" "}
                    <span className="text-base">{p.cliente}</span>
                  </span>
                  <span className="flex items-center gap-3 text-base">
                    <span className="text-muted-foreground">{ESTADO[p.estado] ?? p.estado}</span>
                    <span className="tabular font-semibold">{formatearMonto(p.total)}</span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
