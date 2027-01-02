import fenolico from "@/lib/sitio/fenolico.webp";
import galpon from "@/lib/sitio/galpon.webp";
import galponPasillo from "@/lib/sitio/galpon-pasillo.webp";
import moldavaCasilleros from "@/lib/sitio/moldava-casilleros.webp";
import seccionadora from "@/lib/sitio/seccionadora.webp";
import { ALCANCE_MOLDAVA } from "@/lib/empresa";
import { MARCAS_DE_PAGO } from "@/lib/medios-de-pago";
import { bannerDelProfesional } from "@/lib/profesionales/beneficios";
import type { CampoEditable, PaginaEditable } from "./tipos";
import { LEER_MAS, LETRA_CHICA } from "./varios";

/** El interruptor de una sección entera: prendido, como estuvo siempre. */
function mostrarSeccion(clave: string): CampoEditable {
  return { clave, etiqueta: "Mostrar esta sección", porDefecto: "si" };
}

/**
 * Las marcas con las que se paga, una por una: nombre, logo y si se muestra.
 * Salen de la misma constante que dibuja la franja (`lib/medios-de-pago.ts`),
 * así que una marca nueva ahí aparece sola en el panel. Los bancos no van en
 * la franja: su logo es el de las tarjetas de promoción.
 */
const CAMPOS_DE_MARCAS: CampoEditable[] = MARCAS_DE_PAGO.flatMap((m) => {
  const base = `portada.pagos.marca.${m.clave}`;
  const banco = m.tipo === "banco";
  return [
    { clave: `${base}.nombre`, etiqueta: `${m.nombre}: nombre`, porDefecto: m.nombre },
    {
      clave: `${base}.imagen`,
      etiqueta: `${m.nombre}: logo`,
      porDefecto: m.logo,
      ayuda: "Mejor sin fondo y recortado al dibujo: va sobre una ficha blanca.",
    },
    {
      clave: `${base}.mostrar`,
      etiqueta: banco ? `${m.nombre}: usar el logo en sus promociones` : `${m.nombre}: mostrar`,
      porDefecto: "si",
      ...(banco ? { ayuda: "Apagado, la promoción lleva el nombre escrito." } : {}),
    },
  ];
});

const PROFESIONAL_CON_TIENDA = bannerDelProfesional(true);
const PROFESIONAL_SIN_TIENDA = bannerDelProfesional(false);
const SIN_TIENDA = "Cuando la tienda está apagada.";
const CON_TIENDA = "Cuando la tienda está prendida.";

/** La portada del sitio, sección por sección en el orden en que se ve. */
export const PORTADA: PaginaEditable = {
  id: "portada",
  titulo: "Portada",
  ruta: "/",
  secciones: [
    {
      id: "buscadores",
      titulo: "Buscadores (Google)",
      campos: [
        {
          clave: "portada.seo.titulo",
          etiqueta: "Título en Google",
          porDefecto: "Maderera en Mar del Plata desde 1981 | Maderera Juan B. Justo",
          ayuda: "Lo que se ve en la pestaña y en el resultado de Google. Mejor de menos de 60 letras.",
        },
        {
          clave: "portada.seo.descripcion.parrafo",
          etiqueta: "Descripción en Google",
          porDefecto:
            "Maderera en Mar del Plata desde 1981: tirantes, machimbre, placas con corte a medida, molduras Moldava, pisos, decks y ferretería. Casa Central y Aserradero.",
          ayuda: "Google muestra hasta unas 160 letras.",
        },
        {
          clave: "portada.compartir.imagen",
          etiqueta: "Foto al compartir",
          porDefecto: "/og/sitio",
          ayuda: "Sin cambiar, va la de todo el sitio (Datos del negocio). Mejor apaisada.",
        },
        {
          clave: "portada.seo.encabezado",
          etiqueta: "Encabezado para buscadores",
          porDefecto: "Maderera Juan B. Justo: maderera en Mar del Plata desde 1981",
          ayuda: "No se ve en la página: lo leen Google y los lectores de pantalla.",
        },
      ],
    },
    {
      id: "respaldo",
      titulo: "Carrusel: la diapositiva de siempre",
      campos: [
        {
          clave: "portada.respaldo.etiqueta",
          etiqueta: "Etiqueta",
          porDefecto: "Desde 1981",
          ayuda: "Esta diapositiva sale solo cuando no hay ningún banner cargado o vigente.",
        },
        { clave: "portada.respaldo.titulo", etiqueta: "Título", porDefecto: "Construí con propósito y respaldo." },
        {
          clave: "portada.respaldo.bajada.parrafo",
          etiqueta: "Texto",
          porDefecto: "Placas, maderas y ferretería para obra y carpintería. Cortes a medida y entrega en toda la ciudad.",
        },
        { clave: "portada.respaldo.boton", etiqueta: "Texto del botón", porDefecto: "Ver el catálogo" },
        { clave: "portada.respaldo.enlace", etiqueta: "A dónde lleva el botón", porDefecto: "/catalogo" },
        { clave: "portada.respaldo.imagen", etiqueta: "Foto", porDefecto: galpon },
      ],
    },
    {
      id: "buscador",
      titulo: "Buscador debajo del carrusel",
      campos: [
        mostrarSeccion("portada.buscador.mostrar"),
        { clave: "portada.buscador.texto", etiqueta: "Texto del campo", porDefecto: "¿Qué buscás?" },
        { clave: "portada.buscador.boton", etiqueta: "Botón", porDefecto: "Buscar" },
      ],
    },
    {
      id: "beneficios",
      titulo: "Franja de beneficios",
      campos: [
        {
          clave: "portada.beneficios.obra",
          etiqueta: "Primero",
          porDefecto: "Todo para tu obra en un solo lugar",
          ayuda: "La franja también sale arriba del catálogo.",
        },
        { clave: "portada.beneficios.obra.mostrar", etiqueta: "Mostrar el primero", porDefecto: "si" },
        { clave: "portada.beneficios.cortes", etiqueta: "Segundo", porDefecto: "Cortes a medida y pegado de tapacantos" },
        { clave: "portada.beneficios.cortes.mostrar", etiqueta: "Mostrar el segundo", porDefecto: "si" },
        { clave: "portada.beneficios.entrega", etiqueta: "Tercero", porDefecto: "Coordinamos la entrega y el flete" },
        { clave: "portada.beneficios.entrega.mostrar", etiqueta: "Mostrar el tercero", porDefecto: "si" },
        { clave: "portada.beneficios.pago", etiqueta: "Cuarto", porDefecto: "Facilidades de pago y cuenta corriente" },
        { clave: "portada.beneficios.pago.mostrar", etiqueta: "Mostrar el cuarto", porDefecto: "si" },
      ],
    },
    {
      id: "resenas",
      titulo: "Reseñas",
      campos: [
        {
          clave: "portada.resenas.titulo",
          etiqueta: "Título",
          porDefecto: "Lo que dicen de nosotros",
          ayuda: "El bloque también sale en Nosotros y en Sucursales. Aparece con tres reseñas publicadas o más.",
        },
        { clave: "portada.resenas.todas", etiqueta: "Pestaña de todas las sucursales", porDefecto: "Toda la maderera" },
        { clave: "portada.resenas.dejar", etiqueta: "Botón para dejar una reseña", porDefecto: "Dejanos tu reseña" },
        { clave: "portada.resenas.ver_en_google", etiqueta: "Enlace a Google", porDefecto: "Ver todas en Google" },
        ...Object.values(LEER_MAS),
      ],
    },
    {
      id: "ofertas",
      titulo: "Ofertas",
      campos: [
        {
          clave: "portada.ofertas.titulo",
          etiqueta: "Título",
          porDefecto: "Ofertas",
          ayuda: "La sección aparece sola cuando hay productos en oferta.",
        },
        { clave: "portada.ofertas.ver", etiqueta: "Texto del enlace", porDefecto: "Ver todas las ofertas" },
        { clave: "portada.ofertas.enlace", etiqueta: "A dónde lleva", porDefecto: "/catalogo?ofertas=1" },
      ],
    },
    {
      id: "categorias",
      titulo: "Categorías",
      campos: [
        { clave: "portada.categorias.titulo", etiqueta: "Título", porDefecto: "Categorías" },
        { clave: "portada.categorias.ver", etiqueta: "Texto del enlace", porDefecto: "Ver el catálogo completo" },
        { clave: "portada.categorias.enlace", etiqueta: "A dónde lleva", porDefecto: "/catalogo" },
      ],
    },
    {
      id: "moldava",
      titulo: "Categorías: la tarjeta de Moldava",
      campos: [
        { clave: "portada.moldava.imagen", etiqueta: "Foto", porDefecto: moldavaCasilleros },
        { clave: "portada.moldava.etiqueta", etiqueta: "Etiqueta", porDefecto: "Línea propia" },
        { clave: "portada.moldava.titulo", etiqueta: "Título", porDefecto: "Moldava" },
        { clave: "portada.moldava.texto", etiqueta: "Texto", porDefecto: "Molduras y listonería en pino finger joint" },
        { clave: "portada.moldava.enlace", etiqueta: "A dónde lleva", porDefecto: "/moldava" },
      ],
    },
    {
      id: "destacados",
      titulo: "Los que más salen",
      campos: [
        {
          clave: "portada.destacados.titulo",
          etiqueta: "Título",
          porDefecto: "Los que más salen",
          ayuda: "La sección aparece sola cuando hay productos destacados.",
        },
        { clave: "portada.destacados.ver", etiqueta: "Texto del enlace", porDefecto: "Ver todo el catálogo" },
        { clave: "portada.destacados.enlace", etiqueta: "A dónde lleva", porDefecto: "/catalogo" },
      ],
    },
    {
      id: "corte",
      titulo: "Servicios: corte y tapacantos",
      campos: [
        { clave: "portada.corte.etiqueta", etiqueta: "Etiqueta", porDefecto: "Servicios" },
        { clave: "portada.corte.titulo", etiqueta: "Título", porDefecto: "Cortes a medida\ny pegado de tapacantos", ayuda: "Un salto de línea parte el título en dos renglones." },
        { clave: "portada.corte.bajada.parrafo", etiqueta: "Texto", porDefecto: "Cargá las medidas, elegí el canto de cada pieza y mandalo por WhatsApp." },
        { clave: "portada.corte.boton", etiqueta: "Texto del botón", porDefecto: "Pedir un corte" },
        { clave: "portada.corte.enlace", etiqueta: "A dónde lleva el botón", porDefecto: "/corte" },
        { clave: "portada.corte.imagen", etiqueta: "Foto", porDefecto: seccionadora },
      ],
    },
    {
      id: "como-comprar",
      titulo: "Cómo comprar",
      campos: [
        mostrarSeccion("portada.como.mostrar"),
        { clave: "portada.como.titulo", etiqueta: "Título", porDefecto: "Cómo comprar" },
        { clave: "portada.como.paso1.titulo", etiqueta: "Paso 1: título", porDefecto: "Elegí" },
        { clave: "portada.como.paso1.texto", etiqueta: "Paso 1: texto", porDefecto: "Lo que necesitás, del catálogo." },
        { clave: "portada.como.paso2.titulo", etiqueta: "Paso 2: título", porDefecto: "Pedí", ayuda: CON_TIENDA },
        { clave: "portada.como.paso2.texto", etiqueta: "Paso 2: texto", porDefecto: "Armá el carrito o pedí presupuesto.", ayuda: CON_TIENDA },
        { clave: "portada.como.paso2_sin_tienda.titulo", etiqueta: "Paso 2: título", porDefecto: "Escribinos", ayuda: SIN_TIENDA },
        {
          clave: "portada.como.paso2_sin_tienda.texto",
          etiqueta: "Paso 2: texto",
          porDefecto: "Te pasamos el precio por WhatsApp.",
          ayuda: SIN_TIENDA,
        },
        { clave: "portada.como.paso3.titulo", etiqueta: "Paso 3: título", porDefecto: "Retirá o te lo llevamos" },
        { clave: "portada.como.paso3.texto", etiqueta: "Paso 3: texto", porDefecto: "En la sucursal o en tu obra." },
      ],
    },
    {
      id: "pagos",
      titulo: "Medios de pago y promociones",
      campos: [
        {
          clave: "portada.pagos.titulo",
          etiqueta: "Título",
          porDefecto: "Medios de pago y promociones",
          ayuda: "Las promociones bancarias se cargan aparte, en Promociones bancarias.",
        },
        {
          clave: "portada.pagos.contado",
          etiqueta: "Descuento de contado",
          porDefecto: "Pagando de contado, todos los días",
          ayuda: "Sale solo si el descuento de contado es el mismo para todos los medios.",
        },
        { clave: "portada.pagos.medio.efectivo", etiqueta: "Cómo se nombra el efectivo", porDefecto: "efectivo" },
        { clave: "portada.pagos.medio.transferencia", etiqueta: "Cómo se nombra la transferencia", porDefecto: "transferencia" },
        { clave: "portada.pagos.medio.debito", etiqueta: "Cómo se nombra el débito", porDefecto: "débito" },
        { clave: "portada.pagos.marcas", etiqueta: "Título de los logos", porDefecto: "Tarjetas y billeteras" },
        ...CAMPOS_DE_MARCAS,
        ...Object.values(LETRA_CHICA),
      ],
    },
    {
      // Notas de la reunión con la clienta (8/12/2026): «Podés financiar tu
      // remodelación o proyecto con Banco Provincia. Ver cómo financiar, que
      // lleve al WhatsApp».
      id: "financiacion",
      titulo: "Financiación con Banco Provincia",
      campos: [
        { clave: "portada.financiacion.mostrar", etiqueta: "Mostrar esta sección", porDefecto: "si" },
        { clave: "portada.financiacion.etiqueta", etiqueta: "Etiqueta", porDefecto: "Financiación" },
        { clave: "portada.financiacion.titulo", etiqueta: "Título", porDefecto: "Podés financiar tu remodelación o proyecto con Banco Provincia" },
        {
          clave: "portada.financiacion.bajada.parrafo",
          etiqueta: "Texto",
          porDefecto: "Préstamos para la refacción o la obra que tengas en mente. Te contamos cómo hacerlo, paso a paso.",
        },
        { clave: "portada.financiacion.boton", etiqueta: "Texto del botón", porDefecto: "Ver cómo financiar" },
        {
          clave: "portada.financiacion.mensaje",
          etiqueta: "Mensaje de WhatsApp",
          porDefecto: "Hola! Quiero saber cómo financiar mi proyecto con Banco Provincia.",
          ayuda: "Lo que le queda escrito al cliente cuando toca el botón.",
        },
      ],
    },
    {
      id: "profesionales",
      titulo: "Portal de profesionales",
      campos: [
        mostrarSeccion("portada.profesionales.mostrar"),
        { clave: "portada.profesionales.imagen", etiqueta: "Foto", porDefecto: fenolico },
        { clave: "portada.profesionales.etiqueta", etiqueta: "Etiqueta", porDefecto: "Portal profesionales" },
        { clave: "portada.profesionales.titulo", etiqueta: "Título", porDefecto: PROFESIONAL_CON_TIENDA.titulo, ayuda: CON_TIENDA },
        { clave: "portada.profesionales.bajada", etiqueta: "Texto", porDefecto: PROFESIONAL_CON_TIENDA.bajada, ayuda: CON_TIENDA },
        { clave: "portada.profesionales.titulo_sin_tienda", etiqueta: "Título", porDefecto: PROFESIONAL_SIN_TIENDA.titulo, ayuda: SIN_TIENDA },
        { clave: "portada.profesionales.bajada_sin_tienda", etiqueta: "Texto", porDefecto: PROFESIONAL_SIN_TIENDA.bajada, ayuda: SIN_TIENDA },
        { clave: "portada.profesionales.boton", etiqueta: "Texto del botón", porDefecto: "Solicitar cuenta profesional" },
        {
          clave: "portada.profesionales.boton_profesional",
          etiqueta: "Texto del botón para quien ya es profesional",
          porDefecto: "Ir a mi portal",
        },
      ],
    },
    {
      id: "historia",
      titulo: "Historia",
      campos: [
        mostrarSeccion("portada.historia.mostrar"),
        {
          clave: "portada.historia.titulo",
          etiqueta: "Título",
          porDefecto: "Más de {anios} años construyendo confianza",
          ayuda: "{anios} se reemplaza por los años de la empresa y «{anios} años» va resaltado.",
        },
        { clave: "portada.historia.texto.parrafo", etiqueta: "Texto", porDefecto: "Desde 1981 en Mar del Plata. Dos sucursales y marca propia, Moldava." },
        { clave: "portada.historia.boton", etiqueta: "Texto del botón", porDefecto: "Conocé nuestra historia" },
        { clave: "portada.historia.enlace", etiqueta: "A dónde lleva el botón", porDefecto: "/nosotros" },
        { clave: "portada.historia.imagen", etiqueta: "Foto", porDefecto: galponPasillo },
        {
          clave: "portada.historia.imagen_alt",
          etiqueta: "Qué se ve en la foto",
          porDefecto: "El pasillo del galpón, entre los tableros y los racks",
          ayuda: "Para quien no ve la foto (lectores de pantalla y Google).",
        },
        { clave: "portada.historia.moldava.titulo", etiqueta: "Recuadro: título", porDefecto: "Moldava" },
        {
          clave: "portada.historia.moldava.texto",
          etiqueta: "Recuadro: texto",
          porDefecto: `Nuestra marca propia de molduras, con envíos a {alcance}.`,
          ayuda: `{alcance} se reemplaza por hasta dónde llegan los envíos de Moldava (hoy, «${ALCANCE_MOLDAVA}»).`,
        },
      ],
    },
    {
      id: "marcas",
      titulo: "Marcas con las que trabajamos",
      campos: [
        {
          clave: "portada.marcas.titulo",
          etiqueta: "Título",
          porDefecto: "Trabajamos con",
          ayuda: "También sale en Nosotros. Las marcas se cargan en Tienda y contenido › Nosotros.",
        },
      ],
    },
    {
      id: "sucursales",
      titulo: "Nuestras sucursales",
      campos: [
        mostrarSeccion("portada.sucursales.mostrar"),
        {
          clave: "portada.sucursales.titulo",
          etiqueta: "Título",
          porDefecto: "Nuestras sucursales",
          ayuda: "Las direcciones, horarios y teléfonos se cambian en cada sucursal.",
        },
        { clave: "portada.sucursales.como_llegar", etiqueta: "Botón del mapa", porDefecto: "Cómo llegar" },
        { clave: "portada.sucursales.llamar", etiqueta: "Botón de llamar", porDefecto: "Llamar" },
        { clave: "portada.sucursales.whatsapp", etiqueta: "Botón de WhatsApp", porDefecto: "WhatsApp" },
      ],
    },
    {
      id: "cierre",
      titulo: "Cierre",
      campos: [
        mostrarSeccion("portada.cierre.mostrar"),
        { clave: "portada.cierre.titulo", etiqueta: "Título", porDefecto: "¿Arrancamos tu proyecto?" },
        { clave: "portada.cierre.bajada", etiqueta: "Texto", porDefecto: "Escribinos y lo armamos juntos." },
        { clave: "portada.cierre.boton", etiqueta: "Primer botón", porDefecto: "Ver el catálogo" },
        { clave: "portada.cierre.enlace", etiqueta: "A dónde lleva el primer botón", porDefecto: "/catalogo" },
        {
          clave: "portada.cierre.cuenta",
          etiqueta: "Botón de crear cuenta",
          porDefecto: "Crear una cuenta",
          ayuda: "Lo ve solo quien no entró con su cuenta.",
        },
        {
          clave: "portada.cierre.whatsapp",
          etiqueta: "Botón de WhatsApp",
          porDefecto: "Escribinos por WhatsApp",
          ayuda: "Abre el WhatsApp de los datos de contacto.",
        },
      ],
    },
  ],
};
