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
  "/admin/personal": "usuarios empleados equipo contraseñas pin puestos cuentas dar baja alta nuevo nueva fue renuncia blanquear clave rol",
  "/admin/reglas": "ajustes opciones",
  "/admin/configuracion": "ajustes opciones",
  "/admin/contenido": "tienda sitio web portada",
  "/admin/contenido/textos": "sitio web página textos fotos",
  "/admin/arca": "impuestos afip iva puntos de venta",
  "/admin/arca/libro-iva": "iva ventas contador",
  "/admin/arca/libro-iva-compras": "iva compras contador",
  "/admin/cierre": "contador asientos fin de mes excel exportar paquete todo bajar descargar planillas",
  "/admin/bitacora": "quién hizo qué historial auditoría empleado",
  "/admin/migracion": "importar planillas excel isis",
  "/admin/envios": "flete reparto zonas",
  "/admin/avisos": "correos mails automáticos",
  "/admin/campanas": "mails correos newsletter",
  "/admin/reportes": "ventas números estadísticas",
  "/admin/pagos": "mercado pago transferencias",
  "/admin/caja": "efectivo cajas",
  // Casos de la dueña (C): con las palabras con que lo pide.
  "/admin/whatsapp": "bot apagar prender atiendo yo mensajes chat",
  "/admin/clientes": "borrar datos personales anonimizar ley 25326 privacidad",
  "/admin/cortes": "taller cuando sale",
  "/admin/mi-contrasena": "cambiar clave olvidé",
};

/**
 * Lo que no dice qué se busca: «se fue un empleado» buscaba también «se» y
 * «un», y no encontraba Personal.
 */
const VACIAS = new Set(["el", "la", "los", "las", "un", "una", "de", "del", "al", "a", "se", "que", "me", "mi", "le", "lo", "en", "y", "o", "por", "para", "con"]);

/**
 * Sin tildes ni mayúsculas, palabra por palabra. Sin el tope de seis palabras
 * de `normalizarBusqueda` (es de la caché del catálogo): cortaba los alias
 * largos y «se fue un empleado» no llegaba a «fue».
 */
function palabras(texto: string): string[] {
  return texto
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
}

export function pantallasQueCoinciden(termino: string, pantallas: PantallaBuscable[], maximo = 4): PantallaBuscable[] {
  const buscadas = palabras(termino).filter((p) => p.length >= 2 && !VACIAS.has(p));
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
