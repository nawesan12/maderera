/**
 * La pantalla del manual de cada dirección del panel (la cabecera `ruta:`
 * de docs/MANUAL/00-pantallas), para el botón de ayuda del encabezado
 * (components/admin/boton-ayuda.tsx). Lo escribe scripts/manual-indice.ts;
 * no se edita a mano.
 */
export const PANTALLA_DE_CADA_RUTA: Record<string, string> = {
  "/admin": "pantalla-resumen",
  "/admin/agente-meta": "pantalla-agente-de-meta",
  "/admin/arca": "pantalla-arca-e-impuestos",
  "/admin/arca/libro-iva": "pantalla-libro-iva-ventas",
  "/admin/arca/libro-iva-compras": "pantalla-libro-iva-compras",
  "/admin/avisos": "pantalla-avisos",
  "/admin/bitacora": "pantalla-bitacora",
  "/admin/caja": "pantalla-caja",
  "/admin/campanas": "pantalla-campanas",
  "/admin/catalogo-moldava": "pantalla-catalogo-moldava",
  "/admin/cheques": "pantalla-cheques",
  "/admin/cierre": "pantalla-cierre-del-mes",
  "/admin/claude": "pantalla-claude",
  "/admin/clientes": "pantalla-clientes",
  "/admin/clientes/seguimiento": "pantalla-seguimiento",
  "/admin/clientes/sin-comprar": "pantalla-dejaron-de-comprar",
  "/admin/clientes/vendedores": "pantalla-vendedores",
  "/admin/compras/facturas": "pantalla-facturas-de-compra",
  "/admin/compras/gastos": "pantalla-gastos",
  "/admin/compras/ordenes": "pantalla-ordenes-de-compra",
  "/admin/compras/pagos": "pantalla-pagos",
  "/admin/compras/reponer": "pantalla-armar-ordenes",
  "/admin/conexiones": "pantalla-conexiones",
  "/admin/configuracion": "pantalla-configuracion",
  "/admin/consultas": "pantalla-consultas-del-sitio",
  "/admin/contenido": "pantalla-tienda-y-contenido",
  "/admin/contenido/banners": "pantalla-avisos-y-promociones",
  "/admin/contenido/carrusel": "pantalla-carrusel-de-la-portada",
  "/admin/contenido/cierres": "pantalla-cierres-y-feriados",
  "/admin/contenido/compartir": "pantalla-como-se-ve-al-compartir",
  "/admin/contenido/contacto": "pantalla-telefonos-y-horarios",
  "/admin/contenido/nosotros": "pantalla-nosotros",
  "/admin/contenido/promociones": "pantalla-promociones-bancarias",
  "/admin/contenido/resenas-negocio": "pantalla-resenas-del-negocio",
  "/admin/contenido/textos": "pantalla-textos-y-fotos-del-sitio",
  "/admin/correos": "pantalla-correos-enviados",
  "/admin/cortes": "pantalla-cortes",
  "/admin/cortes/mantenimiento": "pantalla-mantenimiento",
  "/admin/documentacion": "pantalla-documentacion",
  "/admin/envios": "pantalla-zonas-de-envio",
  "/admin/eventos": "pantalla-eventos",
  "/admin/exportar": "pantalla-llevarse-los-datos",
  "/admin/facturacion": "pantalla-facturacion",
  "/admin/mayoristas": "pantalla-mayoristas",
  "/admin/migracion": "pantalla-importar-planillas",
  "/admin/pagos": "pantalla-cobranzas",
  "/admin/pedidos": "pantalla-pedidos",
  "/admin/personal": "pantalla-personal",
  "/admin/precios": "pantalla-precios",
  "/admin/presupuestos": "pantalla-presupuestos",
  "/admin/productos": "pantalla-productos",
  "/admin/productos/rubros": "pantalla-categorias",
  "/admin/profesionales": "pantalla-profesionales",
  "/admin/proveedores": "pantalla-proveedores",
  "/admin/recepciones": "pantalla-recepciones",
  "/admin/reglas": "pantalla-reglas-del-negocio",
  "/admin/reparto": "pantalla-reparto",
  "/admin/reportes": "pantalla-reportes",
  "/admin/reportes/compras-y-ventas": "pantalla-comprado-y-vendido",
  "/admin/reportes/productos": "pantalla-lo-que-se-vende",
  "/admin/reportes/sucursales": "pantalla-sucursales-lado-a-lado",
  "/admin/retazos": "pantalla-retazos",
  "/admin/sistema": "pantalla-sistema",
  "/admin/sitio": "pantalla-visitas-del-sitio",
  "/admin/stock": "pantalla-stock",
  "/admin/stock/inventario": "pantalla-inventario",
  "/admin/sucursales": "pantalla-sucursales",
  "/admin/whatsapp": "pantalla-whatsapp",
  "/atencion": "pantalla-atencion",
  "/mostrador": "pantalla-mostrador",
  "/taller": "pantalla-taller",
};

/** La pantalla del manual de una dirección: la de la ruta más larga que la contiene. */
export function pantallaDelManual(ruta: string): string | null {
  let mejor: string | null = null;
  for (const r of Object.keys(PANTALLA_DE_CADA_RUTA)) {
    const contiene = r === "/admin" ? ruta === "/admin" : ruta === r || ruta.startsWith(r + "/");
    if (contiene && (!mejor || r.length > mejor.length)) mejor = r;
  }
  return mejor ? PANTALLA_DE_CADA_RUTA[mejor] : null;
}
