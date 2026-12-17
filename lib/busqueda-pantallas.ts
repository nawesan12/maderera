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
};

function palabras(texto: string): string[] {
  return (normalizarBusqueda(texto) ?? "").split(" ").filter(Boolean);
}

export function pantallasQueCoinciden(termino: string, pantallas: PantallaBuscable[], maximo = 4): PantallaBuscable[] {
  const buscadas = palabras(termino).filter((p) => p.length >= 2);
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
