import type { Metadata } from "next";
import type { StaticImageData } from "next/image";
import { BotonProfesional } from "@/components/sitio/boton-profesional";
import Image from "next/image";
import { FondoDeRubro } from "@/components/catalogo/fondo-de-rubro";
import { TONOS, tonoDePlaca } from "@/lib/catalogo/placa";
import { enlaceWhatsapp, numeroWhatsapp } from "@/lib/whatsapp/enlace";
import Link from "next/link";
import {
  ArrowRight,
  Landmark,
  ClipboardList,
  Clock,
  MapPin,
  MessageCircle,
  Phone,
  Scissors,
  Search,
  Truck,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { ResenasDelNegocio } from "@/components/home/resenas";
import { MarcasPartners } from "@/components/sitio/marcas-partners";
import { ConSaltos } from "@/components/sitio/con-saltos";
import { textos, type Textos } from "@/lib/sitio/textos";
import { resenasDelNegocio, resumenDelNegocio } from "@/lib/google/resenas";
import { ProductCard } from "@/components/product-card";
import { datosDePortada, numerosDeLaEmpresa } from "@/lib/dal/catalog";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { bannersDe, type BannerPublicado } from "@/lib/dal/banners";
import { paginaNosotros, promosVigentes, tienda, type PromoVigente } from "@/lib/dal/contenido";
import type { Tienda } from "@/lib/tienda";
import { escalasDePagoPublicas } from "@/lib/dal/descuentos-pago";
import { ALCANCE_MOLDAVA } from "@/lib/empresa";
import { SliderDePromos } from "@/components/home/slider-promos";
import { FranjaBeneficios } from "@/components/franja-beneficios";
import { LetraChica } from "@/components/home/letra-chica";
import { BotonCrearCuenta } from "@/components/boton-crear-cuenta";
import { MARCAS_DE_PAGO, marcaDelMedio, type MarcaDePago } from "@/lib/medios-de-pago";
import { metadatosDePagina } from "@/lib/seo";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { BuscadorDelSitio } from "@/components/sitio/buscador-del-sitio";
import { horarioParaLeer } from "@/lib/formato";

/*
 * Cada texto, foto y enlace de la portada se edita en el panel (Tienda y
 * contenido › Textos y fotos del sitio); los de siempre, y las fotos propias
 * del Drive de la clienta (docs/fotos.md), viven en
 * `lib/sitio/editables/portada.ts`.
 */

/** La dirección de una foto, sea la importada de siempre o una subida. */
function rutaDe(foto: string | StaticImageData): string {
  return typeof foto === "string" ? foto : foto.src;
}

/**
 * La portada mientras no haya ningún banner cargado (o se venzan todos): la
 * del galpón con el lema de la clienta. Sin esto, borrar el último banner
 * dejaba la página arrancando por la franja de beneficios.
 */
function portadaDeRespaldo(tx: Textos): BannerPublicado {
  return {
    id: "respaldo",
    etiqueta: tx.t("portada.respaldo.etiqueta"),
    titulo: tx.t("portada.respaldo.titulo"),
    bajada: tx.t("portada.respaldo.bajada.parrafo"),
    enlace: tx.t("portada.respaldo.enlace"),
    textoEnlace: tx.t("portada.respaldo.boton"),
    imagenUrl: rutaDe(tx.imagen("portada.respaldo.imagen")),
    imagenMovilUrl: null,
    posicionTexto: "izquierda-medio",
    actualizado: new Date(0),
  };
}

/**
 * La portada dice primero qué es y dónde: «maderera en Mar del Plata» es lo
 * que se escribe en el buscador. La marca va al final del título, que es lo
 * que Google recorta primero si no entra.
 */
export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return metadatosDePagina({
    titulo: tx.t("portada.seo.titulo"),
    tituloAbsoluto: true,
    descripcion: tx.t("portada.seo.descripcion.parrafo"),
    ruta: "/",
    foto: tx.t("portada.compartir.imagen"),
  });
}

/**
 * Los años de la empresa se leen al renderizar y no una vez al cargar el
 * módulo: un servidor que queda levantado de un año al otro seguiría diciendo
 * el número viejo hasta el próximo despliegue.
 */

/**
 * La portada se prerenderiza y se sirve del CDN.
 *
 * No lee la sesión en ningún lado: sale con precio de público —y con el botón
 * de crear cuenta— y el navegador corrige lo que sea propio de quien mira. Esa
 * era la única razón por la que se armaba de nuevo en cada visita.
 *
 * El día de vencimiento es la red de seguridad, no el mecanismo: cuando alguien
 * toca un precio, un producto o el stock, el panel invalida la etiqueta del
 * catálogo y la página se rehace enseguida.
 */

export default async function HomePage() {
  const [
    portada,
    sucursales,
    numeros,
    avisos,
    promos,
    escalasPago,
    resenas,
    resumenResenas,
    laTienda,
    nosotros,
    tx,
  ] = await Promise.all([
    datosDePortada(),
    listarSucursalesPublicas(),
    numerosDeLaEmpresa(),
    bannersDe("portada"),
    promosVigentes(),
    escalasDePagoPublicas(),
    // Lo que dicen los clientes: el brief pedía que quien entra sienta
    // confianza y trayectoria, y eso lo sostenía el año de fundación solo.
    resenasDelNegocio(),
    resumenDelNegocio(),
    tienda(),
    // Solo por las marcas: si la página no estuviera, la portada sigue.
    paginaNosotros().catch(() => ({ partners: [] })),
    textos(),
  ]);

  return (
    <div className="overflow-hidden">
      {/*
        El encabezado de la página. Lo llevaba el hero, que ya no está: la
        portada abre con el carrusel de banners, y lo que se busca —«maderera
        en Mar del Plata»— tiene que seguir siendo el h1.
      */}
      <h1 className="sr-only">{tx.t("portada.seo.encabezado")}</h1>

      {/*
        Un solo carrusel a todo el ancho, hecho de banners que se cargan desde
        el panel (Contenido › Avisos y promociones › Portada). La clienta: «que
        sea todo un slider enorme que ocupe todo el ancho», y el 8/12/2026,
        sin el texto fijo de la izquierda.
      */}
      <SliderDePromos banners={avisos.length > 0 ? avisos : [portadaDeRespaldo(tx)]} />

      {/* Dónde escribir lo que se busca, en el primer pantallazo del
          teléfono: no había ningún campo fuera del catálogo (clientes del
          sitio, 2/1/2027). */}
      {tx.muestra("portada.buscador.mostrar") && (
        <section className="border-b border-linea-suave bg-card">
          <div className="contenedor py-4">
            <BuscadorDelSitio
              texto={tx.t("portada.buscador.texto")}
              boton={tx.t("portada.buscador.boton")}
              className="mx-auto max-w-[720px]"
            />
          </div>
        </section>
      )}

      <FranjaBeneficios />

      {/* Lo que dicen los clientes, pegado al carrusel: la clienta, el
          17/12/2026, «que las reseñas tengan el mayor protagonismo
          posible». Con menos de tres publicadas no aparece. */}
      <ResenasDelNegocio resenas={resenas} resumen={resumenResenas} />

      {portada.ofertas.length > 0 && <Ofertas productos={portada.ofertas} tx={tx} />}

      {/* Primero qué se vende: los medios de pago, con seis promos
          bancarias, empujaban las categorías al tercer pantallazo del
          celular. */}
      <Categorias categorias={portada.categorias} tx={tx} />

      <Destacados productos={portada.destacados} tx={tx} />

      <BannerCorte tx={tx} />

      {tx.muestra("portada.como.mostrar") && <ComoComprar tienda={laTienda} tx={tx} />}

      <MediosDePago promos={promos} escalasPago={escalasPago} tx={tx} />

      {tx.muestra("portada.financiacion.mostrar") && <Financiacion tx={tx} />}

      {tx.muestra("portada.profesionales.mostrar") && (
        <BannerProfesionales tiendaActiva={laTienda.activa} tx={tx} />
      )}

      {tx.muestra("portada.historia.mostrar") && <Historia anios={numeros.anios} tx={tx} />}

      {/* Las marcas con las que trabaja la maderera (notas de la clienta,
          17/12/2026); se cargan en el panel, junto con Nosotros. */}
      <MarcasPartners marcas={nosotros.partners} />

      {tx.muestra("portada.sucursales.mostrar") && <Sucursales sucursales={sucursales} tx={tx} />}

      {tx.muestra("portada.cierre.mostrar") && <CierreCta tx={tx} />}
    </div>
  );
}

/* -------------------------------------------------------------------------- */

/**
 * Encabezado de sección: título grande y una veta debajo.
 *
 * La barra repite el degradado de `.wood-divider` en chico. Se repite en cinco
 * secciones, así que vive acá y no copiada en cada una.
 */
function TituloSeccion({
  children,
  className = "",
}: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={className}>
      <h2 className="text-[34px] font-bold leading-tight tracking-[-0.03em]">
        {children}
      </h2>
      <span
        className="mt-3 block h-1 w-16 rounded-sm bg-[linear-gradient(90deg,var(--color-brand-orange),var(--color-brand-wood),var(--color-brand-orange))]"
        aria-hidden="true"
      />
    </div>
  );
}


async function Ofertas({
  productos,
  tx,
}: {
  productos: Awaited<ReturnType<typeof datosDePortada>>["ofertas"];
  tx: Textos;
}) {
  const whatsapp = await numeroWhatsapp();

  return (
    <section className="bg-sitio-fondo pt-[48px]">
      <div className="contenedor">
        <div className="flex flex-wrap items-end justify-between gap-6">
          <TituloSeccion>{tx.t("portada.ofertas.titulo")}</TituloSeccion>
          <Link
            href={tx.t("portada.ofertas.enlace")}
            className="group/ver inline-flex min-h-11 items-center gap-1.5 text-[15px] font-semibold text-acento-texto underline-offset-4 hover:underline"
          >
            {tx.t("portada.ofertas.ver")}
            <ArrowRight className="h-4 w-4 transition-transform group-hover/ver:translate-x-0.5" aria-hidden="true" />
          </Link>
        </div>

        <div className="mt-7 grid gap-[18px] sm:grid-cols-2 lg:grid-cols-4">
          {productos.map((p) => (
            <ProductCard key={p.id} product={p} whatsapp={whatsapp} />
          ))}
        </div>
      </div>
    </section>
  );
}

function Categorias({
  categorias,
  tx,
}: {
  categorias: Awaited<ReturnType<typeof datosDePortada>>["categorias"];
  tx: Textos;
}) {
  const fotoMoldava = tx.imagen("portada.moldava.imagen");
  const sinMolduras = categorias.filter((c) => c.slug !== "molduras");
  return (
    <section className="bg-sitio-alt py-[48px]">
      <div className="contenedor">
        <div className="flex flex-wrap items-end justify-between gap-6">
          <TituloSeccion>{tx.t("portada.categorias.titulo")}</TituloSeccion>
          <Link
            href={tx.t("portada.categorias.enlace")}
            className="group/ver inline-flex min-h-11 items-center gap-1.5 text-[15px] font-semibold text-acento-texto underline-offset-4 hover:underline"
          >
            {tx.t("portada.categorias.ver")}
            <ArrowRight className="h-4 w-4 transition-transform group-hover/ver:translate-x-0.5" aria-hidden="true" />
          </Link>
        </div>

        {/* Moldava, la línea propia, abre la grilla en grande (notas del
            9/11/2026): ocupa cuatro celdas y con las ocho categorías completa
            tres filas justas. */}
        <div className="mt-7 grid auto-rows-[184px] grid-cols-2 gap-4 lg:grid-cols-4">
          <Link
            href={tx.t("portada.moldava.enlace")}
            className="group relative col-span-2 row-span-2 overflow-hidden rounded-[14px] bg-oscuro-marca"
          >
            {/* La estantería de Moldava, de cerca: la tarjeta más grande de
                la grilla era un degradado liso (revisión del 19/11). Molduras,
                al lado, lleva un zócalo sobre blanco, así no se leen como el
                mismo rubro dos veces (comité final, M18). */}
            <Image
              src={fotoMoldava}
              alt=""
              fill
              placeholder={typeof fotoMoldava === "string" ? "empty" : "blur"}
              className="object-cover transition-transform duration-500 group-hover:scale-105"
              sizes="(max-width: 1024px) 100vw, 50vw"
            />
            <div className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.92)_0%,rgb(28_25_22_/_0.35)_60%,transparent_100%)]" />
            <div className="absolute inset-x-6 bottom-6">
              <span className="rounded-full bg-accion px-3 py-1 text-[12px] font-bold uppercase tracking-[0.08em] text-white">
                {tx.t("portada.moldava.etiqueta")}
              </span>
              <h3 className="mt-3 text-[40px] font-bold leading-none tracking-[-0.03em] text-white">
                {tx.t("portada.moldava.titulo")}
              </h3>
              <p className="mt-2 text-[15px] text-white/75">{tx.t("portada.moldava.texto")}</p>
            </div>
          </Link>
          {/* Molduras no va al lado de Moldava (22/12/2026, Nahuel: «todas
              las molduras son Moldava»). Con un número impar de rubros, el
              último ocupa dos celdas: así la grilla cierra sin hueco. */}
          {sinMolduras.map((cat, i) => (
            <Link
              key={cat.slug}
              href={`/catalogo?cat=${cat.slug}`}
              className={`group relative overflow-hidden rounded-[14px] ${sinMolduras.length % 2 === 1 && i === sinMolduras.length - 1 ? "col-span-2" : ""}`}
            >
              {cat.image ? (
                <Image
                  src={cat.image}
                  alt=""
                  fill
                  className="object-cover transition-transform duration-500 group-hover:scale-105"
                  sizes="(max-width: 1024px) 50vw, 25vw"
                />
              ) : (
                <FondoDeRubro rubro={cat.slug} />
              )}
              {/* Sin foto, la placa del rubro a la vista y el título en su
                  tinta: con el degradado de las fotos encima, la de Cubiertas
                  era un rectángulo gris liso (mes simulado, M2S2-143). La
                  portada de banco se sacó a propósito (00180). */}
              {cat.image && (
                <div className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.88)_0%,rgb(28_25_22_/_0.28)_52%,transparent_100%)]" />
              )}
              <div
                className={`absolute inset-x-4 bottom-3.5 ${cat.image ? "text-white" : "text-[var(--tinta)] dark:text-[var(--tinta-oscura)]"}`}
                style={
                  cat.image
                    ? undefined
                    : ({
                        "--tinta": TONOS[tonoDePlaca(cat.slug)].claro.texto,
                        "--tinta-oscura": TONOS[tonoDePlaca(cat.slug)].oscuro.texto,
                      } as React.CSSProperties)
                }
              >
                <h3 className="text-[18px] font-bold tracking-[-0.02em]">
                  {cat.name}
                </h3>
                <p className={`tabular mt-0.5 text-[12.5px] ${cat.image ? "text-white/70" : "opacity-75"}`}>
                  {cat.productCount === 1
                    ? "1 producto"
                    : `${cat.productCount} productos`}
                </p>
              </div>
            </Link>
          ))}
        </div>
      </div>
    </section>
  );
}

async function Destacados({
  productos,
  tx,
}: {
  productos: Awaited<ReturnType<typeof datosDePortada>>["destacados"];
  tx: Textos;
}) {
  if (productos.length === 0) return null;

  const whatsapp = await numeroWhatsapp();

  return (
    <section className="bg-sitio-fondo py-[48px]">
      <div className="contenedor">
        <div className="flex flex-wrap items-end justify-between gap-6">
          <TituloSeccion>{tx.t("portada.destacados.titulo")}</TituloSeccion>
          <Link
            href={tx.t("portada.destacados.enlace")}
            className="group/ver inline-flex min-h-11 items-center gap-1.5 text-[15px] font-semibold text-acento-texto underline-offset-4 hover:underline"
          >
            {tx.t("portada.destacados.ver")}
            <ArrowRight className="h-4 w-4 transition-transform group-hover/ver:translate-x-0.5" aria-hidden="true" />
          </Link>
        </div>

        <div className="mt-7 grid gap-[18px] sm:grid-cols-2 lg:grid-cols-4">
          {productos.map((p) => (
            <ProductCard key={p.id} product={p} whatsapp={whatsapp} />
          ))}
        </div>
      </div>
    </section>
  );
}

/**
 * Banner del corte a medida.
 *
 * El servicio del aserradero es lo que diferencia a la maderera de una
 * ferretería, y hasta ahora solo aparecía como una tarjeta más entre las
 * herramientas.
 *
 * El panel de la derecha es la seccionadora de la maderera (Drive de la
 * clienta, 28/11/2026): la máquina que corta es lo que se ofrece.
 */
/**
 * Financiación con Banco Provincia (notas de la reunión con la clienta,
 * 8/12/2026): una franja que lleva a WhatsApp con el mensaje armado. Todo se
 * edita en Textos y fotos del sitio, y se puede ocultar.
 */
async function Financiacion({ tx }: { tx: Textos }) {
  const enlace = await enlaceWhatsapp(tx.t("portada.financiacion.mensaje"));
  return (
    <section className="bg-sitio-fondo pt-11">
      <div className="contenedor">
        <div className="flex flex-col gap-5 rounded-2xl bg-[#0b4d8c] px-7 py-8 text-white sm:px-10 md:flex-row md:items-center md:justify-between">
          <div className="max-w-[640px]">
            <span className="inline-flex items-center gap-2 rounded-full bg-white/15 px-3 py-[5px] text-[12.5px] font-semibold uppercase tracking-[0.06em]">
              <Landmark className="h-3.5 w-3.5" aria-hidden />
              {tx.t("portada.financiacion.etiqueta")}
            </span>
            <h2 className="mt-3 text-balance text-[26px] font-bold leading-[1.15] tracking-[-0.02em] sm:text-[30px]">
              {tx.t("portada.financiacion.titulo")}
            </h2>
            <p className="mt-2 text-base leading-relaxed text-white/80">{tx.t("portada.financiacion.bajada.parrafo")}</p>
          </div>
          <a
            href={enlace}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-12 shrink-0 items-center justify-center gap-2 rounded-[10px] bg-white px-6 text-[15.5px] font-semibold text-[#0b4d8c] transition-colors hover:bg-white/90"
          >
            {tx.t("portada.financiacion.boton")}
            <ArrowRight className="h-4 w-4" aria-hidden />
          </a>
        </div>
      </div>
    </section>
  );
}

function BannerCorte({ tx }: { tx: Textos }) {
  const foto = tx.imagen("portada.corte.imagen");
  return (
    <section className="bg-sitio-fondo pt-11">
      <div className="contenedor">
        <div className="relative overflow-hidden rounded-2xl bg-oscuro-marca text-white">
          <div
            className="absolute inset-0 bg-[repeating-linear-gradient(-45deg,rgb(236_125_56_/_0.08)_0_11px,transparent_11px_22px)]"
            aria-hidden="true"
          />
          <div className="relative grid items-stretch md:grid-cols-[1.35fr_1fr]">
            <div className="px-8 pb-10 pt-9 sm:px-10">
              {/* «Servicios» a secas, y el título nombra los dos (la clienta,
                  8/12/2026): antes decía «Servicio del aserradero» y solo el
                  corte. */}
              <span className="inline-flex items-center gap-2 rounded-full bg-brand-orange/20 px-3 py-[5px] text-[12.5px] font-semibold uppercase tracking-[0.06em] text-brand-orange-light">
                <Scissors className="h-3.5 w-3.5" />
                {tx.t("portada.corte.etiqueta")}
              </span>
              {/* Los textos se editan en el panel (Textos y fotos del sitio). */}
              <h2 className="mt-4 text-[34px] font-bold leading-[1.1] tracking-[-0.03em]">
                <ConSaltos texto={tx.t("portada.corte.titulo")} />
              </h2>
              <p className="mt-3 max-w-[420px] text-base leading-relaxed text-white/70">
                {tx.t("portada.corte.bajada.parrafo")}
              </p>
              <div className="mt-6 flex flex-wrap gap-2.5">
                <Link
                  href={tx.t("portada.corte.enlace")}
                  className="flex h-12 items-center rounded-[10px] bg-accion px-[22px] text-[15.5px] font-semibold text-white transition-colors hover:bg-accion-hover"
                >
                  {tx.t("portada.corte.boton")}
                </Link>
              </div>
            </div>
            <div className="relative order-first min-h-[200px] md:order-none md:min-h-[260px]" aria-hidden="true">
              <Image
                src={foto}
                alt=""
                fill
                placeholder={typeof foto === "string" ? "empty" : "blur"}
                className="object-cover"
                sizes="(max-width: 768px) 100vw, 40vw"
              />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

/**
 * Medios de pago y promociones bancarias.
 *
 * La clienta pidió que el inicio los muestre, y trajo la lista real: cada
 * promoción con su banco, sus condiciones y **su vigencia**. Las filas salen de
 * `bank_promotions` y las vencidas no llegan acá: la consulta las filtra, así
 * que nadie reclama en el mostrador un reintegro que terminó el mes pasado.
 *
 * El descuento de contado va aparte y destacado porque no vence: sale de las
 * mismas escalas que cobra el carrito (`paymentDiscounts`), no de un texto
 * escrito acá. Si las escalas de contado no coinciden entre sí, la franja no se
 * muestra antes que prometer un número que la caja después no aplica.
 */
function MediosDePago({
  promos,
  escalasPago,
  tx,
}: {
  promos: PromoVigente[];
  escalasPago: Awaited<ReturnType<typeof escalasDePagoPublicas>>;
  tx: Textos;
}) {
  /*
   * El descuento de contado, con los medios que de verdad lo tienen cargado.
   * Si las escalas difieren entre sí no se anuncia un número único: mejor
   * ninguna franja que una que la caja después no aplica.
   */
  const NOMBRES: Record<string, string> = {
    efectivo: tx.t("portada.pagos.medio.efectivo"),
    transferencia: tx.t("portada.pagos.medio.transferencia"),
    debito: tx.t("portada.pagos.medio.debito"),
  };
  // Las marcas con el nombre y el logo que dejó la clienta; las que apagó no
  // van en la franja, y un banco apagado va con el nombre escrito.
  const marcas = marcasDePago(tx);
  const conDescuento = Object.keys(NOMBRES)
    .map((medio) => ({
      medio,
      pct:
        escalasPago
          .filter((e) => e.medio === medio && e.desdeMonto === 0)
          .sort((a, b) => b.porcentaje - a.porcentaje)[0]?.porcentaje ?? 0,
    }))
    .filter((m) => m.pct > 0);
  const contadoPct =
    conDescuento.length > 0 &&
    conDescuento.every((m) => m.pct === conDescuento[0].pct)
      ? conDescuento[0].pct
      : 0;
  // "efectivo o transferencia", "efectivo, transferencia o débito".
  const nombres = conDescuento.map((m) => NOMBRES[m.medio]);
  const mediosDeContado =
    nombres.length > 1
      ? `${nombres.slice(0, -1).join(", ")} o ${nombres[nombres.length - 1]}`
      : (nombres[0] ?? "");

  /*
   * Ya no se esconde cuando no hay promociones: la franja de logos siempre
   * tiene algo que decir —con qué se puede pagar— y es lo que la clienta pidió
   * ver en la portada.
   */
  return (
    <section className="bg-sitio-fondo pt-11 pb-3">
      <div className="contenedor">
        <div className="flex flex-wrap items-end justify-between gap-6">
          <TituloSeccion>{tx.t("portada.pagos.titulo")}</TituloSeccion>
        </div>

        {contadoPct > 0 && (
          <div className="mt-7 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-2xl bg-oscuro-marca px-7 py-5 text-white">
            <span className="tabular text-[30px] font-extrabold tracking-[-0.02em] text-brand-orange-light">
              &minus;{contadoPct}%
            </span>
            <div>
              <p className="text-[17px] font-semibold leading-snug">
                {tx.t("portada.pagos.contado")}
              </p>
              <p className="text-[14px] text-white/70">
                {mediosDeContado.charAt(0).toUpperCase() +
                  mediosDeContado.slice(1)}
                .
              </p>
            </div>
          </div>
        )}

        <MarcasQueAceptamos marcas={marcas} titulo={tx.t("portada.pagos.marcas")} />

        {promos.length > 0 && (
          // Compactas y de a dos en el celular: apiladas, seis promos ocupaban
          // 1.500 px; en una fila deslizable, había que correrlas de costado.
          <div className="mt-[18px] grid grid-cols-2 gap-3 sm:gap-[18px] lg:grid-cols-4">
            {promos.map((p) => {
              // Sin imagen cargada, el logo fijo de la marca si es una de
              // las conocidas; si tampoco, el nombre escrito.
              const deSiempre = p.imagenUrl ? null : marcaDelMedio(p.medio);
              const marca = deSiempre ? marcas.find((m) => m.clave === deSiempre.clave) : undefined;
              return (
              <article
                key={p.id}
                className="flex min-w-0 flex-col rounded-2xl superficie px-4 py-4 sm:px-5 sm:py-[18px]"
              >
                {/* El logo del banco, si lo cargaron. Se reconoce antes que
                    el nombre escrito, que es para lo que la clienta lo pidió.
                    Va a altura fija y `object-contain` porque los logos vienen
                    de cualquier proporción. */}
                {p.imagenUrl ? (
                  <Image
                    src={p.imagenUrl}
                    alt={p.medio}
                    width={160}
                    height={40}
                    className="mb-2 h-10 w-auto max-w-[160px] object-contain object-left"
                  />
                ) : marca ? (
                  // Sobre su ficha blanca, como en la franja: en el tema
                  // oscuro el texto de Mercado Pago o del Hipotecario se
                  // perdía contra la tarjeta.
                  <span className="mb-1.5 inline-flex h-10 w-fit items-center rounded-lg bg-white px-3 ring-1 ring-linea">
                    <LogoDeMarca marca={marca} alto={marca.proporcion < 1.8 ? 26 : 24} />
                  </span>
                ) : (
                  <span className="text-xs font-bold uppercase tracking-[0.08em] text-acento-texto">
                    {p.medio}
                  </span>
                )}
                <h3 className="mt-1.5 text-[17px] font-bold leading-snug tracking-[-0.01em]">
                  {p.titulo}
                </h3>
                {/* Se cortaba a dos renglones justo en la condición («…con
                    tope de reintegro de»), que es lo que hay que leer
                    (hallazgo 47). Va entera si entra; si no, tres renglones
                    y «Ver más», medido de verdad en `LetraChica`. */}
                {p.detalle && (
                  <LetraChica texto={p.detalle} verMas={tx.t("portada.pagos.ver-mas")} verMenos={tx.t("portada.pagos.ver-menos")} />
                )}
                <p className="mt-auto pt-3 text-[12.5px] font-medium text-texto-2">
                  {p.dias}
                  {p.dias && p.vigenciaHasta && " · "}
                  {p.vigenciaHasta && `Hasta el ${p.vigenciaHasta}`}
                </p>
              </article>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}

/**
 * Las tarjetas y billeteras con las que se paga, con sus logos.
 *
 * De la clienta (30/9/2026): «agregar logos de entidades bancarias en la
 * home». Van sobre fichas blancas también en el tema oscuro: los logos están
 * pensados para fondo claro —el de Cabal es negro, el texto de Mercado Pago
 * azul oscuro— y sobre el marrón del sitio se perdían. A la misma altura
 * visual cada uno, que es lo que hace que una fila de marcas se vea ordenada
 * y no un collage.
 */
function MarcasQueAceptamos({ marcas, titulo }: { marcas: MarcaDePago[]; titulo: string }) {
  const aceptadas = marcas.filter((m) => m.tipo !== "banco");
  if (aceptadas.length === 0) return null;
  return (
    <div className="mt-7">
      <p className="text-xs font-bold uppercase tracking-[0.08em] text-texto-2">
        {titulo}
      </p>
      <ul className="mt-3 grid grid-cols-4 gap-2 sm:flex sm:flex-wrap sm:gap-2.5">
        {aceptadas.map((m) => (
          <li
            key={m.clave}
            className="flex h-12 items-center justify-center rounded-xl border border-linea bg-white px-2 sm:h-14 sm:min-w-[104px] sm:px-4"
          >
            {/* Los cuadrados (Amex, Cabal, Mastercard) más altos que los
                apaisados: a la misma altura parecían más chicos. */}
            <LogoDeMarca marca={m} alto={m.proporcion < 1.8 ? 36 : 22} />
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * Las marcas de pago como las dejó la clienta en el panel: su nombre, su logo
 * y solo las que tiene prendidas. La constante de siempre no se toca: la usa
 * también la caja del mostrador.
 */
function marcasDePago(tx: Textos): MarcaDePago[] {
  return MARCAS_DE_PAGO.filter((m) => tx.muestra(`portada.pagos.marca.${m.clave}.mostrar`)).map((m) => ({
    ...m,
    nombre: tx.t(`portada.pagos.marca.${m.clave}.nombre`),
    logo: rutaDe(tx.imagen(`portada.pagos.marca.${m.clave}.imagen`)),
  }));
}

/** Un logo fijo a la altura pedida, con el ancho que da su proporción. */
function LogoDeMarca({
  marca,
  alto,
  className = "",
}: {
  marca: MarcaDePago;
  alto: number;
  className?: string;
}) {
  const ancho = Math.round(alto * marca.proporcion);
  return (
    <Image
      src={marca.logo}
      alt={marca.nombre}
      width={ancho}
      height={alto}
      style={{ height: alto, width: "auto" }}
      className={`max-w-full object-contain ${className}`}
    />
  );
}

/**
 * Portal de profesionales. Al lado iba «Dos sucursales en la ciudad», que la
 * portada ya muestra abajo con sus fotos: el local aparecía tres veces.
 *
 * **Acá había una escala de descuentos por cantidad —3 %, 5 %, 8 % desde 10,
 * 25 y 50 unidades— y la maderera no trabaja así.** Lo que tiene una cuenta
 * profesional es su propia lista de precios y cuenta corriente, que es lo que
 * dice ahora. Anunciar un descuento que después no aparece en el presupuesto
 * es peor que no anunciar nada: quien lo leyó viene a reclamarlo.
 *
 * Si algún día existe de verdad, se anuncia con los números de la base y no
 * con ejemplos escritos acá.
 */
function BannerProfesionales({ tiendaActiva, tx }: { tiendaActiva: boolean; tx: Textos }) {
  // La misma regla que `bannerDelProfesional`: sin tienda no se prometen
  // precios de gremio. Cada estado tiene sus textos en el panel.
  const titulo = tx.t(tiendaActiva ? "portada.profesionales.titulo" : "portada.profesionales.titulo_sin_tienda");
  const bajada = tx.t(tiendaActiva ? "portada.profesionales.bajada" : "portada.profesionales.bajada_sin_tienda");
  const foto = tx.imagen("portada.profesionales.imagen");
  return (
    <section className="bg-sitio-fondo py-[48px]">
      <div className="contenedor">
        <div>
          <article className="superficie grid overflow-hidden rounded-2xl md:grid-cols-2">
            {/* La foto arriba: fenólico con film apilado, con los cantos a la
                vista, que es lo que compra el gremio.
                `priority` no: está abajo del hero y cargarla antes le saca
                ancho de banda a lo primero que se ve. */}
            <div className="relative h-[220px] md:h-auto md:min-h-[320px]">
              <Image
                src={foto}
                alt=""
                fill
                placeholder={typeof foto === "string" ? "empty" : "blur"}
                className="object-cover"
                sizes="(max-width: 1024px) 100vw, 50vw"
              />
            </div>

            <div className="flex flex-col justify-center px-8 py-8 sm:px-[34px]">
              <span className="inline-block w-fit rounded-full bg-naranja-claro px-[11px] py-[5px] text-xs font-bold uppercase tracking-[0.08em] text-acento-sobre-claro">
                {tx.t("portada.profesionales.etiqueta")}
              </span>
              <h3 className="mt-3.5 text-[26px] font-bold tracking-[-0.025em]">
                {titulo}
              </h3>
              <p className="mt-2 text-[15.5px] leading-relaxed text-texto-2">
                {bajada}
              </p>

              <BotonProfesional
                texto={tx.t("portada.profesionales.boton")}
                textoProfesional={tx.t("portada.profesionales.boton_profesional")}
              />
            </div>
          </article>


        </div>
      </div>
    </section>
  );
}

/**
 * Cómo se compra, en tres pasos. Con la tienda apagada no hay carrito, y quien
 * no conoce el negocio no sabía qué hacer después de mirar el catálogo: la
 * sección de herramientas tenía una sola tarjeta, el corte, que repetía el
 * banner de arriba.
 */
function ComoComprar({ tienda, tx }: { tienda: Tienda; tx: Textos }) {
  const pasos = [
    { icono: Search, titulo: tx.t("portada.como.paso1.titulo"), texto: tx.t("portada.como.paso1.texto") },
    tienda.activa
      ? { icono: ClipboardList, titulo: tx.t("portada.como.paso2.titulo"), texto: tx.t("portada.como.paso2.texto") }
      : {
          icono: MessageCircle,
          titulo: tx.t("portada.como.paso2_sin_tienda.titulo"),
          texto: tx.t("portada.como.paso2_sin_tienda.texto"),
        },
    { icono: Truck, titulo: tx.t("portada.como.paso3.titulo"), texto: tx.t("portada.como.paso3.texto") },
  ];
  return (
    <section className="bg-sitio-alt py-[48px]">
      <div className="contenedor">
        <TituloSeccion>{tx.t("portada.como.titulo")}</TituloSeccion>
        <ol className="mt-7 grid gap-[18px] sm:grid-cols-3">
          {pasos.map((p, i) => (
            <li key={i} className="superficie flex items-center gap-4 rounded-2xl px-6 py-5">
              <span className="relative flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-naranja-claro text-acento-texto">
                <p.icono className="h-6 w-6" />
                <span className="tabular absolute -left-2 -top-2 flex h-6 w-6 items-center justify-center rounded-full bg-accion text-[13px] font-bold text-white">
                  {i + 1}
                </span>
              </span>
              <span>
                <span className="block text-lg font-bold tracking-[-0.01em]">{p.titulo}</span>
                <span className="block text-[15px] text-texto-2">{p.texto}</span>
              </span>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}

// Los años y las sucursales van en el texto, sin contadores: antes estaban
// en el hero (que el 8/12/2026 pasó a ser un carrusel de banners) y acá se
// repetían, con un párrafo genérico de «sinónimo de calidad».
function Historia({ anios, tx }: { anios: number; tx: Textos }) {
  const foto = tx.imagen("portada.historia.imagen");
  return (
    <section className="bg-sitio-fondo py-[48px]">
      <div className="contenedor">
        <div className="grid items-center gap-14 lg:grid-cols-2">
          <div>
            <TituloSeccion className="mb-6">
              <ConAnios texto={tx.t("portada.historia.titulo")} anios={anios} />
            </TituloSeccion>
            <p className="mb-8 text-lg leading-relaxed text-texto-2">
              {tx.t("portada.historia.texto.parrafo")}
            </p>

            <Button
              render={<Link href={tx.t("portada.historia.enlace")} />}
              variant="outline"
              className="h-11 rounded-full px-5 text-[15px]"
            >
              {tx.t("portada.historia.boton")}
              <ArrowRight className="ml-2 h-4 w-4" />
            </Button>
          </div>

          <div className="relative">
            <div className="relative h-[360px] overflow-hidden rounded-3xl lg:h-[480px]">
              <Image
                src={foto}
                alt={tx.t("portada.historia.imagen_alt")}
                fill
                placeholder={typeof foto === "string" ? "empty" : "blur"}
                className="object-cover"
                sizes="(max-width: 1024px) 100vw, 50vw"
              />
            </div>
            <div className="superficie absolute -bottom-6 -left-2 max-w-[240px] rounded-2xl p-6 sm:-left-6">
              <p className="mb-1 text-lg font-bold">{tx.t("portada.historia.moldava.titulo")}</p>
              {/* El alcance es el que dio la clienta y vive en
                  `lib/empresa.ts`. */}
              <p className="text-sm text-muted-foreground">
                {tx.con("portada.historia.moldava.texto", { alcance: ALCANCE_MOLDAVA })}
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

/**
 * El título de la historia con los años resaltados: «{anios} años» (o
 * {anios} solo, si la clienta sacó la palabra) va en naranja, como siempre.
 */
function ConAnios({ texto, anios }: { texto: string; anios: number }) {
  return (
    <>
      {texto.split(/(\{anios\}(?: años)?)/).map((parte, i) =>
        i % 2 === 1 ? (
          <span key={i} className="text-acento-texto">
            {parte.replace("{anios}", String(anios))}
          </span>
        ) : (
          parte
        ),
      )}
    </>
  );
}

function Sucursales({
  sucursales,
  tx,
}: {
  sucursales: Awaited<ReturnType<typeof listarSucursalesPublicas>>;
  tx: Textos;
}) {
  return (
    <section className="bg-sitio-fondo py-[48px]">
      <div className="contenedor">
        <TituloSeccion>{tx.t("portada.sucursales.titulo")}</TituloSeccion>

        <div className="mt-7 grid gap-[18px] md:grid-cols-2">
          {sucursales.map((s) => (
            <Card
              key={s.id}
              className="superficie overflow-hidden rounded-2xl border-0 py-0"
            >
              {s.imagenUrl && (
                <div className="relative h-48 sm:h-56">
                  <Image
                    src={s.imagenUrl}
                    alt={`La sucursal ${s.nombre}`}
                    fill
                    className="object-cover"
                    sizes="(max-width: 768px) 100vw, 50vw"
                  />
                </div>
              )}
              <CardContent className="p-7">
                <h3 className="mb-3 text-xl font-bold">{s.nombre}</h3>
                <ul className="space-y-2.5 text-sm">
                  <li className="flex items-start gap-2.5">
                    <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" />
                    <span>{s.direccion}</span>
                  </li>
                  {s.horario && (
                    <li className="flex items-start gap-2.5">
                      <Clock className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" />
                      <span className="text-muted-foreground">{horarioParaLeer(s.horario)}</span>
                    </li>
                  )}
                </ul>

                <div className="mt-5 flex flex-wrap gap-2.5">
                  <Button
                    render={
                      <a
                        href={s.mapUrl ?? `https://maps.google.com/?q=${encodeURIComponent(s.direccion)}`}
                        target="_blank"
                        rel="noopener noreferrer"
                      />
                    }
                    variant="outline"
                    className="h-11 rounded-[10px] px-4 text-[15px]"
                  >
                    <MapPin className="mr-1.5 h-4 w-4" />
                    {tx.t("portada.sucursales.como_llegar")}
                  </Button>
                  {/* El número sale de la sucursal de la tarjeta: estaba fijo
                      en el de Casa Central, así que "Llamar" en la ficha del
                      Aserradero discaba al otro local. */}
                  {s.telefono && (
                    <Button
                      render={
                        <a href={`tel:${s.telefono.replace(/[^\d+]/g, "")}`} />
                      }
                      variant="outline"
                      className="h-11 rounded-[10px] px-4 text-[15px]"
                    >
                      <Phone className="mr-1.5 h-4 w-4" />
                      {tx.t("portada.sucursales.llamar")}
                    </Button>
                  )}
                  {s.whatsapp && (
                    <BotonWhatsapp enlace={`https://wa.me/${s.whatsapp.replace(/\D/g, "")}`} className="px-4">
                      {tx.t("portada.sucursales.whatsapp")}
                    </BotonWhatsapp>
                  )}
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </section>
  );
}

async function CierreCta({ tx }: { tx: Textos }) {
  const whatsapp = await enlaceWhatsapp();
  return (
    <section className="relative overflow-hidden bg-oscuro-marca py-[52px] text-white">
      <div
        className="absolute inset-0 opacity-[0.06]"
        style={{
          backgroundImage:
            "repeating-linear-gradient(-45deg, #fff 0 1px, transparent 1px 16px)",
        }}
        aria-hidden="true"
      />
      <div className="contenedor relative flex flex-wrap items-center justify-between gap-8">
        <div>
          <h2 className="text-4xl font-bold tracking-[-0.03em]">
            {tx.t("portada.cierre.titulo")}
          </h2>
          <p className="mt-2.5 text-[17px] text-white/70">
            {tx.t("portada.cierre.bajada")}
          </p>
        </div>
        <div className="flex flex-wrap gap-3">
          <Button
            render={<Link href={tx.t("portada.cierre.enlace")} />}
            size="lg"
            className="h-14 rounded-full bg-accion px-8 text-base font-semibold text-white hover:bg-brand-orange-dark"
          >
            {tx.t("portada.cierre.boton")}
            <ArrowRight className="ml-2 h-5 w-5" />
          </Button>
          {/* "Hacer más promoción de hacer una cuenta": en toda la portada no
              había un solo enlace a registrarse, y en la barra de arriba
              aparece recién desde pantallas anchas. */}
          {/* Se muestra solo a quien no entró, y eso lo decide el navegador:
              preguntarlo en el servidor obligaba a rearmar la portada entera en
              cada visita para esconder un botón. */}
          <BotonCrearCuenta texto={tx.t("portada.cierre.cuenta")} />
          <Button
            render={
              <a href={whatsapp} target="_blank" rel="noopener noreferrer" />
            }
            size="lg"
            className="h-14 rounded-full border-2 border-white/30 bg-white/10 px-8 text-base !text-white backdrop-blur-sm hover:bg-white/20"
          >
            <MessageCircle className="mr-2 h-5 w-5" />
            {tx.t("portada.cierre.whatsapp")}
          </Button>
        </div>
      </div>
    </section>
  );
}
