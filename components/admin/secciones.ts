import type { LucideIcon } from "lucide-react";
import { puedeEntrar, type RolStaff } from "@/lib/roles";
import {
  Banknote,
  BarChart3,
  BookOpen,
  BookOpenText,
  Bot,
  Boxes,
  Building2,
  CalendarCheck,
  CalendarDays,
  CalendarX2,
  ClipboardCheck,
  ArrowLeftRight,
  Columns2,
  ClipboardList,
  CreditCard,
  DatabaseZap,
  Factory,
  FileText,
  FolderTree,
  HandCoins,
  HardHat,
  History,
  ServerCog,
  Landmark,
  Layers,
  LayoutDashboard,
  Mail,
  MapPin,
  Megaphone,
  MessageCircle,
  Newspaper,
  Package,
  PackagePlus,
  PackageSearch,
  PhoneCall,
  Receipt,
  ReceiptText,
  Scissors,
  ShoppingBag,
  SlidersHorizontal,
  Store,
  Tags,
  Truck,
  Settings,
  House,
  Globe,
  Inbox,
  Share2,
  IdCard,
  UserCog,
  UserX,
  Type,
  Users,
  Wallet,
  Wrench,
  Download,
  MailSearch,
  PlugZap,
  Sparkles,
} from "lucide-react";

/**
 * De qué se compone el panel: las secciones y sus destinos.
 *
 * **Vive fuera del menú lateral a propósito.** `sidebar.tsx` es `"use client"`
 * —necesita `usePathname` para marcar dónde está uno— y desde un componente de
 * servidor no se puede llamar a una función que quedó del otro lado de esa
 * frontera. El resumen del panel arma su grilla de botones con esta misma
 * lista, y sin separarla la pantalla compila pero revienta al abrirla.
 *
 * Que la lista sea una sola importa más que dónde vive: el menú y el resumen
 * ofrecen exactamente los mismos destinos, y agregar una sección se hace una
 * vez.
 */
/**
 * Navegación del panel.
 *
 * Casi sin contadores: los que había antes estaban escritos a mano y no se
 * correspondían con nada, y un número que no es cierto es peor que ningún
 * número porque se deja de mirar. Lo que hay que atender aparece dentro de cada
 * pantalla, donde además se puede resolver.
 *
 * La excepción es WhatsApp, y por un motivo concreto: un mensaje sin contestar
 * no se ve desde ninguna otra pantalla y el cliente está del otro lado
 * esperando. Ese contador sale de la base, no de una constante.
 */
export interface ItemNav {
  href: string;
  icon: LucideIcon;
  label: string;
  /** El único contador del menú; sale de la base. */
  contador?: "whatsapp";
  /**
   * Un atajo para quien no entra a la sección que lo contiene: los libros IVA
   * están dentro de ARCA, y el contador no entra a ARCA.
   */
  atajoDe?: string;
  /*
   * Quién la ve **no se declara acá**: sale de `ACCESO`, que es la misma lista
   * que exigen las páginas. Tenerla en dos lugares fue justamente el problema:
   * el menú escondía Precios y la página lo dejaba entrar igual.
   */
}

/**
 * El panel entero, agrupado.
 *
 * Se exporta porque el resumen lo dibuja como botones grandes: es el mismo
 * menú, en otra forma. Tenerlo dos veces sería repetir el problema que este
 * archivo ya documenta —dos listas del mismo dato terminan diciendo cosas
 * distintas—, y encima en la pantalla que existe para no tener que buscar.
 *
 * Quién ve cada cosa sigue saliendo de `ACCESO`, no de acá: para filtrarla está
 * `seccionesPara`.
 */
export const secciones: { titulo: string; items: ItemNav[] }[] = [
  /*
   * Agrupado como piensa quien atiende una maderera, por lo que se hace y no
   * por módulo del sistema: vender, cobrar, comprar, el depósito, el
   * catálogo, los números y lo que se configura de vez en cuando. Antes
   * Stock estaba en Catálogo y Recepciones en Compras, Reportes en Ajustes,
   * y la tienda se prendía desde Contenido.
   */
  {
    titulo: "Vender",
    items: [
      { href: "/admin", icon: LayoutDashboard, label: "Inicio" },
      /*
       * El mostrador es una pantalla completa fuera del panel, como el taller.
       * Va igual en el menú: es la única forma de llegar sin escribir la
       * dirección, y quien atiende entra por acá cada mañana.
       */
      { href: "/mostrador", icon: Store, label: "Mostrador" },
      { href: "/admin/pedidos", icon: ShoppingBag, label: "Pedidos" },
      { href: "/admin/presupuestos", icon: ClipboardList, label: "Presupuestos" },
      // Lo que escriben desde el sitio, para contestar (casos, 65).
      { href: "/admin/consultas", icon: Inbox, label: "Consultas del sitio" },
      { href: "/admin/cortes", icon: Scissors, label: "Cortes" },
      {
        href: "/admin/whatsapp",
        icon: MessageCircle,
        label: "WhatsApp",
        contador: "whatsapp" as const,
      },
      { href: "/admin/clientes", icon: Users, label: "Clientes" },
      { href: "/admin/profesionales", icon: HardHat, label: "Profesionales" },
      // Los que compraban seguido y no vuelven, para llamarlos (casos, 49).
      { href: "/admin/clientes/sin-comprar", icon: UserX, label: "Dejaron de comprar" },
    ],
  },
  {
    titulo: "Cobrar",
    items: [
      { href: "/admin/facturacion", icon: FileText, label: "Facturación" },
      { href: "/admin/pagos", icon: HandCoins, label: "Cobranzas" },
      { href: "/admin/clientes/seguimiento", icon: PhoneCall, label: "Seguimiento" },
      { href: "/admin/caja", icon: Banknote, label: "Caja" },
      { href: "/admin/cheques", icon: CreditCard, label: "Cheques" },
    ],
  },
  /* En el orden del circuito: se pide, llega, se factura, se paga. */
  {
    titulo: "Comprar",
    items: [
      { href: "/admin/proveedores", icon: Factory, label: "Proveedores" },
      { href: "/admin/compras/ordenes", icon: ClipboardList, label: "Órdenes de compra" },
      // Lo que está por debajo del mínimo, en órdenes por proveedor (casos, 79).
      { href: "/admin/compras/reponer", icon: PackageSearch, label: "Armar órdenes" },
      { href: "/admin/compras/facturas", icon: ReceiptText, label: "Facturas de compra" },
      { href: "/admin/compras/pagos", icon: Wallet, label: "Pagos a proveedores" },
      { href: "/admin/compras/gastos", icon: Receipt, label: "Gastos" },
    ],
  },
  {
    titulo: "Depósito",
    items: [
      { href: "/admin/stock", icon: Package, label: "Stock" },
      // El inventario anual por sectores, entre varios (casos, 57).
      { href: "/admin/stock/inventario", icon: ClipboardCheck, label: "Inventario" },
      // Lo que sobra de los cortes, buscado por medida (casos del equipo, 25).
      { href: "/admin/retazos", icon: Layers, label: "Retazos" },
      // Cambiar la sierra a tiempo, por metros cortados (casos, 78).
      { href: "/admin/cortes/mantenimiento", icon: Wrench, label: "Mantenimiento" },
      { href: "/admin/recepciones", icon: PackagePlus, label: "Recepciones" },
      { href: "/admin/reparto", icon: Truck, label: "Reparto" },
    ],
  },
  {
    titulo: "Catálogo",
    items: [
      { href: "/admin/productos", icon: Boxes, label: "Productos" },
      /*
       * Pedido de la clienta (8/12/2026): las subcategorías «más fácil». Estaba
       * escondida detrás de un botón de Productos; ahora es una pestaña de
       * Stock y productos y una tarjeta de Tienda y contenido.
       */
      { href: "/admin/productos/rubros", icon: FolderTree, label: "Categorías y subcategorías" },
      { href: "/admin/precios", icon: Tags, label: "Precios" },
      { href: "/admin/documentacion", icon: BookOpen, label: "Documentación técnica" },
    ],
  },
  {
    titulo: "Números",
    items: [
      { href: "/admin/reportes", icon: BarChart3, label: "Reportes" },
      // Los números para crecer (casos de la dueña, 46 y 50).
      { href: "/admin/reportes/productos", icon: PackageSearch, label: "Lo que se vende y lo quieto" },
      { href: "/admin/reportes/sucursales", icon: Columns2, label: "Sucursales lado a lado" },
      // Lo que entró contra lo que salió de cada producto (casos de compras, 22).
      { href: "/admin/reportes/compras-y-ventas", icon: ArrowLeftRight, label: "Comprado y vendido" },
      // Cuánta gente entra, qué busca y de qué link vino (casos, 63 y 64).
      { href: "/admin/sitio", icon: Globe, label: "Visitas del sitio" },
      { href: "/admin/cierre", icon: CalendarCheck, label: "Cierre del mes" },
      { href: "/admin/arca", icon: Landmark, label: "ARCA e impuestos" },
      { href: "/admin/arca/libro-iva", icon: BookOpen, label: "Libro IVA ventas", atajoDe: "/admin/arca" },
      { href: "/admin/arca/libro-iva-compras", icon: ReceiptText, label: "Libro IVA compras", atajoDe: "/admin/arca" },
      { href: "/admin/sucursales", icon: Building2, label: "Sucursales" },
    ],
  },
  /* Lo que se toca de vez en cuando: el sitio, las reglas y los rastros. */
  {
    titulo: "Sitio y configuración",
    items: [
      { href: "/admin/contenido", icon: Newspaper, label: "Tienda y contenido" },
      // La página «Quiénes somos» y las marcas (17/12/2026): la clienta la
      // buscaba y el botón de arriba de Tienda y contenido no se veía.
      { href: "/admin/contenido/nosotros", icon: Users, label: "Nosotros y marcas" },
      // Todo lo que dice y muestra el sitio (17/12/2026: «editar absolutamente
      // toda la plataforma»).
      { href: "/admin/contenido/textos", icon: Type, label: "Textos y fotos del sitio" },
      // Cómo se ve cada página en Google y al compartirla (casos, 61).
      { href: "/admin/contenido/compartir", icon: Share2, label: "Cómo se ve al compartir" },
      // Casos de la dueña (A): el teléfono, el horario y los cierres, cada
      // uno en un solo lugar.
      { href: "/admin/contenido/contacto", icon: PhoneCall, label: "Teléfonos y horarios" },
      { href: "/admin/contenido/cierres", icon: CalendarX2, label: "Cierres y feriados" },
      /*
       * Quiénes bajaron el catálogo de Moldava (8/12/2026). Es del sitio,
       * pero en el menú va con Clientes, al lado de Profesionales: lo usa
       * quien los llama, y el vendedor no entra a Configuración.
       */
      { href: "/admin/catalogo-moldava", icon: BookOpenText, label: "Catálogo Moldava" },
      // Moldava al por mayor (casos de la cuarta tanda, 66 y 68).
      { href: "/admin/mayoristas", icon: Truck, label: "Mayoristas de Moldava" },
      { href: "/admin/eventos", icon: CalendarDays, label: "Eventos y capacitaciones" },
      { href: "/admin/avisos", icon: Mail, label: "Avisos por correo" },
      { href: "/admin/campanas", icon: Megaphone, label: "Campañas" },
      { href: "/admin/reglas", icon: SlidersHorizontal, label: "Reglas del negocio" },
      { href: "/admin/envios", icon: MapPin, label: "Zonas de envío" },
      { href: "/admin/personal", icon: IdCard, label: "Personal" },
      { href: "/admin/clientes/vendedores", icon: UserCog, label: "Vendedores" },
      { href: "/admin/migracion", icon: DatabaseZap, label: "Importar planillas" },
      { href: "/admin/bitacora", icon: History, label: "Bitácora" },
      { href: "/admin/sistema", icon: ServerCog, label: "Sistema" },
      // Casos de la cuarta tanda, N: lo que vence o se corta.
      { href: "/admin/correos", icon: MailSearch, label: "Correos enviados" },
      { href: "/admin/conexiones", icon: PlugZap, label: "Conexiones" },
      // El conector de Claude: quién lo tiene conectado (29/12/2026).
      { href: "/admin/claude", icon: Bot, label: "Claude" },
      // El agente de IA de Meta del WhatsApp: catálogo, documento y pasos (1/1/2027).
      { href: "/admin/agente-meta", icon: Sparkles, label: "Agente de Meta" },
      { href: "/admin/exportar", icon: Download, label: "Llevarse los datos" },
    ],
  },
];

/**
 * Las secciones que le corresponden a un rol, con sus ítems ya filtrados.
 *
 * La usan el menú lateral y el resumen. El permiso sale de `ACCESO` —la misma
 * lista que exigen las páginas— y no de una marca puesta en cada ítem: tenerlo
 * en dos lugares fue el problema que dejaba el menú escondiendo Precios
 * mientras la página lo dejaba entrar igual.
 *
 * Sin rol se devuelve todo: es el caso de quien todavía no se resolvió, y el
 * servidor vuelve a chequear en cada página.
 */
export function seccionesPara(rol?: RolStaff | null) {
  return secciones
    .map((seccion) => ({
      ...seccion,
      // `puedeEntrar` y no la clave exacta: el menú tiene que preguntar lo
      // mismo que pregunta la página. Vendedores y Seguimiento no tienen
      // clave propia y heredan la de `/admin/clientes`; con la clave exacta
      // le aparecían al depósito y al tocarlas rebotaba.
      items: seccion.items.filter(
        (item) =>
          (!rol || puedeEntrar(item.href, rol)) &&
          !(item.atajoDe && rol && puedeEntrar(item.atajoDe, rol)),
      ),
    }))
    .filter((seccion) => seccion.items.length > 0);
}

/**
 * El menú lateral: once entradas en vez de cuarenta.
 *
 * Nahuel, 30/11/2026: «es gente grande la que trabaja ahí». El menú tenía
 * siete grupos y hacía falta scroll para llegar a Proveedores. Ahora cada
 * entrada es un **grupo de pantallas** que comparten tarea —Cobranzas,
 * Facturación, Caja y Cheques son «cobrar»— y adentro se pasa de una a otra
 * con las pestañas de arriba (`pestanasPara`). Lo que se toca una vez por mes
 * o nunca va a Configuración, una página con tarjetas.
 *
 * `secciones` sigue siendo el catálogo completo: de ahí salen los nombres de
 * las pestañas, el buscador y el aviso del rebote. Quién ve qué sigue
 * saliendo de `ACCESO` (por `seccionesPara`): un grupo aparece si el rol entra
 * a alguna de sus pantallas, y lleva a la primera que puede abrir.
 */
export interface GrupoMenu {
  label: string;
  icon: LucideIcon;
  /** Las pantallas del grupo, en el orden de las pestañas. */
  hrefs: string[];
  contador?: "whatsapp";
  /** Configuración no lleva pestañas: son doce, y tiene su página. */
  sinPestanas?: boolean;
  /** A dónde lleva siempre, aunque no sea la primera pantalla. */
  destino?: string;
}

export const RUTA_CONFIGURACION = "/admin/configuracion";

export const menu: GrupoMenu[] = [
  { label: "Inicio", icon: House, hrefs: ["/admin"] },
  { label: "Mostrador", icon: Store, hrefs: ["/mostrador"] },
  { label: "Pedidos y presupuestos", icon: ShoppingBag, hrefs: ["/admin/pedidos", "/admin/presupuestos", "/admin/consultas"] },
  {
    label: "Clientes",
    icon: Users,
    hrefs: [
      "/admin/clientes",
      "/admin/clientes/seguimiento",
      "/admin/profesionales",
      "/admin/clientes/sin-comprar",
      "/admin/catalogo-moldava",
      "/admin/mayoristas",
      "/admin/eventos",
      "/admin/clientes/vendedores",
    ],
  },
  { label: "Cortes", icon: Scissors, hrefs: ["/admin/cortes"] },
  { label: "WhatsApp", icon: MessageCircle, hrefs: ["/admin/whatsapp"], contador: "whatsapp" },
  {
    label: "Cobrar y facturar",
    icon: HandCoins,
    hrefs: ["/admin/pagos", "/admin/facturacion", "/admin/caja", "/admin/cheques"],
  },
  {
    label: "Compras y proveedores",
    icon: Wallet,
    hrefs: ["/admin/proveedores", "/admin/compras/ordenes", "/admin/compras/reponer", "/admin/compras/facturas", "/admin/compras/pagos", "/admin/compras/gastos"],
  },
  {
    label: "Stock y productos",
    icon: Package,
    hrefs: [
      "/admin/stock",
      "/admin/stock/inventario",
      "/admin/retazos",
      "/admin/cortes/mantenimiento",
      "/admin/recepciones",
      "/admin/reparto",
      "/admin/productos",
      "/admin/productos/rubros",
      "/admin/precios",
      "/admin/documentacion",
    ],
  },
  {
    label: "Números del negocio",
    icon: BarChart3,
    hrefs: [
      "/admin/reportes",
      "/admin/reportes/productos",
      "/admin/reportes/sucursales",
      "/admin/reportes/compras-y-ventas",
      "/admin/sitio",
      "/admin/cierre",
      "/admin/arca",
      "/admin/arca/libro-iva",
      "/admin/arca/libro-iva-compras",
    ],
  },
  {
    label: "Configuración",
    icon: Settings,
    destino: RUTA_CONFIGURACION,
    sinPestanas: true,
    hrefs: [
      RUTA_CONFIGURACION,
      "/admin/contenido",
      "/admin/contenido/nosotros",
      "/admin/contenido/textos",
      "/admin/contenido/compartir",
      "/admin/contenido/contacto",
      "/admin/contenido/cierres",
      "/admin/envios",
      "/admin/avisos",
      "/admin/campanas",
      "/admin/reglas",
      "/admin/sucursales",
      "/admin/personal",
      "/admin/migracion",
      "/admin/bitacora",
      "/admin/sistema",
      "/admin/correos",
      "/admin/conexiones",
      "/admin/claude",
      "/admin/agente-meta",
      "/admin/exportar",
    ],
  },
];

/**
 * La bandeja de WhatsApp sale del menú con el número en la app WhatsApp
 * Business (ajuste «whatsapp_bandeja» en «no», 01420): no recibe nada y se
 * prende de nuevo desde Agente de Meta. La pantalla sigue abriendo por su
 * dirección: no se borra, se esconde.
 */
export const RUTA_BANDEJA = "/admin/whatsapp";

export function ocultasPorAjustes(ajustes: Record<string, string>): string[] {
  return ajustes.whatsapp_bandeja === "no" ? [RUTA_BANDEJA] : [];
}

/** El renglón del catálogo para una ruta (nombre e ícono de la pestaña). */
export function itemDe(href: string): ItemNav | undefined {
  for (const s of secciones) for (const i of s.items) if (i.href === href) return i;
  return undefined;
}

export interface GrupoVisible {
  label: string;
  icon: LucideIcon;
  href: string;
  hrefs: string[];
  contador?: "whatsapp";
  sinPestanas?: boolean;
}

/**
 * Los grupos que ve un rol, cada uno con las pantallas que puede abrir y el
 * enlace a la primera. Las mismas reglas que `seccionesPara` (atajos
 * incluidos): el contador ve «Números» y adentro el cierre y los libros IVA.
 */
export function menuPara(rol?: RolStaff | null, ocultas: readonly string[] = []): GrupoVisible[] {
  const permitidas = new Set(
    seccionesPara(rol)
      .flatMap((s) => s.items.map((i) => i.href))
      .filter((h) => !ocultas.includes(h)),
  );
  const puede = (href: string) =>
    href === RUTA_CONFIGURACION ? !rol || puedeEntrar(href, rol) : permitidas.has(href);
  return menu.flatMap((g) => {
    const hrefs = g.hrefs.filter(puede);
    // Configuración aparece si el rol entra a alguna de sus pantallas, no por
    // la página de tarjetas sola.
    const propias = hrefs.filter((h) => h !== RUTA_CONFIGURACION);
    if (propias.length === 0) return [];
    return [{
      label: g.label,
      icon: g.icon,
      href: g.destino && hrefs.includes(g.destino) ? g.destino : propias[0],
      hrefs,
      contador: g.contador,
      sinPestanas: g.sinPestanas,
    }];
  });
}

/** La ruta del grupo que contiene a `ruta` (el href más largo que la contiene). */
function hrefQueContiene(hrefs: string[], ruta: string): string | undefined {
  return hrefs
    .filter((h) => (h === "/admin" ? ruta === "/admin" : ruta === h || ruta.startsWith(h + "/")))
    .sort((a, b) => b.length - a.length)[0];
}

/** El grupo del menú en el que está `ruta`, o undefined. */
export function grupoActivo(grupos: GrupoVisible[], ruta: string): GrupoVisible | undefined {
  const todas = grupos.flatMap((g) => g.hrefs);
  const h = hrefQueContiene(todas, ruta);
  return h ? grupos.find((g) => g.hrefs.includes(h)) : undefined;
}

/**
 * Las pestañas de la pantalla: las otras del mismo grupo, solo en la pantalla
 * de lista (en la ficha de un pedido no hacen falta) y si hay más de una.
 */
export function pestanasPara(rol: RolStaff | null | undefined, ruta: string) {
  const grupos = menuPara(rol);
  const g = grupoActivo(grupos, ruta);
  if (!g || g.sinPestanas || g.hrefs.length < 2 || !g.hrefs.includes(ruta)) return [];
  return g.hrefs.map((href) => ({ href, label: itemDe(href)?.label ?? href, activa: href === ruta }));
}

/**
 * El nombre de la sección a la que pertenece una ruta (la de href más largo
 * que la contiene), para el aviso del rebote de permisos. Null si no es de
 * ninguna: el aviso no repite una dirección que vino en la URL.
 */
export function nombreDeSeccion(ruta: string): string | null {
  let mejor: ItemNav | null = null;
  for (const seccion of secciones) {
    for (const item of seccion.items) {
      const contiene = ruta === item.href || ruta.startsWith(item.href + "/");
      if (contiene && (!mejor || item.href.length > mejor.href.length)) mejor = item;
    }
  }
  return mejor && mejor.href !== "/admin" ? mejor.label : null;
}

/** El parámetro con que el panel rebota a quien no puede entrar. */
export const PARAMETRO_SIN_ACCESO = "sin-acceso";

/**
 * El destino del rebote: el inicio del rol, con la ruta que no pudo abrir.
 * El resumen del panel no lleva aviso: es a donde se cae por omisión (el
 * aserradero que abre /admin va a su taller sin más).
 */
export function rebote(inicio: string, ruta: string): string {
  if (!ruta || ruta === "/admin") return inicio;
  return `${inicio}?${PARAMETRO_SIN_ACCESO}=${encodeURIComponent(ruta)}`;
}
