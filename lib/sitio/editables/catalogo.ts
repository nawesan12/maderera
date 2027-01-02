import { TEXTOS_DE_CATEGORIA, TEXTOS_DE_RUBRO } from "@/lib/textos-categorias";
import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * El catálogo, la ficha de producto, el armador de cortes y el stock.
 *
 * **Los textos van en grupos con nombre** (`TARJETA.agregar`, `CORTE.titulo`)
 * y no sueltos por clave: buena parte de estas pantallas son componentes de
 * cliente, que no pueden leer los textos guardados. El servidor resuelve el
 * grupo entero (`resolver`) y el componente lo recibe por props, ya con lo
 * que cambió la clienta; la clave no se escribe dos veces.
 *
 * Los marcadores entre llaves —{producto}, {categoria}, {donde}— se
 * reemplazan al mostrar: la ayuda de cada campo dice cuáles lleva.
 */

/** Los textos de un grupo, ya resueltos, por su nombre. */
export type TextosDe<G extends Record<string, CampoEditable>> = { [K in keyof G]: string };

/** Lee un grupo entero con `tx.t` (del servidor). */
export function resolver<G extends Record<string, CampoEditable>>(t: (clave: string) => string, grupo: G): TextosDe<G> {
  return Object.fromEntries(Object.entries(grupo).map(([k, c]) => [k, t(c.clave)])) as TextosDe<G>;
}

/** Los valores de siempre de un grupo, para lo que se arma sin servidor (pruebas, respaldo). */
export function porDefectoDe<G extends Record<string, CampoEditable>>(grupo: G): TextosDe<G> {
  return resolver((clave) => {
    const c = Object.values(grupo).find((x) => x.clave === clave)!;
    return typeof c.porDefecto === "string" ? c.porDefecto : c.porDefecto.src;
  }, grupo);
}

export { rellenar, renglones } from "./rellenar";

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

const CON_DONDE = "{donde} es dónde se corta (lo dicen las sucursales): «en el Aserradero».";

// --- Catálogo ---

export const CATALOGO = {
  titulo: c("catalogo.titulo", "Título del catálogo entero", "Catálogo"),
  bajadaConTienda: c(
    "catalogo.bajada-con-tienda.parrafo",
    "Bajada, con la tienda prendida",
    "Maderas, placas, molduras y todo lo que necesita tu obra, con precios y disponibilidad al día.",
    "La de una categoría es su descripción del panel; esta va en el catálogo entero.",
  ),
  bajadaSinTienda: c(
    "catalogo.bajada-sin-tienda.parrafo",
    "Bajada, con la tienda apagada",
    "Maderas, placas, molduras y todo lo que necesita tu obra. Elegí la medida y te pasamos el precio por WhatsApp.",
  ),
  migaInicio: c("catalogo.miga-inicio", "Migas: el primer tramo", "Inicio"),
} satisfies Record<string, CampoEditable>;

export const GRILLA = {
  producto: c("catalogo.grilla.producto", "Cantidad: uno", "producto", "Va después del número: «1 producto»."),
  productos: c("catalogo.grilla.productos", "Cantidad: varios", "productos", "«24 productos»."),
  enOferta: c("catalogo.grilla.en-oferta", "Cuántos en oferta", "{n} en oferta", "{n} es la cantidad."),
  marcas: c("catalogo.grilla.marcas", "Rótulo de las marcas", "Marcas"),
  vacioTitulo: c("catalogo.vacio.titulo", "Sin resultados: título", "No encontramos nada así"),
  vacioTexto: c("catalogo.vacio.parrafo", "Sin resultados: texto", "Probá con otra palabra o mirá el catálogo completo."),
  vacioBoton: c("catalogo.vacio.boton", "Sin resultados: botón", "Ver todo el catálogo"),
  vacioWhatsapp: c("catalogo.vacio.whatsapp", "Sin resultados: botón de WhatsApp", "Preguntar por WhatsApp", "Sale cuando se buscó algo y no apareció nada."),
  vacioMensaje: c(
    "catalogo.vacio.mensaje",
    "Sin resultados: mensaje de WhatsApp",
    "Hola! Busco {busqueda} y no lo encontré en el sitio. ¿Lo tienen?",
    "{busqueda} es lo que escribió el cliente.",
  ),
  // «¿Me consiguen tal cosa?» (casos, 65): lo que no apareció se pide y
  // llega al panel como consulta.
  conseguirBoton: c("catalogo.conseguir.boton", "Sin resultados: botón para pedirlo", "Pedinos que lo consigamos"),
  conseguirTitulo: c("catalogo.conseguir.titulo", "Pedirlo: título", "¿Te lo conseguimos?"),
  conseguirNombre: c("catalogo.conseguir.nombre", "Pedirlo: tu nombre", "Tu nombre"),
  conseguirWhatsapp: c("catalogo.conseguir.whatsapp", "Pedirlo: WhatsApp", "WhatsApp"),
  conseguirCorreo: c("catalogo.conseguir.correo", "Pedirlo: correo", "O tu correo"),
  conseguirQue: c("catalogo.conseguir.que", "Pedirlo: qué busca", "Qué buscás"),
  conseguirDetalle: c("catalogo.conseguir.detalle", "Pedirlo: detalle", "Medida, cantidad o marca (si sabés)"),
  conseguirEnviar: c("catalogo.conseguir.enviar", "Pedirlo: botón", "Pedir que lo consigamos"),
  conseguirListo: c("catalogo.conseguir.listo", "Pedirlo: enviado (título)", "¡Listo! Lo buscamos"),
  conseguirListoTexto: c(
    "catalogo.conseguir.listo-texto.parrafo",
    "Pedirlo: enviado (texto)",
    "Te escribimos por {por} cuando sepamos si lo conseguimos.",
    "{por} es «WhatsApp» o «correo», según lo que dejó.",
  ),
  viste: c("catalogo.grilla.viste", "Cuántos se vieron", "Viste {vistos} de {total} productos", "{vistos} y {total} son cantidades."),
  verMas: c("catalogo.grilla.ver-mas", "Botón para ver más", "Ver más productos"),
  tope: c(
    "catalogo.grilla.tope.parrafo",
    "Mensaje cuando ya no se cargan más",
    "Para ver el resto, elegí un rubro o buscá por nombre, marca o medida. Si no lo encontrás, escribinos y lo buscamos nosotros.",
  ),
} satisfies Record<string, CampoEditable>;

export const SOBRE_LA_CATEGORIA = {
  titulo: c("catalogo.sobre.titulo", "Título del texto de abajo", "{titulo} en Mar del Plata", "{titulo} es el título de la categoría."),
  rubrosDe: c("catalogo.sobre.rubros-de", "Rubros de la categoría", "Rubros de {categoria}", "{categoria} es su nombre."),
  teSirve: c("catalogo.sobre.te-sirve", "Título de los enlaces", "También te puede servir"),
  corte: c("catalogo.sobre.corte", "Enlace al corte (en placas)", "Armar un corte a medida"),
  moldava: c("catalogo.sobre.moldava", "Enlace a Moldava (en molduras)", "Conocer la línea Moldava"),
  sucursales: c("catalogo.sobre.sucursales", "Enlace a las sucursales", "Dónde retirar: nuestras sucursales"),
  otras: c("catalogo.sobre.otras", "Título de las otras categorías", "Otras categorías"),
} satisfies Record<string, CampoEditable>;

export const FILTROS = {
  buscar: c("catalogo.filtros.buscar", "Buscador", "Buscar en el catálogo…"),
  ordenar: c("catalogo.filtros.ordenar", "Ordenar", "Ordenar"),
  sugeridos: c("catalogo.filtros.orden-sugeridos", "Orden: sugeridos", "Sugeridos"),
  menorPrecio: c("catalogo.filtros.orden-menor", "Orden: menor precio", "Menor precio"),
  mayorPrecio: c("catalogo.filtros.orden-mayor", "Orden: mayor precio", "Mayor precio"),
  nombre: c("catalogo.filtros.orden-nombre", "Orden: nombre", "Nombre"),
  filtros: c("catalogo.filtros.boton", "Botón de filtros (teléfono)", "Filtros"),
  ofertas: c("catalogo.filtros.ofertas", "Ofertas", "Ofertas"),
  categorias: c("catalogo.filtros.categorias", "Título de las categorías", "Categorías"),
  todoElCatalogo: c("catalogo.filtros.todo", "Todo el catálogo", "Todo el catálogo"),
  rubro: c("catalogo.filtros.rubro", "Título de los rubros", "Rubro"),
  todosLosRubros: c("catalogo.filtros.todos-los-rubros", "Todos los rubros", "Todos los rubros"),
  disponibilidad: c("catalogo.filtros.disponibilidad", "Título de la disponibilidad", "Disponibilidad"),
  todos: c("catalogo.filtros.todos", "Disponibilidad: todos", "Todos los productos"),
  conStock: c("catalogo.filtros.con-stock", "Disponibilidad: con stock", "Solo con stock"),
  limpiar: c("catalogo.filtros.limpiar", "Limpiar filtros", "Limpiar filtros"),
  corteTitulo: c("catalogo.filtros.corte-titulo", "Recuadro del corte: título", "¿No encontrás la medida?"),
  corteTexto: c("catalogo.filtros.corte.parrafo", "Recuadro del corte: texto", "Lo cortamos {donde}. Mandanos el despiece y te cotizamos.", CON_DONDE),
  corteBoton: c("catalogo.filtros.corte-boton", "Recuadro del corte: botón", "Pedir corte a medida"),
} satisfies Record<string, CampoEditable>;

export const AVISO_GREMIO = {
  titulo: c("catalogo.gremio.titulo", "Título", "¿Comprás para tu obra o tu taller?"),
  texto: c(
    "catalogo.gremio.texto.parrafo",
    "Texto",
    "Estos son los precios de público. Si tenés cuenta, {entrar} para ver tu lista y tus precios sin IVA. Si todavía no la tenés, {pedir}.",
    "{entrar} y {pedir} son los dos enlaces de abajo.",
  ),
  entrar: c("catalogo.gremio.entrar", "Enlace para entrar", "entrá"),
  pedir: c("catalogo.gremio.pedir", "Enlace para pedir la cuenta", "pedila acá"),
} satisfies Record<string, CampoEditable>;

export const TARJETA = {
  consultarPrecio: c("catalogo.tarjeta.consultar-precio", "Botón sin precio", "Consultar precio"),
  elegirMedida: c("catalogo.tarjeta.elegir-medida", "Botón con varias medidas", "Elegir medida"),
  agregar: c("catalogo.tarjeta.agregar", "Botón para agregar", "Agregar"),
  desde: c("catalogo.tarjeta.desde", "Antes del precio, con varias medidas", "desde"),
  por: c("catalogo.tarjeta.por", "La unidad de venta", "por {unidad}", "{unidad}: «placa», «m²»…"),
  mensajeUna: c(
    "catalogo.tarjeta.mensaje-una.parrafo",
    "Mensaje de WhatsApp, con una medida",
    "Hola! Quería el precio de {producto} — {medida}.",
    "{producto} y {medida} se completan solos.",
  ),
  mensajeVarias: c(
    "catalogo.tarjeta.mensaje-varias.parrafo",
    "Mensaje de WhatsApp, con varias medidas",
    "Hola! Quería consultar por {producto}.",
    "{producto} se completa solo.",
  ),
} satisfies Record<string, CampoEditable>;

/** Hay o no hay: la ficha, el selector de medidas y /stock dicen lo mismo. */
export const DISPONIBILIDAD = {
  hay: c("catalogo.disponibilidad.hay", "Hay", "Hay"),
  pocas: c("catalogo.disponibilidad.pocas", "Quedan pocas", "Quedan pocas"),
  sinStock: c("catalogo.disponibilidad.sin-stock", "Sin stock", "Sin stock"),
} satisfies Record<string, CampoEditable>;

const AL_DIA = "{aldia} es «con precio final y stock al día» (o la variante sin tienda, de acá abajo).";

export const SEO_CATALOGO = {
  alDiaConTienda: c("catalogo.seo.al-dia-con-tienda", "Frase: con la tienda prendida", "con precio final y stock al día"),
  alDiaSinTienda: c("catalogo.seo.al-dia-sin-tienda", "Frase: con la tienda apagada", "con medidas, fichas y asesoramiento"),
  titulo: c("catalogo.seo.titulo", "Título del catálogo", "Catálogo de maderas, placas y materiales"),
  foto: c("catalogo.compartir.imagen", "Foto al compartir el catálogo", "/og/sitio", "Sin cambiar, va la de todo el sitio. Una categoría y un producto llevan la suya."),
  descripcion: c(
    "catalogo.seo.descripcion.parrafo",
    "Descripción del catálogo",
    "Techos, placas, pisos, molduras, ferretería, decks, construcción en seco y cubiertas, {aldia} en Mar del Plata.",
    AL_DIA,
  ),
  tituloCategoria: c("catalogo.seo.titulo-categoria", "Título de una categoría o rubro", "{nombre} en Mar del Plata", "{nombre} es la categoría o el rubro."),
  cantidad: c(
    "catalogo.seo.cantidad.parrafo",
    "Descripción de una categoría: cuántos hay",
    "{cantidad}{desde}, {aldia} en Casa Central y el Aserradero.",
    `{cantidad} es «24 productos»; {desde}, « desde $ 1.000» si hay precio. ${AL_DIA}`,
  ),
  desde: c("catalogo.seo.desde", "Desde cuánto", " desde {precio}", "Arranca con un espacio. {precio} es el más barato."),
  tituloBusqueda: c("catalogo.seo.titulo-busqueda", "Título de una búsqueda", "Buscar «{busqueda}»"),
  tituloSinFiltro: c("catalogo.seo.titulo-sin-filtro", "Título de las demás páginas", "Catálogo de productos", "Ordenado, filtrado o en la página 2: no se indexa."),
  descripcionSinFiltro: c(
    "catalogo.seo.descripcion-sin-filtro.parrafo",
    "Descripción de las demás páginas",
    "Maderas, placas, molduras, pisos y ferretería {aldia} en Maderera Juan B. Justo, Mar del Plata.",
    AL_DIA,
  ),
  altFoto: c("catalogo.seo.alt-foto", "Texto de la foto para compartir", "{nombre} — Maderera Juan B. Justo"),
} satisfies Record<string, CampoEditable>;

/** Las claves del texto de una categoría (`lib/textos-categorias.ts`). */
export function clavesDeCategoria(slug: string) {
  return {
    titulo: `catalogo.categoria.${slug}.titulo`,
    parrafos: `catalogo.categoria.${slug}.texto.parrafo`,
    incluye: `catalogo.categoria.${slug}.incluye.parrafo`,
  };
}

export const claveDeRubro = (slug: string) => `catalogo.rubro.${slug}.parrafo`;

const seccionesDeCategorias = Object.entries(TEXTOS_DE_CATEGORIA).map(([slug, texto]) => {
  const k = clavesDeCategoria(slug);
  return {
    id: `categoria-${slug}`,
    titulo: `Categoría: ${texto.titulo}`,
    campos: [
      c(k.titulo, "Título", texto.titulo, "El de la cabecera y el del texto de abajo de la grilla."),
      c(
        k.parrafos,
        "Qué es",
        texto.parrafos.join("\n"),
        slug === "placas" ? `Cada renglón es un párrafo. ${CON_DONDE}` : "Cada renglón es un párrafo.",
      ),
      c(k.incluye, "Qué se consigue", texto.incluye.join("\n"), "Un renglón por cada punto de la lista."),
    ],
  };
});

export const PAGINA_CATALOGO: PaginaEditable = {
  id: "catalogo",
  titulo: "Catálogo",
  ruta: "/catalogo",
  secciones: [
    { id: "cabecera", titulo: "Cabecera", campos: Object.values(CATALOGO) },
    ...seccionesDeCategorias,
    {
      id: "rubros",
      titulo: "Textos de los rubros",
      campos: Object.entries(TEXTOS_DE_RUBRO).map(([slug, texto]) =>
        c(claveDeRubro(slug), `Rubro «${slug}»`, texto, "Va debajo del título cuando se mira ese rubro."),
      ),
    },
    { id: "sobre", titulo: "Debajo de la grilla de una categoría", campos: Object.values(SOBRE_LA_CATEGORIA) },
    { id: "grilla", titulo: "La grilla", campos: Object.values(GRILLA) },
    { id: "filtros", titulo: "Buscador y filtros", campos: Object.values(FILTROS) },
    { id: "gremio", titulo: "Aviso de precios de gremio", campos: Object.values(AVISO_GREMIO) },
    { id: "tarjeta", titulo: "Tarjeta de producto", campos: Object.values(TARJETA) },
    { id: "disponibilidad", titulo: "Disponibilidad", campos: Object.values(DISPONIBILIDAD) },
    { id: "seo", titulo: "Para los buscadores", campos: Object.values(SEO_CATALOGO) },
  ],
};

// --- Ficha de producto ---

export const ENTREGA = {
  retiro: c("ficha.entrega.retiro", "Retiro: título", "Retiro sin cargo"),
  retiroConTienda: c("ficha.entrega.retiro-con-tienda", "Retiro, con la tienda prendida", "En Casa Central o en el Aserradero, con el número de pedido."),
  retiroSinTienda: c("ficha.entrega.retiro-sin-tienda", "Retiro, con la tienda apagada", "En Casa Central o en el Aserradero."),
  envio: c("ficha.entrega.envio", "Envío: título", "Envío a domicilio"),
  envioConTienda: c("ficha.entrega.envio-con-tienda", "Envío, con la tienda prendida", "En Mar del Plata y zona. El costo se calcula al finalizar."),
  envioSinTienda: c("ficha.entrega.envio-sin-tienda", "Envío, con la tienda apagada", "En Mar del Plata y zona. Te lo cotizamos junto con el pedido."),
} satisfies Record<string, CampoEditable>;

export const FICHA = {
  migaCatalogo: c("ficha.miga-catalogo", "Migas: el catálogo", "Catálogo"),
  marca: c("ficha.marca", "Antes de la marca", "Marca"),
  mensaje: c(
    "ficha.mensaje.parrafo",
    "Mensaje de WhatsApp precargado",
    "Hola! Me interesa: {producto}. ¿Podrían darme más información?",
    "{producto} se completa solo; abajo va el enlace a la ficha.",
  ),
  // «Compartir» (casos, 62): el menú del teléfono, o WhatsApp y copiar el link.
  compartir: c("ficha.compartir", "Botón para compartir", "Compartir"),
  compartirWhatsapp: c("ficha.compartir.whatsapp", "Compartir: por WhatsApp", "Mandar por WhatsApp"),
  compartirCopiar: c("ficha.compartir.copiar", "Compartir: copiar el link", "Copiar el link"),
  compartirCopiado: c("ficha.compartir.copiado", "Compartir: link copiado", "Link copiado"),
  compartirMensaje: c(
    "ficha.compartir.mensaje",
    "Compartir: mensaje",
    "Mirá {producto} en la Maderera Juan B. Justo:",
    "{producto} se completa solo; después va el link a la ficha.",
  ),
  complementarios: c("ficha.complementarios", "Complementarios: título", "También vas a necesitar"),
  complementariosBajada: c("ficha.complementarios-bajada", "Complementarios: bajada", "Lo que se lleva junto con {producto}.", "{producto} se completa solo."),
  similares: c("ficha.similares", "Similares: título", "Otros productos de {categoria}", "{categoria} se completa sola."),
  alternativas: c("ficha.alternativas", "Similares de otras categorías: título", "Alternativas"),
  verTodos: c("ficha.ver-todos", "Ver todos", "Ver todos"),
} satisfies Record<string, CampoEditable>;

export const SELECTOR = {
  medida: c("ficha.selector.medida", "Título de las medidas", "Medida"),
  opciones: c("ficha.selector.opciones", "Cuántas medidas", "({n} opciones)", "{n} es la cantidad."),
  sinExistencia: c("ficha.selector.sin-existencia", "Medida agotada", "sin existencia"),
  comoLaQueres: c("ficha.selector.como", "Entera o media: título", "Cómo la querés"),
  entera: c("ficha.selector.entera", "Placa entera", "Placa entera"),
  mediaLargo: c("ficha.selector.media-largo", "Media al largo", "Media, al largo"),
  mediaAncho: c("ficha.selector.media-ancho", "Media al ancho", "Media, al ancho"),
  porUnidad: c("ficha.selector.por", "La unidad del precio", "por {unidad}", "{unidad}: «placa», «m²»…"),
  ivaIncluido: c("ficha.selector.iva", "IVA incluido", "IVA incluido"),
  laPlaca: c("ficha.selector.la-placa", "Precio de la placa (por m²)", "la placa"),
  tira: c("ficha.selector.tira", "Lo que se vende por tira", "Tira de {largo} m · {precio} el metro", "{largo} es lo que mide; {precio}, lo que sale el metro."),
  agregar: c("ficha.selector.agregar", "Botón para comprar", "Agregar al carrito"),
  consultarWhatsapp: c("ficha.selector.consultar-whatsapp", "Botón de WhatsApp", "Consultar por WhatsApp"),
  consultarPrecio: c("ficha.selector.consultar-precio", "Botón sin precio (tienda apagada)", "Consultar precio"),
  pedirCotizacion: c("ficha.selector.pedir-cotizacion", "Botón sin precio (tienda prendida)", "Pedir presupuesto"),
  consultarDisponibilidad: c("ficha.selector.consultar-disponibilidad", "Botón sin stock", "Consultar disponibilidad"),
  aPedido: c(
    "ficha.selector.a-pedido.parrafo",
    "Se fabrica a pedido",
    "Se fabrica a pedido, en nuestra planta. Escribinos con la medida y te pasamos el plazo.",
  ),
  aPedidoCorto: c("ficha.selector.a-pedido-corto", "Se fabrica a pedido (tienda apagada)", "Se fabrica a pedido, en nuestra planta."),
  seCotiza: c("ficha.selector.se-cotiza", "Sin precio", "Este producto se cotiza según la medida y el trabajo."),
  sinStock: c("ficha.selector.sin-stock", "Sin stock de la medida", "Ahora mismo no tenemos stock de esta medida."),
  sinMedidas: c("ficha.selector.sin-medidas", "Sin medidas cargadas", "Este producto todavía no tiene medidas cargadas."),
  seVendePor: c("ficha.selector.se-vende-por", "Cómo se vende (tienda apagada)", "Se vende por {unidad}", "{unidad}: «placa», «metro lineal»…"),
  cantidad: c("ficha.selector.cantidad", "Campo de la cantidad", "Cant."),
  pedilaCortada: c("ficha.selector.pedila-cortada", "Botón del corte", "Pedila cortada"),
  codigo: c("ficha.selector.codigo", "El código", "Código {codigo}", "{codigo} es el de la medida."),
  volumen: c(
    "ficha.selector.volumen",
    "Descuento por cantidad (solo profesionales)",
    "−{porcentaje} % llevando {desde} o más",
    "Lo ve quien tiene una lista con descuento por cantidad. {porcentaje} y {desde} salen de su lista.",
  ),
} satisfies Record<string, CampoEditable>;

export const FICHA_TECNICA = {
  titulo: c("ficha.tecnica.titulo", "Título", "Ficha técnica"),
  medida: c("ficha.tecnica.medida", "Columna: medida", "Medida"),
  largo: c("ficha.tecnica.largo", "Columna: largo", "Largo"),
  ancho: c("ficha.tecnica.ancho", "Columna: ancho", "Ancho"),
  espesor: c("ficha.tecnica.espesor", "Columna: espesor", "Espesor"),
  material: c("ficha.tecnica.material", "Columna: material", "Material"),
  color: c("ficha.tecnica.color", "Columna: color", "Color"),
  terminacion: c("ficha.tecnica.terminacion", "Columna: terminación", "Terminación"),
  calidad: c("ficha.tecnica.calidad", "Columna: calidad", "Calidad"),
  usos: c("ficha.tecnica.usos", "Título de los usos", "Usos"),
  cuidados: c("ficha.tecnica.cuidados", "Título de los cuidados", "Cuidados"),
  documentacion: c("ficha.tecnica.documentacion", "Título de los documentos", "Documentación"),
} satisfies Record<string, CampoEditable>;

export const RESENAS = {
  titulo: c("ficha.resenas.titulo", "Título", "Opiniones"),
  bajada: c("ficha.resenas.bajada", "Bajada", "Solo de quien compró el producto y ya lo recibió."),
  una: c("ficha.resenas.una", "Cantidad: una", "opinión"),
  varias: c("ficha.resenas.varias", "Cantidad: varias", "opiniones"),
  vacio: c("ficha.resenas.vacio", "Sin opiniones", "Todavía nadie opinó sobre este producto."),
  vacioInvitacion: c(
    "ficha.resenas.invitacion.parrafo",
    "Sin opiniones: invitación",
    "Si ya lo compraste, contanos qué te pareció desde {cuenta}.",
    "{cuenta} es el enlace de abajo.",
  ),
  vacioEnlace: c("ficha.resenas.enlace", "Enlace a la cuenta", "tu cuenta"),
  verificada: c("ficha.resenas.verificada", "Cada opinión", "Compra verificada"),
} satisfies Record<string, CampoEditable>;

export const SEO_FICHA = {
  titulo: c(
    "ficha.seo.titulo",
    "Título",
    "{producto}{marca} — {categoria} en Mar del Plata",
    "{marca} es « Marca» si el nombre no la dice; si no, nada.",
  ),
  precioUna: c("ficha.seo.precio-una", "Precio, con una medida", "{precio} precio final con IVA."),
  precioVarias: c("ficha.seo.precio-varias", "Precio, con varias medidas", "Desde {precio} precio final con IVA, en {medidas} medidas."),
  entrega: c("ficha.seo.entrega", "Cómo se recibe", "Retiro en Casa Central o el Aserradero, o envío en Mar del Plata."),
} satisfies Record<string, CampoEditable>;

export const PAGINA_FICHA: PaginaEditable = {
  id: "ficha",
  titulo: "Ficha de producto",
  ruta: "/catalogo",
  secciones: [
    { id: "general", titulo: "La ficha", campos: Object.values(FICHA) },
    { id: "selector", titulo: "Medidas, precio y botones", campos: Object.values(SELECTOR) },
    { id: "entrega", titulo: "Retiro y envío", campos: Object.values(ENTREGA) },
    { id: "tecnica", titulo: "Ficha técnica", campos: Object.values(FICHA_TECNICA) },
    { id: "resenas", titulo: "Opiniones", campos: Object.values(RESENAS) },
    { id: "seo", titulo: "Para los buscadores", campos: Object.values(SEO_FICHA) },
  ],
};

// --- Corte a medida ---

export const CORTE_PAGINA = {
  titulo: c("corte.titulo", "Título", "Corte de placas a medida"),
  miga: c("corte.miga", "Migas: esta página", "Corte a medida"),
  sinPlacas: c(
    "corte.sin-placas.parrafo",
    "Sin placas para cortar",
    "Por ahora el corte a medida se cotiza por WhatsApp o en el mostrador. {escribinos} y te pasamos el precio con tu despiece.",
    "{escribinos} es el enlace de abajo, a Contacto.",
  ),
  escribinos: c("corte.escribinos", "Enlace a Contacto", "Escribinos"),
  despiece: c("corte.despiece", "Debajo del armador: despiece en foto o PDF", "¿Tenés el despiece en una foto o un PDF?"),
  despieceBoton: c("corte.despiece.boton", "Botón para mandarlo", "Mandalo por WhatsApp"),
  despieceMensaje: c(
    "corte.despiece.mensaje.parrafo",
    "Mensaje que llega por WhatsApp",
    "Hola! Les mando el despiece para cotizar el corte.",
  ),
  seoTitulo: c("corte.seo.titulo", "Título para los buscadores", "Corte de placas a medida en Mar del Plata"),
  foto: c("corte.compartir.imagen", "Foto al compartir", "/og/sitio", "Sin cambiar, va la de todo el sitio (Datos del negocio). Mejor apaisada."),
  seoDescripcion: c(
    "corte.seo.descripcion.parrafo",
    "Descripción para los buscadores",
    "Armá tu despiece en milímetros, elegí el canto de cada pieza y mirá cómo entra en la placa. Melamina, MDF, fenólicos y tableros cortados {donde}.",
    CON_DONDE,
  ),
} satisfies Record<string, CampoEditable>;

/** Lo que ve el cliente en el armador (`app/(public)/corte/vista.tsx`). */
export const CORTE = {
  titulo: CORTE_PAGINA.titulo,
  mDeCanto: c("corte.barra.canto", "Cifra: metros de canto", "m de canto"),
  total: c("corte.barra.total", "Cifra: total", "total"),
  totalSinIva: c("corte.barra.total-sin-iva", "Cifra: total, para quien ve sin IVA", "total sin IVA"),
  masIva: c("corte.precio.mas-iva", "Junto a un precio sin IVA (profesionales)", "+ IVA"),
  sale: c("corte.barra.sale", "Cifra: cuándo sale si lo encarga hoy", "sale, más o menos"),
  saleMovil: c("corte.barra.sale-movil", "Cuándo sale (teléfono)", "Sale {dia}, más o menos", "{dia} es «hoy», «mañana» o «jue 07/01»."),
  saleHoy: c("corte.barra.sale-hoy", "Cuándo sale: el mismo día", "hoy"),
  saleManana: c("corte.barra.sale-manana", "Cuándo sale: al otro día", "mañana"),
  descargar: c("corte.barra.descargar", "Botón del presupuesto", "Descargar presupuesto"),
  descargarCorto: c("corte.barra.descargar-corto", "Botón del presupuesto (pantalla angosta)", "PDF"),
  whatsapp: c("corte.barra.whatsapp", "Botón de WhatsApp (al pasar el mouse)", "Consultar por WhatsApp"),
  carrito: c("corte.barra.carrito", "Botón del carrito (al pasar el mouse)", "Agregarlo al carrito"),
  seguir: c("corte.barra.seguir", "Retomar el corte anterior", "Seguir con el corte anterior ({n} {medidas})", "{n} es la cantidad; {medidas}, «medida» o «medidas»."),
  otraPlaca: c("corte.placas.otra", "Agregar otra placa", "Otra placa"),
  enviado: c("corte.enviado", "Después de mandarlo o bajarlo: texto", "Listo. En este enlace ves en qué está y aceptás el precio."),
  seguirMiCorte: c("corte.enviado.seguir", "Después de mandarlo o bajarlo: botón", "Seguir mi corte"),
  piezas: c("corte.placas.piezas", "Pestaña: piezas (teléfono)", "Piezas"),
  plano: c("corte.placas.plano", "Pestaña: plano (teléfono)", "Plano"),
  noEntra: c("corte.placas.no-entra", "Una placa con piezas que no entran", "no entra"),
  unaNoEntra: c("corte.plano.una-no-entra", "Aviso: una medida no entra", "Una medida no entra en la placa"),
  variasNoEntran: c("corte.plano.varias-no-entran", "Aviso: varias no entran", "{n} medidas no entran en la placa", "{n} es la cantidad."),
  queComprar: c("corte.plano.que-comprar", "Título de lo que hay que comprar", "Qué comprar"),
  material: c("corte.cuenta.material", "Cuenta: material", "Material"),
  corte: c("corte.cuenta.corte", "Cuenta: corte", "Corte"),
  tapacanto: c("corte.cuenta.tapacanto", "Cuenta: tapacanto", "Tapacanto"),
  totalCuenta: c("corte.cuenta.total", "Cuenta: total", "Total"),
  totalCuentaSinIva: c("corte.cuenta.total-sin-iva", "Cuenta: total, para quien ve sin IVA", "Total sin IVA"),
  conIva: c("corte.cuenta.con-iva", "Cuenta: el total con IVA, para quien ve sin IVA", "Con IVA"),
  placaDe: c("corte.planilla.placa-de", "La medida de la placa", "Placa de {medida}", "{medida} se completa sola."),
  nombre: c("corte.planilla.nombre", "Columna: nombre", "Nombre (opcional)"),
  nombrePieza: c("corte.planilla.nombre-pieza", "Campo del nombre", "Nombre (opcional)"),
  largo: c("corte.planilla.largo", "Columna: largo", "Largo (m)"),
  ancho: c("corte.planilla.ancho", "Columna: ancho", "Ancho (m)"),
  cantidad: c("corte.planilla.cantidad", "Columna: cantidad", "Cant."),
  canto: c("corte.planilla.canto", "Columna: canto", "Canto"),
  veta: c("corte.planilla.veta", "Columna: veta", "Veta"),
  otraMedida: c("corte.planilla.otra-medida", "Agregar otra medida", "Otra medida"),
  tapacantoSinElegir: c("corte.tapacanto.sin-elegir", "Tapacanto: sin elegir", "Tapacanto: sin elegir"),
  tapacantoOtro: c("corte.tapacanto.otro", "Tapacanto: otro", "Otro"),
  tapacantoEjemplo: c("corte.tapacanto.ejemplo", "Tapacanto escrito a mano: ejemplo", "Tapacanto: blanco, o el de la placa"),
  sinCanto: c("corte.canto.sin", "Sin canto", "Sin canto"),
  unLado: c("corte.canto.un-lado", "Un lado", "1 lado"),
  lados: c("corte.canto.lados", "Varios lados", "{n} lados", "{n} es la cantidad."),
  cantoTitulo: c("corte.canto.ayuda", "Cómo se elige el canto", "Tocá cada lado de la pieza para ponerle o sacarle canto."),
  cuatroLados: c("corte.canto.cuatro", "Atajo: los cuatro", "Los 4 lados"),
  dosLargos: c("corte.canto.dos-largos", "Atajo: los dos largos", "Los 2 largos"),
  dosAnchos: c("corte.canto.dos-anchos", "Atajo: los dos anchos", "Los 2 anchos"),
  unLargo: c("corte.canto.un-largo", "Atajo: un largo", "1 largo"),
  ladoLargo: c("corte.canto.lado-largo", "El largo, en el dibujo", "Largo"),
  ladoAncho: c("corte.canto.lado-ancho", "El ancho, en el dibujo", "Ancho"),
  listo: c("corte.canto.listo", "Cerrar el canto", "Listo"),
  aLaVeta: c("corte.veta.a-la-veta", "Botón: a la veta", "A la veta"),
  libre: c("corte.veta.libre", "Botón: libre", "Libre"),
  aLaVetaAyuda: c("corte.veta.a-la-veta-ayuda", "A la veta (al pasar el mouse)", "Va a lo largo de la veta: no se gira"),
  libreAyuda: c("corte.veta.libre-ayuda", "Libre (al pasar el mouse)", "Se puede girar para aprovechar la placa"),
  vetaTitulo: c("corte.veta.titulo", "Qué es la veta: título", "La veta de la placa corre a lo largo."),
  vetaAFavor: c(
    "corte.veta.a-favor.parrafo",
    "Qué es la veta: a la veta",
    "la pieza va con su largo en el mismo sentido que la veta (a favor) y no se gira. Para frentes y laterales con dibujo de madera.",
    "Va después de «A la veta:», en negrita.",
  ),
  vetaLibre: c(
    "corte.veta.libre.parrafo",
    "Qué es la veta: libre",
    "se puede girar para aprovechar mejor la placa, y la veta puede quedar a lo ancho (en contra). Para fondos, estantes ocultos o placas lisas.",
    "Va después de «Libre:», en negrita.",
  ),
  entendido: c("corte.veta.entendido", "Cerrar la explicación", "Entendido"),
} satisfies Record<string, CampoEditable>;

/** El enlace de un corte pedido desde el sitio: en qué está (casos, 29). */
export const SEGUIMIENTO_CORTE = {
  recibido: c("corte.seguimiento.recibido", "Paso: recibido", "Recibido"),
  cotizado: c("corte.seguimiento.cotizado", "Paso: cotizado", "Cotizado"),
  taller: c("corte.seguimiento.taller", "Paso: en el taller", "En el taller"),
  listo: c("corte.seguimiento.listo", "Paso: listo", "Listo"),
  recibidoTexto: c("corte.seguimiento.recibido-texto", "Recibido: texto", "Lo revisamos y te pasamos el precio por acá y por WhatsApp."),
  cotizadoTitulo: c("corte.seguimiento.cotizado-titulo", "Cotizado: título", "El precio de tu corte"),
  aceptar: c("corte.seguimiento.aceptar", "Botón para aceptar", "Aceptar y pedir el corte"),
  pdf: c("corte.seguimiento.pdf", "Botón del presupuesto", "Bajar el presupuesto"),
  aceptado: c("corte.seguimiento.aceptado", "Aceptado: texto", "Aceptaste el precio. Te avisamos cuando entre al taller."),
  tallerTexto: c("corte.seguimiento.taller-texto", "En el taller: texto", "Ya está en el taller. Sale más o menos el {dia}.", "{dia} es el día que se le dijo."),
  tallerSinDia: c("corte.seguimiento.taller-sin-dia", "En el taller, sin día: texto", "Ya está en el taller."),
  listoTexto: c("corte.seguimiento.listo-texto", "Listo: texto", "Ya podés pasar a buscarlo."),
  retirado: c("corte.seguimiento.retirado", "Retirado: texto", "Ya lo retiraste. ¡Gracias!"),
} satisfies Record<string, CampoEditable>;

export const PAGINA_CORTE: PaginaEditable = {
  id: "corte",
  titulo: "Corte a medida",
  ruta: "/corte",
  secciones: [
    { id: "pagina", titulo: "Título y buscadores", campos: Object.values(CORTE_PAGINA) },
    {
      id: "armador",
      titulo: "El armador",
      // El título ya está en la sección de arriba.
      campos: Object.values(CORTE).filter((x) => x !== CORTE_PAGINA.titulo),
    },
    { id: "seguimiento", titulo: "El enlace del corte", campos: Object.values(SEGUIMIENTO_CORTE) },
  ],
};

// --- Stock ---

export const STOCK = {
  titulo: c("stock.titulo", "Título", "Stock en las sucursales"),
  miga: c("stock.miga", "Migas: esta página", "Stock por sucursal"),
  total: c("stock.resumen.total", "Resumen: total", "Total productos"),
  enAmbas: c("stock.resumen.ambas", "Resumen: en las dos", "En ambas sucursales"),
  enTodas: c("stock.resumen.todas", "Resumen: en todas", "En todas las sucursales"),
  solo: c("stock.resumen.solo", "Resumen: solo en una", "Solo {sucursal}", "{sucursal} se completa sola."),
  en: c("stock.resumen.en", "Resumen: con una sola sucursal", "En {sucursal}", "{sucursal} se completa sola."),
  producto: c("stock.columna.producto", "Columna: producto", "Producto"),
  categoria: c("stock.columna.categoria", "Columna: categoría", "Categoría"),
  buscar: c("stock.buscar", "Buscador", "Buscar producto..."),
  todasLasCategorias: c("stock.todas", "Todas las categorías", "Todas las categorías"),
  vacio: c("stock.vacio", "Sin resultados", "No encontramos productos con ese criterio."),
  seoTitulo: c("stock.seo.titulo", "Título para los buscadores", "Stock por sucursal"),
  seoDescripcion: c(
    "stock.seo.descripcion.parrafo",
    "Descripción para los buscadores",
    "Consultá qué hay disponible en Casa Central y en el Aserradero antes de ir: maderas, placas, molduras y ferretería, con el stock al día.",
  ),
} satisfies Record<string, CampoEditable>;

export const PAGINA_STOCK: PaginaEditable = {
  id: "stock",
  titulo: "Stock",
  ruta: "/stock",
  secciones: [{ id: "stock", titulo: "Stock por sucursal", campos: Object.values(STOCK) }],
};

export const PAGINAS_DEL_CATALOGO = [PAGINA_CATALOGO, PAGINA_FICHA, PAGINA_CORTE, PAGINA_STOCK];
