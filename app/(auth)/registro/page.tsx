import type { Metadata } from "next";
import { Suspense } from "react";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import Image from "next/image";
import Link from "next/link";
import { PestanasAcceso } from "@/components/pestanas-acceso";
import { redirect } from "next/navigation";
import { ArrowLeft, MapPin, PackageSearch, Receipt, Ruler } from "lucide-react";
import { getSession } from "@/lib/dal/session";
import { FormularioRegistro } from "./formulario";
import Cargando from "../loading";

/**
 * Depende de la sesión antes de dibujar nada. Con Cache Components, `next dev`
 * valida cada página por su cuenta (el `instant = false` de un layout no
 * alcanza a la página) y tapaba la pantalla con «encountered uncached data».
 * No cambia producción: la validación corre solo en desarrollo.
 */
export const instant = false;

export const metadata: Metadata = {
  title: "Crear cuenta",
  description:
    "Creá tu cuenta para seguir tus pedidos, ver tus presupuestos y tu cuenta corriente en Maderera Juan B. Justo.",
  robots: { index: false, follow: false },
};

/**
 * Lo que se gana creando la cuenta, en concreto.
 *
 * No son beneficios genéricos de e-commerce: son las cuatro cosas que este
 * portal hace de verdad, y cada una tiene su pantalla del otro lado.
 */
const VENTAJAS = [
  {
    icono: PackageSearch,
    titulo: "Seguí tu pedido",
    texto: "Mirá en qué anda sin llamar por teléfono, desde que entra hasta que lo retirás.",
  },
  {
    icono: Ruler,
    titulo: "Tus presupuestos, guardados",
    texto: "Los aceptás desde acá y pasan a pedido con los precios que te pasamos.",
  },
  {
    icono: Receipt,
    titulo: "Tu cuenta corriente",
    texto: "El saldo y cada movimiento, con el detalle de dónde salió cada cifra.",
  },
  {
    icono: MapPin,
    titulo: "Direcciones de obra",
    texto: "Se guardan una vez y no las volvés a tipear en cada compra.",
  },
];

/*
 * La pantalla mira la sesión (para mandar a quien ya entró adonde le toca) y
 * el destino de la URL: con Cache Components eso no entra en lo que se arma
 * de antemano y va adentro de un `<Suspense>` de la propia página, como dice
 * la guía de autenticación (node_modules/next/dist/docs/01-app/02-guides/
 * authentication-with-cache-components.md). El `loading` del grupo no
 * alcanza: al ir de «Crear cuenta» a «Ingresar» queda arriba y no se vuelve
 * a mostrar, y Next avisaba en la consola que la navegación se trababa.
 */
export default function RegistroPage({
  searchParams,
}: {
  searchParams: Promise<{ volver?: string }>;
}) {
  return (
    <Suspense fallback={<Cargando />}>
      <Registro searchParams={searchParams} />
    </Suspense>
  );
}

async function Registro({
  searchParams,
}: {
  searchParams: Promise<{ volver?: string }>;
}) {
  const whatsapp = await enlaceWhatsapp();
  const { volver } = await searchParams;

  // Quien ya entró no tiene nada que hacer acá.
  const sesion = await getSession();
  if (sesion) redirect(sesion.role === "staff" ? "/admin" : "/mi-cuenta");

  return (
    <main className="grid min-h-screen lg:grid-cols-[1fr_minmax(28rem,34rem)]">
      {/* Propuesta: solo en pantallas grandes, donde el espacio sobra. */}
      <section className="relative hidden flex-col justify-between overflow-hidden bg-brand-gray p-12 text-white lg:flex">
        <div
          aria-hidden
          className="absolute inset-0 opacity-[0.07]"
          style={{
            backgroundImage:
              "repeating-linear-gradient(102deg, #fff 0 1px, transparent 1px 22px)",
          }}
        />

        <Link
          href="/"
          className="relative inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-white/80 transition-colors hover:text-white"
        >
          <ArrowLeft className="h-4 w-4" />
          Volver al sitio
        </Link>

        <div className="relative max-w-md">
          <p className="text-sm font-medium uppercase tracking-[0.14em] text-acento-texto">
            Desde 1981 en Mar del Plata
          </p>
          <h2 className="mt-3 text-3xl font-bold leading-tight">
            Tu obra, ordenada en un solo lugar
          </h2>

          <ul className="mt-8 space-y-6">
            {VENTAJAS.map((v) => (
              <li key={v.titulo} className="flex gap-4">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-orange/15 text-brand-orange">
                  <v.icono className="h-5 w-5" />
                </span>
                <span>
                  <span className="block font-semibold">{v.titulo}</span>
                  <span className="mt-0.5 block text-sm leading-relaxed text-white/65">
                    {v.texto}
                  </span>
                </span>
              </li>
            ))}
          </ul>
        </div>

        <p className="relative text-sm text-white/50">
          Casa Central y Aserradero · Marca propia Moldava
        </p>
      </section>

      {/* Formulario */}
      <section className="flex flex-col justify-center bg-sitio-alt px-4 py-12 sm:px-8">
        <div className="mx-auto w-full max-w-[460px]">
          <Link
            href="/"
            className="mb-6 inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-texto-2 transition-colors hover:text-acento-texto lg:hidden"
          >
            <ArrowLeft className="h-4 w-4" />
            Volver al sitio
          </Link>

          <div className="rounded-2xl border border-linea bg-card px-[30px] py-7 shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
            <PestanasAcceso activa="registro" volver={volver} />

            <div className="mb-5 mt-[22px] flex items-center gap-3">
              <Image
                src="/cropped-icon-180x180.png"
                alt=""
                width={40}
                height={40}
                className="rounded-[10px]"
              />
              <div>
                <h1 className="text-2xl font-bold tracking-[-0.025em]">
                  Creá tu cuenta
                </h1>
                <p className="mt-0.5 text-[15px] text-texto-2">
                  Con la cuenta web seguís tus pedidos y presupuestos.
                </p>
              </div>
            </div>

            <FormularioRegistro volver={volver} />

            <p className="mt-6 border-t pt-5 text-center text-sm text-muted-foreground">
              ¿Ya tenés cuenta?{" "}
              <Link
                href={
                  volver
                    ? `/ingresar?volver=${encodeURIComponent(volver)}`
                    : "/ingresar"
                }
                className="font-medium text-acento-texto hover:underline"
              >
                Ingresá
              </Link>
            </p>
          </div>

          <p className="mt-6 text-center text-xs text-muted-foreground">
            ¿Comprás a cuenta corriente?{" "}
            <a
              href={whatsapp}
              className="font-medium text-acento-texto hover:underline"
            >
              Escribinos
            </a>{" "}
            y vinculamos tu cuenta del mostrador.
          </p>
        </div>
      </section>
    </main>
  );
}
