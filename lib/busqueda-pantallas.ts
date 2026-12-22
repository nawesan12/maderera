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
  { href: "/admin/stock/etiquetas", label: "Etiquetas con código de barras" },
  // Lo perdido en el año al costo, desde Stock (quinta tanda, 95 y 96).
  { href: "/admin/stock/perdidas", label: "Roturas y robos" },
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
  "/admin/contenido/cierres": "vacaciones feriado cerrado cerramos cierre aviso horario especial navidad nochebuena fiestas año nuevo reducido temprano mediodía 24 31",
  "/admin/contenido/contacto": "whatsapp teléfono celular número horario horarios dirección contacto sucursales datos",
  "/admin/contenido/compartir": "google whatsapp compartir vista previa foto título descripción seo link",
};

/** Otras palabras con que se busca una pantalla. */
const ALIAS: Record<string, string> = {
  "/admin/personal": "usuario usuarios empleado empleados equipo contraseñas pin puestos cuentas dar baja alta nuevo nueva fue renuncia blanquear clave rol agregar sumar crear invitar acceso contador vendedor vendedora depósito aserradero vuelve volvió volver reincorporar temporada",
  "/admin/reglas": "ajustes opciones",
  "/admin/configuracion": "ajustes opciones",
  "/admin/contenido": "tienda sitio web portada",
  "/admin/contenido/textos": "sitio web página textos fotos",
  "/admin/arca": "impuestos afip iva puntos de venta",
  "/admin/arca/libro-iva": "iva ventas contador",
  "/admin/arca/libro-iva-compras": "iva compras contador",
  "/admin/cierre": "contador asientos fin de mes excel exportar paquete todo bajar descargar planillas balance existencias valor stock vale galpón valorizado 31 diciembre cierre cerrar año ejercicio",
  "/admin/bitacora": "quién hizo qué historial auditoría empleado",
  "/admin/migracion": "importar planillas excel isis",
  "/admin/envios": "flete reparto zonas",
  "/admin/avisos": "correos mails automáticos",
  "/admin/correos": "no le llegó no me llegó mail correo rebotó rebote reenviar enviados link",
  "/admin/conexiones": "mercado pago whatsapp desconectado conectar token permiso arca certificado vence correo integraciones",
  "/admin/exportar": "exportar descargar bajar todos los datos excel csv respaldo backup cambiar de sistema",
  "/admin/mayoristas": "mayorista mayoristas revendedor revendedores moldava pedido mínimo lista pdf precios gira camión",
  "/admin/sitio": "visitas web estadísticas búsquedas buscan instagram facebook volante link origen qr",
  "/admin/consultas": "contacto formulario mensajes web conseguir piden buscan",
  "/admin/reportes": "ventas números estadísticas vendimos vendido hoy semana mes pasado vendedor vendedores sucursal año anterior comparar comparación diciembre enero mejores clientes compran más ranking regalo",
  "/admin/pagos": "mercado pago transferencias aviso avisó tarde repetido dos veces devolver",
  "/admin/caja": "efectivo cajas descuentos descuento vendedor vendedores dejó de cobrar",
  // Casos de la dueña, B (8 a 14): con las palabras con que lo pregunta.
  "/admin": "vendimos vendido hoy ventas del día mes pasado semana",
  "/admin/clientes": "deudores deuda deben debe morosos plata saldo cobrar avisar precio especial descuento lista constructora borrar datos personales anonimizar ley 25326 privacidad murió falleció fallecido cerró cerro quebró baja fiar fiado cuenta corriente bloquear cortar",
  "/admin/pedidos": "venta ventas anular anulá devolver devolución cobramos cobro nota crédito equivoqué seña señar reserva reservar acopio guardar retira después resto sobró sobrante saldo favor",
  "/admin/cheques": "vencen vencimiento vence semana depositar cobrar rechazados rechazado rebotó rebote rebotado sin fondos echeq",
  // Casos de la dueña, A (precios, catálogo y sitio): con sus palabras.
  "/admin/precios": "aumento aumentar subir bajar porcentaje ajuste lista proveedor cero ceros equivocado mal cargado volver atrás deshacer programar programado primero mes enero cartel colgar imprimir pared mostrador pdf vendido quién",
  "/admin/productos": "ocultar consultar sacar sitio publicar catálogo borré borrar borrado sin querer recuperar foto fotos medida medidas volver poner variante nueva espesor",
  // Segunda tanda, F (cuando algo sale mal): con las palabras con que lo dice.
  "/admin/stock": "contar conteo contamos galpón no coincide inventario sobra sobran faltan diferencia",
  // Tercera tanda, J (la temporada y el volumen): con sus palabras.
  "/admin/stock/inventario": "inventario anual fin de año contar todo galpón sectores varios a la vez celular teléfono",
  "/admin/proveedores": "lista excel planilla costos importar actualizar cambiar cambiamos nuevo otro proveedor baja dejar comprar",
  "/admin/facturacion": "arca no responde caído cayó pendiente pendientes autorizar factura facturas",
  "/admin/presupuestos": "rechacé rechazado volver abrir reabrir deshacer",
  // Casos de la dueña (C): con las palabras con que lo pide.
  "/admin/whatsapp": "bot apagar prender atiendo yo mensajes chat",
  "/admin/cortes": "taller cuando sale urgente apurar prioridad",
  "/admin/mi-contrasena": "cambiar clave olvidé contraseña sesiones sesión abierta perdí celular teléfono robaron cerrar",
  // Casos del equipo (D, 21 a 27): con las palabras del mostrador y el depósito.
  "/admin/retazos": "retazo retal retales sobrante sobrantes recorte recortes pedazo pedazos",
  // Cuarta tanda, O (el galpón y las máquinas): con sus palabras.
  "/admin/stock/etiquetas": "etiqueta etiquetas código de barras imprimir lector escanear rollo",
  "/admin/cortes/mantenimiento": "sierra afilar cambiar disco seccionadora máquina metros service",
  "/admin/compras/reponer": "orden de compra pedido proveedor mínimo reponer faltante armar",
  // Tercera tanda, H (los números para crecer): con las palabras con que lo pregunta.
  "/admin/reportes/compras-y-ventas": "comprado vendido compré vendí compras ventas entró salió mes producto mercadería",
  "/admin/reportes/productos": "más vendido vendidos ranking quieto quietos parado parada inmovilizado no se mueve no se vende sin ventas oferta liquidar",
  "/admin/reportes/sucursales": "comparar comparación sucursales ticket promedio lado a lado aserradero casa central",
  // Quinta tanda: con las palabras de fin de año y de lo que sale mal.
  "/admin/compras/gastos": "gasto gastos sueldo sueldos aguinaldo sac bono pagar empleados alquiler luz servicios",
  "/admin/compras/pagos": "debemos deuda deudas proveedores pagar pago pagos vence vencen le debo",
  "/admin/campanas": "mails correos newsletter saludo saludar felices fiestas navidad fin año nuevo",
  "/admin/clientes/vendedores": "vendedor vendedores calle salón se fue renunció pasar clientes cartera asignados reasignar",
  "/admin/stock/perdidas": "rotura roturas roto rota robo robos robaron robó merma mermas dañado dañada dañados perdimos perdido pérdida pérdidas faltante faltantes denuncia",
  "/admin/clientes/sin-comprar": "dejaron de comprar no compran no vienen hace mucho perdidos inactivos llamar recuperar volver",
  ...ALIAS_DEL_SITIO,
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
  "lo", "los", "mas", "me", "mi", "nos", "o", "para", "por", "que", "quien", "quienes", "se", "su", "un", "una", "y", "como", "donde", "contra",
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

/** Las que no dicen qué se busca: «cambiar el whatsapp» busca «whatsapp». */
const DE_RELLENO = new Set(["de", "del", "el", "la", "los", "las", "un", "una", "al", "a", "en", "por", "para", "con", "que", "me", "mi", "y", "lo", "como", "cambiar", "cambio", "cargar", "poner", "ver", "donde"]);

export function pantallasQueCoinciden(termino: string, pantallas: PantallaBuscable[], maximo = 4): PantallaBuscable[] {
  // Sin las palabras vacías ni los números (el número lo busca Go). Si no
  // queda nada («cargar»), se busca igual: también es un nombre.
  const todas = palabras(termino).filter((p) => p.length >= 2 && !/^\d+$/.test(p));
  const utiles = todas.filter((p) => !VACIAS.has(p) && !DE_RELLENO.has(p));
  const buscadas = utiles.length > 0 ? utiles : todas.filter((p) => !VACIAS.has(p));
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
