/**
 * Dónde puede ir un banner, en el idioma de quien lo carga.
 *
 * Módulo propio y no dentro de `actions.ts`: un archivo `"use server"` solo
 * puede exportar funciones asíncronas, y desde el cliente una constante
 * declarada ahí no llega como el arreglo que parece.
 */
export const UBICACIONES = [
  {
    valor: "franja",
    etiqueta: "Aviso de bienvenida",
    // Un cartel que se abre una vez por visita, en cualquier página. Para la
    // promoción que no se puede pasar por alto.
  },
  {
    valor: "portada",
    etiqueta: "Carrusel de la portada",
    // Lo primero que se ve del sitio, a todo el ancho. Con texto o como
    // imagen sola; el orden es el de las diapositivas.
  },
  {
    valor: "catalogo",
    etiqueta: "Arriba del catálogo",
    // Lo ve quien ya está buscando productos.
  },
] as const;
