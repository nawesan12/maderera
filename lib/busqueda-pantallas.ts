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
  "/admin/reportes": "ventas números estadísticas vendimos vendido hoy semana mes pasado vendedor vendedores sucursal",
  "/admin/pagos": "mercado pago transferencias",
  "/admin/caja": "efectivo cajas",
  // Casos de la dueña, B (8 a 14): con las palabras con que lo pregunta.
  "/admin": "vendimos vendido hoy ventas del día mes pasado semana",
  "/admin/clientes": "deudores deuda deben debe morosos plata saldo cobrar avisar precio especial descuento lista constructora",
  "/admin/pedidos": "venta ventas anular anulá devolver devolución cobramos cobro nota crédito equivoqué",
  "/admin/cheques": "vencen vencimiento vence semana depositar cobrar rechazados echeq",
};

/**
 * Cajas: «faltan $ 5.000», «cierre de caja», «diferencia». Va aparte para no
 * pisar la línea de arriba, que comparten otras pantallas.
 */
const ALIAS_DE_CAJA = "cierre cierres cerrar cerramos arqueo turno turnos faltan faltante sobra sobrante diferencia diferencias";

/**
 * Las palabras que no buscan nada: con ellas «¿quién nos debe plata?» no
 * encontraba nada, porque todas las palabras tienen que coincidir.
 */
const VACIAS = new Set([
  "a", "al", "con", "cual", "cuanto", "cuantos", "de", "del", "el", "en", "esa", "ese", "esta", "este", "hay", "la", "las", "le", "les",
  "lo", "los", "mas", "me", "mi", "nos", "para", "por", "que", "quien", "quienes", "se", "su", "un", "una", "y", "como", "donde", "contra",
]);

function palabras(texto: string): string[] {
  return (normalizarBusqueda(texto.replace(/[¿?¡!.,;:$%()«»"']/g, " ")) ?? "").split(" ").filter(Boolean);
}

/**
 * Las de una pantalla, sin el tope de seis palabras de lo que se escribe
 * (`normalizarBusqueda` corta ahí): un alias largo perdía sus últimas.
 */
function palabrasDeLaPantalla(texto: string): string[] {
  return texto
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
}

export function pantallasQueCoinciden(termino: string, pantallas: PantallaBuscable[], maximo = 4): PantallaBuscable[] {
  // Sin las palabras vacías ni los números (el número lo busca Go).
  const buscadas = palabras(termino).filter((p) => p.length >= 2 && !VACIAS.has(p) && !/^\d+$/.test(p));
  if (buscadas.length === 0) return [];
  const vistas = new Set<string>();
  return pantallas
    .filter((p) => !vistas.has(p.href) && vistas.add(p.href))
    .map((p) => {
      const nombre = palabrasDeLaPantalla(p.label);
      const otras = palabrasDeLaPantalla(`${ALIAS[p.href] ?? ""} ${p.href === "/admin/caja" ? ALIAS_DE_CAJA : ""}`);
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
