import Image from "next/image";
import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight, Factory, Ruler, Truck } from "lucide-react";
import { textos, type Textos } from "@/lib/sitio/textos";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import { FondoDeRubro } from "@/components/catalogo/fondo-de-rubro";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { migasJsonLd, metadatosDePagina } from "@/lib/seo";
import { listarProductosPublicos, rubrosDeCategoria } from "@/lib/dal/catalog";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { TONOS, tonoDePlaca } from "@/lib/catalogo/placa";
import {
  CATEGORIA_MOLDAVA,
  destinoDeLinea,
  enlaceDeMolduras,
  LINEAS_PRINCIPALES,
} from "@/lib/catalogo/moldava";
import { ALCANCE_MOLDAVA } from "@/lib/empresa";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { DescargarCatalogo } from "./catalogo";

/**
 * Moldava, la línea propia.
 *
 * El cliente contestó "Sección destacada propia" a cómo debe presentarse en el
 * sitio. Hasta ahora Moldava era un valor de `products.brand` y tres párrafos
 * sueltos repartidos entre la portada y "Quiénes somos": no había una dirección
 * que se pudiera pasar a un mayorista.
 *
 * El relato del proceso sale textual del brief. No es decoración: **es el
 * argumento de venta**, porque explica por qué una moldura sin nudos y de largo
 * uniforme cuesta lo que cuesta.
 */

/**
 * Los textos, las fotos y el PDF del catálogo se editan en el panel (Textos y
 * fotos del sitio › Moldava, lib/sitio/editables/paginas.ts). Los rubros y a
 * dónde lleva cada línea siguen saliendo del catálogo.
 */
export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return {
    ...metadatosDePagina({
      titulo: tx.t("moldava.metadata.titulo"),
      descripcion: tx.con("moldava.metadata.descripcion.parrafo", { alcance: ALCANCE_MOLDAVA }),
      ruta: "/moldava",
      foto: tx.t("moldava.compartir.imagen"),
    }),
    keywords: PALABRAS_CLAVE,
  };
}

const PALABRAS_CLAVE = [
    "moldava",
    "molduras pino finger joint",
    "listoneria pino sin nudos",
    "molduras mayorista buenos aires",
    "zocalos pino finger",
];

/** Los tres pasos del proceso: el ícono es fijo, el texto se edita. */
function proceso(tx: Textos) {
  const alcance = { alcance: ALCANCE_MOLDAVA };
  return [
    { icono: Factory, titulo: tx.t("moldava.proceso.paso1.titulo"), detalle: tx.con("moldava.proceso.paso1.detalle", alcance) },
    { icono: Ruler, titulo: tx.t("moldava.proceso.paso2.titulo"), detalle: tx.con("moldava.proceso.paso2.detalle", alcance) },
    { icono: Truck, titulo: tx.t("moldava.proceso.paso3.titulo"), detalle: tx.con("moldava.proceso.paso3.detalle", alcance) },
  ];
}

/**
 * El nombre, la foto y el alt de cada línea principal. Las fotos de siempre
 * salen del catálogo 2026 (la clienta, 17/12/2026: «usar las fotos del
 * catálogo»): el contramarco de la pág. 9, las molduras de la tapa y los
 * listones apilados de la pág. 22 (docs/fotos.md). Las claves se escriben
 * enteras para que la prueba de lib/sitio/editables las encuentre.
 */
function vistaDeLinea(tx: Textos) {
  return {
    contramarcos: {
      nombre: tx.t("moldava.lineas.contramarcos.nombre"),
      foto: tx.imagen("moldava.lineas.contramarcos.imagen"),
      alt: tx.t("moldava.lineas.contramarcos.alt"),
    },
    zocalos: {
      nombre: tx.t("moldava.lineas.zocalos.nombre"),
      foto: tx.imagen("moldava.lineas.zocalos.imagen"),
      alt: tx.t("moldava.lineas.zocalos.alt"),
    },
    listoneria: {
      nombre: tx.t("moldava.lineas.listoneria.nombre"),
      foto: tx.imagen("moldava.lineas.listoneria.imagen"),
      alt: tx.t("moldava.lineas.listoneria.alt"),
    },
  };
}

/** `placeholder="blur"` solo anda con la foto importada; una subida va sin. */
const desenfoque = (foto: string | object) => (typeof foto === "string" ? "empty" : "blur");

/**
 * **Esta página no le pregunta a nadie quién es, y por eso es estática.**
 *
 * Es una presentación fija de la línea propia: el mismo texto y la misma grilla
 * para todo el que entra, incluidas las visitas de los buscadores, que es
 * justamente por quienes existe. No muestra precios ni medidas: todo lo que se
 * toca lleva al listado del catálogo, que es donde están.
 */
export default async function MoldavaPage() {
  const tx = await textos();
  const [rubros, productos, whatsapp] = await Promise.all([
    rubrosDeCategoria(CATEGORIA_MOLDAVA),
    // Solo para la foto de cada rubro: la primera que haya entre sus productos.
    // Toda la línea y no la primera página: con 35 listones adelante, los
    // rubros chicos quedaban sin foto (17/12/2026).
    listarProductosPublicos({ categoria: CATEGORIA_MOLDAVA, orden: "relevancia", limite: 200 }),
    enlaceWhatsapp(tx.t("moldava.mayorista.mensaje.parrafo")),
  ]);

  const vista = vistaDeLinea(tx);
  const lineas = LINEAS_PRINCIPALES.map((linea) => ({
    ...linea,
    ...vista[linea.clave],
    destino: destinoDeLinea(linea, rubros),
  }));

  const puntas = tx.imagen("moldava.proceso.imagen");

  const fotoDeRubro = new Map<string, string>();
  for (const p of productos) {
    if (p.image && p.subcategorySlug && !fotoDeRubro.has(p.subcategorySlug)) {
      fotoDeRubro.set(p.subcategorySlug, p.image);
    }
  }

  return (
    <div className="min-h-screen">
      <DatosEstructurados
        datos={migasJsonLd([
          { nombre: "Inicio", ruta: "/" },
          { nombre: tx.t("moldava.encabezado.titulo"), ruta: "/moldava" },
        ])}
      />

      <EncabezadoPublico
        foto={tx.imagen("moldava.encabezado.imagen")}
        titulo={tx.t("moldava.encabezado.titulo")}
        bajada={tx.t("moldava.encabezado.bajada.parrafo")}
      />

      <div className="contenedor space-y-14 py-12">
        <div className="space-y-8">
          <DescargarCatalogo
            pdf={tx.t("moldava.catalogo.archivo.enlace")}
            textos={{
              titulo: tx.t("moldava.catalogo.titulo"),
              boton: tx.t("moldava.catalogo.boton"),
              dialogo: tx.t("moldava.catalogo.dialogo.titulo"),
              nombre: tx.t("moldava.catalogo.dialogo.nombre"),
              telefono: tx.t("moldava.catalogo.dialogo.telefono"),
              enviar: tx.t("moldava.catalogo.dialogo.enviar"),
              listo: tx.t("moldava.catalogo.dialogo.listo"),
              deNuevo: tx.t("moldava.catalogo.dialogo.de-nuevo"),
            }}
          />

          {/* Contramarcos, zócalos y listonería, lo principal (la clienta,
              8/12/2026). Cada bloque lleva al listado de su rubro, nunca a la
              ficha de un producto con una sola medida. */}
          <section aria-labelledby="lineas-principales">
            <h2 id="lineas-principales" className="text-2xl font-bold">
              {tx.t("moldava.lineas.titulo")}
            </h2>
            <ul className="mt-5 grid gap-4 md:grid-cols-3">
              {lineas.map((linea) => (
                <li key={linea.clave}>
                  <Link
                    href={linea.destino.href}
                    className="group relative block h-[210px] overflow-hidden rounded-[14px] sm:h-[260px] md:h-[340px]"
                  >
                    <Image
                      src={linea.foto}
                      alt={linea.alt}
                      fill
                      placeholder={desenfoque(linea.foto)}
                      className="object-cover transition-transform duration-500 group-hover:scale-105"
                      sizes="(max-width: 768px) 100vw, 33vw"
                    />
                    <div className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.35)_55%,transparent_100%)]" />
                    <div className="absolute inset-x-5 bottom-5 text-white">
                      <h3 className="text-[30px] font-bold leading-none tracking-[-0.03em] md:text-[34px]">
                        {linea.nombre}
                      </h3>
                      <p className="mt-2 inline-flex items-center gap-1.5 text-[15px] font-semibold text-white/85">
                        {linea.destino.cantidad === null
                          ? tx.t("moldava.lineas.ver")
                          : linea.destino.cantidad === 1
                            ? "1 producto"
                            : `${linea.destino.cantidad} productos`}
                        <ArrowRight
                          className="h-4 w-4 transition-transform group-hover:translate-x-0.5"
                          aria-hidden="true"
                        />
                      </p>
                    </div>
                  </Link>
                </li>
              ))}
            </ul>
          </section>

          {/* El acceso mayorista, cerca de arriba.

              Estaba al final de la página, en un bloque discreto: quien viene a
              Moldava buscando precio mayorista es justo el visitante que la
              clienta quiere captar, y le hacía falta bajar la página entera para
              encontrar cómo. Bajó un lugar, debajo de las líneas principales. */}
          <section className="flex flex-wrap items-center justify-between gap-4 rounded-[14px] superficie p-6">
            <div>
              <h2 className="text-lg font-bold">{tx.t("moldava.mayorista.titulo")}</h2>
              <p className="mt-1 text-[15px] text-texto-2">
                {tx.con("moldava.mayorista.texto", { alcance: ALCANCE_MOLDAVA })}
              </p>
            </div>
            <div className="flex flex-wrap gap-3">
              <Link
                href={tx.t("moldava.mayorista.enlace")}
                className="inline-flex h-11 items-center rounded-[10px] bg-accion px-5 font-semibold text-white transition-colors hover:bg-accion-hover"
              >
                {tx.t("moldava.mayorista.boton")}
              </Link>
              <BotonWhatsapp enlace={whatsapp} variante="secundario">
                {tx.t("moldava.mayorista.whatsapp")}
              </BotonWhatsapp>
            </div>
          </section>
        </div>

        {/* La moldura a la vista y el proceso en tres renglones: eran tres
            tarjetas de párrafo y ninguna foto del producto propio. */}
        <section className="grid items-center gap-8 lg:grid-cols-[1.2fr_1fr]">
          <div className="relative h-[300px] overflow-hidden rounded-2xl sm:h-[420px]">
            <Image
              src={puntas}
              alt={tx.t("moldava.proceso.alt")}
              fill
              placeholder={desenfoque(puntas)}
              className="object-cover"
              sizes="(max-width: 1024px) 100vw, 55vw"
            />
          </div>
          <ul className="space-y-6">
            {proceso(tx).map((paso) => (
              <li key={paso.titulo} className="flex items-center gap-4">
                <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-naranja-claro text-acento-texto">
                  <paso.icono className="h-6 w-6" />
                </span>
                <span>
                  <h2 className="text-xl font-bold tracking-[-0.01em]">{paso.titulo}</h2>
                  <p className="text-[15px] text-texto-2">{paso.detalle}</p>
                </span>
              </li>
            ))}
          </ul>
        </section>

        {/* Toda la línea, por rubro. Eran tarjetas de producto y cada una abría
            la ficha de una sola medida: la clienta (8/12/2026) quiere que tocar
            «Zócalos» muestre todos los zócalos. */}
        <section>
          <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
            <div>
              <h2 className="text-2xl font-bold">{tx.t("moldava.linea.titulo")}</h2>
              {rubros.length === 0 && (
                <p className="mt-0.5 text-[15px] text-texto-2">
                  {tx.t("moldava.linea.vacia")}
                </p>
              )}
            </div>
            <Link
              href={enlaceDeMolduras()}
              className="inline-flex min-h-11 items-center gap-1.5 text-[15px] font-semibold text-acento-texto underline-offset-4 hover:underline"
            >
              {tx.t("moldava.linea.todas")}
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>

          {rubros.length > 0 && (
            <ul className="grid auto-rows-[160px] grid-cols-2 gap-4 sm:auto-rows-[184px] lg:grid-cols-4">
              {rubros.map((rubro) => {
                const foto = fotoDeRubro.get(rubro.slug);
                // El tono sale de la categoría: los rubros no tienen uno propio
                // y con su slug la placa quedaba gris, sin la veta del pino.
                const tono = TONOS[tonoDePlaca(CATEGORIA_MOLDAVA)];
                return (
                  <li key={rubro.slug}>
                    <Link
                      href={enlaceDeMolduras(rubro.slug)}
                      className="group relative block h-full overflow-hidden rounded-[14px]"
                    >
                      {foto ? (
                        // La foto de un perfil es su dibujo del catálogo, en
                        // tinta sobre madera clara (scripts/fotos/moldava.mjs):
                        // va entero arriba y el nombre en tinta abajo. Con
                        // `object-cover` y velo oscuro el dibujo salía cortado
                        // y el nombre, sobre una mancha negra.
                        <>
                          <div className="absolute inset-0 bg-[#f6f1ea]" />
                          <Image
                            src={foto}
                            alt=""
                            fill
                            className="object-contain px-4 pb-12 pt-2 mix-blend-darken transition-transform duration-500 group-hover:scale-105"
                            sizes="(max-width: 1024px) 50vw, 25vw"
                          />
                        </>
                      ) : (
                        <FondoDeRubro rubro={CATEGORIA_MOLDAVA} />
                      )}
                      {/* El título en tinta: sobre el dibujo y sobre la placa
                          del rubro, como en la grilla de categorías de la
                          portada. */}
                      <div
                        className={`absolute inset-x-4 bottom-3.5 ${foto ? "text-[#2c2621]" : "text-[var(--tinta)] dark:text-[var(--tinta-oscura)]"}`}
                        style={
                          foto
                            ? undefined
                            : ({
                                "--tinta": tono.claro.texto,
                                "--tinta-oscura": tono.oscuro.texto,
                              } as React.CSSProperties)
                        }
                      >
                        <h3 className="text-[18px] font-bold tracking-[-0.02em]">{rubro.name}</h3>
                        <p className="tabular mt-0.5 text-[12.5px] opacity-70">
                          {rubro.productCount === 1 ? "1 producto" : `${rubro.productCount} productos`}
                        </p>
                      </div>
                    </Link>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
