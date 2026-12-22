import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, Mail, MessageCircle, Phone, UserCheck } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { clientesSinComprar } from "@/lib/dal/admin/crecer";
import { enlaceDeWhatsapp, fechaCorta, formatearMonto, plural, primerNombre } from "@/lib/formato";
import { RUBROS_CLIENTE } from "@/lib/rubros-cliente";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Dejaron de comprar" };

const DIAS = [60, 90, 180] as const;

function leerDias(crudo: string | undefined): number {
  const n = Number(crudo);
  return DIAS.includes(n as (typeof DIAS)[number]) ? n : 90;
}

/**
 * El mensaje ya escrito. A una empresa se le habla en plural y sin su primera
 * palabra («Hola Carpintería» suena raro); a una persona, por su nombre.
 */
function mensajeDe(nombre: string, tipo: string): string {
  if (tipo === "profesional" && !/^(arq|ing|lic|sr|sra)\.?\s/i.test(nombre)) {
    return "Hola, ¿cómo andan? Les escribimos de la maderera: hace un tiempo que no pasan y queríamos saber si necesitan algo para sus trabajos. Si quieren les pasamos precio.";
  }
  const pn = primerNombre(nombre);
  return `Hola${pn ? ` ${pn}` : ""}, ¿cómo estás? Te escribimos de la maderera: hace un tiempo que no pasás y queríamos saber si necesitás algo. Si querés te pasamos precio.`;
}

/**
 * Clientes que dejaron de comprar (casos de la dueña, 49).
 *
 * Los que compraban seguido —tres compras o más en el año antes de la
 * última— y hace más de 60, 90 o 180 días que no vuelven, de lo que más
 * gastaban por mes a lo que menos. Cada uno con WhatsApp con el mensaje ya
 * escrito, la llamada y el seguimiento para anotar qué dijo.
 */
export default async function SinComprarPage({ searchParams }: { searchParams: Promise<{ dias?: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/clientes/sin-comprar", usuario.staffRole)) notFound();
  const dias = leerDias((await searchParams).dias);
  const clientes = await clientesSinComprar(dias);
  const rubro = (v: string | null) => RUBROS_CLIENTE.find((r) => r.valor === v)?.etiqueta;
  const suma = clientes.reduce((t, c) => t + c.porMes, 0);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/clientes"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a clientes
      </Link>

      <EncabezadoPanel
        titulo="Dejaron de comprar"
        resumen={
          clientes.length > 0
            ? `${plural(clientes.length, "cliente", "clientes")} · gastaban ${formatearMonto(Math.round(suma))} por mes entre todos`
            : undefined
        }
      >
        {puedeEntrar("/admin/campanas", usuario.staffRole) && clientes.length > 0 && (
          <Link
            href={`/admin/campanas/nueva?sinComprar=${Math.round(dias / 30)}`}
            className="inline-flex h-11 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
          >
            <Mail className="h-5 w-5" aria-hidden="true" />
            Mandarles una oferta por correo
          </Link>
        )}
      </EncabezadoPanel>

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Sin comprar hace más de">
        {DIAS.map((d) => (
          <Link
            key={d}
            href={d === 90 ? "/admin/clientes/sin-comprar" : `/admin/clientes/sin-comprar?dias=${d}`}
            aria-current={dias === d ? "page" : undefined}
            className={`inline-flex min-h-11 items-center whitespace-nowrap rounded-lg px-4 text-base font-medium transition-colors ${
              dias === d ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            Más de {d} días
          </Link>
        ))}
      </div>

      {clientes.length === 0 ? (
        <Vacio icono={UserCheck} titulo={`Los que compraban seguido volvieron en los últimos ${dias} días`} />
      ) : (
        <ul className="space-y-3">
          {clientes.map((c) => {
            const mensaje = mensajeDe(c.nombre, c.tipo);
            return (
              <li key={c.id} className="tarjeta flex flex-wrap items-center gap-x-6 gap-y-3 p-4">
                <div className="min-w-0 flex-1 basis-64">
                  <Link href={`/admin/clientes/${c.id}`} className="text-lg font-semibold hover:text-acento-texto">
                    {c.nombre}
                  </Link>
                  {rubro(c.rubro) && <span className="ml-2 text-base text-muted-foreground">{rubro(c.rubro)}</span>}
                  <p className="text-base text-muted-foreground">
                    Última compra {fechaCorta.format(new Date(c.ultima))} · hace {c.diasSinComprar} días
                  </p>
                </div>
                <div className="min-w-[9rem]">
                  <p className="tabular text-xl font-bold">{formatearMonto(Math.round(c.porMes))}</p>
                  <p className="text-sm text-muted-foreground">por mes · {plural(c.compras, "compra", "compras")} en el año</p>
                </div>
                <div className="flex w-full flex-wrap gap-2 sm:w-auto">
                  {c.telefono ? (
                    <>
                      <a
                        href={enlaceDeWhatsapp(c.telefono, mensaje)}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-lg bg-verde-whatsapp px-4 text-base font-medium text-white transition-colors hover:bg-brand-green/90 sm:flex-none"
                      >
                        <MessageCircle className="h-5 w-5" aria-hidden="true" />
                        Escribirle por WhatsApp
                      </a>
                      <a
                        href={`tel:${c.telefono.replace(/[^\d+]/g, "")}`}
                        aria-label={`Llamar a ${c.nombre}`}
                        className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-linea px-3 text-base hover:bg-muted"
                      >
                        <Phone className="h-5 w-5" aria-hidden="true" />
                      </a>
                    </>
                  ) : (
                    <Link
                      href={`/admin/clientes/${c.id}`}
                      className="inline-flex min-h-11 flex-1 items-center justify-center rounded-lg border border-linea px-4 text-base font-medium hover:bg-muted sm:flex-none"
                    >
                      Sin teléfono · Abrir la ficha
                    </Link>
                  )}
                  <Link
                    href={`/admin/clientes/seguimiento?cliente=${c.id}`}
                    className="inline-flex min-h-11 flex-1 items-center justify-center rounded-lg border border-linea px-4 text-base font-medium hover:bg-muted sm:flex-none"
                  >
                    Anotar seguimiento
                  </Link>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
