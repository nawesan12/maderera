import type { PaginaEditable } from "./tipos";

/**
 * Lo que flota o salta en todas las páginas: el WhatsApp, el aviso de
 * promoción, el «No te vayas» y el encabezado de las páginas internas.
 *
 * Va en su archivo, sin fotos ni otras dependencias, porque el aviso y el
 * cupón también se dibujan como vista previa en el panel —un componente de
 * cliente, sin los textos resueltos— y ahí salen con su valor de siempre
 * (`deSiempre`).
 */
export const AVISOS: PaginaEditable = {
  id: "avisos",
  titulo: "Botones flotantes y avisos",
  ruta: "/",
  secciones: [
    {
      id: "flotante",
      titulo: "El botón flotante de WhatsApp",
      campos: [
        { clave: "avisos.flotante.etiqueta", etiqueta: "Texto del botón", porDefecto: "WhatsApp", ayuda: "En el teléfono va solo el ícono." },
        {
          clave: "avisos.flotante.descripcion",
          etiqueta: "Qué dice para quien no ve",
          porDefecto: "Escribinos por WhatsApp",
          ayuda: "Lo lee el lector de pantalla.",
        },
        { clave: "avisos.flotante.mensaje", etiqueta: "Mensaje que llega escrito", porDefecto: "Hola! Quisiera consultar sobre..." },
        {
          clave: "avisos.asistente.mensaje",
          etiqueta: "Mensaje desde el asistente",
          porDefecto: "Hola! Vengo del asistente de la web y quería consultar por...",
          ayuda: "Cuando el asistente deriva a WhatsApp.",
        },
      ],
    },
    {
      id: "aviso",
      titulo: "El aviso que salta al entrar",
      campos: [
        { clave: "avisos.aviso.ver", etiqueta: "Botón, si el aviso no trae otro texto", porDefecto: "Ver" },
        { clave: "avisos.aviso.ahora-no", etiqueta: "Botón para cerrar", porDefecto: "Ahora no" },
      ],
    },
    {
      id: "cupon",
      titulo: "El aviso «No te vayas»",
      campos: [
        { clave: "avisos.cupon.beneficio", etiqueta: "Arriba de todo", porDefecto: "Beneficio activo" },
        {
          clave: "avisos.cupon.descuento.parrafo",
          etiqueta: "Al lado del porcentaje",
          porDefecto: "de descuento\npor WhatsApp",
          ayuda: "Cuando el botón lleva a WhatsApp. Un salto de línea lo parte en dos renglones.",
        },
        {
          // Con el botón a una página del sitio, «por WhatsApp» no es cierto
          // (22/12/2026).
          clave: "avisos.cupon.descuento.pagina",
          etiqueta: "Al lado del porcentaje, si el botón lleva a una página",
          porDefecto: "de descuento",
          ayuda: "Un salto de línea lo parte en dos renglones.",
        },
        { clave: "avisos.cupon.tu-codigo", etiqueta: "Arriba del código", porDefecto: "Tu código" },
        { clave: "avisos.cupon.copiar", etiqueta: "Botón para copiar", porDefecto: "Copiar" },
        { clave: "avisos.cupon.copiado", etiqueta: "Después de copiar", porDefecto: "Copiado" },
        { clave: "avisos.cupon.vence", etiqueta: "Antes del tiempo que queda", porDefecto: "Vence en" },
        // Los dos botones (el principal, adónde lleva, y el de cerrar) se
        // editan en la tarjeta del aviso, en Tienda y contenido, con la
        // vista previa: acá la dueña no los encontraba (00973).
      ],
    },
    {
      // Los períodos se cargan en Tienda y contenido › Cierres y feriados
      // (00752); acá, cómo se dicen.
      id: "cierre",
      titulo: "El aviso de cierre (vacaciones, feriados)",
      campos: [
        {
          clave: "avisos.cierre.durante",
          etiqueta: "Mientras está cerrado",
          porDefecto: "Estamos cerrados {motivo} hasta el {hasta}. Volvemos el {vuelta}.",
          ayuda: "{motivo}, {hasta} y {vuelta} se completan solos.",
        },
        {
          clave: "avisos.cierre.antes",
          etiqueta: "La semana anterior",
          porDefecto: "Cerramos {motivo} del {desde} al {hasta}. Volvemos el {vuelta}.",
          ayuda: "{motivo}, {desde}, {hasta} y {vuelta} se completan solos.",
        },
        {
          clave: "avisos.cierre.un-dia",
          etiqueta: "Si es un solo día",
          porDefecto: "El {desde} cerramos {motivo}.",
          ayuda: "{motivo} y {desde} se completan solos.",
        },
        { clave: "avisos.cierre.sucursales", etiqueta: "En Sucursales", porDefecto: "Cerrado del {desde} al {hasta}" },
        // El horario reducido de las fiestas (casos, quinta tanda, 83).
        {
          clave: "avisos.cierre.reducido",
          etiqueta: "Horario reducido, un día",
          porDefecto: "El {desde} abrimos hasta las {hora} {motivo}.",
          ayuda: "{desde}, {hora} y {motivo} se completan solos.",
        },
        {
          clave: "avisos.cierre.reducido-varios",
          etiqueta: "Horario reducido, varios días",
          porDefecto: "Del {desde} al {hasta} abrimos hasta las {hora} {motivo}.",
          ayuda: "{desde}, {hasta}, {hora} y {motivo} se completan solos.",
        },
        {
          clave: "avisos.cierre.sucursales-reducido",
          etiqueta: "Horario reducido en Sucursales",
          porDefecto: "{dias}: hasta las {hora}",
          ayuda: "{dias} y {hora} se completan solos.",
        },
      ],
    },
    {
      id: "encabezado",
      titulo: "El encabezado de las páginas internas",
      campos: [
        { clave: "general.encabezado.inicio", etiqueta: "Primer paso de «Dónde estás»", porDefecto: "Inicio" },
        { clave: "general.encabezado.marca", etiqueta: "Arriba del título", porDefecto: "Maderera JB Justo" },
        {
          clave: "general.encabezado.desde",
          etiqueta: "Al lado, con el año",
          porDefecto: "Desde {anio}",
          ayuda: "{anio} es 1981. Nosotros va sin esta parte.",
        },
      ],
    },
  ],
};

const DE_SIEMPRE = new Map(
  AVISOS.secciones.flatMap((s) => s.campos.map((c) => [c.clave, String(c.porDefecto)] as const)),
);

/** El valor de siempre de un texto de esta página (para las vistas previas del panel). */
export function deSiempre(clave: string): string {
  return DE_SIEMPRE.get(clave) ?? "";
}

/** Los textos de unas claves, resueltos, para pasarlos a un componente de cliente. */
export type TextosResueltos = Record<string, string>;
