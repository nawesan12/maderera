import Link from "next/link";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { Compass, MessageCircle, Search } from "lucide-react";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { EntradaAlAsistente } from "@/components/asistente/entrada";
import { BuscadorDelSitio } from "@/components/sitio/buscador-del-sitio";
import { textos } from "@/lib/sitio/textos";
import type { Metadata } from "next";

// La pestaña dice qué pasó, y no el lema de la portada.
export const metadata: Metadata = { title: "Página no encontrada" };

/**
 * Página no encontrada, dentro del sitio.
 *
 * Cae acá lo que `notFound()` levanta desde una ruta pública: un producto que
 * se dio de baja, una nota borrada, un pedido con número inventado. Hereda el
 * layout, así que mantiene el menú y el pie: una 404 sin navegación es un
 * callejón, y quien llegó desde Google se va.
 *
 * Los tres caminos que se ofrecen son los que resuelven el 404 real: el
 * producto cambió de nombre (buscador), la página se movió (catálogo), o hace
 * falta preguntar (WhatsApp). Los textos se editan en el panel (Textos y
 * fotos del sitio › Página no encontrada).
 */
export default async function NoEncontrado() {
  const [whatsapp, tx] = await Promise.all([enlaceWhatsapp(), textos()]);
  return (
    <>
      <EncabezadoPublico
        titulo={tx.t("no-encontrada.titulo")}
        bajada={tx.t("no-encontrada.bajada.parrafo")}
      />

      <div className="contenedor py-14">
        {/* Lo más probable es que buscara un producto con otro nombre
            (/melaminas): el campo acá, sin un paso más (clientes, 2/1). */}
        <BuscadorDelSitio
          texto={tx.t("menu.buscar")}
          boton={tx.t("menu.buscar.boton")}
          className="mx-auto mb-6 max-w-3xl"
        />
        <div className="mx-auto grid max-w-3xl gap-3 sm:grid-cols-3">
          <Link
            href="/catalogo"
            className="rounded-[14px] superficie p-5 transition-colors hover:border-linea-hover"
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-naranja-claro text-acento-sobre-claro">
              <Search className="h-5 w-5" />
            </span>
            <p className="mt-3.5 font-semibold">{tx.t("no-encontrada.catalogo.titulo")}</p>
            <p className="mt-1 text-sm text-texto-2">
              {tx.t("no-encontrada.catalogo.detalle")}
            </p>
          </Link>

          <Link
            href="/"
            className="rounded-[14px] superficie p-5 transition-colors hover:border-linea-hover"
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-naranja-claro text-acento-sobre-claro">
              <Compass className="h-5 w-5" />
            </span>
            <p className="mt-3.5 font-semibold">{tx.t("no-encontrada.inicio.titulo")}</p>
            <p className="mt-1 text-sm text-texto-2">
              {tx.t("no-encontrada.inicio.detalle")}
            </p>
          </Link>

          <a
            href={whatsapp}
            target="_blank"
            rel="noopener noreferrer"
            className="rounded-[14px] superficie p-5 transition-colors hover:border-linea-hover"
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-verde-whatsapp/15 text-verde-whatsapp">
              <MessageCircle className="h-5 w-5" />
            </span>
            <p className="mt-3.5 font-semibold">{tx.t("no-encontrada.whatsapp.titulo")}</p>
            <p className="mt-1 text-sm text-texto-2">
              {tx.t("no-encontrada.whatsapp.detalle")}
            </p>
          </a>
        </div>

        {/* Quien no sabe cómo se llama lo que buscaba: el asistente pregunta
            por el uso y no por el nombre. */}
        <div className="mt-6 flex justify-center">
          <EntradaAlAsistente />
        </div>
      </div>
    </>
  );
}
