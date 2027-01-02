/**
 * Los roles del panel.
 *
 * Vive fuera de `lib/dal/session.ts` porque eso es `server-only` y el menú
 * lateral es un componente de cliente. Acá no hay nada que consultar ni que
 * proteger: es el tipo y una función pura, y las dos partes necesitan las
 * mismas para no escribir la lista de roles dos veces.
 */
export type RolStaff = "admin" | "vendedor" | "deposito" | "aserradero" | "contador";

/**
 * A dónde va cada rol cuando entra o cuando lo rebotan de una sección.
 *
 * El aserradero no arranca en el resumen: arranca en su pantalla. Mandarlo al
 * resumen sería mostrarle ventas del mes, que no es lo suyo y con lo que no
 * puede hacer nada.
 */
/**
 * Cómo se llama cada rol en pantalla.
 *
 * Estaba escrito solo en el encabezado del panel, así que la bitácora mostraba
 * `deposito` en minúscula y sin tilde mientras la barra de arriba, en la misma
 * pantalla, decía "Depósito".
 */
export const ETIQUETA_ROL: Record<RolStaff, string> = {
  admin: "Administración",
  vendedor: "Ventas",
  deposito: "Depósito",
  aserradero: "Aserradero",
  contador: "Contador",
};

/**
 * Qué ve cada puesto, en una línea, para quien da el alta (panel sin
 * objeciones, 17/12/2026): elegir «Depósito» o «Contador» sin saber qué
 * abre cada uno era elegir a ciegas. Tiene que coincidir con `ACCESO`.
 */
export const QUE_VE_EL_ROL: Record<RolStaff, string> = {
  admin: "Todo el panel: precios, caja, reportes, personal y reglas.",
  vendedor: "Mostrador, pedidos, clientes, WhatsApp, productos y stock. Sin caja, precios ni reportes.",
  deposito: "Pedidos para preparar, stock, recepciones, reparto y cortes. Sin precios ni plata.",
  aserradero: "Solo el taller: los cortes que tiene que hacer.",
  contador: "Mira sin cambiar nada: facturación, ARCA, libros IVA, cheques, reportes de ventas facturadas y el cierre del mes.",
};

/** El nombre de un rol, tolerando los que vengan sueltos de la base. */
export function etiquetaDeRol(rol: string | null): string | null {
  if (!rol) return null;
  return ETIQUETA_ROL[rol as RolStaff] ?? rol;
}

export function inicioDelRol(rol: RolStaff | null): string {
  if (rol === "contador") return "/admin/cierre";
  return rol === "aserradero" ? "/taller" : "/admin";
}

/**
 * Quién puede entrar a cada sección del panel.
 *
 * **Es una sola fuente y no dos.** Antes esta lista vivía en el menú lateral, y
 * el menú solo esconde: escondía Precios, ARCA, Cobros y Caja de quien no era
 * admin, pero las páginas solo pedían ser personal. Un vendedor tecleando la
 * dirección entraba igual y podía cambiar precios. Se comprobó con un usuario
 * de rol vendedor: de las seis pantallas restringidas, cinco se abrían.
 *
 * Ahora el menú filtra con esto y cada página lo exige con esto. Agregar una
 * sección nueva sin decidir quién la ve la deja abierta a todo el personal, que
 * es la decisión por defecto correcta para una pantalla de consulta y hay que
 * pensarla dos veces para una que toca plata.
 *
 * Vive acá y no en `lib/dal/session.ts` porque ese módulo es `server-only` y el
 * menú es un componente de cliente.
 */
export const ACCESO: Record<string, readonly RolStaff[]> = {
  "/admin": ["admin", "vendedor", "deposito"],
  "/admin/pedidos": ["admin", "vendedor", "deposito"],
  "/admin/whatsapp": ["admin", "vendedor"],
  /*
   * La configuración de WhatsApp es del admin: prender un aviso le escribe a
   * todos los clientes que lleguen a ese estado, y cada mensaje se cobra. El
   * diagnóstico muestra además datos de la cuenta de Meta.
   */
  "/admin/whatsapp/configuracion": ["admin"],
  "/admin/presupuestos": ["admin", "vendedor"],
  /*
   * Los cortes los ve todo el personal, **incluido el aserradero**, que es el
   * único rol que no tiene el panel detrás: la ficha de un trabajo y el formato
   * para la máquina son suyos y se ajustan parados frente a la seccionadora.
   *
   * Hay que declararlo y no dejarlo heredar de `/admin`, que excluye al
   * aserradero. Adentro de esta carpeta manda la clave más larga, y por eso
   * `/admin/cortes/tarifas` sigue siendo solo del admin: el precio por pasada
   * fija cuánto entra por caja, y eso no es regular la máquina.
   */
  "/admin/cortes": ["admin", "vendedor", "deposito", "aserradero"],
  "/mostrador": ["admin", "vendedor"],
  /*
   * Las otras dos pantallas de puesto fijo. Como el mostrador, viven **fuera
   * de `/admin`** para no arrastrar el menú lateral, y justamente por eso el
   * layout del panel no las cubre: hay que declararlas igual, porque esta lista
   * es la fuente única y una ruta que no está acá queda librada a lo que decida
   * su propia página.
   *
   * `/atencion` es la misma bandeja que `/admin/whatsapp` a pantalla completa,
   * así que le corresponde el mismo par. Se comprobó que no era así: con un
   * usuario de depósito, `/admin/whatsapp` rebotaba y `/atencion` abría, con
   * las conversaciones de los clientes y su saldo al costado.
   */
  "/atencion": ["admin", "vendedor"],
  "/taller": ["admin", "vendedor", "deposito", "aserradero"],
  "/admin/productos": ["admin", "vendedor"],
  /*
   * Categorías y subcategorías: las ordena quien carga productos, que es quien
   * se da cuenta de que falta una. Se declara aunque herede lo mismo porque es
   * pantalla del menú, y el permiso de la API de Go sale de esta clave.
   */
  "/admin/productos/rubros": ["admin", "vendedor"],
  "/admin/stock": ["admin", "vendedor", "deposito"],
  "/admin/stock/inventario": ["admin", "vendedor", "deposito"],
  /*
   * Los retazos que sobran de los cortes (casos del equipo, 25): los guarda
   * el aserradero desde la ficha del corte y los busca quien vende.
   */
  "/admin/retazos": ["admin", "vendedor", "deposito", "aserradero"],
  "/admin/precios": ["admin"],
  "/admin/clientes": ["admin", "vendedor"],
  "/admin/profesionales": ["admin", "vendedor"],
  /*
   * Quienes bajaron el catálogo de Moldava: los llaman los mismos que
   * atienden Profesionales, donde aparecen los pendientes.
   */
  "/admin/catalogo-moldava": ["admin", "vendedor"],
  "/admin/mayoristas": ["admin", "vendedor"],
  "/admin/documentacion": ["admin", "vendedor"],
  "/admin/contenido": ["admin"],
  "/admin/eventos": ["admin", "vendedor"],
  "/admin/pagos": ["admin"],
  /*
   * El contador (repasada contable, 25/11) entra solo a lo que lo nombra, y
   * desde el 17/12/2026 también **mira** Facturación, ARCA, Cheques y
   * Reportes: no emite, no anula ni cambia nada (`SOLO_LECTURA`). De todo
   * ve el circuito blanco, y el filtro está en Go, no en la pantalla.
   */
  "/admin/facturacion": ["admin", "contador"],
  // Emitir una factura a mano y configurar ARCA (certificado, puntos de
  // venta, padrón) no son de mirar: solo el admin.
  "/admin/facturacion/nueva": ["admin"],
  "/admin/arca": ["admin", "contador"],
  "/admin/arca/configuracion": ["admin"],
  "/admin/arca/libro-iva": ["admin", "contador"],
  "/admin/arca/libro-iva-compras": ["admin", "contador"],
  "/admin/avisos": ["admin"],
  // Una campaña sale a toda la cartera de una vez: un error ahí no se
  // deshace, así que la manda quien decide qué dice la maderera hacia afuera.
  "/admin/campanas": ["admin"],
  "/admin/caja": ["admin"],
  /*
   * Compras. Lo que se le paga a un proveedor y a qué costo entró cada tabla es
   * tan sensible como los precios de venta: de ahí sale el margen, que es el
   * número que no se muestra en el mostrador.
   */
  "/admin/proveedores": ["admin"],
  /*
   * El depósito recibe el camión y controla el remito (mes simulado, H097):
   * entra a recepciones, corrige lo que vino y la confirma, sin ver precios.
   * Cargar una a mano, con sus costos, y anularla queda para el admin.
   */
  "/admin/recepciones": ["admin", "deposito"],
  "/admin/recepciones/nueva": ["admin"],
  /*
   * Las de compras van **una por una y no solo el prefijo**.
   *
   * `puedeEntrar` toma la clave más larga que sea prefijo, así que
   * `/admin/compras` alcanzaba para cerrar las páginas. Pero el menú filtra con
   * `quienEntra`, que busca la ruta **exacta**: sin estas líneas devolvía `null`
   * y le mostraba Pagos, Gastos y Facturas de compra a todo el personal, que al
   * entrar rebotaba. Es justamente lo que advierte el comentario de arriba.
   */
  "/admin/compras": ["admin"],
  "/admin/compras/ordenes": ["admin"],
  "/admin/compras/facturas": ["admin"],
  "/admin/compras/pagos": ["admin"],
  "/admin/compras/gastos": ["admin"],
  // La cartera de cheques es plata en juego: mismo criterio que Pagos. El
  // contador la mira (solo los del circuito blanco).
  "/admin/cheques": ["admin", "contador"],
  "/admin/cierre": ["admin", "contador"],
  // Los reportes son los números del negocio: quién compra, cuánto se vende y
  // a qué margen. Es la misma sensibilidad que precios y cobros. El contador
  // ve las ventas que salieron facturadas enteras; la reposición, que mezcla
  // lo vendido de los dos circuitos y es para comprar, no.
  "/admin/reportes": ["admin", "contador"],
  "/admin/reportes/reposicion": ["admin"],
  // Lo más vendido y lo quieto mezcla los dos circuitos, como la reposición.
  // Las sucursales lado a lado sí: al contador, solo lo facturado entero.
  "/admin/reportes/productos": ["admin"],
  "/admin/reportes/compras-y-ventas": ["admin"],
  "/admin/reportes/sucursales": ["admin", "contador"],
  // Lo que gastaba cada cliente: números del negocio, no del mostrador.
  "/admin/clientes/sin-comprar": ["admin"],
  // Roturas, robos y faltantes del año al costo (casos, quinta tanda, 95 y 96).
  "/admin/stock/perdidas": ["admin"],
  // Las visitas del sitio y de dónde vienen (casos, 63 y 64): números del negocio.
  "/admin/sitio": ["admin"],
  // Lo que escriben desde el sitio, para contestar (casos, 65): como Presupuestos.
  "/admin/consultas": ["admin", "vendedor"],
  "/admin/sucursales": ["admin"],
  // Una tarifa de envío es un precio: no la cambia quien atiende el mostrador.
  "/admin/envios": ["admin"],
  /* El reparto lo arma el depósito con quien vende: qué sale y adónde. */
  "/admin/reparto": ["admin", "vendedor", "deposito"],
  "/admin/reglas": ["admin"],
  // Las dos reglas que fijan cuánto entra por caja: tarifa de corte y
  // descuento por forma de pago. Son precios, no operación.
  "/admin/cortes/tarifas": ["admin"],
  // Tomar un corte es del mostrador, como «Nuevo corte» en la cola (H127):
  // el aserradero abría el alta escribiendo la dirección, sin buscador de
  // clientes ni de placas, y recién Go lo frenaba al mandar (mes simulado).
  "/admin/cortes/nuevo": ["admin", "vendedor", "deposito"],
  // El mantenimiento de las máquinas (78): lo anota quien está al lado.
  "/admin/cortes/mantenimiento": ["admin", "deposito", "aserradero"],
  // Armar las órdenes de compra de lo que está por debajo del mínimo (79).
  "/admin/compras/reponer": ["admin"],
  "/admin/precios/formas-de-pago": ["admin"],
  "/admin/migracion": ["admin"],
  "/admin/bitacora": ["admin"],
  // Los trabajos automáticos que fallaron y las tareas del worker: a donde
  // lleva el aviso de un trabajo fallido (mes simulado, M2S2-061).
  "/admin/sistema": ["admin"],
  // La página de tarjetas con lo que se toca poco (menú corto, 30/11).
  "/admin/configuracion": ["admin"],
  "/admin/correos": ["admin"],
  "/admin/conexiones": ["admin"],
  // Las conexiones con Claude de todo el personal (conector MCP, 29/12).
  "/admin/claude": ["admin"],
  // El agente de IA de Meta del WhatsApp (1/1/2027): lo conecta el admin.
  "/admin/agente-meta": ["admin"],
  "/admin/exportar": ["admin"],
  // Dar usuario al personal y cambiarle el puesto es repartir permisos.
  "/admin/personal": ["admin"],
  /*
   * Las guías son de **todo** el personal, aserradero incluido: la número 8
   * está escrita para el taller.
   *
   * Hay que declararla aunque "la vea todo el mundo", porque `puedeEntrar`
   * toma la clave más larga que sea prefijo y sin esta línea heredaba de
   * `/admin`, que no incluye al aserradero. Es el mismo mecanismo que ya se
   * documentó para las de compras: no declarar **también** decide.
   */
  "/admin/ayuda": ["admin", "vendedor", "deposito", "aserradero", "contador"],
  // La contraseña de cada uno, desde el menú de su nombre.
  "/admin/mi-contrasena": ["admin", "vendedor", "deposito", "aserradero", "contador"],
};

/**
 * Los roles que miran sin cambiar nada (17/12/2026): el contador entra a
 * Facturación, ARCA, Cheques y Reportes para ver, y ningún botón que emite,
 * anula, cobra, carga o guarda es para él. Go lo exige ruta por ruta
 * (`roles.QuienModifica`); la pantalla esconde los botones con
 * `puedeModificar`.
 */
export const SOLO_LECTURA: readonly RolStaff[] = ["contador"];

/** Si un rol, además de entrar a una ruta, puede cambiar algo en ella. */
export function puedeModificar(ruta: string, rol: RolStaff | null): boolean {
  return puedeEntrar(ruta, rol) && !SOLO_LECTURA.includes(rol as RolStaff);
}

/**
 * Quién mueve plata desde la ficha de un pedido: cobrarlo, emitirle el recibo,
 * facturarlo (T3, 18/11/2026). Pedidos lo abre también el depósito, que
 * prepara y entrega, y hasta ahora podía marcar un pedido como cobrado sin
 * recibo ni caja. La ficha se le sigue mostrando; los botones de plata, no.
 * También registra, desde la ficha del cliente, que el banco rechazó un
 * cheque (H272): quien no es admin, con el PIN de uno.
 */
export const MANEJAN_PLATA: readonly RolStaff[] = ["admin", "vendedor"];

/**
 * Quién decide en la cola de corte: marcarlo urgente, entregarlo, anularlo o
 * corregirlo. Todos los de `/admin/cortes` menos el aserradero, que empieza y
 * termina (mes simulado, H115).
 */
export const DECIDEN_EN_LA_COLA: readonly RolStaff[] = ["admin", "vendedor", "deposito"];

/** Los roles que pueden entrar a una ruta, o `null` si la ve todo el personal. */
export function quienEntra(ruta: string): readonly RolStaff[] | null {
  return ACCESO[ruta] ?? null;
}

/**
 * Si un rol puede entrar a una dirección, incluidas las de adentro.
 *
 * Toma la clave más larga que sea prefijo: `/admin/pedidos/PED-1` hereda de
 * `/admin/pedidos`. Va por segmento y no por texto para que `/admin/pagos` no
 * termine cubriendo una futura `/admin/pagos-especiales`, que sería otra
 * sección y otra decisión.
 */
export function puedeEntrar(ruta: string, rol: RolStaff | null): boolean {
  if (!rol) return false;

  let mejor: readonly RolStaff[] | null = null;
  let largo = -1;

  for (const [clave, permitidos] of Object.entries(ACCESO)) {
    if (ruta !== clave && !ruta.startsWith(clave + "/")) continue;
    if (clave.length > largo) {
      largo = clave.length;
      mejor = permitidos;
    }
  }

  // Sin regla declarada entra todo el personal menos el contador: una
  // sección nueva no queda trabada por olvido, pero tampoco abierta sin que
  // se note en esta lista. El contador entra solo a lo que lo nombra.
  return mejor ? mejor.includes(rol) : rol !== "contador";
}

/**
 * Qué rol le queda a una cuenta web cuando se le aprueba el acceso profesional.
 *
 * Devuelve `null` cuando no hay que tocarlo.
 *
 * **El personal conserva su rol.** Apareció probando el alta: alguien del
 * equipo manda el formulario público para ver cómo quedó, se aprueba la
 * solicitud, y el rol `profesional` le pisa el `staff` con el que entra al
 * panel. Queda afuera del sistema sin ninguna pista de por qué.
 *
 * La lista de precios se le asigna igual —un empleado puede comprar con precio
 * de profesional—; lo que no cambia es por qué puerta entra.
 */
export function rolTrasAprobarProfesional(
  rolActual: string | null | undefined,
): "profesional" | null {
  return rolActual === "staff" ? null : "profesional";
}

/**
 * Si un rol edita el contenido del sitio: entra a Textos y fotos del sitio.
 * Decide quién ve «Editar esta página» en las páginas públicas (20/12/2026);
 * la página del panel lo vuelve a exigir igual.
 */
export function puedeEditarElSitio(rol: RolStaff | null): boolean {
  return puedeEntrar("/admin/contenido/textos", rol);
}
