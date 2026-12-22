import Link from "next/link";
import {
  ArrowRight,
  AudioLines,
  Clock,
  CreditCard,
  Database,
  DatabaseBackup,
  FileBadge,
  Globe,
  HardDrive,
  ListChecks,
  LockKeyhole,
  Mail,
  MessageCircle,
  RefreshCw,
  Server,
  type LucideIcon,
} from "lucide-react";
import type { Esquemas } from "@/lib/api/tipos";
import { haceCuanto } from "@/lib/formato";

/**
 * Cómo está cada servicio según la vigía del worker (backend/internal/vigia,
 * casos de operación y fallas): una tarjeta por servicio en /admin/sistema, y
 * lo que no anda arriba del inicio del admin.
 */

export type Servicio = Esquemas["EstadoDelSistema"]["servicios"][number];

const ICONO: Record<string, LucideIcon> = {
  whatsapp: MessageCircle,
  correo: Mail,
  arca: FileBadge,
  mercadopago: CreditCard,
  respaldos: DatabaseBackup,
  disco: HardDrive,
  cola: ListChecks,
  base: Database,
  https: LockKeyhole,
  dominio: Globe,
  whisper: AudioLines,
  reloj: Clock,
  despliegue: RefreshCw,
};

const ESTADO: Record<Servicio["estado"], { texto: string; clase: string; orden: number }> = {
  falla: { texto: "No anda", clase: "estado-problema", orden: 0 },
  atencion: { texto: "Ojo", clase: "estado-espera", orden: 1 },
  bien: { texto: "Anda", clase: "estado-ok", orden: 2 },
  apagado: { texto: "Sin conectar", clase: "estado-cerrado", orden: 3 },
};

/** Lo que no anda primero; dentro de cada estado, el orden de la vigía. */
export function ordenarServicios(servicios: Servicio[]): Servicio[] {
  return servicios
    .map((s, i) => ({ s, i }))
    .sort((a, b) => ESTADO[a.s.estado].orden - ESTADO[b.s.estado].orden || a.i - b.i)
    .map(({ s }) => s);
}

/** La vigía corre cada minuto: si lo último revisado tiene más de esto, el worker no corre. */
export const VIGIA_DETENIDA_MS = 15 * 60 * 1000;

/** El último chequeo de todos, o null si todavía no corrió ninguno. */
export function ultimaRevision(servicios: Servicio[]): Date | null {
  let max = 0;
  for (const s of servicios) max = Math.max(max, new Date(s.chequeadoAt).getTime());
  return max ? new Date(max) : null;
}

/** Si la vigía dejó de revisar (el worker no corre). */
export function vigiaDetenida(revisado: Date | null, ahora: Date = new Date()): boolean {
  return revisado !== null && ahora.getTime() - revisado.getTime() > VIGIA_DETENIDA_MS;
}

function cuando(s: Servicio): string | null {
  if (s.estado === "bien" || s.estado === "apagado") return null;
  const ultimo = s.ultimoBienAt ? new Date(s.ultimoBienAt) : null;
  return ultimo ? `Anduvo bien por última vez ${haceCuanto(ultimo)}` : "Todavía no anduvo bien desde que se revisa";
}

export function TarjetaDeServicio({ s }: { s: Servicio }) {
  const Icono = ICONO[s.clave] ?? Server;
  const e = ESTADO[s.estado];
  const problema = s.estado === "falla" || s.estado === "atencion";
  const cuandoAnduvo = cuando(s);
  return (
    // La familia del estado pinta solo el ícono, la pastilla, el título y el
    // borde: en la tarjeta entera teñía también el detalle.
    <li className="tarjeta relative flex flex-col gap-3 p-4">
      {problema && (
        <span
          className={`${e.clase} pointer-events-none absolute inset-0 rounded-[inherit] ring-2 ring-[var(--estado-acento)]`}
          aria-hidden="true"
        />
      )}
      <div className="flex items-center gap-3">
        <span
          className={`${e.clase} flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[var(--estado-fondo)] text-[var(--estado-tinta)]`}
          aria-hidden="true"
        >
          <Icono className="h-6 w-6" />
        </span>
        <h3 className="min-w-0 flex-1 text-lg font-bold leading-tight">{s.nombre}</h3>
        <span
          className={`${e.clase} shrink-0 rounded-full bg-[var(--estado-fondo)] px-3 py-1 text-base font-semibold text-[var(--estado-tinta)]`}
        >
          {e.texto}
        </span>
      </div>
      {problema && s.titulo && <p className={`${e.clase} text-lg font-semibold leading-snug`}>{s.titulo}</p>}
      {s.detalle && <p className="break-words text-base text-texto-2 [overflow-wrap:anywhere]">{s.detalle}</p>}
      {problema && s.queHacer && (
        <p className="break-words rounded-[10px] bg-hundida px-3 py-2.5 text-base [overflow-wrap:anywhere]">
          <span className="font-semibold">Qué hacer: </span>
          {s.queHacer}
        </p>
      )}
      <div className="mt-auto flex flex-wrap items-center justify-between gap-x-4 gap-y-2 pt-1">
        <p className="text-sm text-texto-3">
          {cuandoAnduvo ?? `Revisado ${haceCuanto(new Date(s.chequeadoAt))}`}
        </p>
        {problema && s.href && s.href !== "/admin/sistema" && (
          <Link
            href={s.href}
            className="boton-accion inline-flex min-h-11 items-center gap-1.5 rounded-[10px] px-4 text-base font-semibold"
          >
            Ir a arreglarlo
            <ArrowRight className="h-4 w-4" aria-hidden="true" />
          </Link>
        )}
      </div>
    </li>
  );
}

/**
 * Arriba del inicio del admin: lo que no anda y no está ya en los avisos de
 * conexión (Mercado Pago, WhatsApp, correo y ARCA tienen el suyo).
 */
export function AvisoDelSistema({ servicios, yaAvisados }: { servicios: Servicio[]; yaAvisados: string[] }) {
  const fallas = servicios.filter((s) => s.estado === "falla" && !yaAvisados.includes(s.clave));
  if (fallas.length === 0) return null;
  const [primera] = fallas;
  return (
    <section
      aria-label="Estado del sistema"
      className="estado-problema flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl bg-[var(--estado-fondo)] px-4 py-3.5"
    >
      <Server className="h-6 w-6 shrink-0" aria-hidden="true" />
      <div className="min-w-0 flex-1 basis-56">
        <p className="text-lg font-bold leading-snug">{primera.titulo || `${primera.nombre} no anda`}</p>
        <p className="text-base text-foreground/80">
          {fallas.length > 1 ? `Y ${fallas.length - 1} cosa${fallas.length > 2 ? "s" : ""} más del sistema.` : primera.detalle}
        </p>
      </div>
      <Link href="/admin/sistema" className="boton-accion inline-flex min-h-11 items-center gap-1.5 rounded-[10px] px-4 text-base font-semibold">
        Ver qué pasa
        <ArrowRight className="h-4 w-4" aria-hidden="true" />
      </Link>
    </section>
  );
}
