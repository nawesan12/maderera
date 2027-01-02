"use client";

import { Suspense, useRef, useState, useSyncExternalStore, type ComponentProps } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import Image, { type StaticImageData } from "next/image";
import { FondoDeRubro } from "@/components/catalogo/fondo-de-rubro";
import { ThemeToggle } from "@/components/theme-toggle";
import {
  Menu,
  Phone,
  Clock,
  ChevronDown,
  ShoppingCart,
  Home,
  Layers,
  Grid3X3,
  Minus,
  Wrench,
  Footprints,
  Building,
  ArrowRight,
  UserRound,
  LayoutDashboard,
  Scissors,
  Warehouse,
  MessageCircle,
} from "lucide-react";
import { Sheet, SheetContent, SheetTrigger } from "@/components/ui/sheet";
import { PersonajeAsistente } from "@/components/asistente/personaje";
import { ETIQUETA_ASISTENTE, abrirAsistente } from "@/lib/asistente/abrir";
import { useCarrito } from "@/lib/carrito-context";
import { useTienda } from "@/lib/tienda-context";
import { useEstado } from "@/lib/estado-context";
import { primerNombre, telefonoParaMarcar, horarioParaLeer } from "@/lib/formato";
import { Marca } from "@/components/marca";
import { BuscadorDelSitio } from "@/components/sitio/buscador-del-sitio";

/*
 * Los nombres y los íconos de los rubros. La descripción de cada uno y la
 * foto de Moldava se editan desde el panel (`lib/sitio/editables/general.ts`,
 * «Menú y barra de arriba») y llegan resueltas en `textos`.
 */
const productLinks: {
  name: string;
  slug: string;
  icon: typeof Home;
  /** Para lo que no es una categoría del catálogo: Moldava. */
  href?: string;
  /** De qué rubro toma el tono de la placa, cuando no es una categoría. */
  tonoDe?: string;
  propia?: boolean;
}[] = [
  { name: "Techos", slug: "techos", icon: Home },
  { name: "Placas", slug: "placas", icon: Layers },
  { name: "Pisos", slug: "pisos", icon: Grid3X3 },
  {
    // «Molduras» salió del menú (22/12/2026, Nahuel: «todas las molduras son
    // Moldava»): eran el mismo rubro dos veces. Moldava lleva a su página, y
    // de ahí a cada línea del catálogo.
    // La línea propia, como un rubro más (notas del 9/11/2026). No es una
    // categoría de la base sino una marca: lleva a su página. Con su propia
    // foto, sacada del catálogo Moldava (17/12/2026), y no la de las
    // molduras, que repetida al lado parecía el mismo rubro dos veces
    // (comité final, M18).
    name: "Moldava",
    slug: "moldava",
    href: "/moldava",
    tonoDe: "molduras",
    icon: Minus,
    propia: true,
  },
  { name: "Ferretería", slug: "ferreteria", icon: Wrench },
  { name: "Pisos deck", slug: "decks-y-escaleras", icon: Footprints },
  { name: "Construcción en Seco", slug: "construccion-en-seco", icon: Building },
];

/**
 * Lo que la maderera hace, que no es un rubro del catálogo.
 *
 * El desplegable listaba ocho rubros y nada más: ocho filas del mismo peso,
 * sin nada que ayudara a decidir. Quien entra al menú de una maderera muchas
 * veces no viene a buscar "placas" sino a resolver algo —cortar, calcular
 * cuánto lleva, ver si hay stock— y eso no estaba en ningún lado del menú.
 */
const herramientas = [
  { id: "corte", icon: Scissors },
  { id: "stock", icon: Warehouse },
];

/**
 * La navegación, en dos listas explícitas.
 *
 * Antes era una sola lista recortada con `slice(1, 5)` y `slice(5)`, lo que
 * ataba el menú al orden del arreglo: mover un elemento cambiaba en silencio
 * qué quedaba a la vista y qué se escondía en "Más". Ahora cada grupo se
 * declara.
 *
 * Stock salió del chrome por pedido del cliente; las calculadoras salieron
 * del sitio el 9/11/2026.
 */
const enlacesDirectos = [
  // El corte a medida es la herramienta del sitio desde que salieron las
  // calculadoras (9/11/2026): va primero y a la vista.
  "cortes",
  // Moldava salió de "Más" a la barra: es la marca propia, y la clienta pidió
  // darle mucha más presencia. Escondida detrás de un desplegable no la
  // encontraba nadie.
  "moldava",
  // Profesionales también sube a la barra (tercera tanda): estaba solo en la
  // barra superior, que en el teléfono ni existe, y la clienta pidió que la
  // cuenta profesional se encuentre sin buscarla.
  "profesionales",
];

/*
 * Sucursales va en la barra de arriba, con el teléfono y el horario: es dónde
 * encontrarnos, lo mismo que esa barra. En la de abajo no entraba: medida
 * (revisión del comité), a 1024, 1280 y desde 1536 px la barra se pasaba del
 * ancho y «Ingresar» quedaba cortado. En el teléfono sigue en el cajón.
 */

/*
 * "Catálogo" no está en esta lista y no es un olvido.
 *
 * Estaba, y llevaba al mismo `/catalogo` que "Productos", que está justo al
 * lado: dos botones pegados con el mismo destino. El que quedó es "Productos",
 * que además abre las ocho categorías y tiene adentro "Ver catálogo completo".
 */

const enlacesMas = ["nosotros", "documentacion", "eventos"];

/**
 * Quién está navegando.
 *
 * Lo resuelve el servidor en el mismo pedido (`estadoDelVisitante`) y llega
 * por streaming: la barra sale armada con la página y solo el saludo y el
 * contador esperan, cada uno detrás de su `<Suspense>`. Antes lo completaba el
 * navegador después de cargar, y quien tenía la sesión abierta leía
 * «Ingresar» un instante antes de leer su nombre.
 *
 * Mientras no se sabe, el lugar queda reservado y en blanco: ni «Ingresar» ni
 * un nombre. Decir «Ingresar» a quien ya entró era el parpadeo que esto viene
 * a sacar.
 */
export interface SesionNavbar {
  nombre: string;
  esStaff: boolean;
}

/**
 * El teléfono y el horario bajan por prop desde el layout, que los lee de Casa
 * Central. Estuvieron escritos a mano acá y por eso corregir el teléfono en el
 * panel lo dejaba viejo en la barra superior de todas las páginas: el dato de
 * contacto tiene una sola fuente, que es la ficha de la sucursal.
 */
interface PropsDeLaBarra {
  telefono?: string | null;
  horario?: string | null;
  /** El enlace armado, que sale del número cargado en el panel. */
  whatsapp?: string | null;
  /** Lo que el catálogo sabe de cada rubro, por slug: cuántos productos tiene
   *  y con qué foto se muestra. Las dos cosas se editan desde el panel. */
  rubros?: Record<string, { cantidad: number; imagen: string | null }>;
  /** Si «Documentación» va en el menú: la regla «ficha_tecnica» (/admin/reglas). */
  documentacion?: boolean;
  /**
   * Los textos y enlaces del menú, resueltos en el layout: los edita la
   * clienta desde el panel («Menú y barra de arriba»). Por clave.
   */
  textos: Record<string, string>;
  /** La foto de Moldava en el desplegable, también editable. */
  imagenMoldava?: string | StaticImageData;
  /** El nombre del asistente (Textos y fotos del sitio › Asistente). */
  nombreDelAsistente?: string;
}

/** Un enlace del menú, ya con su texto y su dirección. */
interface EnlaceDelMenu {
  id: string;
  name: string;
  href: string;
}

export function Navbar({
  telefono,
  horario,
  whatsapp,
  rubros = {},
  documentacion = false,
  textos,
  imagenMoldava,
  nombreDelAsistente = ETIQUETA_ASISTENTE,
}: PropsDeLaBarra) {
  const t = (clave: string) => textos[clave] ?? "";

  const [productsOpen, setProductsOpen] = useState(false);
  const [masOpen, setMasOpen] = useState(false);
  /*
   * Los desplegables se cierran con un instante de demora (8/12/2026, «que
   * sea fácil clickear lo de adentro»): al bajar el mouse hacia las opciones,
   * un desvío de un par de píxeles fuera del menú lo cerraba. Si el mouse
   * vuelve antes, no se cierra.
   */
  const cierre = useRef<{ productos?: ReturnType<typeof setTimeout>; mas?: ReturnType<typeof setTimeout> }>({});
  const abrirMenu = (cual: "productos" | "mas") => {
    clearTimeout(cierre.current[cual]);
    (cual === "productos" ? setProductsOpen : setMasOpen)(true);
  };
  const cerrarMenu = (cual: "productos" | "mas") => {
    clearTimeout(cierre.current[cual]);
    cierre.current[cual] = setTimeout(() => (cual === "productos" ? setProductsOpen : setMasOpen)(false), 220);
  };
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  // Con la tienda apagada no hay carrito: «Pedir presupuesto» abre WhatsApp
  // con el pedido ya empezado, y el stock no se ofrece hasta que se cargue.
  const tienda = useTienda();
  const presupuesto = tienda.activa
    ? "/carrito"
    : whatsapp
      ? `${whatsapp}?text=${encodeURIComponent(t("menu.presupuesto.mensaje"))}`
      : "/contacto";
  const externo = presupuesto.startsWith("http");
  // Se filtran por lo que son y no por la dirección, que ahora es editable.
  const lasHerramientas = herramientas
    .filter((h) => h.id !== "stock" || tienda.stockVisible)
    .map((h) => ({
      ...h,
      name: t(`menu.herramienta.${h.id}`),
      desc: t(`menu.herramienta.${h.id}.descripcion`),
      href: t(`menu.herramienta.${h.id}.enlace`),
    }));
  const directos: EnlaceDelMenu[] = enlacesDirectos.map((id) => ({
    id,
    name: t(`menu.barra.${id}`),
    href: t(`menu.barra.${id}.enlace`),
  }));
  const enlaceSucursales: EnlaceDelMenu = {
    id: "sucursales",
    name: t("menu.arriba.sucursales"),
    href: t("menu.arriba.sucursales.enlace"),
  };
  const losDeMas: EnlaceDelMenu[] = enlacesMas
    .filter((id) => id !== "documentacion" || documentacion)
    .map((id) => ({ id, name: t(`menu.mas.${id}`), href: t(`menu.mas.${id}.enlace`) }));
  const textosDeSesion: TextosDeSesion = {
    ingresar: t("menu.ingresar"),
    miCuenta: t("menu.mi-cuenta"),
    crearCuenta: t("menu.crear-cuenta"),
    ingresarTelefono: t("menu.telefono.ingresar"),
    crearCuentaTelefono: t("menu.telefono.crear-cuenta"),
  };

  return (
    <>
      {/* Barra superior. Siempre oscura, en los dos temas. */}
      <div className="hidden bg-oscuro-marca text-[13.5px] text-white/80 sm:block">
        <div className="contenedor flex h-[38px] items-center gap-5">
          {telefono && (
            <a
              href={`tel:${telefonoParaMarcar(telefono)}`}
              className="flex min-h-6 items-center gap-[7px] transition-colors hover:text-white"
            >
              <Phone className="h-[13px] w-[13px] text-brand-orange" />
              <span className="tabular">{telefono}</span>
            </a>
          )}
          {horario && (
            <span className="hidden items-center gap-[7px] md:flex">
              <Clock className="h-[13px] w-[13px] text-brand-orange" />
              {horarioParaLeer(horario)}
            </span>
          )}
          {/*
            Arriba va cómo comunicarse, y nada más.
            Tenía además "Portal Profesionales" y la sesión, que están los dos
            en la barra de abajo apuntando al mismo lugar: el mismo destino dos
            veces en la misma pantalla no es dar más opciones, es hacer dudar
            cuál de las dos es.
          */}
          <div className="ml-auto flex items-center gap-3.5">
            <Link
              href={enlaceSucursales.href}
              className="inline-flex min-h-6 items-center uppercase tracking-[0.07em] transition-colors hover:text-white"
            >
              {enlaceSucursales.name}
            </Link>
            <span aria-hidden="true" className="text-white/40">|</span>
            <Link
              href={t("menu.arriba.contacto.enlace")}
              className="inline-flex min-h-6 items-center uppercase tracking-[0.07em] transition-colors hover:text-white"
            >
              {t("menu.arriba.contacto")}
            </Link>
            {whatsapp && (
              <>
                <span aria-hidden="true" className="text-white/40">|</span>
                <a
                  href={whatsapp}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex min-h-6 items-center gap-[7px] font-medium uppercase tracking-[0.07em] text-white/80 transition-colors hover:text-white"
                >
                  <MessageCircle className="h-[13px] w-[13px] text-brand-orange" aria-hidden="true" />
                  {t("menu.arriba.whatsapp")}
                </a>
              </>
            )}
          </div>
        </div>
      </div>

      {/* Barra principal */}
      <nav className="sticky top-0 z-50 border-b border-linea-suave bg-[var(--chrome-fondo)] backdrop-blur-[12px]">
        <div className="contenedor flex h-[72px] items-center gap-5 lg:gap-3 xl:gap-6">
          {/* El logo, más grande y con el nombre siempre a la vista: la
              clienta pidió que tenga más presencia y que nunca se pierda. */}
          <Link href="/" aria-label="Maderera Juan B. Justo, inicio" className="shrink-0">
            <Marca />
          </Link>

          <div className="hidden items-center gap-0.5 lg:flex">
            {/* Panel de productos */}
            {/*
              El desplegable abría solo al pasar el mouse por encima. Con el
              teclado no había forma de ver las ocho categorías: se tabulaba
              sobre "Productos" y no pasaba nada. Ahora también abre al recibir
              el foco, se cierra con Escape y se cierra al salir del grupo, que
              es lo que un menú tiene que hacer para ser navegable sin mouse.
            */}
            <div
              className="relative"
              onMouseEnter={() => abrirMenu("productos")}
              onMouseLeave={() => cerrarMenu("productos")}
              onFocus={() => setProductsOpen(true)}
              onBlur={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget as Node)) {
                  setProductsOpen(false);
                }
              }}
              onKeyDown={(e) => {
                if (e.key === "Escape" && productsOpen) {
                  e.stopPropagation();
                  setProductsOpen(false);
                }
              }}
            >
              {/* Es un enlace y no un botón: antes solo abría el desplegable
                  al pasar por encima, así que en un teléfono —donde no hay
                  hover— "Productos" no llevaba a ninguna parte. La clienta
                  pidió darle más presencia al catálogo; empezar por hacerlo
                  clicable es lo mínimo. */}
              <EnlaceDeSeccion
                href="/catalogo"
                clase={(activa) =>
                  `relative flex h-10 items-center gap-1.5 rounded-[9px] px-[9px] text-[13.5px] font-bold uppercase tracking-[0.04em] transition-colors ${
                    productsOpen || activa
                      ? "bg-sitio-alt text-acento-texto"
                      : "text-foreground"
                  } ${
                    activa
                      ? "after:absolute after:inset-x-[9px] after:-bottom-[1px] after:h-[2px] after:rounded-full after:bg-accion"
                      : ""
                  }`
                }
                aria-expanded={productsOpen}
              >
                {t("menu.productos")}
                <ChevronDown
                  className={`h-[15px] w-[15px] text-texto-3 transition-transform duration-200 ${
                    productsOpen ? "rotate-180" : ""
                  }`}
                />
              </EnlaceDeSeccion>
              {/* El desplegable entra con una animación de CSS. La salida no se
                  anima: dura 180 ms, se dispara al sacar el mouse y nadie la
                  mira, y mantenerla era el único motivo para tener montada una
                  librería de animación en todas las páginas del sitio. */}
              {/* El desplegable cuelga de un puente invisible (`pt-2`): el
                  hueco entre el botón y el menú era de nadie, y pasar el mouse
                  por ahí lo cerraba. */}
              {productsOpen && (
                <div className="absolute left-0 top-full z-[60] pt-2">
                <div className="flex w-[760px] max-w-[calc(100vw-2rem)] animate-in overflow-hidden rounded-2xl border border-linea-suave bg-popover shadow-[0_24px_50px_-20px_rgb(60_50_40_/_0.4)] duration-200 fade-in slide-in-from-top-2 motion-reduce:animate-none">
                  {/* Lo que se vende */}
                  <div className="min-w-0 flex-1 p-3">
                    <div className="flex items-center justify-between px-3 pb-2 pt-1">
                      <p className="text-[12px] font-bold uppercase tracking-[0.14em] text-texto-3">{t("menu.productos.rubros")}</p>
                      <Link
                        href="/catalogo"
                        className="group/todo inline-flex items-center gap-1 text-[12.5px] font-semibold text-acento-texto hover:underline"
                      >
                        {t("menu.productos.ver-todo")}
                        <ArrowRight className="h-3.5 w-3.5 transition-transform duration-200 group-hover/todo:translate-x-0.5" />
                      </Link>
                    </div>
                    <div className="entra-en-orden grid grid-cols-3 gap-2">
                      {productLinks.map((link, i) => {
                        const rubro = rubros[link.slug];
                        const imagen = rubro?.imagen ?? (link.slug === "moldava" ? imagenMoldava : undefined);
                        return (
                          <Link
                            key={link.slug}
                            href={link.href ?? `/catalogo?cat=${link.slug}`}
                            style={{ "--i": i } as React.CSSProperties}
                            className="group/item relative flex aspect-[4/3] flex-col justify-end overflow-hidden rounded-xl bg-oscuro-marca text-white"
                          >
                            {imagen ? (
                              <Image
                                src={imagen}
                                alt=""
                                fill
                                sizes="160px"
                                className="object-cover transition-transform duration-300 group-hover/item:scale-[1.07]"
                              />
                            ) : (
                              <FondoDeRubro rubro={link.tonoDe ?? link.slug} />
                            )}
                            {/* El velo: sin él, un nombre blanco sobre una foto
                                clara no se lee. Se oscurece al pasar, que es lo
                                que hace legible la descripción. */}
                            <span
                              className="absolute inset-0 bg-gradient-to-t from-oscuro-marca/95 via-oscuro-marca/30 to-transparent transition-colors duration-300 group-hover/item:from-oscuro-marca group-hover/item:via-oscuro-marca/70"
                              aria-hidden="true"
                            />

                            <span className="relative p-2.5">
                              <span className="flex flex-wrap items-center gap-x-1.5">
                                <span className="text-balance text-[12px] font-extrabold uppercase leading-tight tracking-[0.04em]">
                                  {link.name}
                                </span>
                                {/* La línea propia, dicha una sola vez y donde
                                    corresponde. */}
                                {link.propia && (
                                  <span className="rounded-full bg-naranja-claro px-1.5 py-px text-[9.5px] font-bold uppercase tracking-[0.06em] text-acento-sobre-claro">
                                    {t("menu.productos.propia")}
                                  </span>
                                )}
                              </span>

                              {/* El número sale de la base y no está escrito a
                                  mano: dice qué rubro tiene fondo de verdad. */}
                              {rubro?.cantidad ? (
                                <span className="tabular block text-[12px] text-white/85">
                                  {rubro.cantidad}{" "}
                                  {rubro.cantidad === 1 ? "producto" : "productos"}
                                </span>
                              ) : null}

                              {/*
                                La descripción aparece al pasar por encima y no
                                empuja nada: la fila va de alto cero a alto
                                automático, que es lo que permite animar una
                                altura que no se conoce de antemano.
                              */}
                              <span className="grid grid-rows-[0fr] transition-[grid-template-rows] duration-300 group-hover/item:grid-rows-[1fr] group-focus-visible/item:grid-rows-[1fr] motion-reduce:transition-none">
                                <span className="overflow-hidden">
                                  <span className="block pt-0.5 text-[12px] leading-[1.35] text-white/85">
                                    {t(`menu.rubro.${link.slug}.descripcion`)}
                                  </span>
                                </span>
                              </span>
                            </span>
                          </Link>
                        );
                      })}

                    </div>
                  </div>

                  {/*
                    Lo que la maderera hace.
                    Va en su propia columna y sobre otra superficie porque no es
                    más de lo mismo: son las tres cosas que alguien viene a
                    resolver y que antes no estaban en el menú.
                  */}
                  <div className="flex w-[264px] shrink-0 flex-col border-l border-linea-tenue bg-sitio-alt p-3">
                    <p className="px-3 pb-2 pt-1 text-[12px] font-bold uppercase tracking-[0.14em] text-texto-3">
                      {t("menu.ademas")}
                    </p>
                    <div className="entra-en-orden space-y-0.5">
                      {lasHerramientas.map((h, i) => (
                        <Link
                          key={h.id}
                          href={h.href}
                          style={{ "--i": i + 2 } as React.CSSProperties}
                          className="group/h flex items-start gap-3 rounded-xl px-3 py-[11px] transition-colors hover:bg-card"
                        >
                          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-card text-acento-texto transition-colors group-hover/h:bg-naranja-claro">
                            <h.icon className="h-[17px] w-[17px]" />
                          </span>
                          <span className="min-w-0">
                            <span className="block text-[13px] font-bold uppercase tracking-[0.045em] text-foreground">
                              {h.name}
                            </span>
                            <span className="block text-[12.5px] leading-[1.35] text-texto-3">
                              {h.desc}
                            </span>
                          </span>
                        </Link>
                      ))}
                    </div>

                    {/* Al pie de la columna, la salida para quien no sabe qué
                        pedir: en una maderera es media clientela, y hasta acá
                        el menú solo servía a quien ya sabía el nombre del
                        material. */}
                    {whatsapp && (
                      <a
                        href={whatsapp}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="group/ayuda mt-auto flex items-center gap-3 rounded-xl border border-linea-suave bg-card px-3 py-3 transition-colors hover:border-accion/40"
                      >
                        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-whatsapp-boton text-white">
                          <MessageCircle className="h-[17px] w-[17px]" />
                        </span>
                        <span className="min-w-0">
                          <span className="block text-[13.5px] font-semibold text-foreground">
                            {t("menu.consulta.titulo")}
                          </span>
                          <span className="block text-[12px] leading-[1.35] text-texto-3">
                            {t("menu.consulta.texto")}
                          </span>
                        </span>
                      </a>
                    )}
                  </div>
                </div>
                </div>
                )}
            </div>

            {/* En imprenta mayúscula y con más cuerpo, por pedido de la
                clienta: "que todas las del menú sean en imprenta mayúsculas". */}
            {directos.map((link) => (
              <EnlaceDeSeccion
                key={link.id}
                href={link.href}
                clase={(activa) =>
                  `relative flex h-10 items-center whitespace-nowrap rounded-[9px] px-[9px] text-[13.5px] font-bold uppercase tracking-[0.04em] transition-colors hover:bg-sitio-alt hover:text-acento-texto ${
                    activa
                      ? "text-acento-texto after:absolute after:inset-x-[9px] after:-bottom-[1px] after:h-[2px] after:rounded-full after:bg-accion"
                      : "text-foreground"
                  }`
                }
              >
                {link.name}
              </EnlaceDeSeccion>
            ))}

            <div
              className="relative"
              onFocus={() => setMasOpen(true)}
              onBlur={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget as Node)) {
                  setMasOpen(false);
                }
              }}
              onKeyDown={(e) => {
                if (e.key === "Escape" && masOpen) {
                  e.stopPropagation();
                  setMasOpen(false);
                }
              }}
              onMouseEnter={() => abrirMenu("mas")}
              onMouseLeave={() => cerrarMenu("mas")}
            >
              {/* También abre y cierra con un clic: con un trackpad o una
                  pantalla táctil grande no siempre hay «pasar por encima». */}
              {/* Del mismo color que las demás entradas (en gris parecía
                  apagada) y marcada como ellas cuando la página que se ve
                  es una de las suyas: en Sucursales, nada del menú decía
                  dónde se estaba. */}
              <ConRuta>
                {(ruta) => {
                  const activa = ruta !== null && losDeMas.some((l) => l.href.startsWith("/") && ruta.startsWith(l.href));
                  return (
                    <button
                      type="button"
                      onClick={() => setMasOpen((v) => !v)}
                      className={`relative flex h-10 items-center gap-1.5 rounded-[9px] px-[9px] text-[13.5px] font-bold uppercase tracking-[0.04em] transition-colors hover:bg-sitio-alt hover:text-acento-texto ${
                        masOpen ? "bg-sitio-alt text-acento-texto" : activa ? "text-acento-texto" : "text-foreground"
                      } ${
                        activa
                          ? "after:absolute after:inset-x-[9px] after:-bottom-[1px] after:h-[2px] after:rounded-full after:bg-accion"
                          : ""
                      }`}
                      aria-expanded={masOpen}
                    >
                      {t("menu.mas")}
                      <ChevronDown
                        className={`h-[15px] w-[15px] text-texto-3 transition-transform duration-200 ${
                          masOpen ? "rotate-180" : ""
                        }`}
                      />
                    </button>
                  );
                }}
              </ConRuta>
              {/* El mismo puente invisible que en Productos (`pt-2`), y
                  opciones más altas y anchas: costaba acertarles. */}
              {masOpen && (
                <div className="absolute left-0 top-full z-[60] pt-2">
                  <div
                    className="entra-en-orden w-[248px] animate-in rounded-xl border border-linea-suave bg-popover p-2 shadow-[0_18px_40px_-18px_rgb(60_50_40_/_0.4)] duration-200 fade-in slide-in-from-top-2 motion-reduce:animate-none"
                  >
                    {losDeMas.map((link, i) => (
                      <Link
                        key={link.id}
                        href={link.href}
                        onClick={() => setMasOpen(false)}
                        style={{ "--i": i } as React.CSSProperties}
                        className="flex min-h-11 items-center rounded-[10px] px-3.5 text-[14px] font-semibold uppercase tracking-[0.045em] text-foreground transition-colors hover:bg-sitio-alt hover:text-acento-texto focus-visible:bg-sitio-alt"
                      >
                        {link.name}
                      </Link>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* Acciones */}
          {/* A 375 con la tienda prendida no entraban tema, carrito y menú:
              el documento medía 381 a 409 px (mes simulado, M2S1-102). En
              el teléfono el tema va en el menú y el número del carrito va
              sobre el ícono, sin sumar ancho. */}
          <div className="ml-auto flex items-center gap-1 sm:gap-2 lg:gap-1 xl:gap-2">
            {/* El asistente en la barra de escritorio (corrección de T5):
                sin el flotante, en una computadora solo se abría desde el
                catálogo y el 404, y quien estaba en la portada, una ficha o
                el corte no tenía cómo llamarlo ni retomar la charla. En el
                celular vive en el menú. El personaje solo no decía qué era
                (comité final), y la etiqueta entera no entra: medida, desde
                2xl dejaba la barra justa al píxel. Va «Ayuda» en todos los
                anchos, y sin aria-label: el nombre es el texto que se ve, así
                quien dice «clic en Ayuda» por voz lo encuentra. */}
            <button
              type="button"
              aria-haspopup="dialog"
              onClick={abrirAsistente}
              className="hidden h-10 items-center gap-2 rounded-[11px] px-2 text-texto-2 transition-colors hover:bg-sitio-alt hover:text-acento-texto lg:flex"
            >
              <span className="flex h-7 w-7 items-center justify-center rounded-full bg-naranja-claro">
                <PersonajeAsistente className="h-4 w-4 text-acento-sobre-claro" />
              </span>
              <span className="whitespace-nowrap text-[13.5px] font-bold uppercase tracking-[0.045em]">{t("menu.ayuda")}</span>
            </button>

            <span className="hidden sm:contents">
              <ThemeToggle />
            </span>

            <Suspense fallback={<SesionDeEscritorio sesion={undefined} textos={textosDeSesion} />}>
              <SesionDeEscritorioVigente textos={textosDeSesion} />
            </Suspense>

            {/* Dice «Carrito», y ahora lo dice todo el sitio.
                Durante un tiempo esta fue la única palabra: la página se
                llamaba «presupuesto» y el paso siguiente, «checkout». Eran tres
                nombres para dos pantallas. Quedó el que la gente reconoce de
                cualquier otra tienda —/carrito y /carrito/confirmar—, y pedir
                un presupuesto por escrito pasó a ser una de las salidas del
                carrito, que es lo que siempre fue. */}
            {tienda.activa && (
              <Suspense fallback={<EnlaceAlCarrito cantidad={0} texto={t("menu.carrito")} />}>
                <EnlaceAlCarritoVigente texto={t("menu.carrito")} />
              </Suspense>
            )}

            <Link
              href={presupuesto}
              {...(externo ? { target: "_blank", rel: "noopener noreferrer" } : {})}
              // De lg a xl no entra: lleva al mismo carrito que el ícono de al
              // lado, que en ese rango queda solo. Con la tienda apagada no
              // hay ícono, y en ese rango queda el WhatsApp de la barra de
              // arriba. Con la tienda prendida pasa lo mismo de md a lg, y
              // con la sesión abierta («Mi cuenta») la barra se pasaba 4 px.
              className={`hidden h-11 items-center whitespace-nowrap rounded-full bg-accion px-5 text-[15px] font-semibold text-white shadow-[0_4px_14px_-6px_rgb(194_87_15_/_0.6)] transition-colors hover:bg-accion-hover xl:flex ${
                tienda.activa ? "" : "md:flex lg:hidden"
              }`}
            >
              {t("menu.presupuesto")}
            </Link>

            {/* Menú del teléfono */}
            <Sheet open={mobileMenuOpen} onOpenChange={setMobileMenuOpen}>
              <SheetTrigger
                aria-label="Abrir el menú"
                className="inline-flex h-11 w-11 items-center justify-center rounded-[11px] transition-colors hover:bg-sitio-alt lg:hidden"
              >
                <Menu className="h-6 w-6" />
              </SheetTrigger>
              <SheetContent side="right" className="w-80">
                {/* El panel es `h-full` y no crece: sin un hijo que pueda
                    encoger y desbordar por su cuenta, la lista quedaba cortada
                    abajo y no había forma de llegar a "Pedir Presupuesto" en
                    una pantalla de teléfono. `min-h-0` es lo que habilita el
                    encogido dentro de un contenedor flex; sin eso, el
                    `overflow-y-auto` no tiene efecto. Los hijos, en cambio, no
                    encogen (`*:shrink-0`): con la lista más alta que la
                    pantalla, «Pedir Presupuesto» —que mide por su `h-11` y no
                    por su relleno— quedaba aplastado a una línea de 20 px. El
                    `px-3` despega la cuenta y el botón del borde del cajón. */}
                <div className="mt-8 flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto overscroll-contain px-3 pb-8 *:shrink-0">
                  {/* Dónde escribir lo que se busca desde cualquier página
                      (clientes del sitio, 2/1/2027): en la barra del
                      teléfono no entra un ícono más. */}
                  <BuscadorDelSitio
                    texto={t("menu.buscar")}
                    boton={t("menu.buscar.boton")}
                    className="mb-3 mt-6"
                    alBuscar={() => setMobileMenuOpen(false)}
                  />
                  {/* La cuenta va arriba de todo en el teléfono: es lo que se
                      busca cuando el pedido ya está hecho. */}
                  <Suspense
                    fallback={<SesionDelTelefono sesion={undefined} textos={textosDeSesion} cerrar={() => setMobileMenuOpen(false)} />}
                  >
                    <SesionDelTelefonoVigente textos={textosDeSesion} cerrar={() => setMobileMenuOpen(false)} />
                  </Suspense>

                  {/* La acción principal del sitio va arriba, a mano: estaba al
                      fondo, debajo de los rubros y de «Y además» (mes
                      simulado, H307). */}
                  <Link
                    href={presupuesto}
                    {...(externo ? { target: "_blank", rel: "noopener noreferrer" } : {})}
                    onClick={() => setMobileMenuOpen(false)}
                    className="mb-4 inline-flex h-11 w-full items-center justify-center rounded-full bg-accion font-semibold text-white transition-colors hover:bg-accion-hover"
                  >
                    {t("menu.presupuesto")}
                  </Link>

                  <p className="mb-2 px-3 text-[12px] font-bold uppercase tracking-[0.15em] text-texto-3">
                    {t("menu.telefono.productos")}
                  </p>
                  {/* En el cajón del teléfono la foto va de miniatura y no de
                      tarjeta: una grilla de tarjetas en 320 px deja los nombres
                      ilegibles, y acá lo que se busca es leer rápido. */}
                  {productLinks.map((link) => {
                    const rubro = rubros[link.slug];
                    const imagen = rubro?.imagen ?? (link.slug === "moldava" ? imagenMoldava : undefined);
                    return (
                      <Link
                        key={link.slug}
                        href={link.href ?? `/catalogo?cat=${link.slug}`}
                        onClick={() => setMobileMenuOpen(false)}
                        className="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm hover:bg-sitio-alt"
                      >
                        {imagen ? (
                          <Image
                            src={imagen}
                            alt=""
                            width={36}
                            height={36}
                            className="h-9 w-9 shrink-0 rounded-lg object-cover"
                          />
                        ) : (
                          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-naranja-claro">
                            <link.icon className="h-4 w-4 text-acento-texto" />
                          </span>
                        )}
                        <span className="min-w-0 flex-1 text-[13px] font-bold uppercase tracking-[0.045em]">
                          {link.name}
                        </span>
                        {rubro?.cantidad ? (
                          <span className="tabular shrink-0 text-[12px] text-texto-3">
                            {rubro.cantidad}
                          </span>
                        ) : null}
                      </Link>
                    );
                  })}

                  <Link
                    href="/catalogo"
                    onClick={() => setMobileMenuOpen(false)}
                    className="flex items-center gap-3 rounded-xl px-3 py-2.5 text-[13px] font-bold uppercase tracking-[0.045em] text-acento-texto hover:bg-sitio-alt"
                  >
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-naranja-claro">
                      <ArrowRight className="h-4 w-4" />
                    </span>
                    {t("menu.productos.ver-todo")}
                  </Link>

                  <div className="my-3 border-t border-linea-tenue" />
                  <p className="mb-2 px-3 text-[12px] font-bold uppercase tracking-[0.15em] text-texto-3">
                    {t("menu.ademas")}
                  </p>
                  {/* El asistente, como una fila más. Se abre recién cuando el
                      cajón terminó de irse (200 ms): el cajón le devuelve el
                      foco a la hamburguesa al desmontarse, y si el asistente
                      ya estaba abierto le sacaba el foco del campo. Así, al
                      cerrar el asistente el foco vuelve a la hamburguesa. */}
                  <button
                    type="button"
                    aria-haspopup="dialog"
                    onClick={() => {
                      setMobileMenuOpen(false);
                      setTimeout(abrirAsistente, 220);
                    }}
                    className="flex items-center gap-3 rounded-xl px-3 py-2.5 text-left text-[13px] font-bold uppercase tracking-[0.045em] hover:bg-sitio-alt"
                  >
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-naranja-claro">
                      <PersonajeAsistente className="h-[18px] w-[18px] text-acento-sobre-claro" />
                    </span>
                    {nombreDelAsistente}
                  </button>
                  {lasHerramientas.map((h) => (
                    <Link
                      key={h.id}
                      href={h.href}
                      onClick={() => setMobileMenuOpen(false)}
                      className="flex items-center gap-3 rounded-xl px-3 py-2.5 text-[13px] font-bold uppercase tracking-[0.045em] hover:bg-sitio-alt"
                    >
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-sitio-alt">
                        <h.icon className="h-4 w-4 text-acento-texto" />
                      </span>
                      {h.name}
                    </Link>
                  ))}

                  <div className="my-3 border-t border-linea-tenue" />
                  <p className="mb-2 px-3 text-[12px] font-bold uppercase tracking-[0.15em] text-texto-3">
                    {t("menu.telefono.navegacion")}
                  </p>
                  {[...directos, enlaceSucursales, ...losDeMas].map((link) => (
                    <EnlaceDeSeccion
                      key={link.id}
                      href={link.href}
                      onClick={() => setMobileMenuOpen(false)}
                      clase={(activa) =>
                        `rounded-xl px-3 py-2.5 text-[13px] font-bold uppercase tracking-[0.045em] hover:bg-sitio-alt ${
                          activa ? "bg-sitio-alt text-acento-texto" : ""
                        }`
                      }
                    >
                      {link.name}
                    </EnlaceDeSeccion>
                  ))}


                  {/* Crear cuenta también acá. En la barra de arriba solo
                      aparece desde `xl`, así que en celular y en tablet —que
                      es donde entra la mayoría— no había un solo enlace para
                      registrarse en todo el sitio. */}
                  <Suspense fallback={null}>
                    <CrearCuentaDelTelefono textos={textosDeSesion} cerrar={() => setMobileMenuOpen(false)} />
                  </Suspense>

                  <div className="mt-3 flex items-center justify-between border-t border-linea-tenue px-3 pt-3 sm:hidden">
                    <span className="text-[13px] font-bold uppercase tracking-[0.045em]">{t("menu.telefono.tema")}</span>
                    <ThemeToggle />
                  </div>
                </div>
              </SheetContent>
            </Sheet>
          </div>
        </div>
      </nav>
    </>
  );
}

/*
 * Las piezas de la barra que dependen de quién mira.
 *
 * Cada una tiene dos caras: la «vigente», que espera lo que resolvió el
 * servidor (`useEstado` suspende), y la de respaldo, que es la misma pieza sin
 * saber todavía nada. El respaldo es lo que queda en la página armada; la
 * vigente llega por streaming en la misma respuesta.
 *
 * `sesion === undefined` quiere decir «todavía no se sabe»: se reserva el
 * lugar en blanco, sin decir «Ingresar» a alguien que quizás ya entró.
 */

type SesionConocida = SesionNavbar | null | undefined;

/** Lo que dicen los botones de la cuenta, editable desde el panel. */
interface TextosDeSesion {
  ingresar: string;
  miCuenta: string;
  crearCuenta: string;
  ingresarTelefono: string;
  crearCuentaTelefono: string;
}

function datosDeSesion(sesion: SesionConocida, textos: TextosDeSesion) {
  return {
    destino: sesion ? (sesion.esStaff ? "/admin" : "/mi-cuenta") : "/ingresar",
    Icono: sesion?.esStaff ? LayoutDashboard : UserRound,
    texto: sesion ? (sesion.esStaff ? "Ir al panel" : textos.miCuenta) : textos.ingresar,
  };
}

function SesionDeEscritorioVigente({ textos }: { textos: TextosDeSesion }) {
  const { sesion } = useEstado();
  return <SesionDeEscritorio sesion={sesion} textos={textos} />;
}

function SesionDeEscritorio({ sesion, textos }: { sesion: SesionConocida; textos: TextosDeSesion }) {
  const { destino, Icono, texto } = datosDeSesion(sesion, textos);
  const sinSaber = sesion === undefined;

  return (
    <>
      <Link
        href={destino}
        aria-busy={sinSaber || undefined}
        className={`hidden h-11 items-center gap-2 whitespace-nowrap rounded-[11px] border border-linea px-[15px] text-[14.5px] font-semibold transition-colors hover:bg-sitio-alt md:flex ${
          sesion ? "text-acento-texto" : "text-foreground"
        }`}
      >
        {/* Con sesión, la inicial en lugar del ícono: entre lg y 2xl solo
            queda el ícono, y el de quien entró se veía igual al de un
            visitante (mes simulado, M2S3-094). */}
        {sesion && !sesion.esStaff ? (
          <span
            aria-hidden="true"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-full bg-accion text-[12px] font-bold uppercase leading-none text-white"
          >
            {primerNombre(sesion.nombre).charAt(0)}
          </span>
        ) : (
          <Icono className="h-[18px] w-[18px]" />
        )}
        {/* El ancho de «Ingresar» queda reservado mientras no se sabe, para
            que el botón no cambie de tamaño cuando llega el nombre. */}
        {/* Entre lg y 2xl la barra no da para todo: queda el ícono, y el
            texto sigue ahí para los lectores de pantalla. */}
        <span className={`lg:sr-only 2xl:not-sr-only ${sinSaber ? "invisible" : ""}`}>{texto}</span>
      </Link>

      {/* Crear cuenta, solo a quien no entró. La clienta pidió promover
          más el registro: en el escritorio no había ni un enlace, solo
          "Ingresar", que a quien todavía no tiene cuenta no le dice que
          pueda hacerse una. Desde `2xl`: con Cortes en la barra y la marca
          más grande (9/11/2026), en 1280 px ya no entra. Abajo de eso sigue
          en el cajón del teléfono y detrás de «Ingresar». */}
      {sesion === null && (
        <Link
          href="/registro"
          className="hidden h-11 items-center whitespace-nowrap rounded-[11px] px-[13px] text-[14.5px] font-semibold text-acento-texto transition-colors hover:bg-sitio-alt 2xl:flex"
        >
          {textos.crearCuenta}
        </Link>
      )}
    </>
  );
}

/**
 * El contador sale del carrito cuando la pantalla lo trae entero —ahí cuenta
 * los renglones que se ven, con el cambio optimista aplicado— y si no, del
 * encabezado.
 */
function EnlaceAlCarritoVigente({ texto }: { texto: string }) {
  const { cantidadItems: delCarrito } = useCarrito();
  const { cantidadItems } = useEstado();
  return <EnlaceAlCarrito cantidad={delCarrito ?? cantidadItems} texto={texto} />;
}

function EnlaceAlCarrito({ cantidad, texto }: { cantidad: number; texto: string }) {
  return (
    <Link
      href="/carrito"
      aria-label={
        cantidad > 0
          ? `${texto}, ${cantidad} ${cantidad === 1 ? "producto" : "productos"}`
          : texto
      }
      className="relative flex h-10 items-center gap-2 rounded-[11px] px-2.5 text-texto-2 transition-colors hover:bg-sitio-alt hover:text-acento-texto"
    >
      {/* El número va sobre el ícono y no al lado: al lado sumaba ancho y
          «Pedir Presupuesto» se salía 5 px a 1280 (M2S4-075). */}
      <span className="relative shrink-0">
        <ShoppingCart className="h-[19px] w-[19px]" />
        {cantidad > 0 && (
          <span className="tabular absolute -right-2.5 -top-2 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-accion px-1 text-[10.5px] font-bold leading-none text-white ring-2 ring-[var(--chrome-fondo)]">
            {cantidad}
          </span>
        )}
      </span>
      {/* Entre lg y 2xl no entra todo en la barra (desde xl se suma «Crear
          cuenta»): el carrito queda en ícono, con su aria-label. */}
      <span className="hidden text-[13px] font-bold uppercase tracking-[0.045em] sm:inline lg:hidden 2xl:inline">
        {texto}
      </span>
    </Link>
  );
}

function SesionDelTelefonoVigente({ cerrar, textos }: { cerrar: () => void; textos: TextosDeSesion }) {
  const { sesion } = useEstado();
  return <SesionDelTelefono sesion={sesion} textos={textos} cerrar={cerrar} />;
}

/* La cuenta va arriba de todo en el teléfono: es lo que se busca cuando el
   pedido ya está hecho. */
function SesionDelTelefono({
  sesion,
  textos,
  cerrar,
}: {
  sesion: SesionConocida;
  textos: TextosDeSesion;
  cerrar: () => void;
}) {
  const { destino, Icono } = datosDeSesion(sesion, textos);
  return (
    <Link
      href={destino}
      onClick={cerrar}
      className="mb-3 flex items-center gap-3 rounded-xl bg-sitio-alt px-3 py-3 text-sm font-medium"
    >
      <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-naranja-claro">
        <Icono className="h-4 w-4 text-acento-texto" />
      </span>
      <span className={sesion === undefined ? "invisible" : undefined}>
        {sesion
          ? sesion.esStaff
            ? "Ir al panel"
            : `${textos.miCuenta} · ${primerNombre(sesion.nombre)}`
          : textos.ingresarTelefono}
      </span>
    </Link>
  );
}

/* Crear cuenta también en el cajón. En la barra de arriba solo aparece desde
   `xl`, así que en celular y en tablet —que es donde entra la mayoría— no
   había un solo enlace para registrarse en todo el sitio. */
function CrearCuentaDelTelefono({ cerrar, textos }: { cerrar: () => void; textos: TextosDeSesion }) {
  const { sesion } = useEstado();
  if (sesion) return null;
  return (
    <Link
      href="/registro"
      onClick={cerrar}
      className="mt-2 rounded-xl px-3 py-2.5 text-center text-sm font-semibold text-acento-texto hover:bg-sitio-alt"
    >
      {textos.crearCuentaTelefono}
    </Link>
  );
}

/**
 * Un enlace del menú que se marca cuando se está en su sección.
 *
 * El menú no lo decía: se navegaba a Sucursales y la barra seguía viéndose
 * igual que en la portada. `aria-current` es además lo que un lector de
 * pantalla anuncia como "página actual".
 *
 * **La marca se pone recién en el navegador, y sin `<Suspense>`.** En las
 * páginas con parámetros —un pedido, un evento— la ruta es un dato del pedido,
 * y leerla en el servidor obligaba a poner cada enlace detrás de un
 * `<Suspense>`. Eso rompía la hidratación (React #419) en el catálogo y en la
 * consulta de stock, por un defecto de React con Cache Components:
 *
 * - React arma la parte fija de la página y anota hasta qué número de segmento
 *   usó (`getPostponedState`) **antes** de escribir el HTML.
 * - Al escribirlo, un límite ya resuelto de más de 500 bytes —«Productos», con
 *   su flechita— se manda aparte, y para eso toma el número siguiente.
 * - En cada visita, lo que se arma por pedido arranca desde el número anotado,
 *   así que el primer límite nuevo de la página —el esqueleto del listado—
 *   recibe **el mismo número**. Dos `B:5` en el mismo documento: uno de los
 *   dos queda sin completar y React tira todo lo de alrededor y lo vuelve a
 *   armar en el navegador.
 *
 * Sin límite no hay número que repetir. La marca aparece un instante después
 * de cargar, en lugar de venir en el HTML; es una raya de dos píxeles. Antes de
 * volver a envolver algo de la barra en un `<Suspense>`, correr
 * `scripts/revisar-limites.ts`, que encuentra los números repetidos.
 */
function EnlaceDeSeccion({
  clase,
  ...props
}: Omit<ComponentProps<typeof Link>, "className"> & {
  href: string;
  clase: (activa: boolean) => string;
}) {
  const enElNavegador = useSyncExternalStore(sinSuscripcion, siempre, nunca);
  if (!enElNavegador) return <Link {...props} className={clase(false)} />;
  return <EnlaceMarcado {...props} clase={clase} />;
}

/*
 * `useSyncExternalStore` con valores fijos: en el servidor y durante la
 * hidratación da `false` —el HTML y el primer dibujo del navegador coinciden—,
 * y después `true`. Es la forma de saber «ya estoy en el navegador» sin un
 * efecto que dispare un segundo render a mano.
 */
const sinSuscripcion = () => () => {};

/** La ruta actual, con el mismo resguardo que `EnlaceDeSeccion`: `null` en el servidor y al hidratar. */
function ConRuta({ children }: { children: (ruta: string | null) => React.ReactNode }) {
  const enElNavegador = useSyncExternalStore(sinSuscripcion, siempre, nunca);
  if (!enElNavegador) return <>{children(null)}</>;
  return <ConRutaVigente>{children}</ConRutaVigente>;
}

function ConRutaVigente({ children }: { children: (ruta: string | null) => React.ReactNode }) {
  const ruta = usePathname();
  return <>{children(ruta)}</>;
}
const siempre = () => true;
const nunca = () => false;

function EnlaceMarcado({
  clase,
  ...props
}: Omit<ComponentProps<typeof Link>, "className"> & {
  href: string;
  clase: (activa: boolean) => string;
}) {
  const ruta = usePathname();
  const activa = props.href === "/" ? ruta === "/" : ruta.startsWith(props.href);
  return (
    <Link {...props} aria-current={activa ? "page" : undefined} className={clase(activa)} />
  );
}
