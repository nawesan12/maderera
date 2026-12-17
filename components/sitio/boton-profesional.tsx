"use client";

import { Suspense } from "react";
import Link from "next/link";
import { useEstado } from "@/lib/estado-context";

const CLASE =
  "mt-5 flex h-12 w-fit items-center rounded-[10px] bg-accion px-[22px] text-[15.5px] font-semibold text-white transition-colors hover:bg-accion-hover";

/**
 * La acción del bloque de profesionales de la portada. La portada sale igual
 * para todos, y al profesional ya adentro le ofrecía «Solicitar cuenta
 * profesional» (mes 23): con la sesión resuelta, lo lleva a su portal.
 */
interface Textos {
  /** Para quien todavía no tiene cuenta profesional. */
  texto: string;
  /** Para el profesional que ya entró. */
  textoProfesional: string;
}

/**
 * Los textos llegan del servidor, editables en el panel (Textos y fotos del
 * sitio › Portada).
 */
export function BotonProfesional(textos: Textos) {
  return (
    <Suspense fallback={<Boton profesional={false} {...textos} />}>
      <BotonVigente {...textos} />
    </Suspense>
  );
}

function BotonVigente(textos: Textos) {
  const { sesion } = useEstado();
  return <Boton profesional={Boolean(sesion?.profesional)} {...textos} />;
}

function Boton({ profesional, texto, textoProfesional }: Textos & { profesional: boolean }) {
  return (
    <Link href="/profesionales" className={CLASE}>
      {profesional ? textoProfesional : texto}
    </Link>
  );
}
