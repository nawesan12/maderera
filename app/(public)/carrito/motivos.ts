/**
 * Qué hace que un pedido necesite cotización especial.
 *
 * Los cuatro primeros salen del brief, sección 07: precios por volumen,
 * fletes especiales, fabricación a pedido y obras completas. Lo que dice cada
 * uno se edita en el panel (Carrito › Pedir presupuesto por escrito). Saberlo al entrar decide
 * si lo resuelve el mostrador o tiene que pasar por administración, y evita el
 * ida y vuelta.
 *
 * Vive en su propio módulo y **no en `actions.ts`**: un archivo `"use server"`
 * solo puede exportar funciones asíncronas, y desde el cliente una constante
 * declarada ahí no llega como el arreglo que parece.
 */
export const MOTIVOS_DE_COTIZACION = [
  { valor: "volumen", texto: "motivoVolumen" },
  { valor: "flete", texto: "motivoFlete" },
  { valor: "fabricacion", texto: "motivoFabricacion" },
  { valor: "obra", texto: "motivoObra" },
  // Quien compra para la empresa o la obra (casos del cliente web, 6): el
  // presupuesto sale para factura A y el CUIT va en las notas.
  { valor: "factura_a", texto: "motivoFacturaA" },
] as const;
