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
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { ACCESO, REGISTRO } from "@/lib/sitio/editables/acceso";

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
    title: tx.t("registro.seo.titulo"),
    description: tx.t("registro.seo.descripcion.parrafo"),
    robots: { index: false, follow: false },
  };
}

/**
 * Lo que se gana creando la cuenta, en concreto.
 *
 * No son beneficios genéricos de e-commerce: son las cuatro cosas que este
 * portal hace de verdad, y cada una tiene su pantalla del otro lado.
 */
/** Las cuatro ventajas, con sus textos de Textos y fotos del sitio. */
function ventajas(tx: ReturnType<typeof resolver<typeof REGISTRO>>) {
  return [
    { icono: PackageSearch, titulo: tx.ventaja1, texto: tx.ventaja1Texto },
    { icono: Ruler, titulo: tx.ventaja2, texto: tx.ventaja2Texto },
    { icono: Receipt, titulo: tx.ventaja3, texto: tx.ventaja3Texto },
    { icono: MapPin, titulo: tx.ventaja4, texto: tx.ventaja4Texto },
  ].filter((v) => v.titulo.trim());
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
  const [whatsapp, { volver }, tx] = await Promise.all([enlaceWhatsapp(), searchParams, textos()]);
  const txRegistro = resolver(tx.t, REGISTRO);
  const txAcceso = resolver(tx.t, ACCESO);

  // Quien ya entró no tiene nada que hacer acá.
  const sesion = await getSession();
  if (sesion) redirect(sesion.role === "staff" ? "/admin" : "/mi-cuenta");

  return (
    <main
      className={`grid min-h-screen ${txRegistro.mostrarVentajas !== "no" ? "lg:grid-cols-[1fr_minmax(28rem,34rem)]" : ""}`}
    >
      {/* Propuesta: solo en pantallas grandes, donde el espacio sobra. */}
      {txRegistro.mostrarVentajas !== "no" && (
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
          {txAcceso.volver}
        </Link>

        <div className="relative max-w-md">
          <p className="text-sm font-medium uppercase tracking-[0.14em] text-acento-texto">
            {txRegistro.marca}
          </p>
          <h2 className="mt-3 text-3xl font-bold leading-tight">
            {txRegistro.lema}
          </h2>

          <ul className="mt-8 space-y-6">
            {ventajas(txRegistro).map((v) => (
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
          {txRegistro.pie}
        </p>
      </section>
      )}

      {/* Formulario */}
      <section className="flex flex-col justify-center bg-sitio-alt px-4 py-12 sm:px-8">
        <div className="mx-auto w-full max-w-[460px]">
          <Link
            href="/"
            className={`mb-6 inline-flex min-h-11 items-center gap-2 text-[15px] font-medium text-texto-2 transition-colors hover:text-acento-texto ${txRegistro.mostrarVentajas !== "no" ? "lg:hidden" : ""}`}
          >
            <ArrowLeft className="h-4 w-4" />
            {txAcceso.volver}
          </Link>

          <div className="rounded-2xl border border-linea bg-card px-[30px] py-7 shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
            <PestanasAcceso activa="registro" volver={volver} textos={txAcceso} />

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
                  {txRegistro.titulo}
                </h1>
                <p className="mt-0.5 text-[15px] text-texto-2">
                  {txRegistro.bajada}
                </p>
              </div>
            </div>

            <FormularioRegistro volver={volver} textos={txRegistro} />

            <p className="mt-6 border-t pt-5 text-center text-sm text-muted-foreground">
              {txRegistro.yaTenes}{" "}
              <Link
                href={
                  volver
                    ? `/ingresar?volver=${encodeURIComponent(volver)}`
                    : "/ingresar"
                }
                className="font-medium text-acento-texto hover:underline"
              >
                {txRegistro.ingresa}
              </Link>
            </p>
          </div>

          <p className="mt-6 text-center text-xs text-muted-foreground">
            {txRegistro.cuentaCorriente}{" "}
            <a
              href={whatsapp}
              className="font-medium text-acento-texto hover:underline"
            >
              {txRegistro.escribinos}
            </a>{" "}
            {txRegistro.vinculamos}
          </p>
        </div>
      </section>
    </main>
  );
}
