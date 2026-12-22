import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { CircleCheck, Clock, TriangleAlert } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { api, datos } from "@/lib/api/servidor";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { fechaHora, plural } from "@/lib/formato";
import { nombreDeLaTarea, nombreDelTrabajo } from "@/lib/sistema";
import {
  TarjetaDeServicio,
  ordenarServicios,
  ultimaRevision,
  vigiaDetenida,
} from "@/components/admin/servicios-del-sistema";
import { Reintentar } from "./reintentar";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Sistema" };

/**
 * Arriba, una tarjeta por servicio (WhatsApp, correo, ARCA, Mercado Pago,
 * respaldos, disco, cola…) con su estado y la última vez que anduvo: lo que
 * revisa la vigía del worker (casos de operación y fallas). Abajo, lo
 * automático que falló: los trabajos de la cola que agotaron los intentos
 * (o siguen reintentando con error) y la última corrida de cada tarea del
 * worker. Es a donde lleva el aviso «Un trabajo automático no se pudo
 * hacer», que antes terminaba en un 404 (mes simulado, M2S2-061).
 */
export default async function SistemaPage() {
  const { staffRole } = await requireStaff();
  if (!puedeEntrar("/admin/sistema", staffRole)) notFound();
  const estado = datos(await (await api()).GET("/api/v1/admin/sistema"));
  const servicios = ordenarServicios(estado.servicios);
  const noAndan = servicios.filter((s) => s.estado === "falla").length;
  const ojo = servicios.filter((s) => s.estado === "atencion").length;
  const revisado = ultimaRevision(servicios);
  // La vigía corre cada minuto en el worker: si lo último que revisó es de
  // hace un rato, el worker no está corriendo (y nadie más va a avisar).
  const detenida = vigiaDetenida(revisado);
  const fallidos = estado.trabajos.filter((t) => t.estado === "fallido").length;
  // El mismo trabajo con el mismo error va en un renglón con la cantidad:
  // veinte «next.revalidar» iguales tapaban todo lo demás (mes 23). Vienen
  // del más nuevo al más viejo: el primero de cada grupo es el que se ve.
  const grupos: { t: (typeof estado.trabajos)[number]; fallidos: string[]; cantidad: number }[] = [];
  const porClave = new Map<string, (typeof grupos)[number]>();
  for (const t of estado.trabajos) {
    const clave = [t.tipo, t.estado === "fallido" ? "f" : "r", t.ultimoError ?? ""].join("\n");
    let g = porClave.get(clave);
    if (!g) {
      g = { t, fallidos: [], cantidad: 0 };
      porClave.set(clave, g);
      grupos.push(g);
    }
    g.cantidad++;
    if (t.estado === "fallido") g.fallidos.push(t.id);
  }

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Sistema"
        resumen={`${plural(fallidos, "trabajo fallido", "trabajos fallidos")} · ${plural(estado.pendientes, "en cola", "en cola")}`}
      />

      <section aria-labelledby="servicios">
        <h2 id="servicios" className="sr-only">
          Servicios
        </h2>
        {detenida && revisado && (
          <div className="estado-problema mb-4 flex items-start gap-3 rounded-xl bg-[var(--estado-fondo)] px-4 py-3.5">
            <TriangleAlert className="mt-0.5 h-6 w-6 shrink-0" aria-hidden="true" />
            <div>
              <p className="text-lg font-bold leading-snug">La revisión automática está parada</p>
              <p className="text-base text-foreground/80">
                Lo último es de las {fechaHora.format(revisado)}: el worker no está corriendo. Avisale a quien mantiene el sistema.
              </p>
            </div>
          </div>
        )}
        {servicios.length === 0 ? (
          <div className="tarjeta overflow-hidden">
            <Vacio icono={Clock} titulo="La primera revisión corre a los pocos minutos de actualizar el sistema" />
          </div>
        ) : (
          <>
            <p
              className={`${noAndan > 0 ? "estado-problema" : ojo > 0 ? "estado-espera" : "estado-ok"} mb-3 text-xl font-bold text-[var(--estado-tinta)]`}
            >
              {noAndan > 0
                ? `${plural(noAndan, "cosa no anda", "cosas no andan")}`
                : ojo > 0
                  ? `Todo anda · ${plural(ojo, "cosa para mirar", "cosas para mirar")}`
                  : "Todo anda"}
            </p>
            <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {servicios.map((s) => (
                <TarjetaDeServicio key={s.clave} s={s} />
              ))}
            </ul>
          </>
        )}
      </section>

      <section>
        <h2 className="mb-3 text-[19px] font-bold tracking-tight">Trabajos con error</h2>
        <div className="tarjeta overflow-hidden">
          {estado.trabajos.length === 0 ? (
            <Vacio icono={CircleCheck} titulo="Nada falló en los últimos 30 días" />
          ) : (
            <ul className="divide-y divide-linea-suave">
              {grupos.map(({ t, fallidos: ids, cantidad }) => (
                <li key={t.id} className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-start sm:gap-4">
                  <div className="min-w-0 flex-1">
                    <p className="flex flex-wrap items-center gap-2">
                      <span className="text-base font-semibold">{nombreDelTrabajo(t.tipo)}</span>
                      {cantidad > 1 && <span className="tabular text-base font-semibold text-texto-2">× {cantidad}</span>}
                      <span
                        className={`${t.estado === "fallido" ? "estado-problema" : "estado-espera"} rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]`}
                      >
                        {t.estado === "fallido" ? "Falló" : `Reintentando · ${t.intentos} de ${t.maxIntentos}`}
                      </span>
                    </p>
                    {t.ultimoError && (
                      <p className="mt-1 break-words text-sm text-texto-2 [overflow-wrap:anywhere]">{t.ultimoError}</p>
                    )}
                    <p className="tabular mt-1 text-sm text-texto-3">{fechaHora.format(new Date(t.terminadoAt ?? t.createdAt))}</p>
                  </div>
                  {ids.length > 0 && <Reintentar ids={ids} />}
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <section>
        <h2 className="mb-3 text-[19px] font-bold tracking-tight">Tareas</h2>
        {/* Sin ninguna corrida todavía, decirlo: era una caja vacía (manual, 28/11). */}
        {estado.tareas.length === 0 && (
          <div className="tarjeta overflow-hidden">
            <Vacio icono={Clock} titulo="Las tareas automáticas todavía no corrieron" />
          </div>
        )}
        <ul className={`tarjeta divide-y divide-linea-suave overflow-hidden ${estado.tareas.length === 0 ? "hidden" : ""}`}>
          {estado.tareas.map((t) => (
            <li key={t.tarea} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-4 py-3">
              <span className="min-w-0 text-base font-semibold">{nombreDeLaTarea(t.tarea)}</span>
              <span
                className={`tabular text-sm ${
                  t.estado === "error"
                    ? "estado-problema font-semibold text-[var(--estado-tinta)]"
                    : t.estado === "aviso"
                      ? "estado-espera font-semibold text-[var(--estado-tinta)]"
                      : "text-texto-2"
                }`}
              >
                {/* «Aviso»: corrió, pero no pudo hacer lo suyo (las reseñas
                    sin la clave de Google decían «Bien», M4-121). */}
                {t.estado === "error"
                  ? "Error"
                  : t.estado === "aviso"
                    ? "Sin hacer"
                    : t.estado === "corriendo"
                      ? "Corriendo"
                      : "Bien"}{" "}
                · {t.periodo}
              </span>
              {t.error && <p className="w-full break-words text-sm text-texto-2 [overflow-wrap:anywhere]">{t.error}</p>}
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
