import type { Metadata } from "next";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { metadatosDePagina, migasJsonLd } from "@/lib/seo";
import Link from "next/link";
import { placasCortablesPublicas, tapacantosDelCatalogo } from "@/lib/dal/cortes-publico";
import { anchoDeSierra } from "@/lib/dal/sierra";
import { VistaDeCorteDeQuienMira } from "./vista";
import { preciosDePlacas } from "@/lib/dal/visitante";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { Fragment } from "react";
import { textos } from "@/lib/sitio/textos";
import { CATALOGO, CORTE, CORTE_PAGINA, resolver } from "@/lib/sitio/editables/catalogo";
import { partes } from "@/lib/sitio/editables/rellenar";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { BotonWhatsapp } from "@/components/whatsapp/boton";

/** El título y la descripción se editan en el panel (Textos y fotos del sitio › Corte a medida). */
export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    ...metadatosDePagina({
      titulo: tx.t(CORTE_PAGINA.seoTitulo.clave),
      descripcion: tx.con(CORTE_PAGINA.seoDescripcion.clave, { donde: DONDE_SE_CORTA.frase }),
      ruta: "/corte",
      foto: tx.t(CORTE_PAGINA.foto.clave),
    }),
    keywords: [
      "corte a medida",
      "corte de melamina mar del plata",
      "despiece placas",
      "optimizador de corte",
    ],
  };
}

/**
 * El corte a medida, para el cliente.
 *
 * **Por qué está abierto.** Lo pidió la clienta —"los clientes también tienen
 * que poder generar cortes, más simplificado, viendo el dibujito y pudiendo
 * comprarlo"— y la decisión de no pedir cuenta para *ver* es deliberada: el
 * dibujo y el precio son lo que trae gente al sitio. La cuenta se pide recién al
 * comprar, que es cuando hace falta saber a nombre de quién va el trabajo.
 *
 * Es la versión simplificada del alta del panel: la misma geometría, el mismo
 * precio y el mismo dibujo, pero sin acomodo a mano, sin elegir de qué placa
 * sale cada pieza y sin etiquetas por pieza. Lo que el cliente decide es qué
 * placa, qué medidas y si lleva tapacanto.
 *
 * El precio se calcula en el navegador para que se mueva con cada medida que se
 * tipea, y **se vuelve a calcular en el servidor al agregarlo al carrito**: ver
 * `agregarCorteAlCarrito`.
 */
export default async function CortePage() {
  /*
   * A precio de público, y por eso esta pantalla se puede armar de antemano.
   *
   * El armador es la pantalla más pesada del sitio y la que más CPU consume por
   * visita; que además se armara de nuevo cada vez, solo para saber qué lista
   * de precios corresponde, era pagar dos veces. El precio del profesional
   * llega aparte, en la misma respuesta: ver `VistaDeCorteDeQuienMira`.
   */
  const [placas, sierra, sucursales, tapacantos, tx] = await Promise.all([
    placasCortablesPublicas(),
    anchoDeSierra(),
    listarSucursalesPublicas(),
    tapacantosDelCatalogo(),
    textos(),
  ]);
  const pagina = resolver(tx.t, CORTE_PAGINA);
  // El despiece que ya está hecho —en papel, en una foto, en el PDF del
  // arquitecto— no se vuelve a tipear pieza por pieza en el teléfono: va por
  // WhatsApp, donde se adjunta (casos del cliente web, 5).
  const despiece = await enlaceWhatsapp(pagina.despieceMensaje);

  return (
    <div className="bg-sitio-alt">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: tx.t(CATALOGO.migaInicio.clave), ruta: "/" },
          { nombre: pagina.miga, ruta: "/corte" },
        ])}
      />
      {/* El armador es una herramienta de trabajo: ocupa el ancho entero y el
          título va en su propia barra, junto a la cuenta del pedido. */}
      <div className="mx-auto max-w-[1680px] px-4 py-5 lg:px-6">
        {placas.length === 0 ? (
          <>
          <h1 className="text-[30px] font-bold tracking-[-0.03em]">{pagina.titulo}</h1>
          <p className="mt-4 rounded-xl superficie px-5 py-6 text-base">
            {/* El enlace va donde la clienta dejó {escribinos}. */}
            {partes(pagina.sinPlacas).map((p, i) =>
              typeof p === "string" ? (
                p
              ) : (
                <Fragment key={i}>
                  {p.marcador === "escribinos" ? (
                    <Link href="/contacto" className="font-medium underline underline-offset-2">
                      {pagina.escribinos}
                    </Link>
                  ) : (
                    `{${p.marcador}}`
                  )}
                </Fragment>
              ),
            )}
          </p>
          </>
        ) : (
          <div>
            <VistaDeCorteDeQuienMira
              // Sin esperar: la pantalla sale armada y solo el precio espera.
              precios={preciosDePlacas()}
              placas={placas}
              tapacantos={tapacantos}
              anchoSierra={sierra}
              sucursales={sucursales.map((s) => ({ slug: s.slug, nombre: s.nombre, whatsapp: s.whatsapp }))}
              textos={resolver(tx.t, CORTE)}
            />
            <div className="mt-5 flex flex-wrap items-center justify-between gap-3 rounded-xl superficie px-5 py-4">
              <p className="text-[15px] font-medium">{pagina.despiece}</p>
              <BotonWhatsapp enlace={despiece} variante="secundario" className="w-full sm:w-auto">
                {pagina.despieceBoton}
              </BotonWhatsapp>
            </div>
          </div>
        )}

      </div>
    </div>
  );
}
