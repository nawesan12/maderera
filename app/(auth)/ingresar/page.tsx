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
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { ACCESO, INGRESO } from "@/lib/sitio/editables/acceso";

/**
 * Depende de la sesión antes de dibujar nada. Con Cache Components, `next dev`
 * valida cada página por su cuenta (el `instant = false` de un layout no
 * alcanza a la página) y tapaba la pantalla con «encountered uncached data».
 * No cambia producción: la validación corre solo en desarrollo.
 */
export const instant = false;

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    title: tx.t("ingresar.seo.titulo"),
    description: tx.t("ingresar.seo.descripcion.parrafo"),
    robots: { index: false, follow: false },
  };
}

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
  searchParams: Promise<{ volver?: string; link?: string; cambio?: string }>;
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
  searchParams: Promise<{ volver?: string; link?: string; cambio?: string }>;
}) {
  const [whatsapp, { volver, link, cambio }, tx] = await Promise.all([enlaceWhatsapp(), searchParams, textos()]);
  const txIngreso = resolver(tx.t, INGRESO);
  const txAcceso = resolver(tx.t, ACCESO);

  // Con la sesión abierta, esta pantalla no tiene sentido: va a donde
  // corresponda según quién sea.
  const sesion = await getSession();
  if (sesion) redirect(sesion.role === "staff" ? "/admin" : "/mi-cuenta");

  /*
   * Volver a una pantalla del personal es que la sesión se cerró en medio del
   * trabajo (el mostrador cobrando, el taller): se dice eso, y no «Creá tu
   * cuenta», que es para clientes (objeciones del sábado, S-07).
   */
  const delPersonal = Boolean(volver && /^\/(mostrador|taller|admin|atencion)(\/|\?|$)/.test(volver));

  return (
    <main className="min-h-screen bg-sitio-alt flex flex-col items-center justify-center px-4 py-12">
      <div className="w-full max-w-[460px]">
        <Link
          href="/"
          className="mb-6 inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-texto-2 transition-colors hover:text-acento-texto"
        >
          <ArrowLeft className="h-4 w-4" />
          {txAcceso.volver}
        </Link>

        <div className="rounded-2xl border border-linea bg-card px-[30px] py-7 shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
          <PestanasAcceso activa="ingresar" volver={volver} textos={txAcceso} />

          <div className="mb-5 mt-[22px] flex items-center gap-3">
            <Image
              src={txAcceso.logo}
              alt=""
              width={40}
              height={40}
              className="rounded-[10px]"
            />
            <div>
              <h1 className="text-2xl font-bold tracking-[-0.025em]">
                {txIngreso.titulo}
              </h1>
              <p className="mt-0.5 text-[15px] text-texto-2">
                {txIngreso.bajada}
              </p>
            </div>
          </div>

          {delPersonal && (
            <p role="status" className="tarjeta-atencion mb-4 px-4 py-3 text-base">
              {/* «Cambiar de vendedor» en el mostrador: no se cerró sola
                  (casos del mostrador, 16). */}
              {cambio === "1"
                ? "Entrá con tu usuario: lo que vendas sale a tu nombre."
                : "Se cerró la sesión. Entrá de nuevo y seguís donde estabas."}
            </p>
          )}

          <FormularioIngreso volver={volver} linkAbierto={link === "1"} textos={txIngreso} />

          {!delPersonal && (
          <p className="mt-6 border-t pt-5 text-center text-sm text-muted-foreground">
            {txIngreso.sinCuenta}{" "}
            <Link
              href={
                volver
                  ? `/registro?volver=${encodeURIComponent(volver)}`
                  : "/registro"
              }
              className="font-medium text-acento-texto hover:underline"
            >
              {txIngreso.crearla}
            </Link>
          </p>
          )}
        </div>

        <p className="mt-6 text-center text-xs text-muted-foreground">
          {txIngreso.problemas}{" "}
          <a
            href={whatsapp}
            className="font-medium text-acento-texto hover:underline"
          >
            {txIngreso.problemasWhatsapp}
          </a>
        </p>
      </div>
    </main>
  );
}
