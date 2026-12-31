import { CompartirProducto } from "@/components/catalogo/compartir-producto";
import type { Metadata } from "next";
import { enlaceWhatsapp, numeroWhatsapp } from "@/lib/whatsapp/enlace";
import Link from "next/link";
import { notFound } from "next/navigation";
import {
  ChevronRight,
  FileText,
  Store,
  Truck,
} from "lucide-react";
import { DocumentosReservados } from "@/components/catalogo/documentos-reservados";
import { reservadosParaQuienMira } from "@/lib/dal/profesionales";
import { ProductCard } from "@/components/product-card";
import { GaleriaProducto } from "@/components/catalogo/galeria-producto";
import { MedidaElegida } from "@/components/catalogo/medida-elegida";
import { ZonaSinFlotante } from "@/components/whatsapp/zona-sin-flotante";
import { SelectorVarianteDeQuienMira } from "@/components/catalogo/selector-variante";
import { metros } from "@/lib/formato";
import { numeroDeEtiqueta } from "@/lib/catalogo/atributos";
import { fichaTecnica, tienda } from "@/lib/dal/contenido";
import { preciosDeFicha } from "@/lib/dal/visitante";
import {
  obtenerProductoPublico,
  productosSugeridos,
} from "@/lib/dal/catalog";
import { AvisoGremio } from "@/components/catalogo/aviso-gremio";
import { combinedStockLevel } from "@/lib/stock-level";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { resenasDelProducto, resumenDeResenas } from "@/lib/dal/resenas";
import { ResenasDelProducto } from "@/components/catalogo/resenas";
import {
  metadatosDePagina,
  migasJsonLd,
  precioEnTexto,
  productoJsonLd,
  productoConMarcado,
  recortar,
  urlAbsoluta,
} from "@/lib/seo";
import { rutasDelCatalogo } from "@/lib/dal/sitemap";
import { degradar } from "@/lib/degradar";
import { hoyEnCurso } from "@/lib/reloj";
import { markdownAHtml } from "@/lib/markdown";
import { placasCortablesPublicas } from "@/lib/dal/cortes-publico";
import type { ProductoDetalle, VarianteDetalle } from "@/lib/dal/catalog";
import { textos } from "@/lib/sitio/textos";
import {
  AVISO_GREMIO,
  CATALOGO,
  DISPONIBILIDAD,
  ENTREGA,
  FICHA,
  FICHA_TECNICA,
  RESENAS,
  SELECTOR,
  SEO_FICHA,
  rellenar,
  resolver,
  type TextosDe,
} from "@/lib/sitio/editables/catalogo";

/**
 * Unas pocas fichas se arman en el build; el resto, en la primera visita.
 *
 * Antes devolvía la lista vacía, que era la forma de decirle a Next «esta ruta
 * es prerenderizable» sin pedirle nada a la base al compilar. Con Cache
 * Components eso ya no vale: Next exige **al menos un** parámetro, porque es
 * con esa muestra que verifica en el build que la página no lee nada por
 * pedido fuera de un `<Suspense>`. Si la muestra no existiera, el error
 * aparecería recién con la primera visita.
 *
 * El build ya necesita la base —la portada se arma ahí, y el `Dockerfile` la
 * pide—, así que se toman las primeras fichas del catálogo. Si la base está
 * vacía o no contesta, va un slug que no existe: la ficha da 404 en el build
 * y la verificación se hace igual.
 *
 * **Un costo conocido:** una ficha que no existe responde 200 con la pantalla
 * de «no encontrado» y `noindex`, y no un 404. La parte armada de antemano
 * sale antes de saber si el producto existe, y con ella el código de estado.
 * Para los buscadores alcanza —el `noindex` la saca del índice— y se probó
 * que llamar a `notFound()` desde `generateMetadata` no lo cambia.
 */
const FICHAS_DEL_BUILD = 12;

export async function generateStaticParams() {
  const rutas = await degradar("las fichas del build", rutasDelCatalogo, []);
  const slugs = rutas
    .map((r) => r.ruta.replace(/^\/catalogo\//, ""))
    .filter((s) => s && !s.includes("/"))
    .slice(0, FICHAS_DEL_BUILD);
  return (slugs.length > 0 ? slugs : ["sin-productos"]).map((slug) => ({ slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const [producto, tx] = await Promise.all([obtenerProductoPublico(slug), textos()]);

  if (!producto) return { title: "Producto no encontrado", robots: { index: false } };
  // Las plantillas se editan en el panel (Textos y fotos del sitio › Ficha de producto).
  const seo = resolver(tx.t, SEO_FICHA);

  /*
   * El título y la descripción con lo que decide la compra: qué es, la marca,
   * desde cuánto sale y en cuántas medidas. La descripción cargada en el panel
   * puede venir vacía o ser una línea genérica; los datos de la ficha siempre
   * están y son distintos en cada producto.
   */
  const precios = producto.variantes
    .map((v) => Number(v.precio))
    .filter((n) => Number.isFinite(n) && n > 0);
  const desde = precios.length ? Math.min(...precios) : null;
  const medidas = producto.variantes.length;

  const marca = producto.brand && !producto.name.includes(producto.brand)
    ? ` ${producto.brand}`
    : "";
  // Sin precio a la vista (tienda apagada), lo que distingue a la ficha son
  // las medidas: si no, 35 listones Moldava compartían la misma descripción.
  const etiquetas = [...new Set(producto.variantes.map((v) => v.label.trim()).filter(Boolean))];
  const lasMedidas = desde || etiquetas.length === 0
    ? null
    : `${etiquetas.slice(0, 3).join(", ")}${etiquetas.length > 3 ? ` y ${etiquetas.length - 3} más` : ""}.`;
  const datos = [
    desde
      ? rellenar(medidas > 1 ? seo.precioVarias : seo.precioUna, { precio: precioEnTexto(desde), medidas })
      : lasMedidas,
    seo.entrega,
  ]
    .filter(Boolean)
    .join(" ");

  return metadatosDePagina({
    titulo: rellenar(seo.titulo, { producto: producto.name, marca, categoria: producto.categoryName }),
    // La primera oración de la descripción cargada, si entra; si no, la
    // descripción recortada. Después, los datos de la ficha.
    descripcion: producto.description
      ? `${desde ? "" : `${producto.name}. `}${primeraOracion(producto.description, 100)} ${datos}`
      : `${producto.name}${marca}. ${datos}`,
    ruta: `/catalogo/${slug}`,
    imagen: {
      url: `/og/producto/${slug}`,
      ancho: 1200,
      alto: 630,
      alt: producto.name,
    },
  });
}

/** La primera oración, con su punto, o el texto recortado si es muy larga. */
function primeraOracion(texto: string, limite: number): string {
  const limpio = texto.replace(/\s+/g, " ").trim();
  const fin = limpio.search(/[.!?](\s|$)/);
  if (fin > 0 && fin < limite) return limpio.slice(0, fin + 1);
  return recortar(limpio, limite);
}

export default async function ProductoPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const producto = await obtenerProductoPublico(slug);

  if (!producto) notFound();

  const sugeridos = await productosSugeridos(
    producto.id,
    producto.categorySlug,
    producto.slug,
  );

  const tx = await textos();
  const ficha = resolver(tx.t, FICHA);
  const entrega = resolver(tx.t, ENTREGA);

  const [whatsapp, numeroDelNegocio, resenas, resumenResenas, hoy, laTienda, placas, conFichaTecnica] =
    await Promise.all([
      // Con el enlace a la ficha: quien atiende ve de qué producto se habla
      // sin preguntar, y WhatsApp lo muestra como tarjeta con la foto.
      enlaceWhatsapp(
        `${rellenar(ficha.mensaje, { producto: producto.name })}\n${urlAbsoluta(`/catalogo/${producto.slug}`)}`,
      ),
      numeroWhatsapp(),
      resenasDelProducto(producto.id),
      resumenDeResenas(producto.id),
      hoyEnCurso(),
      tienda(),
      degradar("las placas cortables", placasCortablesPublicas, []),
      degradar("la ficha técnica", fichaTecnica, false),
    ]);
  // Las medidas de este producto que el aserradero corta: «Pedila cortada».
  const cortables = placas
    .filter((p) => producto.variantes.some((v) => v.id === p.variantId))
    .map((p) => p.variantId);

  // Las medidas se arman de las variantes: si ninguna las tiene cargadas, la
  // ficha técnica no se muestra en lugar de quedar con guiones.
  const conMedidas = producto.variantes.filter(
    (v) => v.largoMm || v.anchoMm || v.espesorMm,
  );

  // Lo que ve el buscador: el producto con una oferta por medida y las migas
  // de pan, que es lo que Google muestra en vez de la URL cruda.
  const marcado = [
    // Sin precio ni reseñas, Google marca el Product como «no válido» (le
    // falta offers, review o aggregateRating): con la tienda apagada quedan
    // solo las migas.
    productoConMarcado(producto.variantes, resumenResenas) && productoJsonLd({
      slug: producto.slug,
      name: producto.name,
      description: producto.description,
      brand: producto.brand,
      categoryName: producto.categoryName,
      imagenes: producto.imagenes,
      aPedido: producto.aPedido,
      resenas: resumenResenas,
      variantes: producto.variantes.map((v) => ({
        sku: v.sku,
        label: v.label,
        precio: v.precio,
        disponibilidad: combinedStockLevel(v.stock.map((s) => s.nivel)),
        color: v.color,
        conMedidas: Boolean(v.largoMm || v.anchoMm || v.espesorMm),
      })),
    }, new Date(`${hoy}T12:00:00Z`)),
    migasJsonLd([
      { nombre: tx.t(CATALOGO.migaInicio.clave), ruta: "/" },
      { nombre: ficha.migaCatalogo, ruta: "/catalogo" },
      { nombre: producto.categoryName, ruta: `/catalogo?cat=${producto.categorySlug}` },
      // «Placas › MDF › MDF»: el rubro que se llama igual que el producto no
      // suma una miga.
      ...(producto.subcategorySlug && producto.subcategoryName &&
        producto.subcategoryName.trim().toLowerCase() !== producto.name.trim().toLowerCase()
        ? [
            {
              nombre: producto.subcategoryName,
              ruta: `/catalogo?cat=${producto.categorySlug}&rubro=${producto.subcategorySlug}`,
            },
          ]
        : []),
      { nombre: producto.name, ruta: `/catalogo/${producto.slug}` },
    ]),
  ].filter((m) => m !== false);

  return (
    <div className="min-h-screen bg-sitio-alt">
      <DatosEstructurados datos={marcado} />

      {/* Breadcrumb */}
      <div className="border-b border-linea-suave bg-card">
        <div className="contenedor py-3.5">
          <nav
            className="-my-3 flex flex-wrap items-center gap-x-2 text-[13.5px] text-texto-2"
            aria-label="Ubicación"
          >
            <Link href="/" className="inline-flex min-h-11 items-center underline-offset-4 transition-colors hover:text-acento-texto hover:underline">
              {tx.t(CATALOGO.migaInicio.clave)}
            </Link>
            <ChevronRight className="h-3 w-3" />
            <Link
              href="/catalogo"
              className="inline-flex min-h-11 items-center underline-offset-4 transition-colors hover:text-acento-texto hover:underline"
            >
              {ficha.migaCatalogo}
            </Link>
            <ChevronRight className="h-3 w-3" />
            <Link
              href={`/catalogo?cat=${producto.categorySlug}`}
              className="inline-flex min-h-11 items-center underline-offset-4 transition-colors hover:text-acento-texto hover:underline"
            >
              {producto.categoryName}
            </Link>
            {producto.subcategorySlug && producto.subcategoryName && (
              <>
                <ChevronRight className="h-3 w-3" />
                <Link
                  href={`/catalogo?cat=${producto.categorySlug}&rubro=${producto.subcategorySlug}`}
                  className="inline-flex min-h-11 items-center underline-offset-4 transition-colors hover:text-acento-texto hover:underline"
                >
                  {producto.subcategoryName}
                </Link>
              </>
            )}
            <ChevronRight className="h-3 w-3" />
            <span className="font-medium text-foreground" aria-current="page">
              {producto.name}
            </span>
          </nav>
        </div>
      </div>

      <div className="contenedor py-8">
        {/* `[&>*]:min-w-0` no es adorno: un hijo de grid arranca con
            `min-width: auto`, así que se planta en el ancho mínimo de su
            contenido y se niega a encoger. Con eso, la columna medía 380 px
            dentro de una pista de 342 y empujaba el ancho del documento entero:
            en el teléfono la página quedaba corrida y se podía arrastrar de
            costado. Medido: 403 px de scroll en una pantalla de 390. */}
        {/* El WhatsApp flotante tapaba «Consultar precio por WhatsApp», que
            acá ya está con la medida escrita (hallazgo 27): se va mientras
            esto se ve y vuelve al bajar a la ficha técnica. */}
        <MedidaElegida>
        <ZonaSinFlotante className="grid gap-9 lg:grid-cols-2 lg:items-start [&>*]:min-w-0">
          <GaleriaProducto
            imagenes={producto.imagenes}
            fotoDeMedida={producto.fotoDeMedida}
            nombre={producto.name}
            categoria={producto.categorySlug}
          />

          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.12em] text-acento-texto">
              {producto.subcategory ?? producto.categoryName}
            </p>
            <h1 className="mt-2 text-[34px] font-bold leading-[1.15] tracking-[-0.03em]">
              {producto.name}
            </h1>
            {producto.brand && (
              <p className="mt-2 text-[15px] text-texto-2">
                {ficha.marca}{" "}
                <span className="font-semibold text-foreground">
                  {producto.brand}
                </span>
              </p>
            )}
            <p className="mt-3.5 max-w-[520px] text-base leading-relaxed text-texto-2">
              {producto.description}
            </p>
            {/* «Compartir» (casos, 62): el link llega con la foto, el nombre y el precio. */}
            <div className="mt-4">
              <CompartirProducto
                url={urlAbsoluta(`/catalogo/${producto.slug}`)}
                titulo={producto.name}
                textos={{
                  compartir: ficha.compartir,
                  whatsapp: ficha.compartirWhatsapp,
                  copiar: ficha.compartirCopiar,
                  copiado: ficha.compartirCopiado,
                  mensaje: rellenar(ficha.compartirMensaje, { producto: producto.name }),
                }}
              />
            </div>

            <div className="mt-6">
              <SelectorVarianteDeQuienMira
                // Sin esperar: la ficha sale armada y solo el precio espera.
                precios={preciosDeFicha(producto.variantes.map((v) => v.id))}
                productName={producto.name}
                unit={producto.unit}
                variantes={producto.variantes}
                atributos={producto.atributos}
                atributoLibre={producto.atributoLibre}
                whatsapp={whatsapp}
                numeroWhatsapp={numeroDelNegocio}
                cortables={cortables}
                alicuota={Number(producto.alicuotaIva) || 21}
                aPedido={producto.aPedido}
                formaDeVenta={producto.formaDeVenta}
                precioMediaPct={producto.precioMediaPct}
                textos={resolver(tx.t, SELECTOR)}
                disponibilidad={resolver(tx.t, DISPONIBILIDAD)}
                fracciones={producto.fracciones ?? []}
              />
            </div>

            {/* Se retira solo si hay sesión: lo resuelve el servidor en la
                misma respuesta. */}
            <AvisoGremio className="mt-3.5" textos={resolver(tx.t, AVISO_GREMIO)} />

            {/* Cómo lo recibe */}
            <ul className="mt-3.5 grid gap-3 sm:grid-cols-2">
              <li className="rounded-xl superficie px-4 py-3.5">
                <span className="flex items-center gap-2 text-[14.5px] font-semibold">
                  <Store className="h-[18px] w-[18px] shrink-0 text-acento-texto" />
                  {entrega.retiro}
                </span>
                <p className="mt-1.5 text-[13.5px] leading-snug text-texto-2">
                  {laTienda.activa ? entrega.retiroConTienda : entrega.retiroSinTienda}
                </p>
              </li>
              <li className="rounded-xl superficie px-4 py-3.5">
                <span className="flex items-center gap-2 text-[14.5px] font-semibold">
                  <Truck className="h-[18px] w-[18px] shrink-0 text-acento-texto" />
                  {entrega.envio}
                </span>
                <p className="mt-1.5 text-[13.5px] leading-snug text-texto-2">
                  {laTienda.activa ? entrega.envioConTienda : entrega.envioSinTienda}
                </p>
              </li>
            </ul>

            {/* «Consultar por WhatsApp» va dentro del selector, con la medida
                elegida (M2S4-028). */}
          </div>
        </ZonaSinFlotante>
        </MedidaElegida>

        {/* Con la ficha técnica apagada (regla «ficha_tecnica», la clienta
            8/12/2026) no van la tabla de medidas ni los documentos; usos y
            cuidados sí, que dicen para qué sirve el producto. */}
        <FichaTecnica
          producto={producto}
          medidas={conFichaTecnica ? conMedidas : []}
          conDocumentos={conFichaTecnica}
          textos={resolver(tx.t, FICHA_TECNICA)}
        />

        {/* «Solo de quien compró» con la tienda apagada no tiene a nadie que
            opine: sin opiniones cargadas el bloque no aparece. */}
        {(laTienda.activa || resenas.length > 0) && (
          <ResenasDelProducto resenas={resenas} resumen={resumenResenas} textos={resolver(tx.t, RESENAS)} />
        )}

        {/*
          Sugeridos. Los complementarios van primero y solo si alguien los
          cargó: son los que suben el ticket —el sellador del deck, los clavos
          del machimbre— y los que le ahorran a la persona un segundo viaje.
        */}
        {sugeridos.complementarios.length > 0 && (
          <section className="mt-11">
            <div className="mb-5">
              <h2 className="text-xl font-bold">{ficha.complementarios}</h2>
              <p className="mt-0.5 text-sm text-muted-foreground">
                {rellenar(ficha.complementariosBajada, { producto: producto.name })}
              </p>
            </div>
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              {sugeridos.complementarios.map((p) => (
                <ProductCard key={p.id} product={p} whatsapp={numeroDelNegocio} />
              ))}
            </div>
          </section>
        )}

        {sugeridos.similares.length > 0 && (
          <section className="mt-11">
            <div className="mb-5 flex items-baseline justify-between gap-4">
              <h2 className="text-xl font-bold">
                {sugeridos.similaresPorCategoria
                  ? rellenar(ficha.similares, { categoria: producto.categoryName })
                  : ficha.alternativas}
              </h2>
              <Link
                href={`/catalogo?cat=${producto.categorySlug}`}
                className="inline-flex min-h-11 shrink-0 items-center whitespace-nowrap text-sm font-medium text-acento-texto hover:underline"
              >
                {ficha.verTodos}
              </Link>
            </div>
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              {sugeridos.similares.map((p) => (
                <ProductCard key={p.id} product={p} whatsapp={numeroDelNegocio} />
              ))}
            </div>
          </section>
        )}
      </div>
    </div>
  );
}

/**
 * La ficha técnica: la tabla de medidas con solo las columnas que tienen algo,
 * y al lado para qué sirve, cómo se cuida y los documentos.
 */
function FichaTecnica({
  producto,
  medidas,
  conDocumentos,
  textos: t,
}: {
  producto: ProductoDetalle;
  medidas: VarianteDetalle[];
  conDocumentos: boolean;
  textos: TextosDe<typeof FICHA_TECNICA>;
}) {
  const columnas = (
    [
      // El largo y el ancho en metros para el cliente; el espesor, en mm,
      // que es como se nombra en el rubro (8/12/2026).
      [t.largo, (v) => (v.largoMm ? `${metros(v.largoMm)} m` : null), true],
      [t.ancho, (v) => (v.anchoMm ? `${metros(v.anchoMm)} m` : null), true],
      [t.espesor, (v) => (v.espesorMm ? `${numeroDeEtiqueta(v.espesorMm)} mm` : null), true],
      [t.material, (v) => v.material, false],
      [t.color, (v) => v.color, false],
      [t.terminacion, (v) => v.terminacion, false],
      [t.calidad, (v) => v.calidad, false],
    ] as [string, (v: VarianteDetalle) => string | number | null, boolean][]
  ).filter(([, valor]) => medidas.some((v) => valor(v)));

  const textos = [
    [t.usos, producto.usos],
    [t.cuidados, producto.cuidados],
  ].filter((t): t is [string, string] => Boolean(t[1]));
  const hayDocumentos = conDocumentos && (producto.documentos.length > 0 || producto.documentosReservados > 0);
  const hayLado = textos.length > 0 || hayDocumentos;

  if (medidas.length === 0 && !hayLado) return null;

  return (
    <section className={`mt-11 grid gap-8 ${hayLado && medidas.length > 0 ? "lg:grid-cols-[1.4fr_1fr]" : ""}`}>
      {medidas.length > 0 && (
        <div className="min-w-0">
          <h2 className="mb-3.5 text-2xl font-bold tracking-[-0.025em]">{t.titulo}</h2>
          <div
            tabIndex={0}
            role="region"
            aria-label={t.titulo}
            className="overflow-x-auto rounded-2xl superficie focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-acento-texto"
          >
            {/* En el teléfono cada medida es una tarjeta (`.tabla-apilable` en
                globals.css): con seis columnas, la tabla se corría de costado. */}
            <table className="tabla-apilable w-full text-sm">
              <thead>
                <tr className="border-b bg-muted/40 text-left">
                  <th className="px-5 py-3 font-semibold">{t.medida}</th>
                  {columnas.map(([nombre, , numero]) => (
                    <th key={nombre} className={`px-4 py-3 font-semibold ${numero ? "text-right" : ""}`}>
                      {nombre}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {medidas.map((v) => (
                  <tr key={v.id} className="border-b last:border-0">
                    <td className="px-5 py-3 font-medium">{v.label}</td>
                    {columnas.map(([nombre, valor, numero]) => (
                      <td
                        key={nombre}
                        data-label={nombre}
                        className={`px-4 py-3 text-muted-foreground ${numero ? "tabular text-right" : ""}`}
                      >
                        {valor(v) ?? "—"}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {hayLado && (
        <div className="space-y-7">
          {textos.map(([titulo, texto]) => (
            <div key={titulo}>
              <h2 className="mb-2 text-xl font-bold tracking-[-0.02em]">{titulo}</h2>
              <div
                className="nota-cuerpo text-base leading-relaxed text-texto-2"
                // markdownAHtml escapa todo antes de dar formato.
                dangerouslySetInnerHTML={{ __html: markdownAHtml(texto) }}
              />
            </div>
          ))}

          {hayDocumentos && (
            <div>
              <h2 className="mb-2 text-xl font-bold tracking-[-0.02em]">{t.documentacion}</h2>
              <ul className="divide-y divide-linea-tenue rounded-xl superficie">
                {producto.documentos.map((d) => (
                  <li key={d.id}>
                    <a
                      href={d.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="flex items-center gap-3 px-4 py-3 transition-colors hover:bg-sitio-alt"
                    >
                      <FileText className="h-5 w-5 shrink-0 text-acento-texto" />
                      <span className="min-w-0 flex-1 font-medium">{d.titulo}</span>
                      <span className="text-sm uppercase text-texto-3">{d.formato}</span>
                    </a>
                  </li>
                ))}
                {producto.documentosReservados > 0 && (
                  <DocumentosReservados
                    cantidad={producto.documentosReservados}
                    paraQuienMira={reservadosParaQuienMira(producto.reservados)}
                  />
                )}
              </ul>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
