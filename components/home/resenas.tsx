import type { ResenaDelNegocio, ResumenDeResenas } from "@/lib/google/resenas";
import { sucursalesDelSitio } from "@/lib/sitio/sucursales";
import { textos } from "@/lib/sitio/textos";
import {
  deLaSucursal,
  pestanasDeResenas,
  type ClaveDePestana,
} from "@/lib/sitio/resenas";
import { CarruselDeResenas, type ResenaParaMostrar } from "./resenas-carrusel";

/**
 * Lo que dicen los clientes: el bloque protagonista de la portada, de
 * /nosotros y de las sucursales.
 *
 * **Por qué está, y tan arriba.** El brief decía que quien entra por primera
 * vez tiene que sentir «confianza y trayectoria», y la clienta, el 17/12/2026:
 * «que las reseñas tengan el mayor protagonismo posible». Una reseña con
 * nombre y fecha hace ese trabajo mejor que cualquier frase nuestra, así que
 * va pegada a la portada, antes que el catálogo.
 *
 * **Por sucursal.** Cada local tiene su Perfil de Empresa con sus reseñas:
 * las pestañas muestran el promedio de cada uno y el de la maderera entera.
 *
 * **Sin JSON-LD, a propósito.** Marcar como propias reseñas que están publicadas
 * en Google va contra sus reglas de datos estructurados, y la penalización cae
 * sobre todo el sitio. Se muestran porque son verdad y porque sirven, no para
 * sacar estrellitas en el buscador.
 */

/**
 * Cuántas publicadas hacen falta para que el bloque aparezca. Con una o dos
 * opiniones resta: «5,0 sobre 1 opinión» parece un sitio recién armado. El
 * panel lo cuenta igual, para que quien publica la primera no crea que ya se
 * ve (mes simulado, M3S3-062).
 */
export const MINIMO_EN_PORTADA = 3;

export async function ResenasDelNegocio({
  resenas,
  resumen,
  sucursal,
  titulo,
  fondo = "alt",
}: {
  resenas: ResenaDelNegocio[];
  resumen: ResumenDeResenas | null;
  /** En la ficha de un local, arranca en su pestaña si tiene las suficientes. */
  sucursal?: string;
  /** Sin título propio, el del panel (Textos y fotos del sitio › Portada). */
  titulo?: string;
  fondo?: "alt" | "fondo";
}) {
  if (resenas.length < MINIMO_EN_PORTADA || !resumen) return null;
  const tx = await textos();

  // Los nombres, con lo que la clienta haya editado de cada sucursal.
  const sucursales = await sucursalesDelSitio();
  const pestanas = pestanasDeResenas(resumen, sucursales);
  const propia = pestanas.find((p) => p.clave === sucursal);
  const inicial: ClaveDePestana =
    propia && propia.cuantas >= MINIMO_EN_PORTADA ? propia.clave : "todas";
  // En la ficha del local, el título lo nombra solo si arranca en su pestaña.
  const tituloFinal = propia && inicial === propia.clave ? `Lo que dicen ${deLaSucursal(propia.clave, propia.nombre)}` : (titulo ?? tx.t("portada.resenas.titulo"));

  const nombres = Object.fromEntries(sucursales.map((s) => [s.slug, s.nombre]));
  // Las de más estrellas primero, y entre iguales la más nueva: por fecha, la
  // de 3 estrellas encabezaba (M3S1-073). El orden que llega es el de la base
  // (fecha), y el sort es estable.
  const lista: ResenaParaMostrar[] = [...resenas]
    .sort((a, b) => b.estrellas - a.estrellas)
    .map((r) => ({
      id: r.id,
      autor: r.autor,
      estrellas: r.estrellas,
      texto: r.texto,
      // La fecha fija para el HTML; el «hace cuánto» lo pone el navegador:
      // la portada se prerenderiza y no puede leer la hora.
      fechaFija: r.fecha.toLocaleDateString("es-AR", {
        month: "long",
        year: "numeric",
        timeZone: "America/Argentina/Buenos_Aires",
      }),
      fechaIso: r.fecha.toISOString(),
      fotoUrl: r.fotoUrl,
      sucursal: r.sucursal,
      nombreSucursal: r.sucursal ? (nombres[r.sucursal] ?? null) : null,
      deGoogle: r.origen === "google",
    }));

  return (
    <section
      aria-labelledby="resenas-titulo"
      className={`${fondo === "alt" ? "bg-sitio-alt" : "bg-sitio-fondo"} py-14 sm:py-20`}
    >
      <CarruselDeResenas
        titulo={tituloFinal}
        textos={{
          todas: tx.t("portada.resenas.todas"),
          dejar: tx.t("portada.resenas.dejar"),
          verEnGoogle: tx.t("portada.resenas.ver_en_google"),
          leerMas: tx.t("portada.resenas.leer-mas"),
          leerMenos: tx.t("portada.resenas.leer-menos"),
        }}
        pestanas={pestanas}
        inicial={inicial}
        resenas={lista}
      />
    </section>
  );
}
