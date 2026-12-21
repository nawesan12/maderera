import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { AlertTriangle, ArrowLeft, ArrowRight, Printer } from "lucide-react";
import { NOMBRE_DEL_PUESTO, puestoParaImprimir } from "@/lib/manual-puestos";
import { puedeEntrar } from "@/lib/roles";
import { paginaDelManual, SECCIONES } from "@/lib/manual";
import { requireStaff } from "@/lib/dal/session";
import { TextoDelPaso } from "@/components/manual/piezas";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const p = await paginaDelManual(slug, null);
  return { title: p ? p.pagina.pregunta : "Manual" };
}

/**
 * Una pregunta del manual: los pasos grandes, cada uno con su captura, y al
 * pie la pregunta anterior y la siguiente.
 */
export default async function PreguntaPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const usuario = await requireStaff();
  const { slug } = await params;
  const encontrada = await paginaDelManual(slug, usuario.staffRole ?? null);
  if (!encontrada) notFound();
  const { pagina, anterior, siguiente } = encontrada;
  const puesto = puestoParaImprimir(usuario.staffRole ?? null, pagina.para);

  return (
    <article className="mx-auto max-w-4xl space-y-8">
      <Link
        href="/admin/ayuda"
        className="inline-flex min-h-11 items-center gap-2 text-base text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Manual · {SECCIONES[pagina.seccion] ?? pagina.seccion}
      </Link>

      <h1 className="text-[30px] font-bold leading-tight tracking-tight sm:text-[34px]">{pagina.pregunta}</h1>
      {/* El manual del puesto que usa esta página, para dejarlo impreso al
          lado de la caja (casos, 71). */}
      {puesto && (
        <a
          href={`/manual?puesto=${puesto}`}
          target="_blank"
          className="tarjeta-hundida inline-flex min-h-11 items-center gap-2 rounded-xl px-4 text-base font-medium"
        >
          <Printer className="h-5 w-5" aria-hidden />
          {usuario.staffRole === "admin" ? `Imprimir el manual de ${NOMBRE_DEL_PUESTO[puesto]}` : "Imprimir el de mi puesto"}
        </a>
      )}

      {/* Una pantalla: para qué sirve, cómo se ve y qué tiene. */}
      {pagina.tipo === "pantalla" && (
        <>
          {pagina.descripcion && <p className="text-xl leading-snug text-texto-2">{pagina.descripcion}</p>}
          {pagina.ruta && puedeEntrar(pagina.ruta, usuario.staffRole) && (
            <Link
              href={pagina.ruta}
              className="boton-accion inline-flex h-12 items-center gap-2 rounded-xl px-5 text-base font-semibold"
            >
              Abrir {pagina.pregunta}
              <ArrowRight className="h-5 w-5" aria-hidden />
            </Link>
          )}
          {pagina.imagen && (
            <a href={pagina.imagen} target="_blank" className="block">
              {/* eslint-disable-next-line @next/next/no-img-element -- captura fija del manual */}
              <img src={pagina.imagen} alt="" className="w-full rounded-xl border border-linea shadow-sm" />
            </a>
          )}
          <ul className="tarjeta divide-y divide-linea overflow-hidden">
            {pagina.partes.map((parte, i) => (
              <li key={i} className="px-5 py-4 text-lg leading-snug text-texto-2">
                <TextoDelPaso texto={parte} />
              </li>
            ))}
          </ul>
        </>
      )}

      <ol className="space-y-8">
        {pagina.pasos.map((paso, i) => (
          <li key={i} className="space-y-4">
            <div className="flex items-start gap-4">
              <span
                className="boton-accion flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-lg font-bold"
                aria-hidden
              >
                {i + 1}
              </span>
              <p className="pt-1 text-xl leading-snug text-texto-2">
                <TextoDelPaso texto={paso.texto} />
              </p>
            </div>
            {paso.imagen && (
              <a href={paso.imagen} target="_blank" className="block sm:pl-14">
                {/* eslint-disable-next-line @next/next/no-img-element -- capturas fijas del manual, sin optimizar */}
                <img
                  src={paso.imagen}
                  alt=""
                  loading="lazy"
                  className="w-full rounded-xl border border-linea shadow-sm"
                />
              </a>
            )}
          </li>
        ))}
      </ol>

      {pagina.ojo && (
        <p className="tarjeta-atencion flex items-start gap-3 rounded-xl px-5 py-4 text-lg">
          <AlertTriangle className="mt-0.5 h-6 w-6 shrink-0" aria-hidden />
          <span>
            <TextoDelPaso texto={pagina.ojo} />
          </span>
        </p>
      )}

      {pagina.verTambien.length > 0 && (
        <nav aria-label="Ver también" className="flex flex-wrap gap-2">
          {pagina.verTambien.map((v) => (
            <Link
              key={v.slug}
              href={`/admin/ayuda/${v.slug}`}
              className="tarjeta-hundida inline-flex min-h-11 items-center rounded-xl px-4 text-base font-medium"
            >
              {v.texto}
            </Link>
          ))}
        </nav>
      )}

      <nav className="grid gap-3 border-t border-linea pt-6 sm:grid-cols-2" aria-label="Otras preguntas">
        {anterior ? (
          <Link href={`/admin/ayuda/${anterior.slug}`} className="tarjeta tarjeta-activa flex items-center gap-3 p-4">
            <ArrowLeft className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
            <span className="text-base font-medium">{anterior.pregunta}</span>
          </Link>
        ) : (
          <span />
        )}
        {siguiente && (
          <Link
            href={`/admin/ayuda/${siguiente.slug}`}
            className="tarjeta tarjeta-activa flex items-center justify-end gap-3 p-4 text-right"
          >
            <span className="text-base font-medium">{siguiente.pregunta}</span>
            <ArrowRight className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
          </Link>
        )}
      </nav>
    </article>
  );
}
