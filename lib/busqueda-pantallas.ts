import { normalizarBusqueda } from "@/lib/busqueda";

/**
 * Las pantallas que encuentra el buscador del panel (⌘K).
 *
 * Panel sin objeciones (17/12/2026): «reglas», «personal» o «libro iva» no
 * encontraban nada, porque Go busca datos (clientes, pedidos, productos) y no
 * pantallas. Quien no sabe en qué grupo del menú quedó algo escribe su nombre
 * y tiene que llegar. Las otras palabras con que se la busca van en `ALIAS`.
 *
 * Es pura: recibe las pantallas que ese rol puede abrir (sale de `ACCESO` en
 * quien llama) y devuelve las que coinciden, la mejor primero.
 */
export interface PantallaBuscable {
  href: string;
  label: string;
}

/**
 * Pantallas que no están en el menú pero se buscan por su nombre: viven
 * dentro de otra (Tienda y contenido, Stock, Productos). Quien llama las
 * suma a las del menú, filtradas por `puedeEntrar` como todas.
 */
export const PANTALLAS_ADENTRO: PantallaBuscable[] = [
  { href: "/admin/productos/nuevo", label: "Producto nuevo" },
  { href: "/admin/stock?estado=reponer", label: "Para reponer" },
  { href: "/admin/contenido/promociones", label: "Promociones bancarias" },
  { href: "/admin/contenido/carrusel", label: "Carrusel de la portada" },
  { href: "/admin/contenido/banners", label: "Avisos y banners" },
];

const ALIAS_DEL_SITIO: Record<string, string> = {
  "/admin/productos/nuevo": "cargar alta subir agregar crear foto",
  "/admin/stock?estado=reponer": "reponer sin stock faltante falta bajo mínimo agotado comprar",
  "/admin/contenido/promociones": "promo promos banco bancos descuento tarjeta reintegro cuotas modo provincia nación",
  "/admin/contenido/carrusel": "banner banners portada imagen foto inicio canva slider día padre madre",
  "/admin/contenido/banners": "banner aviso cartel catálogo",
  "/admin/contenido/cierres": "vacaciones feriado cerrado cerramos cierre aviso horario especial navidad",
  "/admin/contenido/contacto": "whatsapp teléfono celular número horario horarios dirección contacto sucursales datos",
};

/** Otras palabras con que se busca una pantalla. */
const ALIAS: Record<string, string> = {
  "/admin/personal": "usuarios empleados equipo contraseñas pin puestos cuentas",
  "/admin/reglas": "ajustes opciones",
  "/admin/configuracion": "ajustes opciones",
  "/admin/contenido": "tienda sitio web portada",
  "/admin/contenido/textos": "sitio web página textos fotos",
  "/admin/arca": "impuestos afip iva puntos de venta",
  "/admin/arca/libro-iva": "iva ventas contador",
  "/admin/arca/libro-iva-compras": "iva compras contador",
  "/admin/cierre": "contador asientos fin de mes",
  "/admin/bitacora": "quién hizo qué historial auditoría",
  "/admin/migracion": "importar planillas excel isis",
  "/admin/envios": "flete reparto zonas",
  "/admin/avisos": "correos mails automáticos",
  "/admin/campanas": "mails correos newsletter",
  "/admin/reportes": "ventas números estadísticas",
  "/admin/pagos": "mercado pago transferencias",
  "/admin/caja": "efectivo cajas",
  // Casos de la dueña, A (precios, catálogo y sitio): con sus palabras.
  "/admin/precios": "aumento aumentar subir bajar porcentaje ajuste lista proveedor",
  "/admin/productos": "ocultar consultar sacar sitio publicar catálogo",
  ...ALIAS_DEL_SITIO,
};

function palabras(texto: string): string[] {
  // Sin el tope de seis palabras de `normalizarBusqueda` (es para lo que se
  // escribe): un alias largo perdía sus últimas palabras.
  return texto.split(/\s+/).flatMap((p) => (normalizarBusqueda(p) ?? "").split(" ")).filter(Boolean);
}

/** Las que no dicen qué se busca: «cambiar el whatsapp» busca «whatsapp». */
const DE_RELLENO = new Set(["de", "del", "el", "la", "los", "las", "un", "una", "al", "a", "en", "por", "para", "con", "que", "me", "mi", "y", "lo", "como", "cambiar", "cambio", "cargar", "poner", "ver", "donde"]);

export function pantallasQueCoinciden(termino: string, pantallas: PantallaBuscable[], maximo = 4): PantallaBuscable[] {
  const todas = palabras(termino).filter((p) => p.length >= 2);
  const utiles = todas.filter((p) => !DE_RELLENO.has(p));
  // Solo relleno («cargar»): se busca igual, que también es un nombre.
  const buscadas = utiles.length > 0 ? utiles : todas;
  if (buscadas.length === 0) return [];
  const vistas = new Set<string>();
  return pantallas
    .filter((p) => !vistas.has(p.href) && vistas.add(p.href))
    .map((p) => {
      const nombre = palabras(p.label);
      const otras = palabras(ALIAS[p.href] ?? "");
      let puntos = 0;
      for (const b of buscadas) {
        if (nombre.some((n) => n.startsWith(b))) puntos += 3;
        else if (otras.some((n) => n.startsWith(b))) puntos += 1;
        else return { p, puntos: 0 };
      }
      return { p, puntos };
    })
    .filter((r) => r.puntos > 0)
    .sort((a, b) => b.puntos - a.puntos)
    .slice(0, maximo)
    .map((r) => r.p);
}
