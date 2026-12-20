import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, ChevronRight, Images, Plus } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { EtiquetaEstado } from "@/components/admin/etiqueta-estado";
import { requireStaff } from "@/lib/dal/session";
import { fechaParaInput, listarBannersDelPanel } from "@/lib/dal/admin/contenido";
import { CrearAviso, EditorDeBanner } from "./editor";
import { UBICACIONES } from "./ubicaciones";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Avisos y promociones" };

/** "2026-09-05", que es lo que espera un input de fecha. */
const paraInput = fechaParaInput;

/**
 * Los avisos y promociones del sitio.
 *
 * **Por qué existe.** La maderera cambia precios todas las semanas, tiene
 * promociones con MODO y con tarjetas, y descuentos por pagar de contado.
 * Nada de eso se podía anunciar: el sitio no tenía un solo lugar donde poner
 * un aviso, así que una promoción de quince días o exigía un despliegue o
 * directamente no se publicaba.
 *
 * Las fechas son lo que hace que sirva de verdad: un banner con fecha de fin
 * se apaga solo, y no queda anunciando en noviembre una promo de septiembre.
 */
export default async function BannersPage() {
  await requireStaff();

  const filas = await listarBannersDelPanel();

  const ahora = new Date();
  const alAire = (b: (typeof filas)[number]) =>
    b.activo &&
    (!b.desde || b.desde <= ahora) &&
    (!b.hasta || b.hasta >= ahora);

  const enVivo = filas.filter(alAire).length;

  // Una lista que se abre de a un aviso: con todos abiertos, cada banner era
  // un formulario entero y solo se distinguían leyendo los campos (M2S1-133).
  return (
    <div className="space-y-6">
      <Link
        href="/admin/contenido"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a Tienda y contenido
      </Link>

      <EncabezadoPanel
        titulo="Avisos y promociones"
        resumen={enVivo === 0 ? "Ninguno al aire" : `${enVivo} al aire`}
      />

      <CrearAviso titulo="Crear un aviso">
        <Plus className="h-5 w-5 text-brand-orange transition-transform group-open:rotate-45" aria-hidden />
      </CrearAviso>

      {UBICACIONES.map((ubicacion) => {
        const deAca = filas.filter((b) => b.ubicacion === ubicacion.valor);

        // El carrusel se edita en su pantalla, mirándolo (9/12/2026).
        if (ubicacion.valor === "portada") {
          const alAireAca = deAca.filter(alAire).length;
          return (
            <section key={ubicacion.valor} id={ubicacion.valor} className="scroll-mt-20 space-y-3">
              <h2 className="text-base font-semibold">{ubicacion.etiqueta}</h2>
              <Link
                href="/admin/contenido/carrusel"
                className="tarjeta group flex items-center gap-4 px-5 py-4 transition-colors hover:bg-muted/40"
              >
                <span className="ficha-icono flex h-11 w-11 shrink-0 items-center justify-center rounded-xl">
                  <Images className="h-5 w-5" aria-hidden />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-base font-semibold">Abrir el editor del carrusel</span>
                  <span className="block text-sm text-muted-foreground">
                    {deAca.length === 0
                      ? "Sin diapositivas"
                      : `${deAca.length} ${deAca.length === 1 ? "diapositiva" : "diapositivas"} · ${alAireAca} al aire`}
                  </span>
                </span>
                <span className="hidden gap-1.5 sm:flex" aria-hidden>
                  {deAca
                    .filter((b) => b.imagenUrl)
                    .slice(0, 4)
                    .map((b) => (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img key={b.id} src={b.imagenUrl!} alt="" className="h-10 w-[96px] rounded-md bg-muted object-cover" />
                    ))}
                </span>
                <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden />
              </Link>
            </section>
          );
        }

        return (
          <section key={ubicacion.valor} id={ubicacion.valor} className="scroll-mt-20 space-y-3">
            <h2 className="text-base font-semibold">{ubicacion.etiqueta}</h2>

            {deAca.length === 0 ? (
              <p className="tarjeta-hundida rounded-lg px-4 py-3 text-base text-muted-foreground">
                Sin avisos acá.
              </p>
            ) : (
              // `overflow-clip`: con `hidden` la vista previa del editor no
              // se quedaba quieta al bajar (vuelve a la tarjeta un
              // contenedor de desplazamiento).
              <div className="tarjeta divide-y overflow-clip">
                {deAca.map((b) => {
                  const estado = !b.activo
                    ? "apagado"
                    : alAire(b)
                      ? "al_aire"
                      : b.desde && b.desde > ahora
                        ? "banner_programado"
                        : "fuera_de_fecha";
                  return (
                    <details key={b.id} className="group">
                      <summary className="flex cursor-pointer list-none items-center gap-3 px-5 py-4 hover:bg-muted/40">
                        {/* Una imagen sola no tiene título: se reconoce por
                            la miniatura y por lo que dice (su bajada). */}
                        {b.imagenUrl && (
                          // eslint-disable-next-line @next/next/no-img-element
                          <img
                            src={b.imagenUrl}
                            alt=""
                            className="h-10 w-[96px] shrink-0 rounded-md bg-muted object-cover"
                          />
                        )}
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-base font-semibold">
                            {b.titulo || b.bajada || "Imagen sin título"}
                          </span>
                          <span className="tabular block text-sm text-muted-foreground">
                            {vigencia(b.desde, b.hasta)}
                          </span>
                        </span>
                        <EtiquetaEstado estado={estado} />
                      </summary>
                      <div className="px-5 pb-5 sm:px-8">
                        <EditorDeBanner
                          banner={{
                            id: b.id,
                            ubicacion: b.ubicacion,
                            etiqueta: b.etiqueta,
                            titulo: b.titulo,
                            bajada: b.bajada,
                            enlace: b.enlace,
                            textoEnlace: b.textoEnlace,
                            imagenUrl: b.imagenUrl,
                            imagenMovilUrl: b.imagenMovilUrl,
                            posicionTexto: b.posicionTexto,
                            desde: paraInput(b.desde),
                            hasta: paraInput(b.hasta),
                            orden: b.orden,
                            activo: b.activo,
                          }}
                        />
                      </div>
                    </details>
                  );
                })}
              </div>
            )}
          </section>
        );
      })}
    </div>
  );
}

/** «26/11 al 30/11», «desde 26/11», «hasta 30/11» o «sin fechas». */
function vigencia(desde: Date | null, hasta: Date | null): string {
  const dia = (f: Date) =>
    f.toLocaleDateString("es-AR", { day: "2-digit", month: "2-digit", timeZone: "America/Argentina/Buenos_Aires" });
  if (desde && hasta) return `${dia(desde)} al ${dia(hasta)}`;
  if (desde) return `desde ${dia(desde)}`;
  if (hasta) return `hasta ${dia(hasta)}`;
  return "sin fechas";
}
