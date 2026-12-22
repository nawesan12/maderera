import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * Lo que faltaba de páginas que ya eran editables (20/12/2026): el calendario
 * de eventos, la ficha de cada sucursal, «Leer más» de las reseñas y la
 * página para dejar de recibir novedades. Cada grupo se suma como sección a
 * su página (paginas.ts, portada.ts) o como página propia.
 */

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

/** Lista o calendario, en /eventos (componente de cliente). */
export const CALENDARIO = {
  lista: c("eventos.vista.lista", "Botón «Lista»", "Lista"),
  calendario: c("eventos.vista.calendario", "Botón «Calendario»", "Calendario"),
  proximos: c("eventos.calendario.proximos", "Referencia: próximos", "Próximos"),
  pasaron: c("eventos.calendario.pasaron", "Referencia: los que pasaron", "Ya pasaron"),
  enElMes: c("eventos.calendario.en-el-mes", "Título de la agenda del mes", "En {mes}", "{mes} es el mes que se ve."),
  verTodoElMes: c("eventos.calendario.ver-todo", "Botón para ver todo el mes", "Ver todo el mes"),
  sinEventosDia: c("eventos.calendario.sin-dia", "Día sin eventos", "Ese día no hay eventos."),
  sinEventosMes: c("eventos.calendario.sin-mes", "Mes sin eventos", "Este mes no hay eventos."),
  mesAnterior: c("eventos.calendario.anterior", "Botón «Mes anterior»", "Mes anterior"),
  mesSiguiente: c("eventos.calendario.siguiente", "Botón «Mes siguiente»", "Mes siguiente"),
  yaPaso: c("eventos.calendario.ya-paso", "Al lado de uno que pasó", "Ya pasó"),
} satisfies Record<string, CampoEditable>;

/** «Leer más» de las reseñas y «Ver más» de la letra chica de la portada. */
export const LEER_MAS = {
  leerMas: c("portada.resenas.leer-mas", "Reseña larga: «Leer más»", "Leer más"),
  leerMenos: c("portada.resenas.leer-menos", "Reseña abierta: «Leer menos»", "Leer menos"),
} satisfies Record<string, CampoEditable>;

export const LETRA_CHICA = {
  verMas: c("portada.pagos.ver-mas", "Letra chica: «Ver más»", "Ver más"),
  verMenos: c("portada.pagos.ver-menos", "Letra chica: «Ver menos»", "Ver menos"),
} satisfies Record<string, CampoEditable>;

/** El listado de sucursales y la ficha de cada una. */
export const SUCURSAL = {
  seoTitulo: c("sucursales.seo.titulo", "Título en Google", "Sucursales en Mar del Plata: dirección, horario y teléfono"),
  seoDescripcion: c(
    "sucursales.seo.descripcion.parrafo",
    "Descripción en Google",
    "Nuestras sucursales en Mar del Plata: {detalle}. Horarios, servicios y contacto directo.",
    "{detalle} es «Casa Central en … y Aserradero en …».",
  ),
  comoLlegar: c("sucursales.como-llegar", "Botón «Cómo llegar»", "Cómo llegar"),
  foto: c("sucursales.compartir.imagen", "Foto al compartir", "/og/sitio", "Sin cambiar, va la de todo el sitio (Datos del negocio). Mejor apaisada."),
  fichaTitulo: c("sucursales.ficha.titulo", "Ficha: título", "Sucursal {nombre}", "{nombre} es el de la sucursal."),
  comoEncontrarnos: c("sucursales.ficha.encontrarnos", "Ficha: título de los datos", "Cómo encontrarnos"),
  llamar: c("sucursales.ficha.llamar", "Ficha: botón para llamar", "Llamar"),
  whatsapp: c("sucursales.ficha.whatsapp", "Ficha: botón de WhatsApp", "WhatsApp"),
  queVasAEncontrar: c("sucursales.ficha.servicios", "Ficha: título de los servicios", "Qué vas a encontrar"),
  antesDeVenir: c(
    "sucursales.ficha.antes",
    "Ficha: antes de venir",
    "Antes de venir, {stock} o mirá el {catalogo}.",
    "{stock} y {catalogo} son los dos enlaces de abajo.",
  ),
  stock: c("sucursales.ficha.stock", "Ficha: enlace al stock", "fijate si hay stock"),
  catalogoConPrecios: c("sucursales.ficha.catalogo-precios", "Ficha: enlace al catálogo (con tienda)", "catálogo con precios"),
  catalogo: c("sucursales.ficha.catalogo", "Ficha: enlace al catálogo (sin tienda)", "catálogo"),
  verMapa: c("sucursales.ficha.ver-mapa", "Ficha: botón para ver el mapa", "Ver el mapa"),
  tambien: c("sucursales.ficha.tambien", "Ficha: las otras sucursales", "También estamos en"),
} satisfies Record<string, CampoEditable>;

export const BAJA = {
  pestana: c("baja.pestana", "Título en la pestaña", "Dejar de recibir novedades"),
  titulo: c("baja.titulo", "Título", "Novedades por correo"),
  para: c("baja.para", "Debajo del título", "Para {correo}", "{correo} es el de quien se da de baja."),
  explicacion: c(
    "baja.explicacion.parrafo",
    "Antes de darse de baja",
    "Si te das de baja, no te mandamos más promociones ni novedades. Los avisos de tus pedidos y tus recibos te siguen llegando.",
  ),
  boton: c("baja.boton", "Botón", "Darme de baja"),
  listo: c("baja.listo", "Ya dado de baja: título", "Listo: no te vamos a mandar más novedades."),
  listoTexto: c("baja.listo-texto", "Ya dado de baja: texto", "Los avisos de tus pedidos y tus recibos te van a seguir llegando."),
  deshacer: c("baja.deshacer", "Ya dado de baja: volver atrás", "Me equivoqué, quiero seguir recibiéndolas"),
  invalido: c("baja.invalido", "Enlace roto: título", "Este enlace no es válido"),
  invalidoTexto: c(
    "baja.invalido-texto.parrafo",
    "Enlace roto: texto",
    "Puede que se haya cortado al copiarlo. Usá el enlace del final de cualquiera de nuestros correos, o escribinos y te damos de baja nosotros.",
  ),
} satisfies Record<string, CampoEditable>;

export const PAGINA_BAJA: PaginaEditable = {
  id: "baja",
  titulo: "Dejar de recibir novedades",
  ruta: "/baja",
  secciones: [{ id: "pantalla", titulo: "La pantalla", campos: Object.values(BAJA) }],
};
