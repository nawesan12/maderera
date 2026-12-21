import type { Metadata } from "next";
import Link from "next/link";
import { ChevronRight, MonitorSmartphone, Printer, Search } from "lucide-react";
import { buscarEnElManual, manualPara } from "@/lib/manual";
import { requireStaff } from "@/lib/dal/session";
import { type RolStaff } from "@/lib/roles";
import { NOMBRE_DEL_PUESTO } from "@/lib/manual-puestos";
import { ICONO_DE_SECCION } from "@/components/manual/piezas";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Manual" };

/**
 * El manual de uso: una pregunta por página («¿Cómo facturo un pedido?»),
 * agrupadas por lo que se hace. Está adentro del panel porque hace falta
 * mientras se usa una pantalla; la versión para imprimir sale de los mismos
 * archivos (/manual).
 *
 * Cada puesto ve las preguntas de lo que puede hacer. La búsqueda entra por la
 * URL, así un resultado se pasa por WhatsApp tal cual.
 */
export default async function ManualPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string }>;
}) {
  const usuario = await requireStaff();
  const rol = usuario.staffRole ?? null;
  const { q } = await searchParams;
  const termino = q?.trim() ?? "";

  const [todas, resultados] = await Promise.all([
    manualPara(rol),
    termino ? buscarEnElManual(termino, rol) : Promise.resolve([]),
  ]);
  // Arriba, las pantallas del puesto: qué es cada una (pedido de Nahuel,
  // 28/11/2026). Abajo, las preguntas por tema.
  const pantallas = todas.find((s) => s.slug === "pantallas")?.paginas ?? [];
  const secciones = todas.filter((s) => s.slug !== "pantallas");

  return (
    <div className="mx-auto max-w-5xl space-y-8">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <h1 className="text-[30px] font-bold tracking-tight">Manual</h1>
        {/* Imprimir el de un puesto (casos, 71): en A4, con las capturas y sin
            menús. Cada uno imprime el suyo; el admin, el de cualquiera. */}
        <nav aria-label="Imprimir el manual" className="flex flex-wrap items-center gap-2">
          {rol && rol !== "admin" ? (
            <a
              href={`/manual?puesto=${rol}`}
              target="_blank"
              className="tarjeta-hundida inline-flex h-11 items-center gap-2 rounded-xl px-4 text-base font-medium"
            >
              <Printer className="h-5 w-5" aria-hidden />
              Imprimir el de mi puesto
            </a>
          ) : (
            <>
              <span className="inline-flex items-center gap-2 text-base font-medium text-muted-foreground">
                <Printer className="h-5 w-5" aria-hidden />
                Imprimir el de este puesto:
              </span>
              {(["vendedor", "deposito", "aserradero", "contador"] as RolStaff[]).map((r) => (
                <a
                  key={r}
                  href={`/manual?puesto=${r}`}
                  target="_blank"
                  className="tarjeta-hundida inline-flex h-11 items-center rounded-xl px-4 text-base font-medium"
                >
                  {NOMBRE_DEL_PUESTO[r]}
                </a>
              ))}
              <a
                href="/manual"
                target="_blank"
                className="inline-flex h-11 items-center rounded-xl px-3 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
              >
                Entero
              </a>
            </>
          )}
        </nav>
      </header>

      <form method="get" role="search">
        <label htmlFor="q" className="sr-only">
          ¿Qué querés hacer?
        </label>
        <div className="relative">
          <Search className="pointer-events-none absolute left-4 top-1/2 h-6 w-6 -translate-y-1/2 text-muted-foreground" />
          <input
            id="q"
            name="q"
            type="search"
            defaultValue={termino}
            placeholder="¿Qué querés hacer? Facturar, cerrar la caja…"
            className="h-14 w-full rounded-2xl border bg-card pl-13 pr-4 text-lg shadow-sm"
          />
        </div>
      </form>

      {termino ? (
        <section aria-labelledby="resultados">
          <h2 id="resultados" className="mb-3 text-lg font-semibold">
            {resultados.length === 0
              ? `Nada sobre «${termino}»`
              : `Sobre «${termino}»`}
          </h2>
          {resultados.length > 0 ? (
            <ul className="tarjeta divide-y divide-linea overflow-hidden">
              {resultados.map((p) => (
                <li key={p.slug}>
                  <Pregunta slug={p.slug} pregunta={p.pregunta} />
                </li>
              ))}
            </ul>
          ) : (
            <Link
              href="/admin/ayuda"
              className="text-lg font-medium text-acento-texto hover:underline"
            >
              Ver todas las preguntas
            </Link>
          )}
        </section>
      ) : (
        <>
          {pantallas.length > 0 && (
            <section aria-labelledby="tus-pantallas" className="space-y-3">
              <h2
                id="tus-pantallas"
                className="flex items-center gap-3 text-xl font-semibold"
              >
                <MonitorSmartphone
                  className="h-6 w-6 text-acento-texto"
                  aria-hidden
                />
                {rol && rol !== "admin" ? "Tus pantallas" : "Las pantallas"}
              </h2>
              <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {pantallas.map((p) => (
                  <li key={p.slug}>
                    <Link
                      href={`/admin/ayuda/${p.slug}`}
                      className="tarjeta tarjeta-activa flex h-full flex-col gap-1 p-4"
                    >
                      <span className="text-lg font-semibold">
                        {p.pregunta}
                      </span>
                      <span className="text-base text-muted-foreground">
                        {p.descripcion}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </section>
          )}
          <h2 className="sr-only">Preguntas</h2>
          <div className="gap-5 lg:columns-2">
            {secciones.map((s) => {
              const Icono = ICONO_DE_SECCION[s.slug];
              return (
                <section
                  key={s.slug}
                  className="tarjeta mb-5 break-inside-avoid overflow-hidden"
                  aria-labelledby={`s-${s.slug}`}
                >
                  <h2
                    id={`s-${s.slug}`}
                    className="flex items-center gap-3 border-b border-linea px-5 py-4 text-xl font-semibold"
                  >
                    {Icono && (
                      <Icono
                        className="h-6 w-6 text-acento-texto"
                        aria-hidden
                      />
                    )}
                    {s.titulo}
                  </h2>
                  <ul className="divide-y divide-linea">
                    {s.paginas.map((p) => (
                      <li key={p.slug}>
                        <Pregunta slug={p.slug} pregunta={p.pregunta} />
                      </li>
                    ))}
                  </ul>
                </section>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}

function Pregunta({ slug, pregunta }: { slug: string; pregunta: string }) {
  return (
    <Link
      href={`/admin/ayuda/${slug}`}
      className="flex min-h-14 items-center justify-between gap-3 px-5 py-3 text-lg transition-colors hover:bg-hundida"
    >
      <span>{pregunta}</span>
      <ChevronRight
        className="h-5 w-5 shrink-0 text-muted-foreground"
        aria-hidden
      />
    </Link>
  );
}
