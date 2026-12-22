import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, Star } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { fechaParaInput } from "@/lib/dal/admin/contenido";
import { listarResenasDelNegocio } from "@/lib/google/resenas";
import { EditorDeResenas } from "./editor";
import { MINIMO_EN_PORTADA } from "@/components/home/resenas";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Reseñas del negocio" };

/**
 * Las reseñas que se ven en la portada.
 *
 * **No son las de producto.** Aquéllas son de compra verificada y hablan de una
 * placa; éstas hablan del negocio —la atención, el corte, la entrega— y son las
 * que alguien lee antes de decidir si compra acá. La clienta las pidió al pedir
 * «sumar reseñas de Google».
 *
 * Se cargan de dos formas y conviven: copiadas a mano de Google —eligiendo
 * cuáles— y traídas por la API de Places cuando haya clave. Las de Google entran
 * **sin publicar**: Google devuelve las cinco que él elige, y no siempre son las
 * que uno pondría al frente del negocio.
 */
export default async function ResenasDelNegocioPage() {
  await requireStaff();

  const resenas = await listarResenasDelNegocio();
  // La clave y el lugar de al menos un local; el GOOGLE_PLACE_ID de antes
  // vale como Casa Central (backend/internal/contenido/negocio.go).
  const hayGoogle = Boolean(
    process.env.GOOGLE_PLACES_API_KEY &&
      (process.env.GOOGLE_PLACE_ID_CASA_CENTRAL ||
        process.env.GOOGLE_PLACE_ID_ASERRADERO ||
        process.env.GOOGLE_PLACE_ID),
  );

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
        titulo="Reseñas del negocio"
        resumen={resumen(resenas.filter((r) => r.publicada).length, resenas.length)}
      />

      {!hayGoogle && (
        <p className="tarjeta-atencion flex items-start gap-2.5 p-4 text-base">
          <Star className="mt-0.5 h-5 w-5 shrink-0 text-acento-texto" />
          {/* Cuando lleguen GOOGLE_PLACES_API_KEY y el lugar de cada local aparece el
              botón para traerlas solas, y lo cargado sigue funcionando igual. */}
          <span>
            Sin la cuenta de Google conectada: las reseñas se copian a mano de la
            ficha del negocio.
          </span>
        </p>
      )}

      <EditorDeResenas
        resenas={resenas.map((r) => ({
          id: r.id,
          autor: r.autor,
          estrellas: r.estrellas,
          texto: r.texto,
          fecha: r.fecha.toLocaleDateString("es-AR", {
            day: "2-digit",
            month: "2-digit",
            year: "2-digit",
            timeZone: "America/Argentina/Buenos_Aires",
          }),
          fechaIso: fechaParaInput(r.fecha),
          origen: r.origen,
          publicada: r.publicada,
          sucursal: r.sucursal ?? null,
        }))}
        hayGoogle={hayGoogle}
      />
    </div>
  );
}

/**
 * Por debajo del mínimo, cuántas faltan para la portada: «1 publicada de 1»
 * hacía creer que ya se veía (M2S1-131, M3S3-062).
 */
function resumen(publicadas: number, cargadas: number): string {
  if (cargadas === 0) return "Ninguna cargada";
  if (publicadas < MINIMO_EN_PORTADA) return `${publicadas} de ${MINIMO_EN_PORTADA} para mostrarse en la portada`;
  return `${publicadas} publicadas de ${cargadas} cargadas`;
}
