import moldavaEstanteria from "@/lib/sitio/moldava-estanteria.webp";
import moldavaPuntas from "@/lib/sitio/moldava-puntas.webp";
import moldavaContramarcos from "@/lib/sitio/moldava-contramarcos.webp";
import moldavaZocalo from "@/lib/sitio/moldava-zocalo.webp";
import moldavaListones from "@/lib/sitio/moldava-listones.webp";
import moldavaCasilleros from "@/lib/sitio/moldava-casilleros.webp";
import fenolicoBanda from "@/lib/sitio/fenolico-banda.webp";
import galponBanda from "@/lib/sitio/galpon-banda.webp";
import type { CampoEditable, PaginaEditable } from "./tipos";
import { PAGINA_ERROR } from "./error";
import { MOTIVOS } from "@/lib/contacto/consulta";
import { CALENDARIO, SUCURSAL } from "./varios";
import { SUCURSALES } from "@/lib/sucursales";
import { PAGINA_INFORMACION } from "./informacion";

/**
 * Las páginas de contenido del sitio: Moldava, Profesionales, Eventos,
 * Nosotros (lo que no se edita en su propia pantalla), Contacto, Cambios y
 * devoluciones, Documentación, la de «no encontrada» y la de error.
 *
 * Lo que sale de la base (los eventos, las sucursales, los documentos, el
 * relato de Nosotros) se edita en su pantalla y no está acá; los motivos del
 * formulario de contacto viven en Go (backend/internal/contenido/sitio.go).
 *
 * Las claves `{algo}` se reemplazan al mostrar: la ayuda de cada campo dice
 * con qué.
 */

const ALCANCE = "{alcance} es a dónde envía Moldava (hoy, «todo el país»).";
const DONDE = "{donde} es dónde se corta (hoy, «en el Aserradero»).";
const PARRAFO = "Una línea en blanco abre otro párrafo; **así** va en negrita.";
/** «La de todo el sitio» (app/og/sitio): la foto al compartir sin cambiar. */
export const FOTO_DEL_SITIO = "/og/sitio";
export const FOTO_AYUDA = "Sin cambiar, va la de todo el sitio (Datos del negocio). Mejor apaisada.";

/** Título y descripción para Google y al compartir el enlace. */
function buscadores(pagina: string, titulo: string, descripcion: string, ayuda?: string): CampoEditable[] {
  return [
    { clave: `${pagina}.metadata.titulo`, etiqueta: "Título en Google", porDefecto: titulo },
    { clave: `${pagina}.metadata.descripcion.parrafo`, etiqueta: "Descripción en Google", porDefecto: descripcion, ayuda },
    // La foto que sale al compartir el link (casos, 61).
    { clave: `${pagina}.compartir.imagen`, etiqueta: "Foto al compartir", porDefecto: FOTO_DEL_SITIO, ayuda: FOTO_AYUDA },
  ];
}

export const MOLDAVA: PaginaEditable = {
  id: "moldava",
  titulo: "Moldava",
  ruta: "/moldava",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "moldava.encabezado.imagen", etiqueta: "Foto de fondo", porDefecto: moldavaEstanteria },
        { clave: "moldava.encabezado.titulo", etiqueta: "Título", porDefecto: "Moldava" },
        { clave: "moldava.encabezado.bajada.parrafo", etiqueta: "Bajada", porDefecto: "Nuestra línea propia de molduras y listonería en pino finger joint." },
      ],
    },
    {
      id: "catalogo",
      titulo: "Catálogo en PDF",
      campos: [
        { clave: "moldava.catalogo.titulo", etiqueta: "Título", porDefecto: "Catálogo Moldava 2026" },
        { clave: "moldava.catalogo.boton", etiqueta: "Texto del botón", porDefecto: "Descargar el catálogo" },
        {
          clave: "moldava.catalogo.archivo.enlace",
          etiqueta: "El archivo PDF",
          porDefecto: "/moldava/catalogo-moldava-2026.pdf",
          ayuda: "La dirección del PDF que se baja. Si cambia el catálogo, poné la del nuevo.",
        },
        { clave: "moldava.catalogo.dialogo.titulo", etiqueta: "Título de la ventana", porDefecto: "Descargar el catálogo" },
        { clave: "moldava.catalogo.dialogo.nombre", etiqueta: "Etiqueta del nombre", porDefecto: "Nombre" },
        { clave: "moldava.catalogo.dialogo.telefono", etiqueta: "Etiqueta del teléfono", porDefecto: "WhatsApp" },
        { clave: "moldava.catalogo.dialogo.enviar", etiqueta: "Botón para bajarlo", porDefecto: "Descargar" },
        { clave: "moldava.catalogo.dialogo.listo", etiqueta: "Cuando ya se baja", porDefecto: "Listo, ya se está bajando." },
        { clave: "moldava.catalogo.dialogo.de-nuevo", etiqueta: "Botón para bajarlo otra vez", porDefecto: "Bajarlo de nuevo" },
      ],
    },
    {
      id: "lineas",
      titulo: "Líneas principales",
      campos: [
        { clave: "moldava.lineas.titulo", etiqueta: "Título", porDefecto: "Líneas principales" },
        { clave: "moldava.lineas.ver", etiqueta: "Sin productos cargados", porDefecto: "Ver la línea", ayuda: "Lo que dice una línea que todavía no tiene su rubro." },
        { clave: "moldava.lineas.contramarcos.nombre", etiqueta: "Contramarcos: nombre", porDefecto: "Contramarcos" },
        { clave: "moldava.lineas.contramarcos.imagen", etiqueta: "Contramarcos: foto", porDefecto: moldavaContramarcos },
        { clave: "moldava.lineas.contramarcos.alt", etiqueta: "Contramarcos: descripción de la foto", porDefecto: "Contramarco Moldava de pino finger joint" },
        { clave: "moldava.lineas.zocalos.nombre", etiqueta: "Zócalos: nombre", porDefecto: "Zócalos" },
        { clave: "moldava.lineas.zocalos.imagen", etiqueta: "Zócalos: foto", porDefecto: moldavaZocalo },
        { clave: "moldava.lineas.zocalos.alt", etiqueta: "Zócalos: descripción de la foto", porDefecto: "Zócalos y molduras Moldava de pino" },
        { clave: "moldava.lineas.listoneria.nombre", etiqueta: "Listonería: nombre", porDefecto: "Listonería" },
        { clave: "moldava.lineas.listoneria.imagen", etiqueta: "Listonería: foto", porDefecto: moldavaListones },
        { clave: "moldava.lineas.listoneria.alt", etiqueta: "Listonería: descripción de la foto", porDefecto: "Listones Moldava apilados, vistos de punta" },
      ],
    },
    {
      id: "mayorista",
      titulo: "Venta mayorista",
      campos: [
        { clave: "moldava.mayorista.titulo", etiqueta: "Título", porDefecto: "¿Comprás al por mayor?" },
        { clave: "moldava.mayorista.texto", etiqueta: "Texto", porDefecto: "Envíos a {alcance}, con precio mayorista.", ayuda: ALCANCE },
        { clave: "moldava.mayorista.boton", etiqueta: "Botón principal", porDefecto: "Pedir cuenta mayorista" },
        { clave: "moldava.mayorista.enlace", etiqueta: "A dónde lleva el botón principal", porDefecto: "/profesionales" },
        { clave: "moldava.mayorista.whatsapp", etiqueta: "Botón de WhatsApp", porDefecto: "Consultar por WhatsApp" },
        {
          clave: "moldava.mayorista.mensaje.parrafo",
          etiqueta: "Mensaje con el que se abre WhatsApp",
          porDefecto: "Hola! Quería consultar por la línea Moldava y precios mayoristas.",
        },
      ],
    },
    {
      id: "proceso",
      titulo: "La foto y los tres pasos",
      campos: [
        { clave: "moldava.proceso.imagen", etiqueta: "Foto", porDefecto: moldavaPuntas },
        { clave: "moldava.proceso.alt", etiqueta: "Descripción de la foto", porDefecto: "Perfiles Moldava apilados, vistos de punta" },
        { clave: "moldava.proceso.paso1.titulo", etiqueta: "Paso 1: título", porDefecto: "Producción propia" },
        { clave: "moldava.proceso.paso1.detalle", etiqueta: "Paso 1: detalle", porDefecto: "Hecha en nuestra planta." },
        { clave: "moldava.proceso.paso2.titulo", etiqueta: "Paso 2: título", porDefecto: "Sistema Finger Joint" },
        { clave: "moldava.proceso.paso2.detalle", etiqueta: "Paso 2: detalle", porDefecto: "Pino sin nudos, en piezas de 3,05 m." },
        { clave: "moldava.proceso.paso3.titulo", etiqueta: "Paso 3: título", porDefecto: "Mayorista con envíos" },
        { clave: "moldava.proceso.paso3.detalle", etiqueta: "Paso 3: detalle", porDefecto: "Envíos a {alcance}.", ayuda: ALCANCE },
      ],
    },
    {
      id: "linea",
      titulo: "La línea",
      campos: [
        { clave: "moldava.linea.titulo", etiqueta: "Título", porDefecto: "La línea" },
        { clave: "moldava.linea.vacia", etiqueta: "Sin rubros cargados", porDefecto: "Consultanos la línea por WhatsApp." },
        { clave: "moldava.linea.todas", etiqueta: "Enlace a todas", porDefecto: "Ver todas las molduras" },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "moldava",
        "Moldava — molduras y listonería en pino finger joint",
        "Línea propia de Maderera Juan B. Justo: molduras y listonería en pino finger joint, sin nudos, en piezas uniformes de 3,05 m. Venta minorista y mayorista en {alcance}.",
        ALCANCE,
      ),
    },
  ],
};

/** Un paso numerado: título y detalle. */
function paso(prefijo: string, n: number, titulo: string, detalle: string): CampoEditable[] {
  return [
    { clave: `${prefijo}.paso${n}.titulo`, etiqueta: `Paso ${n}: título`, porDefecto: titulo },
    { clave: `${prefijo}.paso${n}.detalle`, etiqueta: `Paso ${n}: detalle`, porDefecto: detalle },
  ];
}

/** Una pregunta frecuente, con su respuesta y si se muestra. */
function pregunta(n: number, preguntaTexto: string, respuesta: string): CampoEditable[] {
  const p = `profesionales.preguntas.p${n}`;
  return [
    { clave: `${p}.pregunta`, etiqueta: `Pregunta ${n}`, porDefecto: preguntaTexto },
    { clave: `${p}.respuesta.parrafo`, etiqueta: `Respuesta ${n}`, porDefecto: respuesta },
    { clave: `${p}.mostrar`, etiqueta: `Mostrar la pregunta ${n}`, porDefecto: "si" },
  ];
}

/** Un acceso del panel del profesional: título y detalle. */
function atajo(clave: string, nombre: string, titulo: string, detalle: string, ayuda?: string): CampoEditable[] {
  const p = `profesionales.panel.${clave}`;
  return [
    { clave: `${p}.titulo`, etiqueta: `${nombre}: título`, porDefecto: titulo },
    { clave: `${p}.detalle`, etiqueta: `${nombre}: detalle`, porDefecto: detalle, ayuda },
  ];
}

export const PROFESIONALES: PaginaEditable = {
  id: "profesionales",
  titulo: "Profesionales",
  ruta: "/profesionales",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "profesionales.encabezado.imagen", etiqueta: "Foto de fondo", porDefecto: fenolicoBanda },
        { clave: "profesionales.encabezado.titulo", etiqueta: "Título", porDefecto: "Cuenta profesional" },
        {
          clave: "profesionales.encabezado.bajada-con-tienda",
          etiqueta: "Bajada con la tienda prendida",
          porDefecto: "Precios de gremio, cuenta corriente y presupuestos para la obra.",
        },
        {
          clave: "profesionales.encabezado.bajada-sin-tienda",
          etiqueta: "Bajada con la tienda apagada",
          porDefecto: "Cuenta corriente y presupuestos para la obra.",
        },
        {
          clave: "profesionales.encabezado.saludo",
          etiqueta: "Bajada para el profesional ya aprobado",
          porDefecto: "Hola {nombre}, tu cuenta está activa.",
          ayuda: "{nombre} es el nombre del cliente.",
        },
      ],
    },
    {
      id: "beneficios",
      titulo: "Beneficios",
      campos: [
        { clave: "profesionales.beneficios.titulo", etiqueta: "Título", porDefecto: "Beneficios de crear tu cuenta mayorista" },
        {
          clave: "profesionales.beneficios.precios",
          etiqueta: "Beneficio: listas de precios",
          porDefecto: "Listas de precios mayoristas vigentes",
          ayuda: "Sale solo si el profesional va a ver precios (tienda prendida o la regla de precios sin tienda).",
        },
        { clave: "profesionales.beneficios.cuenta", etiqueta: "Beneficio: cuenta corriente", porDefecto: "Cuenta corriente" },
        { clave: "profesionales.beneficios.eventos", etiqueta: "Beneficio: eventos", porDefecto: "Eventos exclusivos" },
      ],
    },
    {
      id: "como-funciona",
      titulo: "Cómo funciona",
      campos: [
        { clave: "profesionales.como.titulo", etiqueta: "Título", porDefecto: "Cómo funciona" },
        ...paso("profesionales.como", 1, "Pedís la cuenta", "Tres pasos, dos minutos."),
        ...paso("profesionales.como", 2, "La revisamos", "Un asesor mira cada pedido."),
        ...paso("profesionales.como", 3, "Entrás", "Te llega un link para activar la cuenta."),
      ],
    },
    {
      id: "preguntas",
      titulo: "Preguntas frecuentes",
      campos: [
        { clave: "profesionales.preguntas.titulo", etiqueta: "Título", porDefecto: "Preguntas frecuentes" },
        ...pregunta(
          1,
          "¿Quién puede pedirla?",
          "Arquitectos, constructoras, carpinteros, diseñadores, instaladores y quien compre seguido para obra o taller.",
        ),
        ...pregunta(2, "¿Necesito CUIT?", "No. Con DNI entrás igual; con CUIT además te facturamos A."),
        ...pregunta(
          3,
          "¿Cómo pago con cuenta corriente?",
          "El límite se acuerda al aprobar la cuenta. Ves el saldo y cada movimiento desde tu cuenta.",
        ),
        ...pregunta(4, "¿Tiene costo?", "No. La cuenta profesional es sin cargo."),
      ],
    },
    {
      id: "pedir",
      titulo: "Pedí tu cuenta (formulario)",
      campos: [
        { clave: "profesionales.pedir.titulo", etiqueta: "Título", porDefecto: "Pedí tu cuenta" },
        { clave: "profesionales.pedir.ya-tengo", etiqueta: "Para quien ya tiene cuenta", porDefecto: "¿Ya tenés cuenta?" },
        { clave: "profesionales.pedir.entrar", etiqueta: "Botón para entrar", porDefecto: "Entrar" },
        { clave: "profesionales.formulario.paso1", etiqueta: "Paso 1", porDefecto: "Vos" },
        { clave: "profesionales.formulario.paso2", etiqueta: "Paso 2", porDefecto: "Tu trabajo" },
        { clave: "profesionales.formulario.paso3", etiqueta: "Paso 3", porDefecto: "Contacto" },
        { clave: "profesionales.formulario.nombre", etiqueta: "Etiqueta del nombre", porDefecto: "Nombre y apellido" },
        { clave: "profesionales.formulario.documento", etiqueta: "Etiqueta del documento", porDefecto: "DNI o CUIT" },
        { clave: "profesionales.formulario.documento-ayuda", etiqueta: "Ayuda del documento", porDefecto: "Con DNI la factura sale B." },
        { clave: "profesionales.formulario.empresa", etiqueta: "Etiqueta de la empresa", porDefecto: "Empresa (opcional)" },
        { clave: "profesionales.formulario.rubro", etiqueta: "Pregunta del rubro", porDefecto: "A qué te dedicás" },
        { clave: "profesionales.formulario.rubro.arquitecto", etiqueta: "Rubro: arquitectura", porDefecto: "Arquitectura" },
        { clave: "profesionales.formulario.rubro.constructora", etiqueta: "Rubro: constructora", porDefecto: "Constructora" },
        { clave: "profesionales.formulario.rubro.carpintero", etiqueta: "Rubro: carpintería", porDefecto: "Carpintería y mueblería" },
        { clave: "profesionales.formulario.rubro.disenador", etiqueta: "Rubro: diseño", porDefecto: "Diseño de interiores" },
        { clave: "profesionales.formulario.rubro.woodframer", etiqueta: "Rubro: wood frame", porDefecto: "Wood frame" },
        { clave: "profesionales.formulario.rubro.instalador", etiqueta: "Rubro: instalación", porDefecto: "Instalación" },
        { clave: "profesionales.formulario.rubro.otro", etiqueta: "Rubro: otro", porDefecto: "Otro" },
        { clave: "profesionales.formulario.red", etiqueta: "Etiqueta de la red social", porDefecto: "Instagram o web (opcional)" },
        { clave: "profesionales.formulario.red-ejemplo", etiqueta: "Ejemplo de la red social", porDefecto: "@tutaller" },
        { clave: "profesionales.formulario.volumen", etiqueta: "Etiqueta de lo que compra", porDefecto: "Qué comprás habitualmente (opcional)" },
        { clave: "profesionales.formulario.volumen-ejemplo", etiqueta: "Ejemplo de lo que compra", porDefecto: "Placas y molduras, unas 40 por mes" },
        { clave: "profesionales.formulario.email", etiqueta: "Etiqueta del correo", porDefecto: "Correo" },
        { clave: "profesionales.formulario.telefono", etiqueta: "Etiqueta del teléfono", porDefecto: "WhatsApp" },
        { clave: "profesionales.formulario.mensaje", etiqueta: "Etiqueta del mensaje", porDefecto: "Algo más (opcional)" },
        { clave: "profesionales.formulario.seguir", etiqueta: "Botón para seguir", porDefecto: "Seguir" },
        { clave: "profesionales.formulario.enviar", etiqueta: "Botón para mandarlo", porDefecto: "Pedir mi cuenta" },
        { clave: "profesionales.formulario.listo", etiqueta: "Al mandarlo", porDefecto: "Recibimos tu solicitud" },
      ],
    },
    {
      id: "solicitud",
      titulo: "La solicitud ya mandada",
      campos: [
        { clave: "profesionales.solicitud.revisando.titulo", etiqueta: "En revisión: título", porDefecto: "Estamos revisando tu solicitud" },
        {
          clave: "profesionales.solicitud.revisando.texto",
          etiqueta: "En revisión: texto",
          porDefecto: "La recibimos el {fecha}. Un asesor la está mirando.",
          ayuda: "{fecha} es el día en que la mandó.",
        },
        {
          clave: "profesionales.solicitud.revisando.precios",
          etiqueta: "En revisión: aviso de precios",
          porDefecto: "Al habilitarte, los precios cambian solos.",
          ayuda: "Sale solo con la tienda prendida.",
        },
        { clave: "profesionales.solicitud.rechazada.titulo", etiqueta: "Rechazada: título", porDefecto: "Sobre tu solicitud" },
        {
          clave: "profesionales.solicitud.rechazada.texto",
          etiqueta: "Rechazada: texto",
          porDefecto: "Por ahora no pudimos habilitarte el acceso.",
          ayuda: "Después va el motivo que se cargó al rechazarla, si hay.",
        },
        {
          clave: "profesionales.solicitud.rechazada.ayuda.parrafo",
          etiqueta: "Rechazada: ayuda",
          porDefecto: "Si creés que hay un error, escribinos: la mayoría de los casos se resuelven hablando.",
        },
        { clave: "profesionales.solicitud.rechazada.boton", etiqueta: "Rechazada: botón", porDefecto: "Hablar con un asesor" },
      ],
    },
    {
      id: "capacitaciones",
      titulo: "Próximas capacitaciones",
      campos: [
        { clave: "profesionales.capacitaciones.titulo", etiqueta: "Título", porDefecto: "Próximas capacitaciones" },
        { clave: "profesionales.capacitaciones.todas", etiqueta: "Enlace a todas", porDefecto: "Ver todas" },
        { clave: "profesionales.capacitaciones.sin-cargo", etiqueta: "Evento gratis", porDefecto: "Sin cargo" },
        { clave: "profesionales.capacitaciones.sin-cupo", etiqueta: "Sin lugares", porDefecto: "Sin cupo" },
      ],
    },
    {
      id: "hablar",
      titulo: "¿Preferís hablar con alguien?",
      campos: [
        { clave: "profesionales.hablar.titulo", etiqueta: "Título", porDefecto: "¿Preferís hablar con alguien?" },
        { clave: "profesionales.hablar.texto", etiqueta: "Texto", porDefecto: "Escribinos por WhatsApp y te asignamos un asesor." },
        { clave: "profesionales.hablar.boton", etiqueta: "Botón de WhatsApp", porDefecto: "Escribir por WhatsApp" },
      ],
    },
    {
      id: "panel",
      titulo: "Panel del profesional aprobado",
      campos: [
        ...atajo("catalogo", "Precios", "Tus precios en el catálogo", "Los precios que ves ya son los tuyos."),
        {
          clave: "profesionales.panel.catalogo.detalle-con-lista",
          etiqueta: "Precios: detalle con lista asignada",
          porDefecto: "Estás viendo {lista}.",
          ayuda: "{lista} es el nombre de su lista de precios («la lista Gremio»).",
        },
        ...atajo(
          "cuenta",
          "Cuenta corriente",
          "Cuenta corriente",
          "Consultanos para habilitarla.",
          "Sale cuando todavía no tiene límite; con límite se ve su saldo.",
        ),
        ...atajo("presupuesto", "Presupuesto", "Presupuesto express", "Mandá la lista de la obra."),
        ...atajo("corte", "Corte", "Corte a medida", "Armá el despiece y lo cortamos {donde}.", DONDE),
        ...atajo("pedidos", "Pedidos", "Tus pedidos", "En qué está cada uno."),
        ...atajo("presupuestos", "Presupuestos", "Tus presupuestos", "Los que pediste y los que te pasamos."),
        ...atajo("capacitaciones", "Capacitaciones", "Capacitaciones", "Las próximas fechas."),
        ...atajo("lista", "Lista en PDF", "Tu lista de precios en PDF", "Con tus precios y la fecha de vigencia, para cotizar la obra."),
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "profesionales",
        "Portal de profesionales: cuenta corriente y presupuestos para la obra",
        "Cuenta corriente y presupuestos para la obra para arquitectos, constructoras y carpinteros de Mar del Plata.",
      ),
    },
  ],
};

export const EVENTOS: PaginaEditable = {
  id: "eventos",
  titulo: "Eventos",
  ruta: "/eventos",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "eventos.encabezado.titulo", etiqueta: "Título", porDefecto: "Capacitaciones y eventos" },
        { clave: "eventos.encabezado.bajada.parrafo", etiqueta: "Bajada", porDefecto: "Jornadas en la sucursal, con cupo limitado." },
      ],
    },
    {
      id: "vacio",
      titulo: "Sin próximas fechas",
      campos: [
        { clave: "eventos.vacio.titulo", etiqueta: "Título", porDefecto: "Pronto hay nuevas fechas" },
        { clave: "eventos.vacio.con-pasados", etiqueta: "Texto si hay eventos pasados", porDefecto: "Mientras tanto, mirá cómo fueron las anteriores." },
        { clave: "eventos.vacio.sin-pasados", etiqueta: "Texto si no hay ninguno", porDefecto: "Escribinos y te avisamos cuando abra la inscripción." },
        { clave: "eventos.vacio.boton", etiqueta: "Botón de WhatsApp", porDefecto: "Avisame" },
        {
          clave: "eventos.vacio.mensaje.parrafo",
          etiqueta: "Mensaje con el que se abre WhatsApp",
          porDefecto: "Hola, quiero enterarme de las próximas capacitaciones.",
        },
      ],
    },
    {
      id: "tarjetas",
      titulo: "Las tarjetas",
      campos: [
        { clave: "eventos.asi-fueron", etiqueta: "Título de los que ya pasaron", porDefecto: "Así fueron" },
        { clave: "eventos.tarjeta.sin-cargo", etiqueta: "Evento gratis", porDefecto: "Sin cargo" },
        { clave: "eventos.tarjeta.sin-lugares", etiqueta: "Sin lugares", porDefecto: "Sin lugares" },
        { clave: "eventos.tarjeta.un-lugar", etiqueta: "Queda un lugar", porDefecto: "Queda 1 lugar" },
        { clave: "eventos.tarjeta.lugares", etiqueta: "Quedan varios lugares", porDefecto: "{n} lugares", ayuda: "{n} es cuántos quedan." },
        { clave: "eventos.tarjeta.profesionales", etiqueta: "Solo para profesionales", porDefecto: "Profesionales" },
      ],
    },
    {
      id: "ficha",
      titulo: "La ficha de un evento",
      campos: [
        { clave: "eventos.ficha.volver", etiqueta: "Volver a la lista", porDefecto: "Todas las capacitaciones" },
        { clave: "eventos.ficha.cuando", etiqueta: "«Cuándo»", porDefecto: "Cuándo" },
        { clave: "eventos.ficha.donde", etiqueta: "«Dónde»", porDefecto: "Dónde" },
        { clave: "eventos.ficha.lugares", etiqueta: "«Lugares»", porDefecto: "Lugares" },
        { clave: "eventos.ficha.agotado", etiqueta: "Sin lugares", porDefecto: "Sin lugares disponibles" },
        {
          clave: "eventos.ficha.quedan",
          etiqueta: "Lugares que quedan",
          porDefecto: "Quedan {lugares} de {cupo}",
          ayuda: "{lugares} son los libres y {cupo}, el total.",
        },
        { clave: "eventos.ficha.calendario", etiqueta: "Botón del calendario", porDefecto: "Agregar a mi calendario" },
      ],
    },
    {
      id: "anotarse",
      titulo: "Anotarse",
      campos: [
        { clave: "eventos.anotarse.titulo", etiqueta: "Título (gratis)", porDefecto: "Anotate" },
        { clave: "eventos.anotarse.titulo-pago", etiqueta: "Título (pago)", porDefecto: "Anotate por {precio}", ayuda: "{precio} es lo que cuesta." },
        { clave: "eventos.anotarse.detalle", etiqueta: "Detalle (gratis)", porDefecto: "Sin cargo. Te confirmamos por correo." },
        { clave: "eventos.anotarse.detalle-pago", etiqueta: "Detalle (pago)", porDefecto: "Te llevamos al pago y confirmamos el lugar al acreditarse." },
        { clave: "eventos.anotarse.nombre", etiqueta: "Etiqueta del nombre", porDefecto: "Nombre y apellido" },
        { clave: "eventos.anotarse.email", etiqueta: "Etiqueta del correo", porDefecto: "Correo" },
        { clave: "eventos.anotarse.telefono", etiqueta: "Etiqueta del teléfono", porDefecto: "Teléfono" },
        { clave: "eventos.anotarse.boton", etiqueta: "Botón (gratis)", porDefecto: "Anotarme" },
        { clave: "eventos.anotarse.boton-pago", etiqueta: "Botón (pago)", porDefecto: "Anotarme y pagar" },
        { clave: "eventos.anotarse.enviando", etiqueta: "Mientras anota (gratis)", porDefecto: "Anotando…" },
        { clave: "eventos.anotarse.enviando-pago", etiqueta: "Mientras abre el pago", porDefecto: "Abriendo el pago…" },
        { clave: "eventos.anotarse.prueba", etiqueta: "Aviso de cobros de prueba", porDefecto: "Los cobros están en modo de prueba: no se mueve plata." },
        { clave: "eventos.anotarse.por-whatsapp", etiqueta: "Pago sin cobro online", porDefecto: "Anotarme por WhatsApp" },
        { clave: "eventos.anotarse.anotado", etiqueta: "Ya anotado: título", porDefecto: "Ya estás anotado" },
        {
          clave: "eventos.anotarse.anotado-texto",
          etiqueta: "Ya anotado: texto",
          porDefecto: "Te esperamos. Si no vas a poder venir, avisanos así le damos el lugar a otra persona.",
        },
        { clave: "eventos.anotarse.no-voy", etiqueta: "Ya anotado: botón para liberar el lugar", porDefecto: "No voy a poder ir" },
        { clave: "eventos.anotarse.no-voy-confirmar", etiqueta: "Ya anotado: confirmar que no va", porDefecto: "Sí, liberar mi lugar" },
        { clave: "eventos.anotarse.reservado", etiqueta: "Reservado sin pagar: título", porDefecto: "Tenés el lugar reservado" },
        {
          clave: "eventos.anotarse.reservado-texto",
          etiqueta: "Reservado sin pagar: texto",
          porDefecto: "Nos falta recibir el pago para confirmarlo. Si quedó a medias, escribinos y lo resolvemos.",
        },
        { clave: "eventos.anotarse.profesionales", etiqueta: "Solo profesionales: título", porDefecto: "Es para clientes profesionales" },
        { clave: "eventos.anotarse.profesionales-texto", etiqueta: "Solo profesionales: texto", porDefecto: "Pedí tu acceso al portal y te anotamos." },
        { clave: "eventos.anotarse.profesionales-boton", etiqueta: "Solo profesionales: botón", porDefecto: "Pedir acceso" },
        { clave: "eventos.anotarse.profesionales-entrar", etiqueta: "Solo profesionales: botón para entrar", porDefecto: "Ya tengo cuenta" },
        { clave: "eventos.anotarse.agotado", etiqueta: "Agotado: título", porDefecto: "Se agotaron los lugares" },
        {
          clave: "eventos.anotarse.agotado-texto",
          etiqueta: "Agotado: texto",
          porDefecto: "Escribinos por WhatsApp y te avisamos si se libera alguno o si repetimos la fecha.",
        },
        { clave: "eventos.anotarse.agotado-boton", etiqueta: "Agotado: botón", porDefecto: "Avísenme si hay lugar" },
        {
          clave: "eventos.anotarse.pago-mensaje",
          etiqueta: "Con precio y sin pago en línea: mensaje de WhatsApp",
          porDefecto: "Hola, quiero anotarme en «{evento}».",
          ayuda: "{evento} se completa solo.",
        },
        {
          clave: "eventos.anotarse.agotado-mensaje",
          etiqueta: "Agotado: mensaje de WhatsApp",
          porDefecto: "Hola, ¿me avisan si se libera un lugar en «{evento}»?",
          ayuda: "{evento} se completa solo.",
        },
      ],
    },
    {
      id: "pasado",
      titulo: "La ficha de un evento que ya pasó",
      campos: [
        { clave: "eventos.pasado.volver", etiqueta: "Volver a la lista", porDefecto: "Capacitaciones y eventos" },
        { clave: "eventos.pasado.etiqueta", etiqueta: "Etiqueta", porDefecto: "Así fue" },
        { clave: "eventos.pasado.fotos", etiqueta: "Título de la galería", porDefecto: "Las fotos" },
        { clave: "eventos.pasado.perdiste.titulo", etiqueta: "Cierre: título", porDefecto: "¿Te lo perdiste?" },
        { clave: "eventos.pasado.perdiste.texto", etiqueta: "Cierre: texto", porDefecto: "Mirá las próximas fechas o pedinos que lo repitamos." },
        { clave: "eventos.pasado.proximas", etiqueta: "Cierre: botón", porDefecto: "Próximas fechas" },
        { clave: "eventos.pasado.escribinos", etiqueta: "Cierre: botón de WhatsApp", porDefecto: "Escribinos" },
        {
          clave: "eventos.pasado.mensaje.parrafo",
          etiqueta: "Mensaje con el que se abre WhatsApp",
          porDefecto: "Hola, me interesa que repitan «{titulo}».",
          ayuda: "{titulo} es el nombre del evento.",
        },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: [
        ...buscadores(
          "eventos",
          "Capacitaciones y eventos en Mar del Plata",
          "Capacitaciones, charlas técnicas y jornadas de Maderera Juan B. Justo en Mar del Plata, para profesionales y para quien hace su propia obra. Inscripción online y fotos de las que ya pasaron.",
        ),
        {
          clave: "eventos.metadata.titulo-pasado",
          etiqueta: "Título en Google de un evento que ya pasó",
          porDefecto: "Así fue: {titulo}",
          ayuda: "{titulo} es el nombre del evento.",
        },
        {
          clave: "eventos.metadata.descripcion-proximo.parrafo",
          etiqueta: "Descripción en Google de un evento sin resumen",
          porDefecto: "{titulo}: capacitación de Maderera Juan B. Justo en Mar del Plata. Inscripción online.",
          ayuda: "{titulo} es el nombre del evento. Con resumen, va el resumen.",
        },
        {
          clave: "eventos.metadata.descripcion-pasado.parrafo",
          etiqueta: "Descripción en Google de un evento que ya pasó, sin resumen",
          porDefecto: "{titulo}: las fotos y cómo fue la jornada de Maderera Juan B. Justo en Mar del Plata.",
          ayuda: "{titulo} es el nombre del evento. Con resumen, va el resumen.",
        },
      ],
    },
    { id: "calendario", titulo: "Lista y calendario", campos: Object.values(CALENDARIO), ruta: "/eventos?vista=calendario" },
  ],
};

export const NOSOTROS_FIJO: PaginaEditable = {
  id: "nosotros",
  titulo: "Nosotros",
  ruta: "/nosotros",
  secciones: [
    {
      id: "donde",
      titulo: "Dónde estamos",
      campos: [
        { clave: "nosotros.donde.titulo", etiqueta: "Título", porDefecto: "Dónde estamos" },
        { clave: "nosotros.donde.como-llegar", etiqueta: "Botón del mapa", porDefecto: "Cómo llegar" },
        { clave: "nosotros.donde.whatsapp", etiqueta: "Botón de WhatsApp", porDefecto: "WhatsApp" },
      ],
    },
    {
      id: "moldava",
      titulo: "El bloque de Moldava",
      campos: [
        { clave: "nosotros.moldava.etiqueta", etiqueta: "Etiqueta", porDefecto: "Línea propia" },
        { clave: "nosotros.moldava.titulo", etiqueta: "Título", porDefecto: "Moldava" },
        {
          clave: "nosotros.moldava.texto.parrafo",
          etiqueta: "Texto",
          porDefecto:
            "Molduras y listonería en pino finger joint, fabricadas en nuestra planta, sin nudos. Venta minorista y mayorista en {alcance}.",
          ayuda: ALCANCE,
        },
        { clave: "nosotros.moldava.boton", etiqueta: "Texto del botón", porDefecto: "Conocer Moldava" },
        { clave: "nosotros.moldava.enlace", etiqueta: "A dónde lleva el botón", porDefecto: "/moldava" },
        { clave: "nosotros.moldava.imagen", etiqueta: "Foto", porDefecto: moldavaCasilleros },
        { clave: "nosotros.moldava.alt", etiqueta: "Descripción de la foto", porDefecto: "La estantería de molduras Moldava" },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "nosotros",
        "Quiénes somos",
        "Maderera Juan B. Justo: empresa familiar de Mar del Plata. Casa Central y Aserradero, corte a medida y Moldava, nuestra marca propia de molduras.",
      ),
    },
  ],
};

/** Un atajo de Contacto: título, detalle y a dónde lleva. */
function atajoDeContacto(clave: string, nombre: string, titulo: string, detalle: string, enlace: string, ayuda?: string): CampoEditable[] {
  const p = `contacto.atajos.${clave}`;
  return [
    { clave: `${p}.titulo`, etiqueta: `${nombre}: título`, porDefecto: titulo },
    { clave: `${p}.detalle`, etiqueta: `${nombre}: detalle`, porDefecto: detalle, ayuda },
    { clave: `${p}.enlace`, etiqueta: `${nombre}: a dónde lleva`, porDefecto: enlace },
  ];
}

export const CONTACTO: PaginaEditable = {
  id: "contacto",
  titulo: "Contacto",
  ruta: "/contacto",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "contacto.encabezado.titulo", etiqueta: "Título", porDefecto: "Contacto" },
        {
          clave: "contacto.encabezado.bajada.parrafo",
          etiqueta: "Bajada",
          porDefecto: "Escribinos, llamanos o pasá por el local. Te contestamos el mismo día hábil.",
        },
      ],
    },
    {
      id: "atajos",
      titulo: "Atajos",
      campos: [
        ...atajoDeContacto(
          "presupuesto",
          "Presupuesto",
          "Pedir un presupuesto",
          "Armá la lista y te pasamos el precio con validez.",
          "/carrito",
        ),
        ...atajoDeContacto(
          "corte",
          "Corte",
          "Pedir un corte a medida",
          "Cargá el despiece, mirá el plano y lo cortamos {donde}.",
          "/corte",
          DONDE,
        ),
        ...atajoDeContacto("stock", "Disponibilidad", "Ver disponibilidad", "Qué hay en cada sucursal antes de venir.", "/stock"),
        { clave: "contacto.sucursal.whatsapp", etiqueta: "En cada sucursal: enlace de WhatsApp", porDefecto: "Escribir por WhatsApp" },
      ],
    },
    {
      id: "formulario",
      titulo: "Formulario",
      campos: [
        { clave: "contacto.formulario.titulo", etiqueta: "Título", porDefecto: "Escribinos" },
        { clave: "contacto.formulario.motivo", etiqueta: "Pregunta del motivo", porDefecto: "¿Sobre qué nos consultás?" },
        ...MOTIVOS.map((m) => ({
          clave: `contacto.formulario.motivo.${m.valor}`,
          etiqueta: `Motivo: ${m.etiqueta.toLowerCase()}`,
          porDefecto: m.etiqueta,
        })),
        { clave: "contacto.formulario.nombre", etiqueta: "Etiqueta del nombre", porDefecto: "Nombre completo" },
        { clave: "contacto.formulario.nombre-ejemplo", etiqueta: "Ejemplo del nombre", porDefecto: "Tu nombre" },
        { clave: "contacto.formulario.telefono", etiqueta: "Etiqueta del WhatsApp", porDefecto: "WhatsApp" },
        { clave: "contacto.formulario.email", etiqueta: "Etiqueta del correo", porDefecto: "Correo" },
        { clave: "contacto.formulario.mensaje", etiqueta: "Etiqueta del mensaje", porDefecto: "Mensaje" },
        { clave: "contacto.formulario.mensaje-ejemplo", etiqueta: "Ejemplo del mensaje", porDefecto: "Medidas, cantidades o el tipo de proyecto." },
        { clave: "contacto.formulario.enviar", etiqueta: "Botón para mandarla", porDefecto: "Enviar consulta" },
        { clave: "contacto.formulario.enviando", etiqueta: "Mientras se manda", porDefecto: "Enviando…" },
        { clave: "contacto.formulario.prefiero-whatsapp", etiqueta: "Botón de WhatsApp (con correo)", porDefecto: "Prefiero WhatsApp" },
        { clave: "contacto.formulario.por-whatsapp", etiqueta: "Botón de WhatsApp (sin correo)", porDefecto: "Mandar por WhatsApp" },
        { clave: "contacto.formulario.enviada", etiqueta: "Al mandarla", porDefecto: "Consulta enviada" },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "contacto",
        "Contacto y presupuestos",
        "Escribinos, llamanos o pasá por nuestras dos sucursales en Mar del Plata: Casa Central y Aserradero. Presupuestos sin cargo y asesoramiento sobre materiales.",
      ),
    },
  ],
};

/** Una sección de Cambios: si se muestra, el título y el texto. */
function seccionDeCambios(n: number, titulo: string, texto: string): CampoEditable[] {
  const p = `cambios.s${n}`;
  return [
    { clave: `${p}.mostrar`, etiqueta: "Mostrar esta sección", porDefecto: "si" },
    { clave: `${p}.titulo`, etiqueta: "Título", porDefecto: titulo },
    { clave: `${p}.texto.parrafo`, etiqueta: "Texto", porDefecto: texto, ayuda: PARRAFO },
  ];
}

export const CAMBIOS: PaginaEditable = {
  id: "cambios",
  titulo: "Cambios y devoluciones",
  ruta: "/cambios-y-devoluciones",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "cambios.encabezado.titulo", etiqueta: "Título", porDefecto: "Cambios y devoluciones" },
        { clave: "cambios.encabezado.bajada.parrafo", etiqueta: "Bajada", porDefecto: "Cómo lo resolvemos, y por qué preferimos hablarlo." },
      ],
    },
    {
      id: "s1",
      titulo: "Cada caso se mira",
      campos: seccionDeCambios(
        1,
        "Cada caso se mira",
        "No tenemos un plazo único, y es a propósito. Una placa entera sin cortar, una tirantería a medida y un tarro de laca abierto no son la misma situación: las unidades de medida son muy distintas y el stock cambia todos los días.\n\nLo que miramos en cada caso es **cuánto tiempo pasó desde que retiraste la mercadería**, en qué estado está y si tenemos disponible aquello por lo que la querés cambiar.",
      ),
    },
    {
      id: "s2",
      titulo: "Lo que no se cambia",
      campos: [
        // Una lista y no un texto: cada punto lleva su viñeta.
        { clave: "cambios.s2.mostrar", etiqueta: "Mostrar esta sección", porDefecto: "si" },
        { clave: "cambios.s2.titulo", etiqueta: "Título", porDefecto: "Lo que no se cambia" },
        {
          clave: "cambios.s2.item1.parrafo",
          etiqueta: "Primer punto",
          porDefecto:
            "**La mercadería cortada o maquinada a tu medida.** Una placa que se cortó según tus medidas, o una escalera hecha a pedido, no se puede volver a vender.",
          ayuda: PARRAFO,
        },
        {
          clave: "cambios.s2.item2.parrafo",
          etiqueta: "Segundo punto",
          porDefecto: "**Los productos abiertos o usados** —lacas, selladores, adhesivos— salvo que tengan una falla.",
          ayuda: `${PARRAFO} Vacío, el punto no sale.`,
        },
      ],
    },
    {
      id: "s3",
      titulo: "Si el producto vino fallado",
      campos: seccionDeCambios(
        3,
        "Si el producto vino fallado",
        "Es otra cosa y se resuelve aparte: avisanos apenas lo veas, con el número de pedido o el remito a mano. La madera es un material natural y tiene variaciones propias —vetas, tonos, algún nudo—; eso no es una falla, pero cualquier duda la miramos con vos.",
      ),
    },
    {
      id: "s4",
      titulo: "Devolución del dinero",
      campos: seccionDeCambios(
        4,
        "Devolución del dinero o compra desconocida",
        "Si pediste que te devolvamos el dinero, o no reconocés una compra hecha con tu tarjeta, **escribinos directo por WhatsApp**. Son los dos casos que no se resuelven por formulario: hace falta identificar la operación y hablar con administración.",
      ),
    },
    {
      id: "cierre",
      titulo: "Escribinos y lo vemos",
      campos: [
        { clave: "cambios.cierre.titulo", etiqueta: "Título", porDefecto: "Escribinos y lo vemos" },
        {
          clave: "cambios.cierre.texto.parrafo",
          etiqueta: "Texto",
          porDefecto: "Tené a mano el número de pedido o el remito. Atendemos {horario}.",
          ayuda: "{horario} es el horario de atención de la sucursal.",
        },
        { clave: "cambios.cierre.whatsapp", etiqueta: "Botón de WhatsApp", porDefecto: "Escribir por WhatsApp" },
        {
          clave: "cambios.cierre.mensaje.parrafo",
          etiqueta: "Mensaje con el que se abre WhatsApp",
          porDefecto: "Hola! Necesito consultar por un cambio o una devolución.",
        },
        { clave: "cambios.cierre.otras", etiqueta: "Segundo botón", porDefecto: "Otras formas de contacto" },
        { clave: "cambios.cierre.otras.enlace", etiqueta: "A dónde lleva el segundo botón", porDefecto: "/contacto" },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "cambios",
        "Cambios y devoluciones",
        "Cómo resolvemos un cambio o una devolución en Maderera Juan B. Justo: se mira caso por caso, según el material y el tiempo transcurrido. Escribinos por WhatsApp.",
      ),
    },
  ],
};

export const DOCUMENTACION: PaginaEditable = {
  id: "documentacion",
  titulo: "Documentación",
  ruta: "/documentacion",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "documentacion.encabezado.titulo", etiqueta: "Título", porDefecto: "Documentación" },
        {
          clave: "documentacion.encabezado.bajada.parrafo",
          etiqueta: "Bajada",
          porDefecto: "Fichas técnicas, tablas de carga e instructivos, listos para adjuntar al pliego.",
        },
      ],
    },
    {
      id: "estados",
      titulo: "Avisos",
      campos: [
        {
          clave: "documentacion.reservados.uno",
          etiqueta: "Reservados para profesionales (uno)",
          porDefecto: "Hay 1 documento más reservado para clientes profesionales.",
        },
        {
          clave: "documentacion.reservados.varios",
          etiqueta: "Reservados para profesionales (varios)",
          porDefecto: "Hay {cantidad} documentos más reservados para clientes profesionales.",
          ayuda: "{cantidad} es cuántos hay.",
        },
        { clave: "documentacion.reservados.boton", etiqueta: "Botón para pedir acceso", porDefecto: "Pedir acceso" },
        { clave: "documentacion.vacio.titulo", etiqueta: "Sin documentos: título", porDefecto: "Todavía no hay documentación cargada" },
        {
          clave: "documentacion.vacio.texto.parrafo",
          etiqueta: "Sin documentos: texto",
          porDefecto: "Si necesitás la ficha técnica de un producto, escribinos y te la mandamos.",
        },
      ],
    },
    {
      id: "buscadores",
      titulo: "Google",
      campos: buscadores(
        "documentacion",
        "Documentación técnica de maderas, placas y molduras",
        "Fichas de producto, tablas de carga e instructivos de colocación de maderas, placas y molduras, para descargar.",
      ),
    },
  ],
};

/** Una salida de la página «no encontrada»: título y detalle. */
function salida(clave: string, nombre: string, titulo: string, detalle: string): CampoEditable[] {
  return [
    { clave: `no-encontrada.${clave}.titulo`, etiqueta: `${nombre}: título`, porDefecto: titulo },
    { clave: `no-encontrada.${clave}.detalle`, etiqueta: `${nombre}: detalle`, porDefecto: detalle },
  ];
}

export const NO_ENCONTRADA: PaginaEditable = {
  id: "no-encontrada",
  titulo: "Página no encontrada",
  ruta: "/no-existe",
  secciones: [
    {
      id: "pantalla",
      titulo: "Cuando la dirección no existe",
      campos: [
        { clave: "no-encontrada.titulo", etiqueta: "Título", porDefecto: "No encontramos esa página" },
        {
          clave: "no-encontrada.bajada.parrafo",
          etiqueta: "Bajada",
          porDefecto: "Puede que el producto ya no esté publicado o que la dirección haya cambiado.",
        },
        ...salida("catalogo", "Catálogo", "Buscar en el catálogo", "Por nombre, medida o código."),
        ...salida("inicio", "Inicio", "Volver al inicio", "Todo el sitio desde el principio."),
        ...salida("whatsapp", "WhatsApp", "Preguntarnos", "Si sabés qué buscabas, te lo encontramos."),
      ],
    },
  ],
};

/**
 * Sucursales. El encabezado tenía la foto del frente de Casa Central, que
 * mide 358 px: estirada a lo ancho de la pantalla se veía borrosa. Va la
 * banda del galpón, de 1920 px, y la foto chica queda en la ficha de cada
 * sucursal, a su tamaño.
 */
export const SUCURSALES_PAGINA: PaginaEditable = {
  id: "sucursales",
  titulo: "Sucursales",
  ruta: "/sucursales",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "sucursales.encabezado.imagen", etiqueta: "Foto de fondo", porDefecto: galponBanda },
        { clave: "sucursales.encabezado.titulo", etiqueta: "Título", porDefecto: "Sucursales" },
        {
          clave: "sucursales.encabezado.bajada",
          etiqueta: "Bajada",
          porDefecto: "{cantidad} sucursales en Mar del Plata.",
          ayuda: "{cantidad} es cuántas sucursales hay publicadas.",
        },
        {
          clave: "sucursales.encabezado.bajada-una",
          etiqueta: "Bajada con una sola sucursal",
          porDefecto: "Nuestra ubicación en Mar del Plata.",
        },
      ],
    },
    {
      id: "stock",
      titulo: "Disponibilidad",
      campos: [
        { clave: "sucursales.stock.pregunta", etiqueta: "Pregunta", porDefecto: "¿Buscás algo puntual?" },
        { clave: "sucursales.stock.enlace", etiqueta: "Enlace", porDefecto: "Consultá la disponibilidad por sucursal" },
      ],
    },
    { id: "listado", titulo: "El listado", campos: [SUCURSAL.comoLlegar, SUCURSAL.seoTitulo, SUCURSAL.seoDescripcion, SUCURSAL.foto] },
    {
      id: "ficha",
      titulo: "La ficha de cada sucursal",
      ruta: `/sucursales/${SUCURSALES[0]?.slug ?? ""}`,
      campos: [
        SUCURSAL.fichaTitulo,
        SUCURSAL.comoEncontrarnos,
        SUCURSAL.llamar,
        SUCURSAL.whatsapp,
        SUCURSAL.queVasAEncontrar,
        SUCURSAL.antesDeVenir,
        SUCURSAL.stock,
        SUCURSAL.catalogoConPrecios,
        SUCURSAL.catalogo,
        SUCURSAL.verMapa,
        SUCURSAL.tambien,
      ],
    },
  ],
};

/** Las páginas de esta parte, en el orden del panel. */
export const PAGINAS_DE_CONTENIDO: PaginaEditable[] = [
  MOLDAVA,
  PROFESIONALES,
  EVENTOS,
  NOSOTROS_FIJO,
  SUCURSALES_PAGINA,
  CONTACTO,
  CAMBIOS,
  PAGINA_INFORMACION,
  DOCUMENTACION,
  NO_ENCONTRADA,
  PAGINA_ERROR,
];
