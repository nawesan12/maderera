import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowRight, ExternalLink, SearchX } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { visitasDelSitio } from "@/lib/dal/admin/presencia";
import { contar } from "@/lib/formato";
import { urlSitio } from "@/lib/seo";
import { etiquetaDeOrigen } from "@/lib/sitio/origenes";
import { ArmarLink } from "./armar-link";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Visitas del sitio" };

const PERIODOS = [7, 30, 90] as const;

function leerDias(v: string | undefined): number {
  const n = Number(v);
  return PERIODOS.includes(n as (typeof PERIODOS)[number]) ? n : 30;
}

/** «/catalogo/mdf-18» como se lee: la portada, el catálogo, la ficha. */
function nombreDeRuta(ruta: string): string {
  if (ruta === "/") return "Portada";
  const [, primera, resto] = ruta.split("/");
  const nombres: Record<string, string> = {
    catalogo: "Catálogo",
    moldava: "Moldava",
    corte: "Corte a medida",
    contacto: "Contacto",
    sucursales: "Sucursales",
    nosotros: "Nosotros",
    profesionales: "Profesionales",
    eventos: "Eventos",
    carrito: "Presupuesto",
    stock: "Stock",
    documentacion: "Documentación técnica",
  };
  const base = nombres[primera] ?? primera;
  if (!resto) return base;
  const texto = decodeURIComponent(ruta.split("/").slice(2).join("/")).replace(/-/g, " ");
  return `${base} › ${texto.charAt(0).toUpperCase()}${texto.slice(1)}`;
}

const diaCorto = new Intl.DateTimeFormat("es-AR", { day: "numeric", month: "numeric", timeZone: "UTC" });

/**
 * Visitas del sitio (casos de la cuarta tanda, 63 y 64): cuánta gente entra
 * por día, qué mira, qué busca y no encuentra, y de qué link llegó. Sin
 * herramientas de afuera: el sitio cuenta las visitas solo (sin guardar IP ni
 * nada de nadie) y el tablero sale de esos números.
 */
export default async function VisitasDelSitioPage({ searchParams }: { searchParams: Promise<{ dias?: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/sitio", usuario.staffRole)) notFound();
  const dias = leerDias((await searchParams).dias);
  const t = await visitasDelSitio(dias);
  const maximo = Math.max(1, ...t.porDia.map((d) => d.visitas));
  const promedio = Math.round(t.visitas / Math.max(1, t.dias));
  const conLink = t.origenes.reduce((s, o) => s + o.visitas, 0);

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Visitas del sitio" resumen={`Últimos ${dias} días`} />

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Período">
        {PERIODOS.map((d) => (
          <Link
            key={d}
            href={d === 30 ? "/admin/sitio" : `/admin/sitio?dias=${d}`}
            aria-current={dias === d ? "page" : undefined}
            className={`inline-flex min-h-11 items-center whitespace-nowrap rounded-lg px-4 text-base font-medium transition-colors ${
              dias === d ? "boton-accion" : "border text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            {d} días
          </Link>
        ))}
      </div>

      <section className="grid gap-3 sm:grid-cols-3" aria-label="Los números">
        <article className="tarjeta p-4">
          <p className="text-base text-muted-foreground">Visitas</p>
          <p className="tabular text-3xl font-bold">{t.visitas.toLocaleString("es-AR")}</p>
          <p className="text-base text-muted-foreground">{contar(promedio, "por día", "por día")}</p>
        </article>
        <article className="tarjeta p-4">
          <p className="text-base text-muted-foreground">Páginas vistas</p>
          <p className="tabular text-3xl font-bold">{t.paginas.toLocaleString("es-AR")}</p>
          <p className="text-base text-muted-foreground">
            {t.visitas > 0 ? `${(t.paginas / t.visitas).toLocaleString("es-AR", { maximumFractionDigits: 1 })} por visita` : "—"}
          </p>
        </article>
        <article className="tarjeta p-4">
          <p className="text-base text-muted-foreground">Llegaron por un link de Instagram o de una campaña</p>
          <p className="tabular text-3xl font-bold">{conLink.toLocaleString("es-AR")}</p>
          <p className="text-base text-muted-foreground">
            {t.origenes[0] ? `más de ${etiquetaDeOrigen(t.origenes[0].origen)}` : "todavía ninguno"}
          </p>
        </article>
      </section>

      <section className="tarjeta p-5" aria-labelledby="por-dia">
        <h2 id="por-dia" className="text-lg font-semibold">
          Visitas por día
        </h2>
        <div className="mt-4 flex h-40 items-end gap-[2px]" aria-hidden="true">
          {t.porDia.map((d) => (
            <div
              key={d.dia}
              title={`${diaCorto.format(new Date(`${d.dia}T00:00:00Z`))}: ${d.visitas}`}
              className="flex-1 rounded-t-[3px] bg-brand-orange/80"
              style={{ height: `${Math.max(d.visitas > 0 ? 4 : 1, (d.visitas / maximo) * 100)}%`, opacity: d.visitas > 0 ? 1 : 0.25 }}
            />
          ))}
        </div>
        <div className="mt-1.5 flex justify-between text-sm text-muted-foreground" aria-hidden="true">
          <span>{diaCorto.format(new Date(`${t.porDia[0]?.dia}T00:00:00Z`))}</span>
          <span>hoy</span>
        </div>
        <table className="sr-only" data-tabla="fija">
          <caption>Visitas por día</caption>
          <tbody>
            {t.porDia.map((d) => (
              <tr key={d.dia}>
                <th scope="row">{d.dia}</th>
                <td>{d.visitas}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="tarjeta p-5" aria-labelledby="sin-resultado">
          <h2 id="sin-resultado" className="text-lg font-semibold">
            Lo que buscan y no hay
          </h2>
          {t.sinResultado.length === 0 ? (
            <p className="mt-3 flex items-center gap-2 text-base text-muted-foreground">
              <SearchX className="h-5 w-5" aria-hidden />
              Todo lo que buscaron dio resultados.
            </p>
          ) : (
            <ul className="mt-3 divide-y divide-linea">
              {t.sinResultado.map((b) => (
                <li key={b.termino} className="flex min-h-11 items-center justify-between gap-3 py-2">
                  <a
                    href={`/catalogo?buscar=${encodeURIComponent(b.termino)}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="flex min-h-11 min-w-0 items-center break-words text-base font-medium hover:text-brand-orange"
                  >
                    «{b.termino}»
                    <ExternalLink className="ml-1.5 inline h-4 w-4 text-muted-foreground" aria-hidden />
                    <span className="sr-only">(buscarlo en el sitio, en otra pestaña)</span>
                  </a>
                  <span className="tabular shrink-0 text-base text-muted-foreground">{contar(b.sinResultado, "vez", "veces")}</span>
                </li>
              ))}
            </ul>
          )}
          <Link href="/admin/consultas" className="mt-3 inline-flex min-h-11 items-center gap-2 text-base font-medium text-acento-texto hover:underline">
            Ver lo que pidieron que les consigamos
            <ArrowRight className="h-5 w-5" aria-hidden />
          </Link>
        </section>

        <section className="tarjeta p-5" aria-labelledby="mas-vistas">
          <h2 id="mas-vistas" className="text-lg font-semibold">
            Lo más visto
          </h2>
          {t.masVistas.length === 0 ? (
            <p className="mt-3 text-base text-muted-foreground">Todavía no hay visitas en este período.</p>
          ) : (
            <ol className="mt-3 divide-y divide-linea">
              {t.masVistas.map((p) => (
                <li key={p.ruta} className="flex min-h-11 items-center justify-between gap-3 py-2">
                  <a href={p.ruta} target="_blank" rel="noopener noreferrer" className="flex min-h-11 min-w-0 items-center break-words text-base hover:text-brand-orange">
                    {nombreDeRuta(p.ruta)}
                  </a>
                  <span className="tabular shrink-0 text-base text-muted-foreground">{p.vistas.toLocaleString("es-AR")}</span>
                </li>
              ))}
            </ol>
          )}
        </section>

        <section className="tarjeta p-5" aria-labelledby="buscadas">
          <h2 id="buscadas" className="text-lg font-semibold">
            Lo más buscado
          </h2>
          {t.buscadas.length === 0 ? (
            <p className="mt-3 text-base text-muted-foreground">Nadie buscó en el catálogo en este período.</p>
          ) : (
            <ol className="mt-3 divide-y divide-linea">
              {t.buscadas.map((b) => (
                <li key={b.termino} className="flex min-h-11 items-center justify-between gap-3 py-2">
                  <span className="min-w-0 break-words text-base">«{b.termino}»</span>
                  <span className="tabular shrink-0 text-base text-muted-foreground">{contar(b.veces, "vez", "veces")}</span>
                </li>
              ))}
            </ol>
          )}
        </section>

        <section className="tarjeta p-5" aria-labelledby="origenes">
          <h2 id="origenes" className="text-lg font-semibold">
            De qué link llegaron
          </h2>
          {t.origenes.length === 0 ? (
            <p className="mt-3 text-base text-muted-foreground">Nadie entró por un link de Instagram o de una campaña en este período.</p>
          ) : (
            <ul className="mt-3 divide-y divide-linea">
              {t.origenes.map((o) => (
                <li key={o.origen} className="flex min-h-11 items-center justify-between gap-3 py-2">
                  <span className="text-base">{etiquetaDeOrigen(o.origen)}</span>
                  <span className="tabular text-base text-muted-foreground">{contar(o.visitas, "visita")}</span>
                </li>
              ))}
            </ul>
          )}
          <Link href="/admin/reportes#de-donde-vienen" className="mt-3 inline-flex min-h-11 items-center gap-2 text-base font-medium text-acento-texto hover:underline">
            Ver cuánto se vendió por cada uno
            <ArrowRight className="h-5 w-5" aria-hidden />
          </Link>
        </section>
      </div>

      <section className="tarjeta scroll-mt-24 p-5" id="links" aria-labelledby="armar-link">
        <h2 id="armar-link" className="mb-4 text-lg font-semibold">
          Armar un link para Instagram o una campaña
        </h2>
        <ArmarLink sitio={urlSitio()} />
      </section>
    </div>
  );
}
