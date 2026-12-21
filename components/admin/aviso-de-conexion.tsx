import Link from "next/link";
import {
  ArrowRight,
  CreditCard,
  FileBadge,
  Mail,
  MessageCircle,
  type LucideIcon,
} from "lucide-react";
import type { Conexion } from "@/lib/dal/admin/conexiones";

/** El ícono de cada conexión. */
export const ICONO_DE_CONEXION: Record<Conexion["clave"], LucideIcon> = {
  mercadopago: CreditCard,
  whatsapp: MessageCircle,
  correo: Mail,
  arca: FileBadge,
};

/** Cómo se lee cada estado de una conexión, y con qué color. */
export const ESTADO_DE_CONEXION: Record<
  Conexion["estado"],
  { texto: string; clase: string }
> = {
  conectada: { texto: "Conectado", clase: "estado-ok" },
  desconectada: { texto: "Desconectado", clase: "estado-problema" },
  por_vencer: { texto: "Por vencer", clase: "estado-espera" },
  sin_conectar: { texto: "Sin conectar", clase: "estado-cerrado" },
  de_prueba: { texto: "De prueba", clase: "estado-info" },
};

/**
 * El botón de una conexión: dice a dónde lleva. «Volver a conectar» de
 * Mercado Pago va directo a Mercado Pago (una ruta de la API, no una
 * pantalla): por eso es un `<a>` y no un Link.
 */
export function BotonDeConexion({
  accion,
  fuerte = false,
}: {
  accion: { texto: string; href: string };
  fuerte?: boolean;
}) {
  const clase = `inline-flex min-h-11 items-center justify-center gap-2 rounded-[10px] px-4 text-base font-semibold transition-colors ${
    fuerte ? "boton-accion" : "border border-linea hover:bg-muted"
  }`;
  if (accion.href.startsWith("/api/")) {
    return (
      <a href={accion.href} className={clase}>
        {accion.texto}
      </a>
    );
  }
  return (
    <Link href={accion.href} className={clase}>
      {accion.texto}
    </Link>
  );
}

/**
 * Lo que se cortó o está por vencer, arriba del inicio del admin (casos de
 * la cuarta tanda, 73 y 74): «Mercado Pago está desconectado» con «Volver a
 * conectar», «El certificado de ARCA vence en 7 días» con la guía.
 */
export function AvisosDeConexion({ avisos }: { avisos: Conexion[] }) {
  if (avisos.length === 0) return null;
  return (
    <section aria-label="Conexiones" className="space-y-2.5">
      {avisos.map((a) => {
        const Icono = ICONO_DE_CONEXION[a.clave];
        return (
          <div
            key={a.clave}
            className={`${a.estado === "por_vencer" ? "estado-espera" : "estado-problema"} flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl bg-[var(--estado-fondo)] px-4 py-3.5`}
          >
            <Icono className="h-6 w-6 shrink-0" aria-hidden="true" />
            <div className="min-w-0 flex-1 basis-56">
              <p className="text-lg font-bold leading-snug">{a.aviso}</p>
              <p className="text-base text-foreground/80">{a.detalle}</p>
            </div>
            <div className="flex flex-wrap gap-2">
              {a.accion && <BotonDeConexion accion={a.accion} fuerte />}
              <Link
                href="/admin/conexiones"
                className="inline-flex min-h-11 items-center gap-1.5 rounded-[10px] px-3 text-base font-medium text-foreground/80 hover:text-foreground"
              >
                Ver las conexiones
                <ArrowRight className="h-4 w-4" aria-hidden="true" />
              </Link>
            </div>
          </div>
        );
      })}
    </section>
  );
}
