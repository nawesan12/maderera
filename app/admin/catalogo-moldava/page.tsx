import type { Metadata } from "next";
import Link from "next/link";
import { BookOpenText } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Descarga } from "@/components/admin/descarga";
import { FiltroRango } from "@/components/admin/filtro-rango";
import { Vacio } from "@/components/admin/vacio";
import { listadoDelCatalogo } from "@/lib/dal/admin/profesionales";
import {
  atajosDelListado,
  diaCorto,
  enlaceDelListado,
  leerDias,
  RUTA_CATALOGO_MOLDAVA,
} from "@/lib/catalogo-moldava";
import { contar, enlaceDeWhatsapp, fechaHora, hoyEnArgentina, telefonoLegible } from "@/lib/formato";
import { nombreDeSaludo } from "@/lib/whatsapp/saludo";
import { AtenderCatalogo } from "../profesionales/atender-catalogo";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Catálogo Moldava" };

/**
 * Quiénes bajaron el catálogo de Moldava, todos y por fecha (la clienta,
 * 8/12/2026: «cada semana, un reporte con toda la gente que lo descargó»).
 *
 * Profesionales muestra los últimos para llamar; esta es la lista entera, la
 * que abre el reporte de los lunes (el correo y la campana traen la semana
 * puesta) y la que se baja a Excel. Las fechas van por URL, como en el resto
 * de los listados: un corte se pasa por WhatsApp tal como está.
 */
export default async function CatalogoMoldavaPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const texto = (clave: string) => {
    const v = params[clave];
    return Array.isArray(v) ? v[0] : v;
  };
  const dias = leerDias(texto("desde"), texto("hasta"));
  const { filas, total, desde, hasta } = await listadoDelCatalogo(dias);

  const hoy = hoyEnArgentina();
  const atajos = atajosDelListado(hoy);
  const pendientes = filas.filter((p) => !p.atendidoAt).length;
  const resumen = `${contar(total, "persona", "personas")} · del ${diaCorto(desde)} al ${diaCorto(hasta)}`;
  const exportar = `${RUTA_CATALOGO_MOLDAVA}/exportar?desde=${desde}&hasta=${hasta}`;

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Catálogo Moldava" resumen={resumen}>
        {total > 0 && <Descarga href={exportar} texto="CSV" />}
      </EncabezadoPanel>

      <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Período">
          {atajos.map((a) => {
            const activo = a.desde === desde && a.hasta === hasta;
            return (
              <Link
                key={a.etiqueta}
                href={enlaceDelListado(a.desde, a.hasta)}
                aria-current={activo ? "true" : undefined}
                className={`inline-flex h-10 items-center rounded-lg px-3 text-base font-medium transition-colors ${
                  activo
                    ? "boton-accion"
                    : "border border-linea text-muted-foreground hover:bg-hundida hover:text-foreground"
                }`}
              >
                {a.etiqueta}
              </Link>
            );
          })}
        </div>
        <FiltroRango desde={dias.desde} hasta={dias.hasta} />
      </div>

      {filas.length === 0 ? (
        <section className="tarjeta">
          <Vacio
            icono={BookOpenText}
            titulo="Nadie bajó el catálogo en estos días"
            detalle="Probá con otras fechas."
          />
        </section>
      ) : (
        <section className={pendientes > 0 ? "tarjeta-atencion" : "tarjeta"}>
          <div className="flex flex-wrap items-baseline justify-between gap-2 border-b px-5 py-4">
            <h2 className="text-base font-semibold">Bajaron el catálogo</h2>
            <p className="text-base text-muted-foreground">
              {pendientes > 0 ? contar(pendientes, "para llamar", "para llamar") : "Todos atendidos"}
            </p>
          </div>
          <ul className="divide-y">
            {filas.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
                <div className={`min-w-0 flex-1 basis-40 ${p.atendidoAt ? "text-muted-foreground" : ""}`}>
                  <p className="break-words text-base font-medium">{p.nombre}</p>
                  <p className="tabular text-sm text-muted-foreground">{fechaHora.format(p.createdAt)}</p>
                </div>
                <a
                  href={enlaceDeWhatsapp(
                    p.telefono,
                    `Hola ${nombreDeSaludo(p.nombre)}, te escribimos de Maderera Juan B. Justo por el catálogo de Moldava.`,
                  )}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="tabular text-base font-medium text-acento-texto hover:underline"
                >
                  {telefonoLegible(p.telefono)}
                </a>
                <AtenderCatalogo id={p.id} atendido={Boolean(p.atendidoAt)} />
              </li>
            ))}
          </ul>
          {total > filas.length && (
            <p className="border-t px-5 py-3.5 text-sm text-muted-foreground">
              Se ven las {contar(filas.length, "más nueva", "más nuevas")} de {total}: acortá las fechas para ver el resto.
            </p>
          )}
        </section>
      )}
    </div>
  );
}
