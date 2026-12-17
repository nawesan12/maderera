import { enlaceDeWhatsapp, telefonoLegible } from "@/lib/formato";
import type { Metadata } from "next";
import Link from "next/link";
import { HardHat, Percent, Tags } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import {
  AcentoEstado,
  EtiquetaEstado,
} from "@/components/admin/etiqueta-estado";
import { fechaHora, plural } from "@/lib/formato";
import { formatearCuitLargo } from "@/lib/cuit";
import {
  listarSolicitudes,
  listasAsignables,
  pedidosDelCatalogo,
  resumenProfesionales,
  type SolicitudListada,
} from "@/lib/dal/admin/profesionales";
import { LinkDeAcceso } from "./link-acceso";
import { ResolverSolicitud } from "./resolver";
import { AtenderCatalogo } from "./atender-catalogo";
import { nombreDeSaludo } from "@/lib/whatsapp/saludo";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Profesionales" };

const RUBROS: Record<string, string> = {
  arquitecto: "Arquitectura",
  constructora: "Constructora",
  carpintero: "Carpintería",
  disenador: "Diseño de interiores",
  woodframer: "Wood frame",
  instalador: "Instalación",
  otro: "Otro",
};

/**
 * Solicitudes de acceso profesional y política de descuentos.
 *
 * Las pendientes van arriba y con todo lo que hace falta para decidir a la
 * vista —rubro, volumen estimado, si ya es cliente del mostrador—: mandar a
 * alguien a buscar esos datos a otra pantalla es lo que hace que las solicitudes
 * se acumulen sin responder.
 */
export default async function ProfesionalesAdminPage() {
  // Precios es del admin: al vendedor el botón lo rebotaba (manual, 28/11).
  const cambiaPrecios = puedeEntrar("/admin/precios", (await requireStaff()).staffRole);
  const [solicitudes, listas, resumen, catalogo] = await Promise.all([
    listarSolicitudes(),
    listasAsignables(),
    resumenProfesionales(),
    pedidosDelCatalogo(),
  ]);
  const catalogoPendientes = catalogo.filter((p) => !p.atendidoAt);

  const pendientes = solicitudes.filter((s) => s.estado === "pendiente");
  const resueltas = solicitudes.filter((s) => s.estado !== "pendiente");

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Profesionales"
      >
        {cambiaPrecios && (
          <Link
            href="/admin/precios"
            className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
          >
            <Tags className="h-5 w-5" />
            Precios
          </Link>
        )}
      </EncabezadoPanel>

      <div className="grid gap-4 sm:grid-cols-3">
        <Indicador
          titulo="Esperando respuesta"
          valor={String(resumen.pendientes)}
          detalle={
            resumen.pendientes > 0
              ? "El compromiso es contestar en 24 h"
              : "Todo contestado"
          }
          atencion={resumen.pendientes > 0}
        />
        <Indicador
          titulo="Habilitados este mes"
          valor={String(resumen.aprobadosMes)}
          detalle="Altas nuevas"
        />
        <Indicador
          titulo="Clientes profesionales"
          valor={String(resumen.clientesProfesionales)}
          detalle="Con precios diferenciados"
        />
      </div>

      {pendientes.length > 0 && (
        <section className="tarjeta-atencion">
          <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
            <h2 className="text-base font-medium">Esperando respuesta</h2>
            <p className="text-base text-muted-foreground">
              {plural(pendientes.length, "solicitud", "solicitudes")}
            </p>
          </div>

          <ul className="divide-y">
            {pendientes.map((solicitud) => (
              <Fila
                key={solicitud.id}
                solicitud={solicitud}
                listas={listas}
                resoluble
              />
            ))}
          </ul>
        </section>
      )}

      {/* Quien bajó el catálogo de Moldava dejó su WhatsApp para que lo
          llamen (la clienta, 28/11/2026): queda acá hasta que alguien le
          escribe y lo marca. */}
      {catalogo.length > 0 && (
        <section className={catalogoPendientes.length > 0 ? "tarjeta-atencion" : "tarjeta"}>
          <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
            <h2 className="text-base font-medium">Bajaron el catálogo de Moldava</h2>
            <p className="text-base text-muted-foreground">
              {catalogoPendientes.length > 0 ? plural(catalogoPendientes.length, "para llamar", "para llamar") : "Todos atendidos"}
              {" · "}
              <Link href="/admin/catalogo-moldava" className="font-medium text-acento-texto hover:underline">
                Ver todos
              </Link>
            </p>
          </div>
          <ul className="divide-y">
            {catalogo.slice(0, 30).map((p) => (
              <li key={p.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
                <div className={`min-w-0 flex-1 ${p.atendidoAt ? "text-muted-foreground" : ""}`}>
                  <p className="text-base font-medium">{p.nombre}</p>
                  <p className="text-sm text-muted-foreground">{fechaHora.format(p.createdAt)}</p>
                </div>
                <a
                  href={enlaceDeWhatsapp(p.telefono, `Hola ${nombreDeSaludo(p.nombre)}, te escribimos de Maderera Juan B. Justo por el catálogo de Moldava.`)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="tabular text-base font-medium text-acento-texto hover:underline"
                >
                  {telefonoLegible(p.telefono)}
                </a>
                <AtenderCatalogo id={p.id} atendido={Boolean(p.atendidoAt)} />
              </li>
            ))}
          </ul>
        </section>
      )}

      {solicitudes.length === 0 && (
        <section className="tarjeta px-6 py-16 text-center">
          <HardHat className="mx-auto h-10 w-10 text-muted-foreground/60" />
          <h2 className="mt-4 text-lg font-medium">
            Todavía no pidió acceso nadie
          </h2>
          {/* Las solicitudes entran desde /profesionales. También se puede marcar
              a un cliente como profesional desde su ficha. */}
        </section>
      )}

      {resueltas.length > 0 && (
        <section className="tarjeta">
          <div className="border-b px-5 py-4">
            <h2 className="text-base font-medium">Resueltas</h2>
          </div>
          <ul className="divide-y">
            {resueltas.map((solicitud) => (
              <Fila key={solicitud.id} solicitud={solicitud} listas={listas} />
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

function Fila({
  solicitud,
  listas,
  resoluble = false,
}: {
  solicitud: SolicitudListada;
  listas: Awaited<ReturnType<typeof listasAsignables>>;
  resoluble?: boolean;
}) {
  return (
    <li className="relative overflow-hidden px-5 py-4">
      <AcentoEstado
        estado={
          solicitud.estado === "pendiente"
            ? "pendiente"
            : solicitud.estado === "aprobada"
              ? "aceptado"
              : "rechazado"
        }
      />

      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 pl-2">
        <div className="min-w-[16rem] flex-1">
          <p className="text-base font-medium">
            {solicitud.razonSocial || solicitud.nombre}
            {solicitud.razonSocial && (
              <span className="font-normal text-muted-foreground">
                {" "}
                · {solicitud.nombre}
              </span>
            )}
          </p>
          <p className="tabular text-base text-muted-foreground">
            {solicitud.documentoTipo === "cuit"
              ? `CUIT ${formatearCuitLargo(solicitud.documentoNumero)}`
              : `DNI ${solicitud.documentoNumero}`}{" "}
            · {RUBROS[solicitud.rubro] ?? solicitud.rubro}
            {solicitud.localidad ? ` · ${solicitud.localidad}` : ""}
          </p>
          <p className="text-base text-muted-foreground">
            {solicitud.email} ·{" "}
            {/* El teléfono abre WhatsApp: es por donde se le contesta. */}
            {solicitud.telefono ? (
              <a
                href={enlaceDeWhatsapp(solicitud.telefono, `Hola ${nombreDeSaludo(solicitud.nombre)}, te escribimos de Maderera Juan B. Justo por tu solicitud.`)}
                target="_blank"
                rel="noopener noreferrer"
                className="tabular underline-offset-4 hover:text-foreground hover:underline"
              >
                {telefonoLegible(solicitud.telefono)}
              </a>
            ) : null}
            {solicitud.matricula ? ` · matrícula ${solicitud.matricula}` : ""}
          </p>

          {solicitud.redSocial && (
            <p className="text-base text-muted-foreground">
              {solicitud.redSocial}
            </p>
          )}

          {/* Solo mientras hay que decidir: en una rechazada ya no
              corresponde (M2S1-136). */}
          {solicitud.documentoTipo === "dni" && solicitud.estado !== "rechazada" && (
            <p className="mt-1 text-base text-brand-orange">
              Sin CUIT: la ficha se crea como consumidor final y no se le puede
              facturar A.
            </p>
          )}

          {solicitud.volumenEstimado && (
            <p className="mt-1 text-base">
              <span className="text-muted-foreground">Compra: </span>
              {solicitud.volumenEstimado}
            </p>
          )}

          {solicitud.mensaje && (
            <p className="mt-1 text-base text-muted-foreground">
              “{solicitud.mensaje}”
            </p>
          )}

          {solicitud.clienteExistente && solicitud.estado === "pendiente" && (
            <p className="mt-1 text-base text-brand-orange-dark">
              Ya es cliente: {solicitud.clienteExistente.nombre}
            </p>
          )}

          {solicitud.motivoRechazo && (
            <p className="mt-1 text-base text-muted-foreground">
              Motivo del rechazo: {solicitud.motivoRechazo}
            </p>
          )}
        </div>

        <div className="flex flex-col items-end gap-2">
          <EtiquetaEstado
            estado={
              solicitud.estado === "pendiente"
                ? "pendiente"
                : solicitud.estado === "aprobada"
                  ? "aceptado"
                  : "rechazado"
            }
          />
          <span className="tabular text-base text-muted-foreground">
            {fechaHora.format(solicitud.resueltoAt ?? solicitud.createdAt)}
          </span>
          {solicitud.customerId && (
            <Link
              href={`/admin/clientes/${solicitud.customerId}`}
              className="text-base font-medium text-brand-orange-dark hover:underline"
            >
              Ver ficha
            </Link>
          )}
          {solicitud.estado === "aprobada" && <LinkDeAcceso id={solicitud.id} />}
        </div>
      </div>

      {resoluble && (
        <div className="mt-3 pl-2">
          <ResolverSolicitud
            id={solicitud.id}
            nombre={solicitud.razonSocial || solicitud.nombre}
            listas={listas}
            clienteExistente={solicitud.clienteExistente}
            cuit={solicitud.documentoTipo === "cuit" ? solicitud.documentoNumero : null}
          />
        </div>
      )}
    </li>
  );
}

function Indicador({
  titulo,
  valor,
  detalle,
  atencion = false,
}: {
  titulo: string;
  valor: string;
  detalle: string;
  atencion?: boolean;
}) {
  return (
    <div className={atencion ? "tarjeta-atencion p-5" : "tarjeta p-5"}>
      <p className="text-base text-muted-foreground">{titulo}</p>
      <p className="tabular mt-1 text-3xl font-semibold tracking-tight">
        {valor}
      </p>
      <p className="mt-0.5 flex items-center gap-1.5 text-base text-muted-foreground">
        {atencion && <Percent className="h-4 w-4 text-brand-orange" />}
        {detalle}
      </p>
    </div>
  );
}
