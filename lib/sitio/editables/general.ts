import moldavaMenu from "@/lib/sitio/moldava-menu.webp";
import { SUCURSAL_DEL_WHATSAPP, SUCURSALES } from "@/lib/sucursales";
import { REDES } from "@/lib/empresa";
import type { CampoEditable, PaginaEditable, SeccionEditable } from "./tipos";

/*
 * Lo que está en todas las páginas —el menú, el pie, los botones que flotan—
 * y los datos del negocio (17/12/2026). Cada valor de siempre es el que el
 * sitio mostraba escrito en el código; los de las sucursales salen de la
 * constante de `lib/sucursales.ts`, así no hay dos copias que puedan diferir.
 */

/* --------------------------- el menú de arriba --------------------------- */

/**
 * Los rubros del desplegable «Productos», en el orden en que se muestran.
 * El menú (`components/navbar.tsx`) pone el ícono y el nombre; acá va lo que
 * se edita: la descripción que aparece al pasar por encima.
 */
export const RUBROS_DEL_MENU = [
  { slug: "techos", nombre: "Techos", descripcion: "Tirantes, machimbres, aislantes" },
  { slug: "placas", nombre: "Placas", descripcion: "Melaminas, MDF, fenólicos" },
  { slug: "pisos", nombre: "Pisos", descripcion: "Melamínicos Decno Flooring" },
  { slug: "molduras", nombre: "Molduras", descripcion: "Finger Joint y otras marcas" },
  { slug: "moldava", nombre: "Moldava", descripcion: "Molduras de fabricación propia" },
  { slug: "ferreteria", nombre: "Ferretería", descripcion: "Herrajes y accesorios" },
  { slug: "decks-y-escaleras", nombre: "Pisos deck", descripcion: "Madera y PVC" },
  { slug: "construccion-en-seco", nombre: "Construcción en Seco", descripcion: "Durlock, perfiles, aislantes" },
] as const;

/** Lo que la maderera hace y no es un rubro: la columna «Y además». */
export const HERRAMIENTAS_DEL_MENU = [
  { id: "corte", nombre: "Corte a medida", descripcion: "Cargá el despiece y mirá cómo entra", enlace: "/corte" },
  { id: "stock", nombre: "Stock en sucursal", descripcion: "Qué hay hoy, antes de venir", enlace: "/stock" },
] as const;

/** Los enlaces que van a la vista en la barra. */
export const ENLACES_DE_LA_BARRA = [
  { id: "cortes", nombre: "Cortes", enlace: "/corte" },
  { id: "moldava", nombre: "Moldava", enlace: "/moldava" },
  { id: "profesionales", nombre: "Profesionales", enlace: "/profesionales" },
] as const;

/** Los de «Más». */
export const ENLACES_DE_MAS = [
  { id: "nosotros", nombre: "Nosotros", enlace: "/nosotros" },
  { id: "documentacion", nombre: "Documentación", enlace: "/documentacion" },
  { id: "eventos", nombre: "Eventos", enlace: "/eventos" },
] as const;

/** Un nombre con su dirección: el texto es la clave, el enlace le suma «.enlace». */
function conEnlace(clave: string, nombre: string, texto: string, enlace: string): CampoEditable[] {
  return [
    { clave, etiqueta: `${nombre}: texto`, porDefecto: texto },
    { clave: `${clave}.enlace`, etiqueta: `${nombre}: a dónde lleva`, porDefecto: enlace },
  ];
}

export const MENU: PaginaEditable = {
  id: "menu",
  titulo: "Menú y barra de arriba",
  ruta: "/",
  secciones: [
    {
      id: "arriba",
      titulo: "La barra oscura de arriba",
      campos: [
        ...conEnlace("menu.arriba.sucursales", "Sucursales", "Sucursales", "/sucursales"),
        ...conEnlace("menu.arriba.contacto", "Contacto", "Contacto", "/contacto"),
        { clave: "menu.arriba.whatsapp", etiqueta: "WhatsApp: texto", porDefecto: "WhatsApp" },
      ],
    },
    {
      id: "productos",
      titulo: "Productos (el desplegable)",
      campos: [
        { clave: "menu.productos", etiqueta: "Nombre del menú", porDefecto: "Productos" },
        { clave: "menu.productos.rubros", etiqueta: "Título de los rubros", porDefecto: "Rubros" },
        { clave: "menu.productos.ver-todo", etiqueta: "Enlace al catálogo", porDefecto: "Ver todo el catálogo" },
        { clave: "menu.productos.propia", etiqueta: "Marca de la línea propia", porDefecto: "Propia" },
        ...RUBROS_DEL_MENU.map((r) => ({
          clave: `menu.rubro.${r.slug}.descripcion`,
          etiqueta: `${r.nombre}: descripción`,
          porDefecto: r.descripcion,
          ayuda: "Aparece al pasar el mouse por la foto.",
        })),
        { clave: "menu.rubro.moldava.imagen", etiqueta: "Moldava: foto", porDefecto: moldavaMenu },
      ],
    },
    {
      id: "ademas",
      titulo: "Y además",
      campos: [
        { clave: "menu.ademas", etiqueta: "Título de la columna", porDefecto: "Y además" },
        ...HERRAMIENTAS_DEL_MENU.flatMap((h) => [
          { clave: `menu.herramienta.${h.id}`, etiqueta: `${h.nombre}: nombre`, porDefecto: h.nombre },
          { clave: `menu.herramienta.${h.id}.descripcion`, etiqueta: `${h.nombre}: descripción`, porDefecto: h.descripcion },
          { clave: `menu.herramienta.${h.id}.enlace`, etiqueta: `${h.nombre}: a dónde lleva`, porDefecto: h.enlace },
        ]),
        { clave: "menu.consulta.titulo", etiqueta: "Consulta por WhatsApp: título", porDefecto: "¿No sabés qué llevar?" },
        { clave: "menu.consulta.texto", etiqueta: "Consulta por WhatsApp: texto", porDefecto: "Contanos la obra por WhatsApp" },
      ],
    },
    {
      id: "enlaces",
      titulo: "Los enlaces de la barra y «Más»",
      campos: [
        ...ENLACES_DE_LA_BARRA.flatMap((l) => conEnlace(`menu.barra.${l.id}`, l.nombre, l.nombre, l.enlace)),
        { clave: "menu.mas", etiqueta: "Nombre de «Más»", porDefecto: "Más" },
        ...ENLACES_DE_MAS.flatMap((l) => conEnlace(`menu.mas.${l.id}`, l.nombre, l.nombre, l.enlace)),
      ],
    },
    {
      id: "botones",
      titulo: "Los botones de la derecha",
      campos: [
        { clave: "menu.ayuda", etiqueta: "Asistente", porDefecto: "Ayuda" },
        { clave: "menu.presupuesto", etiqueta: "Pedir presupuesto", porDefecto: "Pedir presupuesto" },
        {
          clave: "menu.presupuesto.mensaje",
          etiqueta: "Pedir presupuesto: mensaje de WhatsApp",
          porDefecto: "Hola! Quería pedir un presupuesto de...",
          ayuda: "Lo que llega escrito en WhatsApp cuando la tienda está apagada.",
        },
        { clave: "menu.ingresar", etiqueta: "Ingresar", porDefecto: "Ingresar" },
        { clave: "menu.mi-cuenta", etiqueta: "Mi cuenta", porDefecto: "Mi cuenta" },
        { clave: "menu.crear-cuenta", etiqueta: "Crear cuenta", porDefecto: "Crear cuenta" },
        { clave: "menu.carrito", etiqueta: "Carrito", porDefecto: "Carrito" },
      ],
    },
    {
      id: "telefono",
      titulo: "El menú del teléfono",
      campos: [
        { clave: "menu.buscar", etiqueta: "Buscador: texto del campo", porDefecto: "¿Qué buscás?" },
        { clave: "menu.buscar.boton", etiqueta: "Buscador: botón", porDefecto: "Buscar" },
        { clave: "menu.telefono.productos", etiqueta: "Título de los productos", porDefecto: "Productos" },
        { clave: "menu.telefono.navegacion", etiqueta: "Título de la navegación", porDefecto: "Navegación" },
        { clave: "menu.telefono.ingresar", etiqueta: "Ingresar", porDefecto: "Ingresar o crear cuenta" },
        { clave: "menu.telefono.crear-cuenta", etiqueta: "Crear cuenta", porDefecto: "Crear una cuenta" },
        { clave: "menu.telefono.tema", etiqueta: "Claro u oscuro", porDefecto: "Tema" },
      ],
    },
  ],
};

/* ------------------------------- el pie ------------------------------- */

/** La columna «Productos» del pie. */
export const PRODUCTOS_DEL_PIE = [
  { id: "techos", texto: "Techos", enlace: "/catalogo?cat=techos" },
  { id: "placas", texto: "Placas", enlace: "/catalogo?cat=placas" },
  { id: "pisos", texto: "Pisos", enlace: "/catalogo?cat=pisos" },
  // Moldava en lugar de Molduras (22/12/2026): todas las molduras son Moldava.
  { id: "moldava", texto: "Moldava", enlace: "/moldava" },
  { id: "ferreteria", texto: "Ferretería", enlace: "/catalogo?cat=ferreteria" },
  { id: "decks", texto: "Pisos deck", enlace: "/catalogo?cat=decks-y-escaleras" },
  { id: "construccion-en-seco", texto: "Construcción en Seco", enlace: "/catalogo?cat=construccion-en-seco" },
] as const;

/**
 * La columna «Navegación» del pie. «presupuesto» sale solo con la tienda
 * prendida, aunque esté a la vista.
 */
export const NAVEGACION_DEL_PIE = [
  { id: "catalogo", texto: "Catálogo", enlace: "/catalogo" },
  { id: "presupuesto", texto: "Pedir presupuesto", enlace: "/carrito" },
  { id: "registro", texto: "Crear una cuenta", enlace: "/registro" },
  { id: "profesionales", texto: "Portal de profesionales", enlace: "/profesionales" },
  { id: "sucursales", texto: "Sucursales", enlace: "/sucursales" },
  { id: "moldava", texto: "Moldava", enlace: "/moldava" },
  { id: "nosotros", texto: "Quiénes somos", enlace: "/nosotros" },
  { id: "contacto", texto: "Contacto", enlace: "/contacto" },
  { id: "preguntas", texto: "Preguntas frecuentes", enlace: "/preguntas-frecuentes" },
  { id: "cambios", texto: "Cambios y devoluciones", enlace: "/cambios-y-devoluciones" },
] as const;

/** Un enlace de una lista: texto, dirección y si se muestra. */
function enlaceDeLista(clave: string, texto: string, enlace: string): CampoEditable[] {
  return [
    ...conEnlace(clave, texto, texto, enlace),
    { clave: `${clave}.mostrar`, etiqueta: `${texto}: se muestra`, porDefecto: "si" },
  ];
}

export const PIE: PaginaEditable = {
  id: "pie",
  titulo: "Pie de página",
  ruta: "/",
  secciones: [
    {
      id: "marca",
      titulo: "Debajo del logo",
      campos: [
        {
          clave: "pie.lema.parrafo",
          etiqueta: "Texto",
          porDefecto: "Desde 1981 abasteciendo a Mar del Plata con los mejores productos de la industria maderera.",
        },
      ],
    },
    {
      id: "productos",
      titulo: "Columna Productos",
      campos: [
        { clave: "pie.productos.titulo", etiqueta: "Título", porDefecto: "Productos" },
        ...PRODUCTOS_DEL_PIE.flatMap((l) => enlaceDeLista(`pie.productos.${l.id}`, l.texto, l.enlace)),
      ],
    },
    {
      id: "navegacion",
      titulo: "Columna Navegación",
      campos: [
        { clave: "pie.navegacion.titulo", etiqueta: "Título", porDefecto: "Navegación" },
        ...NAVEGACION_DEL_PIE.flatMap((l) => enlaceDeLista(`pie.navegacion.${l.id}`, l.texto, l.enlace)),
      ],
    },
    {
      id: "contacto",
      titulo: "Columna Contacto",
      campos: [
        {
          clave: "pie.contacto.titulo",
          etiqueta: "Título",
          porDefecto: "Contacto",
          ayuda: "Las direcciones, el teléfono y el horario son los de cada sucursal (Datos del negocio y sucursales).",
        },
      ],
    },
    {
      id: "abajo",
      titulo: "La última línea",
      campos: [
        {
          clave: "pie.copyright",
          etiqueta: "Derechos",
          porDefecto: "© {anio} Maderera Juan B. Justo. Todos los derechos reservados.",
          ayuda: "{anio} es el año en curso.",
        },
        {
          clave: "pie.iva",
          etiqueta: "Leyenda de los precios",
          porDefecto: "Precios finales con IVA incluido · Ley 27.743",
          ayuda: "La pide la Ley 27.743. Sale solo con la tienda prendida.",
        },
      ],
    },
  ],
};

/* ------------------------ el negocio y las sucursales ------------------------ */

/**
 * Lo editable de una sucursal. El slug, las coordenadas y quién corta son
 * lógica y quedan en `lib/sucursales.ts`.
 *
 * El WhatsApp de la sucursal que atiende el del sitio no va: es el «WhatsApp
 * principal» de Ajustes, que lo pisa en todos lados (`conWhatsappDelSitio`).
 * Ofrecerlo acá sería un campo que no cambia nada.
 */
function seccionDeSucursal(s: (typeof SUCURSALES)[number]): SeccionEditable {
  const c = (campo: string) => `sucursal.${s.slug}.${campo}`;
  return {
    id: `sucursal-${s.slug}`,
    titulo: s.nombre,
    campos: [
      { clave: c("nombre"), etiqueta: "Nombre", porDefecto: s.nombre },
      {
        clave: c("direccion"),
        etiqueta: "Dirección",
        porDefecto: s.direccion,
        ayuda: "Calle y número, una coma y la ciudad: así la lee Google.",
      },
      { clave: c("telefono"), etiqueta: "Teléfono", porDefecto: s.telefono },
      ...(s.slug === SUCURSAL_DEL_WHATSAPP
        ? []
        : [
            {
              clave: c("whatsapp"),
              etiqueta: "WhatsApp",
              porDefecto: s.whatsapp,
              ayuda: "Con el 54 y el 9 adelante, sin espacios: 5492235060817.",
            },
          ]),
      { clave: c("email"), etiqueta: "Correo", porDefecto: s.email ?? "" },
      {
        clave: c("horario"),
        etiqueta: "Horario",
        porDefecto: s.horario,
        ayuda: "Con el formato de siempre (Lun a Vie 8:00-16:00 · Sáb 8:00-12:00), Google lo entiende.",
      },
      { clave: c("mapa.enlace"), etiqueta: "Enlace del mapa (Cómo llegar)", porDefecto: s.mapUrl ?? "" },
      { clave: c("foto.imagen"), etiqueta: "Foto del frente", porDefecto: s.foto?.ruta ?? "/sucursales/casa-central.jpg" },
      { clave: c("servicios.parrafo"), etiqueta: "Qué vas a encontrar", porDefecto: s.servicios, ayuda: "Uno por renglón." },
      { clave: c("destacados.parrafo"), etiqueta: "Destacados", porDefecto: s.destacados, ayuda: "Uno por renglón: van como etiquetas." },
    ],
  };
}

export const NEGOCIO: PaginaEditable = {
  id: "negocio",
  titulo: "Datos del negocio y sucursales",
  ruta: "/sucursales",
  secciones: [
    {
      id: "negocio",
      titulo: "El negocio",
      campos: [
        {
          clave: "negocio.nombre",
          etiqueta: "Nombre del negocio",
          porDefecto: "Maderera Juan B. Justo",
          ayuda: "El que leen Google y los buscadores.",
        },
        { clave: "negocio.email", etiqueta: "Correo de contacto", porDefecto: "info@mjbj.com.ar" },
        { clave: "negocio.facebook.enlace", etiqueta: "Facebook", porDefecto: REDES.facebook },
        { clave: "negocio.instagram.enlace", etiqueta: "Instagram", porDefecto: REDES.instagram },
      ],
    },
    {
      id: "buscadores",
      titulo: "Cómo aparece en Google y al compartir",
      campos: [
        {
          clave: "negocio.titulo",
          etiqueta: "Título del sitio",
          porDefecto: "Maderera Juan B. Justo | Desde 1981 en Mar del Plata",
          ayuda: "El de la pestaña en la portada y el de Google.",
        },
        {
          clave: "negocio.descripcion.parrafo",
          etiqueta: "Descripción para Google",
          porDefecto:
            "Maderera en Mar del Plata desde 1981: techos, placas, pisos, molduras Moldava, ferretería, decks y construcción en seco. Presupuestos sin cargo. Casa Central y Aserradero.",
        },
        {
          clave: "negocio.compartir.parrafo",
          etiqueta: "Descripción al compartir un enlace",
          porDefecto:
            "Más de {anios} años proveyendo madera de calidad. Techos, placas, pisos, molduras, ferretería y más. Presupuestos sin cargo.",
          ayuda: "{anios} son los años desde 1981.",
        },
        {
          clave: "negocio.compartir.imagen",
          etiqueta: "Foto al compartir (de todo el sitio)",
          porDefecto: "/opengraph-image",
          ayuda: "La que sale al mandar un link por WhatsApp o Facebook. Sin cambiar, la tarjeta con la marca.",
        },
        {
          clave: "negocio.compartir-x.parrafo",
          etiqueta: "Descripción al compartir en X (Twitter)",
          porDefecto: "Más de {anios} años proveyendo madera de calidad en Mar del Plata. Presupuestos sin cargo.",
          ayuda: "{anios} son los años desde 1981.",
        },
        {
          clave: "negocio.ficha.parrafo",
          etiqueta: "Descripción del negocio (datos para buscadores)",
          porDefecto:
            "Maderera en Mar del Plata desde 1981. Techos, placas, pisos, molduras Moldava, decks, construcción en seco y ferretería.",
          ayuda: "No se ve en el sitio: es la ficha del negocio que leen Google y los asistentes.",
        },
      ],
    },
    ...SUCURSALES.map(seccionDeSucursal),
  ],
};
