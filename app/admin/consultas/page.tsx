import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Inbox, Mail, MessageCircle, PackageSearch, Phone } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { consultasDelSitio, type EstadoDeConsulta } from "@/lib/dal/admin/presencia";
import { haceCuanto, plural, primerNombre } from "@/lib/formato";
import { MOTIVOS } from "@/lib/contacto/consulta";
import { etiquetaDeOrigen } from "@/lib/sitio/origenes";
import { AccionesDeConsulta } from "./acciones";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Consultas del sitio" };

const FILTROS: { estado: EstadoDeConsulta; etiqueta: string }[] = [
  { estado: "nueva", etiqueta: "Sin contestar" },
  { estado: "contestada", etiqueta: "Contestadas" },
  { estado: "todas", etiqueta: "Todas" },
];

function leerEstado(v: string | undefined): EstadoDeConsulta {
  return FILTROS.some((f) => f.estado === v) || v === "descartada" ? (v as EstadoDeConsulta) : "nueva";
}

/**
 * Consultas del sitio (casos de la cuarta tanda, 65): lo que escriben en
 * Contacto y lo que piden que se les consiga desde una búsqueda sin
 * resultados. Antes Contacto solo mandaba un correo; ahora además queda acá,
 * con de dónde vino quien escribió, para contestar con un toque y marcarla.
 */
export default async function ConsultasPage({ searchParams }: { searchParams: Promise<{ estado?: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/consultas", usuario.staffRole)) notFound();
  const estado = leerEstado((await searchParams).estado);
  const { consultas, nuevas } = await consultasDelSitio(estado);

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Consultas del sitio"
        resumen={nuevas > 0 ? `${plural(nuevas, "sin contestar", "sin contestar")}` : "Todas contestadas"}
      />

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Qué consultas ver">
        {FILTROS.map((f) => (
          <Link
            key={f.estado}
            href={f.estado === "nueva" ? "/admin/consultas" : `/admin/consultas?estado=${f.estado}`}
            aria-current={estado === f.estado ? "page" : undefined}
            className={`inline-flex min-h-11 items-center gap-2 whitespace-nowrap rounded-lg px-4 text-base font-medium transition-colors ${
              estado === f.estado ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            {f.etiqueta}
            {f.estado === "nueva" && nuevas > 0 && (
              <span className="tabular rounded-full bg-background/90 px-2 text-sm font-semibold text-foreground">{nuevas}</span>
            )}
          </Link>
        ))}
      </div>

      {consultas.length === 0 ? (
        <Vacio
          icono={Inbox}
          titulo={estado === "nueva" ? "No hay consultas sin contestar" : "No hay consultas acá"}
          accion={estado === "nueva" ? { texto: "Ver las contestadas", href: "/admin/consultas?estado=contestada" } : undefined}
        />
      ) : (
        <ul className="space-y-3">
          {consultas.map((c) => {
            const motivo = MOTIVOS.find((m) => m.valor === c.motivo)?.etiqueta ?? c.motivo;
            const asunto = c.tipo === "conseguir" ? `Lo que buscabas: ${c.busqueda ?? ""}` : "Tu consulta en la Maderera Juan B. Justo";
            const saludo = `Hola ${primerNombre(c.nombre) || c.nombre}, te escribimos de la Maderera Juan B. Justo por tu consulta en la web.`;
            return (
              <li key={c.id} className="tarjeta space-y-3 p-4 sm:p-5">
                <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                  <p className="text-lg font-semibold">{c.nombre}</p>
                  <p className="text-base text-muted-foreground">
                    {haceCuanto(new Date(c.createdAt))}
                    {c.vinoDe && <> · vino de {etiquetaDeOrigen(c.vinoDe)}</>}
                  </p>
                </div>
                <p className="flex flex-wrap items-center gap-2 text-base">
                  {c.tipo === "conseguir" ? (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-naranja-claro px-2.5 py-0.5 text-sm font-semibold text-acento-sobre-claro">
                      <PackageSearch className="h-4 w-4" aria-hidden />
                      Pide que se lo consigan
                    </span>
                  ) : (
                    <span className="rounded-full bg-hundida px-2.5 py-0.5 text-sm font-semibold">{motivo ?? "Contacto"}</span>
                  )}
                  {c.busqueda && <span className="font-semibold">«{c.busqueda}»</span>}
                </p>
                <p className="whitespace-pre-line text-base leading-relaxed text-texto-2">{c.mensaje}</p>
                <p className="text-base text-muted-foreground">
                  {[c.telefono, c.email].filter(Boolean).join(" · ")}
                  {c.estado !== "nueva" && c.atendidaAt && (
                    <>
                      {" "}
                      · {c.estado === "contestada" ? "Contestada" : "Descartada"} {haceCuanto(new Date(c.atendidaAt))}
                      {c.atendidaPor && ` por ${c.atendidaPor}`}
                    </>
                  )}
                </p>
                <div className="flex flex-wrap gap-2">
                  {c.whatsapp && (
                    <a
                      href={c.whatsapp}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg bg-verde-whatsapp px-4 text-base font-medium text-white transition-colors hover:bg-brand-green/90 sm:w-auto"
                    >
                      <MessageCircle className="h-5 w-5" aria-hidden />
                      Contestar por WhatsApp
                    </a>
                  )}
                  {c.email && (
                    <a
                      href={`mailto:${c.email}?subject=${encodeURIComponent(asunto)}&body=${encodeURIComponent(`${saludo}\n\n`)}`}
                      className={`inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg px-4 text-base font-medium transition-colors sm:w-auto ${
                        c.whatsapp ? "border border-linea hover:bg-muted" : "boton-accion"
                      }`}
                    >
                      <Mail className="h-5 w-5" aria-hidden />
                      Contestar por correo
                    </a>
                  )}
                  {c.telefono && (
                    <a
                      href={`tel:${c.telefono.replace(/[^\d+]/g, "")}`}
                      aria-label={`Llamar a ${c.nombre}`}
                      className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-linea px-3 text-base hover:bg-muted"
                    >
                      <Phone className="h-5 w-5" aria-hidden />
                    </a>
                  )}
                  <AccionesDeConsulta id={c.id} estado={c.estado} />
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
