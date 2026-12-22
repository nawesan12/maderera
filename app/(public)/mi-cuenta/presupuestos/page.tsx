import type { Metadata } from "next";
import { textos } from "@/lib/sitio/textos";
import Link from "next/link";
import { PasadoAPedido } from "@/components/cuenta/pasado-a-pedido";
import { ChevronRight, ScrollText } from "lucide-react";
import {
  AcentoEstado,
  EtiquetaEstado,
} from "@/components/admin/etiqueta-estado";
import { misPresupuestos, type PresupuestoPropio } from "@/lib/dal/cuenta";
import { diasHasta, fechaCorta, formatearMonto, plural } from "@/lib/formato";
import { RespuestaPresupuesto } from "./respuesta";
import { tienda } from "@/lib/dal/contenido";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { mensajeDeConsulta } from "@/lib/cuenta/portal";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { puede, SinPermiso } from "../sin-permiso";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/(public)/mi-cuenta/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Presupuestos" };

export default async function MisPresupuestosPage() {
  const [presupuestos, laTienda, cliente, tx, verPrecios] = await Promise.all([
    misPresupuestos(),
    tienda(),
    clienteDeLaSesion(),
    textos(),
    puede("precios"),
  ]);
  // Un presupuesto es una lista de precios (Go no los manda sin el permiso).
  if (!verPrecios) return <SinPermiso titulo={tx.t("cuenta.presupuestos.titulo")} />;
  // Pedir otro tiene que estar siempre a mano, no solo en el vacío (H307).
  const pedirOtro = await enlaceWhatsapp(
    mensajeDeConsulta(tx.t("cuenta.presupuestos.mensaje"), cliente ? { nombre: cliente.nombre } : null),
  );

  // Go dice cuáles se contestan desde acá: los enviados y, si la regla lo
  // deja, los pendientes (H085).
  const aResponder = presupuestos.filter((p) => p.aResponder);
  const enCurso = presupuestos.filter(
    (p) => !p.aResponder && (p.estado === "pendiente" || p.estado === "revision"),
  );
  const cerrados = presupuestos.filter(
    (p) =>
      p.estado === "aceptado" ||
      p.estado === "rechazado" ||
      p.estado === "vencido",
  );

  if (presupuestos.length === 0) {
    // Con la tienda apagada no se arma desde el catálogo: se pide por WhatsApp.
    const whatsapp = pedirOtro;
    return (
      <div className="rounded-2xl border border-dashed bg-card/60 px-6 py-16 text-center">
        <ScrollText className="mx-auto h-10 w-10 text-muted-foreground/60" />
        <h1 className="mt-4 text-xl font-semibold">
          {tx.t("cuenta.presupuestos.vacio")}
        </h1>
        <p className="mx-auto mt-1.5 max-w-sm text-muted-foreground">
          {laTienda.activa
            ? tx.t("cuenta.presupuestos.vacio-tienda")
            : tx.t("cuenta.presupuestos.vacio-sin-tienda")}
        </p>
        <div className="mt-5 flex flex-wrap justify-center gap-3">
          {!laTienda.activa && (
            <a
              href={whatsapp}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-11 items-center rounded-lg bg-whatsapp-boton px-5 font-medium text-white transition-colors hover:bg-whatsapp-boton-hover"
            >
              {tx.t("cuenta.consultar-whatsapp")}
            </a>
          )}
          <Link
            href="/catalogo"
            className="inline-flex h-11 items-center rounded-lg border bg-card px-5 font-medium transition-colors hover:bg-muted"
          >
            {tx.t("cuenta.ver-catalogo")}
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-8">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{tx.t("cuenta.presupuestos.titulo")}</h1>
        {laTienda.activa ? (
          <Link
            href="/catalogo"
            className="inline-flex h-11 items-center rounded-lg bg-accion px-5 font-medium text-white transition-colors hover:bg-brand-orange-dark"
          >
            {tx.t("cuenta.presupuestos.otro")}
          </Link>
        ) : (
          <BotonWhatsapp enlace={pedirOtro}>{tx.t("cuenta.presupuestos.otro")}</BotonWhatsapp>
        )}
      </header>

      {aResponder.length > 0 && (
        <section>
          <h2 className="mb-3 flex items-baseline gap-2.5 text-lg font-semibold">
            {tx.t("cuenta.presupuestos.esperan")}
            <span className="text-sm font-normal text-brand-orange-dark">
              {plural(aResponder.length, "presupuesto")}
            </span>
          </h2>
          <div className="space-y-3">
            {aResponder.map((p) => (
              <article
                key={p.id}
                className="rounded-xl border-2 border-brand-orange/35 bg-card p-5"
              >
                <Cabecera presupuesto={p} />
                <div className="mt-4">
                  <RespuestaPresupuesto numero={p.numero} />
                </div>
              </article>
            ))}
          </div>
        </section>
      )}

      {enCurso.length > 0 && (
        <section>
          <h2 className="mb-3 flex items-baseline gap-2.5 text-lg font-semibold">
            {tx.t("cuenta.presupuestos.preparando")}
            <span className="text-sm font-normal text-muted-foreground">
              {plural(enCurso.length, "presupuesto")}
            </span>
          </h2>
          <div className="space-y-3">
            {enCurso.map((p) => (
              <Fila key={p.id} presupuesto={p} />
            ))}
          </div>
        </section>
      )}

      {cerrados.length > 0 && (
        <section>
          <h2 className="mb-3 text-lg font-semibold">{tx.t("cuenta.presupuestos.anteriores")}</h2>
          <div className="space-y-3">
            {cerrados.map((p) => (
              <Fila key={p.id} presupuesto={p} />
            ))}
          </div>
        </section>
      )}
    </div>
  );
}

function Cabecera({ presupuesto }: { presupuesto: PresupuestoPropio }) {
  const dias = diasHasta(presupuesto.validoHasta);

  return (
    <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
      <div className="min-w-0">
        <Link
          href={`/mi-cuenta/presupuestos/${presupuesto.numero}`}
          className="tabular inline-flex items-center gap-1.5 font-semibold hover:text-brand-orange"
        >
          {presupuesto.numero}
          <ChevronRight className="h-4 w-4 text-muted-foreground" />
        </Link>
        <p className="mt-0.5 text-sm text-muted-foreground">
          {plural(presupuesto.items, "producto")} ·{" "}
          {fechaCorta.format(presupuesto.createdAt)}
          {presupuesto.hechoPor && <> · por {presupuesto.hechoPor}</>}
          {dias !== null && presupuesto.aResponder && (
            <>
              {" · "}
              <span className={dias <= 3 ? "text-brand-orange-dark" : undefined}>
                {dias > 0 ? `vale ${plural(dias, "día")} más` : "vencido"}
              </span>
            </>
          )}
        </p>
      </div>
      <span className="tabular text-xl font-semibold">
        {formatearMonto(presupuesto.total)}
      </span>
    </div>
  );
}

function Fila({ presupuesto }: { presupuesto: PresupuestoPropio }) {
  return (
    <Link
      href={`/mi-cuenta/presupuestos/${presupuesto.numero}`}
      className="relative block overflow-hidden rounded-xl border bg-card p-5 pl-6 transition-shadow hover:shadow-md"
    >
      <AcentoEstado estado={presupuesto.estado} />
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0">
          <p className="tabular font-semibold">{presupuesto.numero}</p>
          <p className="mt-0.5 text-sm text-muted-foreground">
            {plural(presupuesto.items, "producto")} ·{" "}
            {fechaCorta.format(presupuesto.createdAt)}
            {/* Quién lo pidió o lo respondió, si no fue el titular (casos del portal y el reparto, 6). */}
            {presupuesto.hechoPor && <> · por {presupuesto.hechoPor}</>}
            {presupuesto.respondidoPor && <> · respondió {presupuesto.respondidoPor}</>}
          </p>
        </div>
        <div className="flex items-center gap-3">
          <span className="tabular text-lg font-semibold">
            {formatearMonto(presupuesto.total)}
          </span>
          {presupuesto.conPedido ? <PasadoAPedido /> : <EtiquetaEstado estado={presupuesto.estado} />}
        </div>
      </div>
    </Link>
  );
}
