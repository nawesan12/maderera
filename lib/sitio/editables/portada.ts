import seccionadora from "@/lib/sitio/seccionadora.webp";
import type { PaginaEditable } from "./tipos";

/** La portada del sitio. */
export const PORTADA: PaginaEditable = {
  id: "portada",
  titulo: "Portada",
  ruta: "/",
  secciones: [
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
  ],
};
