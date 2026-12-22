import type { PaginaEditable } from "./tipos";

/**
 * La pantalla de «se nos rompió algo» del sitio público.
 *
 * Va en su propio archivo y sin fotos porque la lee un componente de cliente
 * (app/(public)/error.tsx no recibe nada del servidor): así no se lleva al
 * navegador el resto de la lista.
 */
export const PAGINA_ERROR: PaginaEditable = {
  id: "error",
  titulo: "Error",
  ruta: "/",
  secciones: [
    {
      id: "pantalla",
      titulo: "Cuando algo falla",
      campos: [
        { clave: "error.titulo", etiqueta: "Título", porDefecto: "Se nos rompió algo" },
        { clave: "error.texto.parrafo", etiqueta: "Texto", porDefecto: "No es culpa tuya. Probá de nuevo; si sigue pasando, escribinos y lo miramos." },
        { clave: "error.reintentar", etiqueta: "Botón para reintentar", porDefecto: "Probar de nuevo" },
        { clave: "error.inicio", etiqueta: "Botón al inicio", porDefecto: "Ir al inicio" },
        { clave: "error.codigo", etiqueta: "Antes del código del error", porDefecto: "Si nos escribís, pasanos este código:" },
        { clave: "error.sin-senal.titulo", etiqueta: "Sin señal: título", porDefecto: "Sin conexión" },
        {
          clave: "error.sin-senal.texto.parrafo",
          etiqueta: "Sin señal: texto",
          porDefecto: "Se cortó la señal. Cuando vuelva, la página se carga sola.",
        },
      ],
    },
  ],
};

/** Los valores de siempre de la pantalla de error, por clave. */
export const TEXTOS_DEL_ERROR: Record<string, string> = Object.fromEntries(
  PAGINA_ERROR.secciones.flatMap((s) => s.campos.map((c) => [c.clave, c.porDefecto as string])),
);
