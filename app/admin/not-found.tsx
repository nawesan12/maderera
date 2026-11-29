import Link from "next/link";

/**
 * Lo que no existe adentro del panel (un cliente borrado, un enlace viejo):
 * con el menú alrededor y la vuelta al Resumen. Caía en la 404 del sitio, con
 * «Ir al sitio» y sin forma de volver al panel (manual, 28/11/2026).
 */
export default function NoEncontradoEnElPanel() {
  return (
    <section className="mx-auto flex max-w-lg flex-col items-center py-20 text-center">
      <h1 className="text-[28px] font-bold tracking-tight">Esto no está</h1>
      <p className="mt-2 text-lg text-texto-2">Puede que se haya borrado o que el enlace sea viejo.</p>
      <Link href="/admin" className="boton-accion mt-7 inline-flex h-12 items-center rounded-xl px-6 text-base font-semibold">
        Volver al panel
      </Link>
    </section>
  );
}
