import type { Metadata } from "next";
import { Suspense } from "react";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import Image from "next/image";
import Link from "next/link";
import { PestanasAcceso } from "@/components/pestanas-acceso";
import { redirect } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { getSession } from "@/lib/dal/session";
import { FormularioIngreso } from "./formulario";
import Cargando from "../loading";

/**
 * Depende de la sesión antes de dibujar nada. Con Cache Components, `next dev`
 * valida cada página por su cuenta (el `instant = false` de un layout no
 * alcanza a la página) y tapaba la pantalla con «encountered uncached data».
 * No cambia producción: la validación corre solo en desarrollo.
 */
export const instant = false;

export const metadata: Metadata = {
  title: "Ingresar",
  description:
    "Entrá a tu cuenta de Maderera Juan B. Justo para ver tus pedidos, presupuestos y cuenta corriente.",
  robots: { index: false, follow: false },
};

/*
 * La pantalla mira la sesión (para mandar a quien ya entró adonde le toca) y
 * el destino de la URL: con Cache Components eso no entra en lo que se arma
 * de antemano y va adentro de un `<Suspense>` de la propia página, como dice
 * la guía de autenticación (node_modules/next/dist/docs/01-app/02-guides/
 * authentication-with-cache-components.md). El `loading` del grupo no
 * alcanza: al ir de «Crear cuenta» a «Ingresar» queda arriba y no se vuelve
 * a mostrar, y Next avisaba en la consola que la navegación se trababa.
 */
export default function IngresarPage({
  searchParams,
}: {
  searchParams: Promise<{ volver?: string; link?: string }>;
}) {
  return (
    <Suspense fallback={<Cargando />}>
      <Ingreso searchParams={searchParams} />
    </Suspense>
  );
}

async function Ingreso({
  searchParams,
}: {
  searchParams: Promise<{ volver?: string; link?: string }>;
}) {
  const whatsapp = await enlaceWhatsapp();
  const { volver, link } = await searchParams;

  // Con la sesión abierta, esta pantalla no tiene sentido: va a donde
  // corresponda según quién sea.
  const sesion = await getSession();
  if (sesion) redirect(sesion.role === "staff" ? "/admin" : "/mi-cuenta");

  return (
    <main className="min-h-screen bg-sitio-alt flex flex-col items-center justify-center px-4 py-12">
      <div className="w-full max-w-[460px]">
        <Link
          href="/"
          className="mb-6 inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-texto-2 transition-colors hover:text-acento-texto"
        >
          <ArrowLeft className="h-4 w-4" />
          Volver al sitio
        </Link>

        <div className="rounded-2xl border border-linea bg-card px-[30px] py-7 shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <PestanasAcceso activa="ingresar" volver={volver} />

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
                Entrá a tu cuenta
              </h1>
              <p className="mt-0.5 text-[15px] text-texto-2">
                Para seguir pedidos, presupuestos y tu cuenta corriente.
              </p>
            </div>
          </div>

          <FormularioIngreso volver={volver} linkAbierto={link === "1"} />

          <p className="mt-6 border-t pt-5 text-center text-sm text-muted-foreground">
            ¿Todavía no tenés cuenta?{" "}
            <Link
              href={
                volver
                  ? `/registro?volver=${encodeURIComponent(volver)}`
                  : "/registro"
              }
              className="font-medium text-acento-texto hover:underline"
            >
              Creala en un minuto
            </Link>
          </p>
        </div>

        <p className="mt-6 text-center text-xs text-muted-foreground">
          ¿Problemas para entrar? Escribinos al{" "}
          <a
            href={whatsapp}
            className="font-medium text-acento-texto hover:underline"
          >
            WhatsApp de Casa Central
          </a>
        </p>
      </div>
    </main>
  );
}
