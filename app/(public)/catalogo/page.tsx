import { ContarBusqueda } from "@/components/sitio/contar-visita";
import { PedirQueLoConsigamos } from "@/components/catalogo/pedir-que-lo-consigamos";
import type { Metadata } from "next";
import { CargandoSitio } from "@/components/sitio/cargando";
import { AvisoGremio } from "@/components/catalogo/aviso-gremio";
import { bannersDe } from "@/lib/dal/banners";
import { Banner } from "@/components/banner";
import { RailDeCategorias } from "@/components/catalogo/rail-categorias";
import { ZonaSinFlotante } from "@/components/whatsapp/zona-sin-flotante";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { FranjaBeneficios } from "@/components/franja-beneficios";
import { numeroWhatsapp } from "@/lib/whatsapp/enlace";
import { Suspense } from "react";
import Link from "next/link";
import { Search } from "lucide-react";
import { ProductCard } from "@/components/product-card";
import { ProductCardSkeleton } from "@/components/product-card-skeleton";
import {
  BarraCatalogo,
  PanelCategorias,
} from "@/components/catalogo/filtros";
import {
  listarCategorias,
  resumenPublico,
  marcasDelCatalogo,
  cantidadDeOfertas,
  paginaDeProductosPublica,
  rubrosDeCategoria,
  type OrdenCatalogo,
} from "@/lib/dal/catalog";
import { DatosEstructurados } from "@/components/datos-estructurados";
import {
  listaDeProductosJsonLd,
  metadatosDePagina,
  migasJsonLd,
  precioEnTexto,
  recortar,
} from "@/lib/seo";
import type { TextoDeCategoria } from "@/lib/textos-categorias";
import { textos, type Textos } from "@/lib/sitio/textos";
import { textoDeCategoria, textoDeRubro } from "@/lib/sitio/textos-del-catalogo";
import {
  AVISO_GREMIO,
  CATALOGO,
  FILTROS,
  GRILLA,
  SEO_CATALOGO,
  SOBRE_LA_CATEGORIA,
  rellenar,
  resolver,
} from "@/lib/sitio/editables/catalogo";
import { partes } from "@/lib/sitio/editables/rellenar";
import { tienda } from "@/lib/dal/contenido";
import { DONDE_SE_CORTA } from "@/lib/sucursales";

interface Params {
  cat?: string;
  /** El rubro dentro de la categoría. Solo tiene sentido junto con `cat`. */
  rubro?: string;
  buscar?: string;
  stock?: string;
  orden?: string;
  ofertas?: string;
  /**
   * La marca. El filtro existía en el DAL desde hace tiempo y la página ni
   * siquiera leía el parámetro, así que no había forma de llegar a él.
   */
  marca?: string;
  pagina?: string;
}

/**
 * Metadata por filtro.
 *
 * Sin esto, `/catalogo?cat=placas` y `/catalogo?buscar=fenolico` son para
 * Google la misma página que `/catalogo` repetida cien veces, y el sitio
 * compite consigo mismo. Cada categoría —y cada rubro adentro de una
 * categoría— es una página propia con su título y su canónica; **la búsqueda,
 * los ordenamientos, las marcas y las páginas siguientes no se indexan**,
 * porque son combinaciones infinitas de las mismas fichas.
 *
 * El título y la descripción se arman con datos reales: cuántos productos
 * hay, desde qué precio y en qué rubros. Es lo que hace que el resultado diga
 * algo distinto de los otros diez de «placas Mar del Plata».
 */
export async function generateMetadata({
  searchParams,
}: {
  searchParams: Promise<Params>;
}): Promise<Metadata> {
  const params = await searchParams;
  const [resuelto, laTienda, tx] = await Promise.all([resolverFiltro(params), tienda(), textos()]);
  // Las plantillas se editan en el panel (Textos y fotos del sitio › Catálogo).
  const seo = resolver(tx.t, SEO_CATALOGO);
  // Sin tienda no hay precios en el sitio: la descripción no los puede prometer.
  const aldia = laTienda.activa ? seo.alDiaConTienda : seo.alDiaSinTienda;

  /*
   * Lo que no se indexa.
   *
   * Las páginas siguientes contienen a la anterior —"Ver más" agrega, no
   * reemplaza—, así que indexarlas sería ofrecerle al buscador cinco versiones
   * del mismo catálogo con la primera repetida en todas. Una categoría o un
   * rubro que no existe tampoco: es una grilla vacía con el título del
   * catálogo, lo que Google llama un 404 encubierto. La canónica apunta a lo
   * más cercano que sí existe.
   */
  const sinIndexar =
    Boolean(params.buscar) ||
    Boolean(params.orden) ||
    Boolean(params.ofertas) ||
    Boolean(params.stock) ||
    Boolean(params.marca) ||
    (params.pagina !== undefined && params.pagina !== "1") ||
    resuelto.desconocido;

  // Las molduras son Moldava: el listado entero de molduras y /moldava
  // competían por la misma búsqueda. La canónica es la página de la línea;
  // los rubros (contramarcos, zócalos…) siguen siendo propios.
  const canonica = resuelto.categoria
    ? resuelto.categoria.slug === "molduras" && !resuelto.rubro
      ? "/moldava"
      : rutaDeFiltro(resuelto.categoria.slug, resuelto.rubro?.slug)
    : "/catalogo";

  if (sinIndexar) {
    return metadatosDePagina({
      titulo: params.buscar
        ? rellenar(seo.tituloBusqueda, { busqueda: recortar(params.buscar, 40) })
        : resuelto.categoria
          ? rellenar(seo.tituloCategoria, { nombre: resuelto.categoria.name })
          : seo.tituloSinFiltro,
      descripcion: rellenar(seo.descripcionSinFiltro, { aldia }),
      ruta: canonica,
      indexar: false,
    });
  }

  if (resuelto.categoria) {
    const { categoria, rubro } = resuelto;
    // Cuántos y desde cuánto, sin bajarse la categoría entera para contarla.
    const { cantidad: total, desde } = await resumenPublico({
      categoria: categoria.slug,
      subcategoria: rubro?.slug,
    });
    const texto = textoDeCategoria(tx, categoria.slug);

    const nombre = rubro ? rubro.name : (texto?.titulo ?? categoria.name);
    const grilla = resolver(tx.t, GRILLA);
    const cantidad = `${total} ${total === 1 ? grilla.producto : grilla.productos}`;
    const titulo = rellenar(seo.tituloCategoria, { nombre });
    const descripcion = [
      `${titulo}.`,
      total > 0
        ? rellenar(seo.cantidad, {
            cantidad,
            desde: desde ? rellenar(seo.desde, { precio: precioEnTexto(desde) }) : "",
            aldia,
          })
        : null,
      rubro ? null : (categoria.description ?? null),
    ]
      .filter(Boolean)
      .join(" ");

    return metadatosDePagina({
      titulo,
      descripcion,
      ruta: canonica,
      imagen: {
        url: `/og/categoria/${categoria.slug}${rubro ? `?rubro=${rubro.slug}` : ""}`,
        ancho: 1200,
        alto: 630,
        alt: rellenar(seo.altFoto, { nombre }),
      },
    });
  }

  return {
    ...metadatosDePagina({
      titulo: seo.titulo,
      descripcion: rellenar(seo.descripcion, { aldia }),
      ruta: "/catalogo",
      foto: seo.foto,
    }),
    keywords: [
      "madera mar del plata",
      "placas melamina",
      "tirantes pino",
      "machimbre",
      "fenolicos",
      "molduras",
      "decks",
      "construccion en seco",
      "maderera",
    ],
  };
}

/** `/catalogo?cat=placas` o `/catalogo?cat=placas&rubro=melaminas`. */
function rutaDeFiltro(categoria: string, rubro?: string): string {
  return rubro
    ? `/catalogo?cat=${categoria}&rubro=${rubro}`
    : `/catalogo?cat=${categoria}`;
}

/**
 * La categoría y el rubro pedidos, si existen.
 *
 * `desconocido` es una categoría o un rubro que vino en la URL y no está:
 * un enlace viejo o mal escrito. Esa página no se indexa.
 */
async function resolverFiltro(params: Params) {
  const pideCategoria = Boolean(params.cat && params.cat !== "todos");
  const categoria = pideCategoria
    ? (await listarCategorias()).find((c) => c.slug === params.cat)
    : undefined;

  const pideRubro = Boolean(categoria && params.rubro && params.rubro !== "todos");
  const rubro = pideRubro
    ? (await rubrosDeCategoria(categoria!.slug)).find((r) => r.slug === params.rubro)
    : undefined;

  return {
    categoria,
    rubro,
    desconocido: (pideCategoria && !categoria) || (pideRubro && !rubro),
  };
}

/**
 * El catálogo lee los filtros del pedido, así que se arma detrás de su propio
 * `<Suspense>`. No con un `loading.tsx` en esta carpeta: envolvería también la
 * ficha de cada producto, que vive debajo, y la dejaría respondiendo 200 cuando
 * el producto no existe (ver `components/sitio/cargando.tsx`).
 */
export default function CatalogoPage({
  searchParams,
}: {
  searchParams: Promise<Params>;
}) {
  return (
    <Suspense fallback={<CargandoSitio />}>
      <Catalogo searchParams={searchParams} />
    </Suspense>
  );
}

async function Catalogo({
  searchParams,
}: {
  searchParams: Promise<Params>;
}) {
  const params = await searchParams;
  const [laTienda, tx] = await Promise.all([tienda(), textos()]);
  const { categoria: categoriaActual, rubro: rubroActual } =
    await resolverFiltro(params);
  const cabecera = resolver(tx.t, CATALOGO);

  // Las migas dicen dónde está la persona, hasta el rubro. Son las mismas en
  // la cabecera y en el marcado.
  const tramos = [
    { nombre: cabecera.migaInicio, ruta: "/" },
    { nombre: cabecera.titulo, ruta: "/catalogo" },
    ...(categoriaActual
      ? [{ nombre: categoriaActual.name, ruta: rutaDeFiltro(categoriaActual.slug) }]
      : []),
    ...(categoriaActual && rubroActual
      ? [{ nombre: rubroActual.name, ruta: rutaDeFiltro(categoriaActual.slug, rubroActual.slug) }]
      : []),
  ];

  const texto = categoriaActual ? textoDeCategoria(tx, categoriaActual.slug) : undefined;
  const titulo = rubroActual
    ? rubroActual.name
    : categoriaActual
      ? (texto?.titulo ?? categoriaActual.name)
      : cabecera.titulo;
  const bajada = rubroActual
    ? (textoDeRubro(tx, rubroActual.slug) ?? categoriaActual?.description ?? null)
    : (categoriaActual?.description ?? (laTienda.activa ? cabecera.bajadaConTienda : cabecera.bajadaSinTienda));

  return (
    <div className="min-h-screen bg-sitio-alt">
      <DatosEstructurados datos={migasJsonLd(tramos)} />
      {/* En el teléfono, la bajada y los beneficios empujaban los productos
          debajo del primer pantallazo: quien buscó «machimbre» no veía
          ningún resultado sin desplazarse (clientes del sitio, 2/1/2027). */}
      <Encabezado titulo={titulo} bajada={params.buscar?.trim() ? null : bajada} tramos={tramos} />
      <FranjaBeneficios tono="claro" className="hidden md:block" />

      <div className="contenedor py-5 sm:py-8">
        <Suspense fallback={<div className="mb-6 h-11" />}>
          <Barra params={params} tx={tx} />
        </Suspense>

        <div className="mt-[22px] lg:grid lg:grid-cols-[248px_minmax(0,1fr)] lg:items-start lg:gap-[26px]">
          <Suspense fallback={null}>
            <Lateral params={params} tx={tx} />
          </Suspense>

          <Suspense key={JSON.stringify(params)} fallback={<GrillaCargando />}>
            <Resultados params={params} tx={tx} />
          </Suspense>
        </div>

        {categoriaActual && texto && !params.buscar && (
          <SobreLaCategoria
            slug={categoriaActual.slug}
            nombre={categoriaActual.name}
            texto={texto}
            tx={tx}
          />
        )}
      </div>
    </div>
  );
}

/**
 * La cabecera del listado, con el nombre de lo que se está mirando.
 *
 * Decía «Catálogo» en todas las categorías: la página de placas no tenía
 * ningún encabezado que dijera «placas», que es lo primero que mira el
 * buscador para saber de qué trata.
 */
function Encabezado({
  titulo,
  bajada,
  tramos,
}: {
  titulo: string;
  bajada: string | null;
  tramos: { nombre: string; ruta: string }[];
}) {
  return (
    <div className="relative overflow-hidden bg-oscuro-marca pb-7 pt-6 text-white sm:pb-11 sm:pt-10">
      <div
        className="absolute inset-0 bg-[repeating-linear-gradient(-45deg,rgb(236_125_56_/_0.07)_0_12px,transparent_12px_24px)]"
        aria-hidden="true"
      />
      <div className="contenedor relative">
        {/* Las migas de la cabecera acompañan al JSON-LD que ya se emite: lo
            que declara el marcado y lo que ve la persona coinciden. */}
        <nav
          aria-label="Dónde estás"
          className="-my-3 flex flex-wrap items-center gap-x-2 text-[13.5px] text-white/70"
        >
          {tramos.slice(0, -1).map((t) => (
            <span key={t.ruta} className="flex items-center gap-2">
              <Link href={t.ruta} className="inline-flex min-h-11 items-center underline-offset-4 transition-colors hover:text-white hover:underline">
                {t.nombre}
              </Link>
              <span aria-hidden="true">&rsaquo;</span>
            </span>
          ))}
          <span className="text-white" aria-current="page">
            {tramos[tramos.length - 1].nombre}
          </span>
        </nav>
        <h1 className="mt-3.5 text-[34px] font-extrabold leading-[1.1] tracking-[-0.035em] sm:text-[42px]">
          {titulo}
        </h1>
        {bajada && (
          <p className="mt-2 line-clamp-2 max-w-[620px] text-[17px] text-white/70 sm:line-clamp-none">{bajada}</p>
        )}
      </div>
    </div>
  );
}

/**
 * Qué es la categoría y qué se consigue, debajo de la grilla.
 *
 * Abajo y no arriba a propósito: quien llega a comprar ve los productos
 * primero, y quien todavía no sabe qué necesita —o el buscador— encuentra la
 * explicación al final. Los enlaces a las herramientas son los que esa
 * persona va a necesitar después: el armador de cortes para las placas, la
 * calculadora para el techo.
 */
async function SobreLaCategoria({
  slug,
  nombre,
  texto,
  tx,
}: {
  slug: string;
  nombre: string;
  texto: TextoDeCategoria;
  tx: Textos;
}) {
  const sobre = resolver(tx.t, SOBRE_LA_CATEGORIA);
  const [rubros, categorias] = await Promise.all([
    rubrosDeCategoria(slug),
    listarCategorias(),
  ]);
  const otras = categorias.filter((c) => c.slug !== slug && c.productCount > 0);

  const herramientas: { ruta: string; texto: string }[] = [
    ...(slug === "placas" ? [{ ruta: "/corte", texto: sobre.corte }] : []),
    ...(slug === "molduras" ? [{ ruta: "/moldava", texto: sobre.moldava }] : []),
    { ruta: "/sucursales", texto: sobre.sucursales },
  ];

  return (
    <section
      aria-labelledby="sobre-la-categoria"
      className="mt-12 grid gap-8 rounded-[14px] superficie p-7 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]"
    >
      <div>
        <h2 id="sobre-la-categoria" className="text-2xl font-bold tracking-[-0.025em]">
          {rellenar(sobre.titulo, { titulo: texto.titulo })}
        </h2>
        {texto.parrafos.map((p, i) => (
          <p key={i} className="mt-3 text-[15.5px] leading-relaxed text-texto-2">
            {p}
          </p>
        ))}

        <ul className="mt-4 grid gap-x-6 gap-y-1.5 text-[15px] sm:grid-cols-2">
          {texto.incluye.map((item, i) => (
            <li key={i} className="flex items-start gap-2">
              <span aria-hidden className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-brand-orange" />
              {item}
            </li>
          ))}
        </ul>
      </div>

      <div className="space-y-6">
        {rubros.length > 0 && (
          <nav aria-label={rellenar(sobre.rubrosDe, { categoria: nombre })}>
            <h3 className="text-[15px] font-semibold">{rellenar(sobre.rubrosDe, { categoria: nombre })}</h3>
            <ul className="mt-2 flex flex-wrap gap-2">
              {rubros.map((r) => (
                <li key={r.slug}>
                  <Link
                    href={rutaDeFiltro(slug, r.slug)}
                    className="inline-flex h-9 items-center rounded-full bg-chip px-3.5 text-sm font-medium text-texto-2 hover:text-texto-1"
                  >
                    {r.name}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        )}

        <nav aria-label="Herramientas">
          <h3 className="text-[15px] font-semibold">{sobre.teSirve}</h3>
          <ul className="mt-2 space-y-1.5 text-[15px]">
            {herramientas.map((h) => (
              <li key={h.ruta}>
                <Link href={h.ruta} className="font-medium text-acento-texto hover:underline">
                  {h.texto}
                </Link>
              </li>
            ))}
          </ul>
        </nav>

        {otras.length > 0 && (
          <nav aria-label={sobre.otras}>
            <h3 className="text-[15px] font-semibold">{sobre.otras}</h3>
            <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1.5 text-[15px]">
              {otras.map((c) => (
                <li key={c.slug}>
                  <Link href={rutaDeFiltro(c.slug)} className="text-texto-2 hover:text-texto-1 hover:underline">
                    {c.name}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        )}
      </div>
    </section>
  );
}

/**
 * El panel de filtros, que va en dos lugares: el cajón del teléfono y la
 * columna del escritorio. Se arma dos veces —son dos árboles distintos— pero
 * sus dos consultas están memoizadas, así que a la base se le pide una vez.
 */
async function armarPanel(params: Params, tx: Textos) {
  const [categorias, ofertas, rubros, marcas] = await Promise.all([
    listarCategorias(),
    cantidadDeOfertas(),
    // Los rubros son de adentro de una categoría: sin una elegida no hay qué
    // listar, y mostrar los de todas mezclados no ayuda a nadie.
    params.cat && params.cat !== "todos"
      ? rubrosDeCategoria(params.cat)
      : Promise.resolve([]),
    marcasDelCatalogo(undefined),
  ]);

  return (
    <PanelCategorias
      // Moldava, con su cantidad como las otras filas (M2S1-204).
      cantidadMoldava={marcas.find((m) => m.nombre.trim().toLowerCase() === "moldava")?.productCount ?? null}
      categorias={categorias.map((c) => ({
        slug: c.slug,
        name: c.name,
        productCount: c.productCount,
      }))}
      rubros={rubros}
      rubroActual={params.rubro ?? "todos"}
      categoriaActual={params.cat ?? "todos"}
      stockActual={params.stock ?? "todos"}
      soloOfertas={params.ofertas === "1"}
      cantidadOfertas={ofertas}
      hayBusqueda={Boolean(params.buscar)}
      textos={resolver(tx.t, FILTROS)}
      donde={DONDE_SE_CORTA.frase}
    />
  );
}

async function Barra({ params, tx }: { params: Params; tx: Textos }) {
  return (
    <BarraCatalogo
      busquedaActual={params.buscar ?? ""}
      ordenActual={params.orden ?? "relevancia"}
      textos={resolver(tx.t, FILTROS)}
    >
      {await armarPanel(params, tx)}
    </BarraCatalogo>
  );
}

async function Lateral({ params, tx }: { params: Params; tx: Textos }) {
  return (
    <aside className="hidden lg:sticky lg:top-[88px] lg:block">
      {await armarPanel(params, tx)}
    </aside>
  );
}

/** Lo que falta por ver que se muestra sin «Ver más»: menos que esto no vale otra página. */
const RESTO_QUE_SE_MUESTRA = 6;

/**
 * La grilla.
 *
 * **Acá no se lee la sesión, y eso es lo que hace que el catálogo sea barato.**
 * Leía dos cosas: con qué vista de IVA mostrar el precio y si poner el aviso al
 * gremio. Ninguna de las dos cambia lo que se vende —son presentación— y las
 * dos se resuelven aparte: el precio y la vista de quien mira llegan detrás
 * del `<Suspense>` de cada tarjeta (`components/product-card.tsx`), y el aviso
 * se retira para quien entró. La grilla en sí es **una sola para todo el
 * mundo**, con las consultas cacheadas por etiqueta.
 *
 * Lo que no se toca: la lista de precios sigue viajando dentro de la clave del
 * caché (`lib/dal/catalog.ts`). Que el precio del profesional llegue aparte no
 * significa que un precio de gremio pueda salir de un caché compartido;
 * significa que no sale de ahí en absoluto.
 */
async function Resultados({ params, tx }: { params: Params; tx: Textos }) {
  const grilla = resolver(tx.t, GRILLA);
  const pagina = Math.max(1, Number(params.pagina) || 1);
  // Sin precios a la vista no se ordena por precio, ni con la dirección
  // escrita a mano (M2S1-203).
  const conPrecios = (await tienda()).activa;
  const ordenPedido = (params.orden as OrdenCatalogo) ?? "relevancia";
  const orden: OrdenCatalogo = !conPrecios && ordenPedido.startsWith("precio") ? "relevancia" : ordenPedido;

  /*
   * Todo junto y no de a uno.
   *
   * Eran siete `await` en fila, cada uno esperando a que terminara el anterior
   * sin necesitarlo: ninguna de estas consultas depende del resultado de otra.
   * En serie, el tiempo de la pantalla es la suma; en paralelo, el de la más
   * lenta. Y el tiempo de una función también se paga.
   */
  const [
    whatsapp,
    avisos,
    categorias,
    /*
     * Las marcas de lo que se está mirando: con una categoría elegida, las de
     * esa categoría; sin ninguna, las del catálogo entero. Mostrar las marcas de
     * ferretería mientras alguien mira placas no ayuda a nadie.
     */
    marcas,
    primera,
  ] = await Promise.all([
    numeroWhatsapp(),
    bannersDe("catalogo"),
    listarCategorias(),
    marcasDelCatalogo(
      params.cat && params.cat !== "todos" ? params.cat : undefined,
    ),
    paginaDeProductosPublica(
      {
        categoria: params.cat,
        subcategoria: params.rubro,
        busqueda: params.buscar,
        stock: params.stock as never,
        orden,
        soloOfertas: params.ofertas === "1",
        marca: params.marca,
      },
      pagina,
    ),
  ]);
  // Si lo que falta es poco, se muestra entero: «Viste 24 de 25 · Ver más»
  // por un solo producto (mes simulado, M2S1-205). La página siguiente trae
  // también las anteriores.
  const { productos, total, hayMas, topeAlcanzado } =
    primera.hayMas && primera.total - primera.productos.length <= RESTO_QUE_SE_MUESTRA
      ? await paginaDeProductosPublica(
          {
            categoria: params.cat,
            subcategoria: params.rubro,
            busqueda: params.buscar,
            stock: params.stock as never,
            orden,
            soloOfertas: params.ofertas === "1",
            marca: params.marca,
          },
          pagina + 1,
        )
      : primera;

  if (productos.length === 0) {
    return (
      <div className="rounded-[14px] superficie px-5 py-12 text-center shadow-[0_1px_2px_rgb(60_50_40_/_0.05)] sm:p-16">
        <div className="mx-auto mb-5 flex h-16 w-16 items-center justify-center rounded-[14px] bg-chip">
          <Search className="h-7 w-7 text-texto-3" />
        </div>
        <h2 className="text-lg font-bold">{grilla.vacioTitulo}</h2>
        <p className="mt-1.5 text-sm text-texto-2">{grilla.vacioTexto}</p>
        {/* Lo buscado viaja escrito en el mensaje: quien no lo encontró no
            tiene que volver a tipearlo en WhatsApp (caso 32). */}
        <div className="mt-5 flex flex-wrap justify-center gap-3">
          {params.buscar?.trim() && (
            <BotonWhatsapp
              enlace={`https://wa.me/${whatsapp}?text=${encodeURIComponent(
                rellenar(grilla.vacioMensaje, { busqueda: `«${recortar(params.buscar.trim(), 60)}»` }),
              )}`}
            >
              {grilla.vacioWhatsapp}
            </BotonWhatsapp>
          )}
          <Link
            href="/catalogo"
            className="inline-flex h-11 items-center rounded-[10px] bg-accion px-5 text-[15px] font-semibold text-white transition-colors hover:bg-accion-hover"
          >
            {grilla.vacioBoton}
          </Link>
        </div>
        {/* «¿Me consiguen tal cosa?» (casos, 65): llega al panel como consulta. */}
        {params.buscar?.trim() && (
          <div className="mt-3">
            <PedirQueLoConsigamos
              busqueda={recortar(params.buscar.trim(), 120)}
              textos={{
                boton: grilla.conseguirBoton,
                titulo: grilla.conseguirTitulo,
                nombre: grilla.conseguirNombre,
                whatsapp: grilla.conseguirWhatsapp,
                correo: grilla.conseguirCorreo,
                que: grilla.conseguirQue,
                detalle: grilla.conseguirDetalle,
                enviar: grilla.conseguirEnviar,
                listo: grilla.conseguirListo,
                listoTexto: grilla.conseguirListoTexto,
              }}
            />
          </div>
        )}
        {params.buscar?.trim() && <ContarBusqueda busqueda={params.buscar.trim()} resultados={0} />}
      </div>
    );
  }

  const buscando = Boolean(params.buscar?.trim());
  const enOferta = productos.filter((p) => p.descuento !== null).length;
  const marcasSinMoldava = marcas.filter(
    (m) => m.nombre.trim().toLowerCase() !== "moldava",
  );

  // En la página de una categoría, la lista de fichas en el orden en que se
  // ven. Solo ahí: una búsqueda o un orden distinto no se indexan.
  const esPaginaIndexable =
    params.cat && !params.buscar && !params.orden && !params.ofertas && !params.stock && !params.marca;

  return (
    <div>
      {/* Lo que se buscó y cuánto dio, para «lo que buscan y no hay» (casos, 64). */}
      {params.buscar?.trim() && <ContarBusqueda busqueda={params.buscar.trim()} resultados={total} />}
      {esPaginaIndexable && (
        <DatosEstructurados
          datos={listaDeProductosJsonLd(
            productos[0]?.categoryName ?? "Catálogo",
            productos.map((p) => p.slug),
          )}
        />
      )}
      {/* Al gremio hay que decirle que su precio existe y está detrás del
          ingreso. A quien ya entró no: vería un cartel que no es cierto. */}
      {/* La misma navegación de la portada, en la forma que corresponde acá.
          Sin esto el catálogo se sentía otro sitio: la lista de categorías
          quedaba escondida detrás de un botón en el teléfono. */}
      {/* En el teléfono el WhatsApp flotante tapaba el último chip de la
          fila («Molduras»): se va mientras los chips se ven y vuelve al bajar
          a los productos. */}
      <ZonaSinFlotante soloEnCelular>
        {/* Desde lg las categorías están en la columna de la izquierda: la
            fila de arriba las repetía (M2S1-204). Con una búsqueda no va: en
            el teléfono eran cuatro filas de chips entre lo buscado y lo
            encontrado, y un chip no conserva la búsqueda. */}
        <div className={buscando ? "hidden" : "lg:hidden"}>
          <RailDeCategorias
            categorias={categorias.map((c) => ({
              slug: c.slug,
              name: c.name,
              productCount: c.productCount,
            }))}
            activa={params.cat ?? "todos"}
            todoElCatalogo={tx.t(FILTROS.todoElCatalogo.clave)}
            cantidadMoldava={marcas.find((m) => m.nombre.trim().toLowerCase() === "moldava")?.productCount ?? null}
          />
        </div>

        {/*
          Las marcas que trabajan.

          La clienta pidió darles lugar y mandó la plancha de logos del sitio
          anterior. Van por nombre hasta que lleguen los logos sueltos: una
          imagen con todos juntos no se puede cortar en enlaces, y un logo que no
          lleva a ningún lado es una figurita.
        */}
        {/* Moldava ya está en la fila de categorías, al lado de Molduras: como
            marca salía dos veces. */}
        {marcasSinMoldava.length > 1 && (
          <nav aria-label={grilla.marcas} className="mb-4 flex flex-wrap items-center gap-2">
            {/* Con su rótulo, como las demás secciones: el renglón suelto
                no se sabía qué era (M2S1-204). */}
            <h2 className="mr-1 text-[11.5px] font-bold uppercase tracking-[0.11em] text-texto-3">{grilla.marcas}</h2>
            {marcasSinMoldava.map((m) => {
              const activa = params.marca === m.nombre;
              return (
                <Link
                  key={m.nombre}
                  href={
                    activa
                      ? `/catalogo?${new URLSearchParams(limpiar({ ...params, marca: undefined }))}`
                      : `/catalogo?${new URLSearchParams(limpiar({ ...params, marca: m.nombre }))}`
                  }
                  aria-current={activa ? "true" : undefined}
                  className={`inline-flex h-9 items-center gap-1.5 rounded-full px-3.5 text-sm font-semibold transition-colors ${
                    activa
                      ? "bg-accion text-white"
                      : "bg-chip text-texto-2 hover:text-texto-1"
                  }`}
                >
                  {m.nombre}
                  <span className="tabular text-xs font-normal opacity-70">
                    {m.productCount}
                  </span>
                </Link>
              );
            })}
          </nav>
        )}
      </ZonaSinFlotante>

      {avisos.length > 0 && (
        <div className="mb-4 space-y-3">
          {avisos.map((aviso) => (
            <Banner key={aviso.id} banner={aviso} />
          ))}
        </div>
      )}

      {/* Se retira solo si hay sesión: lo decide el navegador. Con una
          búsqueda va abajo de la grilla: primero lo que se buscó. */}
      {!buscando && <AvisoGremio className="mb-4" textos={resolver(tx.t, AVISO_GREMIO)} />}

      {/* Con una búsqueda, el foco del teclado llega acá (FocoAlNavegar): el
          Tab siguiente es el primer resultado. */}
      <p className="mb-4 text-[15px] text-texto-2" {...(buscando ? { "data-foco-al-llegar": "" } : {})}>
        <span className="tabular font-semibold text-foreground">{total}</span>{" "}
        {total === 1 ? grilla.producto : grilla.productos}
        {enOferta > 0 && (
          <>
            {" · "}
            <span className="tabular text-rojo-oferta">
              {rellenar(grilla.enOferta, { n: enOferta })}
            </span>
          </>
        )}
      </p>

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {productos.map((producto, i) => (
          <ProductCard
            key={producto.id}
            product={producto}
            whatsapp={whatsapp}
            filtro={{ cat: params.cat, rubro: params.rubro }}
            // La primera fila: la foto que mide el LCP no espera al scroll.
            arriba={i < 3}
          />
        ))}
      </div>

      {(hayMas || topeAlcanzado) && (
        <div className="mt-[26px] rounded-[14px] border border-dashed border-linea bg-card p-7 text-center">
          <p className="text-[15.5px] font-semibold">
            <ConCifras texto={grilla.viste} valores={{ vistos: productos.length, total }} />
          </p>

          {hayMas ? (
            /* Un enlace y no un botón: la página siguiente es una dirección, se
               puede compartir y funciona sin JavaScript. `scroll={false}` para
               no volver arriba de todo después de haber bajado hasta el pie. */
            <Link
              scroll={false}
              href={`?${new URLSearchParams({ ...limpiar(params), pagina: String(pagina + 1) })}`}
              className="mt-3.5 inline-flex h-12 items-center rounded-[10px] border border-linea px-[26px] text-[15px] font-semibold transition-colors hover:bg-sitio-alt"
            >
              {grilla.verMas}
            </Link>
          ) : (
            /* Se llegó al techo de acumulación. Seguir agregando páginas a la
               misma respuesta no ayuda a encontrar nada y sí hace una página
               que en el celular no se puede abrir. */
            <p className="mx-auto mt-2.5 max-w-md text-[15px] leading-relaxed text-texto-2">
              {grilla.tope}
            </p>
          )}
        </div>
      )}
      {buscando && <AvisoGremio className="mt-6" textos={resolver(tx.t, AVISO_GREMIO)} />}
    </div>
  );
}

/**
 * Un texto con cifras adentro («Viste {vistos} de {total} productos»): cada
 * cifra va con números tabulares, como antes de que el texto fuera editable.
 */
function ConCifras({ texto, valores }: { texto: string; valores: Record<string, number> }) {
  return partes(texto).map((p, i) =>
    typeof p === "string" ? (
      p
    ) : (
      <span key={i} className="tabular">
        {p.marcador in valores ? valores[p.marcador] : `{${p.marcador}}`}
      </span>
    ),
  );
}

/** Los filtros vigentes, sin los vacíos, para rearmar la URL. */
function limpiar(params: Params): Record<string, string> {
  return Object.fromEntries(
    Object.entries(params).filter(
      ([clave, valor]) => clave !== "pagina" && Boolean(valor),
    ),
  ) as Record<string, string>;
}

function GrillaCargando() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {Array.from({ length: 9 }).map((_, i) => (
        <ProductCardSkeleton key={i} />
      ))}
    </div>
  );
}
