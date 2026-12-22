import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { requireStaff } from "@/lib/dal/session";
import { api, apiPublica, datos } from "@/lib/api/servidor";
import { PAGINAS_EDITABLES } from "@/lib/sitio/editables";
import { EditorDeTextos } from "./editor";
import type { QuienYCuando } from "./campo";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Textos y fotos del sitio" };

/**
 * Todos los textos, fotos y enlaces del sitio público, por página y sección
 * (17/12/2026: la clienta, «editar absolutamente toda la plataforma»), con
 * la página de verdad al lado (22/12/2026). Lo editable y su valor de
 * siempre está en lib/sitio/editables; acá llega lo que ya se cambió, sin
 * caché, para editar sobre lo último, y quién lo cambió según la bitácora.
 */
export default async function TextosDelSitioPage({
  searchParams,
}: {
  searchParams: Promise<{ seccion?: string; parte?: string; ver?: string }>;
}) {
  await requireStaff();
  // Desde «Editar esta página» llega la página del sitio (y a veces la
  // sección y la dirección exacta) que hay que abrir.
  const { seccion, parte, ver } = await searchParams;
  const cliente = await api();
  const [guardados, bitacora, producto, eventos] = await Promise.all([
    cliente.GET("/api/v1/contenido/textos").then(datos),
    cliente
      .GET("/api/v1/admin/bitacora", { params: { query: { entidad: "texto_del_sitio", limite: 200 } } })
      .then((r) => r.data?.filas ?? [])
      .catch(() => []),
    apiPublica
      .GET("/api/v1/catalogo/productos", { params: { query: { limite: 1, sinFotos: true } } })
      .then((r) => r.data?.[0]?.slug)
      .catch(() => undefined),
    apiPublica
      .GET("/api/v1/contenido/eventos")
      .then((r) => r.data ?? [])
      .catch(() => []),
  ]);

  // Lo más nuevo viene primero: el primero de cada clave es el último cambio.
  const historial: Record<string, QuienYCuando> = {};
  for (const f of bitacora) {
    if (f.entidadId && !historial[f.entidadId]) historial[f.entidadId] = { quien: f.usuarioNombre, cuando: f.createdAt };
  }

  // Las páginas que no tienen una sola dirección se muestran con una de verdad.
  const rutasDeMuestra: Record<string, string> = {};
  if (producto) rutasDeMuestra.ficha = `/catalogo/${producto}`;
  const evento = eventos[0]?.slug;
  if (evento) {
    rutasDeMuestra["eventos.ficha"] = `/eventos/${evento}`;
    rutasDeMuestra["eventos.anotarse"] = `/eventos/${evento}`;
  }
  for (const p of PAGINAS_EDITABLES) {
    for (const s of p.secciones) {
      if (s.id.startsWith("sucursal-")) rutasDeMuestra[`${p.id}.${s.id}`] = `/sucursales/${s.id.slice("sucursal-".length)}`;
    }
  }

  return (
    <div className="space-y-4">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden />
        Volver a Tienda y contenido
      </Link>
      <EditorDeTextos
        guardados={guardados}
        historial={historial}
        paginaInicial={seccion}
        parteInicial={parte}
        rutaInicial={ver}
        rutasDeMuestra={rutasDeMuestra}
      />
    </div>
  );
}
