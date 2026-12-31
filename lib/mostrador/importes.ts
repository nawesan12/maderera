import { revisarNumeroDeCheque } from "@/lib/cheques/numero";
import { admiteDecimales } from "@/lib/unidades";
import type { Presentacion } from "@/lib/ventas/forma-de-venta";

/**
 * Las reglas de una venta de mostrador, sin base de datos.
 *
 * Vive aparte de `venta.ts` a propósito: lo que decide si una venta es válida y
 * cuánto suma es aritmética y reglas, y eso se puede probar sin levantar nada.
 * Lo que queda del otro lado es la transacción, que es lo único que de verdad
 * necesita la base.
 */

export type MedioDeMostrador =
  | "efectivo"
  | "debito"
  | "credito"
  | "transferencia"
  | "cuenta_corriente"
  | "cheque";

/**
 * El cheque con el que se paga una venta: lo que lo identifica en el banco.
 * Entra a la cartera al cobrar, atado al renglón del pago.
 */
export interface ChequeDePago {
  tipo: "fisico" | "echeq";
  numero: string;
  banco: string;
  /** `AAAA-MM-DD`, como lo da el campo de fecha. */
  fechaPago: string;
  librador?: string | null;
}

export interface LineaDeVenta {
  /** Nulo para una línea suelta: un corte, un flete, una diferencia. */
  variantId: string | null;
  descripcion: string;
  unidad: string;
  cantidad: number;
  precioUnitario: number;
  /**
   * La fracción de la placa (media, tercio, cuarto…). Es lo único que dice el navegador sobre
   * la presentación: cuánto stock descuenta lo decide el servidor leyendo el
   * producto (`factoresDeStock`).
   */
  presentacion?: Presentacion;
  /**
   * El precio de lista al cargar el renglón (el del buscador, la media placa
   * o la placa del corte). Sirve para marcar en pantalla lo que se cambió a
   * mano y avisar antes de cobrar: el que vale es el que vuelve a buscar Go,
   * que no le cree a este.
   */
  precioLista?: number | null;
  /**
   * El de antes de la oferta, para tacharlo junto al precio (M2S2-030). Solo
   * de la pantalla: Go no lo lee.
   */
  precioAnterior?: number | null;
  /**
   * Lo disponible en la sucursal al agregarlo (el del buscador), para que el
   * renglón diga «faltan» antes de cobrar (mes simulado, M2S3-050). Solo de
   * la pantalla: Go no lo lee.
   */
  disponible?: number | null;
  /**
   * El corte de la venta del que salió el renglón, en la pantalla (ver
   * `lib/mostrador/cortes-de-la-venta.ts`). A Go viaja como `corte`, el
   * índice del despiece en la venta.
   */
  corteId?: string;
  corte?: number;
  /**
   * La placa que se parte: el precio de lista de la entera (y el de antes de
   * la oferta) y las fracciones que vende, para cambiar el pedazo en el
   * renglón sin volver a buscarla (decisión del 31/12/2026). Solo de la
   * pantalla: Go no lo lee.
   */
  venta?: {
    precioEntera: number;
    anteriorEntera: number | null;
    precioMediaPct: number;
    fracciones: string[];
  };
}

/**
 * La cantidad que admite el renglón: lo que se vende por unidad va entero
 * (comité final, M10). Media bisagra se cobraba y se descontaba del stock;
 * Go la rechaza, y acá se redondea al tipearla para que no llegue a cobrarse.
 * Un renglón a mano (sin variante) lleva la unidad que se tipeó y no se toca.
 */
export function cantidadDelRenglon(l: Pick<LineaDeVenta, "variantId" | "unidad">, cantidad: number): number {
  // La placa también va entera (31/12/2026): un pedazo es una fracción, no
  // «1,3 placas» a precio proporcional. El stock sí lleva decimales.
  const porUnidad = l.unidad === "placa" || !admiteDecimales(l.unidad);
  if (!l.variantId || !porUnidad || !Number.isFinite(cantidad) || Number.isInteger(cantidad)) {
    return cantidad;
  }
  return cantidad > 0 ? Math.max(1, Math.round(cantidad)) : cantidad;
}

/**
 * Si la cantidad no entra en lo que se vende por unidad: «2,5*bisagra» desde
 * el buscador. Ahí no se redondea —cobraba tres bisagras, y 0,4 cobraba una,
 * sin decir nada—: no se agrega y se avisa (revisión del carril F).
 */
export function vaSinDecimales(l: Pick<LineaDeVenta, "variantId" | "unidad">, cantidad: number): boolean {
  return cantidadDelRenglon(l, cantidad) !== cantidad;
}

/**
 * El renglón de las pasadas del corte a medida: sin variante y en «pasada»,
 * la misma marca que mira Go (`esPasada` en mostrador/controles.go).
 *
 * Su cantidad es de pasadas y su descripción nombra las piezas, así que en
 * pantalla y en el papel no se muestra la cantidad: «6 piezas» al lado de un
 * 14 se leía como un error, y el vendedor que «corregía» el 14 a 6 cobraba
 * menos de la mitad del corte (T4). Se cambia volviendo a abrir el corte.
 */
export function esLineaDelCorte(l: { variantId?: string | null; unidad: string }): boolean {
  return l.variantId == null && l.unidad === "pasada";
}

/**
 * Lo que la venta deja de cobrar contra la lista, con la regla de Go
 * (ventas.DesvioDeLaVenta): por renglón lo que quedó por debajo de su lista
 * (uno por encima no compensa), más el descuento tipeado sobre el total. La
 * escala automática por medio de pago no cuenta. `base` es el total a precio
 * de lista.
 */
export function desvioDeLaVenta(
  lineas: LineaDeVenta[],
  descuentoManual: number,
): { total: number; base: number } {
  let base = 0;
  let bajo = 0;
  for (const l of lineas) {
    if (l.precioLista != null) {
      base += aCentavos(l.cantidad * l.precioLista);
      const dif = l.precioLista - l.precioUnitario;
      if (dif > 0.005) bajo += aCentavos(dif * l.cantidad);
    } else {
      base += aCentavos(l.cantidad * l.precioUnitario);
    }
  }
  return { total: aCentavos(aCentavos(bajo) + aCentavos(descuentoManual)), base: aCentavos(base) };
}

/** Lo que pasa el porcentaje libre hay que autorizarlo (0 si no hace falta). */
export function aAutorizar(desvio: { total: number; base: number }, porcentajeLibre: number): number {
  if (desvio.total <= 0.005) return 0;
  return desvio.total <= Math.round(desvio.base * porcentajeLibre) / 100 + 0.005 ? 0 : desvio.total;
}

/** Redondeo a centavos, para que la suma de líneas cierre con el total. */
export function aCentavos(n: number): number {
  return Math.round(n * 100) / 100;
}

/**
 * El total de una venta.
 *
 * Cada línea se redondea antes de sumarse, y no al final. Es la diferencia
 * entre el total y la suma de lo que dice cada renglón impreso: si se redondea
 * recién al final, el comprobante muestra tres números que no dan.
 */
export function totalDeLaVenta(lineas: LineaDeVenta[]): number {
  return aCentavos(
    lineas.reduce((suma, l) => suma + aCentavos(l.cantidad * l.precioUnitario), 0),
  );
}

/**
 * Qué le falta o le sobra a una venta para poder cobrarse.
 *
 * Devuelve el motivo en castellano y listo para mostrar, o `null` si está bien.
 */
export function revisarVenta(
  lineas: LineaDeVenta[],
  medioPago: MedioDeMostrador,
  customerId: string | null,
): string | null {
  if (lineas.length === 0) return "Todavía no cargaste nada para cobrar.";

  for (const l of lineas) {
    if (!Number.isFinite(l.cantidad) || l.cantidad <= 0) {
      return `La cantidad de "${l.descripcion}" tiene que ser mayor a cero.`;
    }
    // El renglón guarda la cantidad con dos decimales: con una tercera el
    // papel diría 2,38 × precio y el subtotal sería el de 2,375.
    if (Math.abs(l.cantidad * 100 - Math.round(l.cantidad * 100)) > 1e-6) {
      return `La cantidad de "${l.descripcion}" va con dos decimales como mucho.`;
    }
    if (!Number.isFinite(l.precioUnitario) || l.precioUnitario < 0) {
      return `El precio de "${l.descripcion}" no puede ser negativo.`;
    }
  }

  if (totalDeLaVenta(lineas) <= 0) {
    return "El total tiene que ser mayor a cero.";
  }

  // Fiar exige saber a quién. "Consumidor final" no tiene libro donde anotar.
  if (medioPago === "cuenta_corriente" && !customerId) {
    return "Para cargar a cuenta corriente hace falta elegir el cliente.";
  }

  return null;
}

/**
 * El vuelto, o `null` si con lo que se recibió no alcanza.
 *
 * Se separa del resto porque es lo que se muestra en pantalla mientras quien
 * atiende tipea, antes de cobrar nada.
 */
export function vuelto(total: number, recibido: number): number | null {
  if (!Number.isFinite(recibido) || recibido < total) return null;
  return aCentavos(recibido - total);
}

/* -------------------------------------------------------------------------- */
/* Pagos                                                                       */
/* -------------------------------------------------------------------------- */

/**
 * Un renglón de cómo se pagó.
 *
 * La compra que se paga mitad en efectivo y mitad con débito existe todos los
 * días en un mostrador, y hasta ahora se guardaba como un solo medio con la
 * caja cerrando con una diferencia inventada. El lote y el cupón son el pedido
 * fiscal de la clienta: "el código de que se pagó con qué".
 */
export interface PagoDeVenta {
  medio: MedioDeMostrador;
  importe: number;
  /** Nro de lote del cierre de la terminal. Solo tarjetas. */
  nroLote?: string | null;
  /** Nro de cupón o valor. Solo tarjetas. */
  nroCupon?: string | null;
  /** Qué tarjeta o banco: "Visa Galicia", "Naranja". */
  tarjeta?: string | null;
  /**
   * En cuántas cuotas. Uno o ausente es "un pago".
   *
   * No cambia el importe: las cuotas sin interés las financia el banco y la
   * maderera cobra el total igual. Se guarda para el comprobante y para
   * conciliar contra la liquidación de la terminal.
   */
  cuotas?: number | null;
  /** Solo para el medio `cheque`. */
  cheque?: ChequeDePago | null;
}

/**
 * Los pagos que efectivamente valen: sin renglones vacíos, y con la venta de
 * un solo medio expresada igual que la partida. Todo lo que sigue —la caja, el
 * ticket, el cierre Z— lee de esta forma única.
 */
export function normalizarPagos(
  pagos: PagoDeVenta[] | undefined,
  medioPago: MedioDeMostrador,
  total: number,
): PagoDeVenta[] {
  const conImporte = (pagos ?? []).filter(
    (p) => Number.isFinite(p.importe) && p.importe > 0,
  );
  if (conImporte.length === 0) return [{ medio: medioPago, importe: total }];
  return conImporte.map((p) => ({ ...p, importe: aCentavos(p.importe) }));
}

/**
 * Qué le falta a una venta partida en varios pagos, o `null` si está bien.
 *
 * La suma tiene que dar el total al centavo: un pago de más es plata que el
 * cliente no debía, uno de menos es una venta que dice cobrada y no lo está.
 */
export function revisarPagos(
  pagos: PagoDeVenta[],
  total: number,
  customerId: string | null,
): string | null {
  if (pagos.length > 4) {
    return "Una venta no puede partirse en más de cuatro pagos.";
  }

  const suma = aCentavos(pagos.reduce((s, p) => s + p.importe, 0));
  if (Math.abs(suma - total) > 0.01) {
    return `Los pagos suman ${suma.toFixed(2)} y la venta es de ${total.toFixed(2)}.`;
  }

  if (pagos.some((p) => p.medio === "cuenta_corriente") && !customerId) {
    return "Para cargar a cuenta corriente hace falta elegir el cliente.";
  }

  for (const p of pagos) {
    if (p.medio !== "cheque") continue;
    const problema = revisarChequeDePago(p.cheque);
    if (problema) return problema;
  }

  return null;
}

/**
 * Qué le falta al cheque de un pago. El número es el pedido de la clienta:
 * «para que la gente sepa cuál cheque es en el banco».
 */
export function revisarChequeDePago(cheque: ChequeDePago | null | undefined): string | null {
  if (!cheque) return "Faltan los datos del cheque: banco, número y fecha de pago.";
  const problema = revisarNumeroDeCheque(cheque.numero);
  if (problema) return problema;
  if (!cheque.banco.trim()) return "Poné el banco del cheque.";
  if (!/^\d{4}-\d{2}-\d{2}$/.test(cheque.fechaPago)) return "Poné la fecha de pago del cheque.";
  return null;
}

/** El medio por el que entró más plata. Es lo que guarda `orders.medioPago`. */
export function medioPrincipal(pagos: PagoDeVenta[]): MedioDeMostrador {
  return pagos.reduce((mayor, p) => (p.importe > mayor.importe ? p : mayor))
    .medio;
}

/** Cuánto entró por un medio dado. */
export function importePorMedio(
  pagos: PagoDeVenta[],
  medio: MedioDeMostrador,
): number {
  return aCentavos(
    pagos.filter((p) => p.medio === medio).reduce((s, p) => s + p.importe, 0),
  );
}

/* -------------------------------------------------------------------------- */
/* Descuento                                                                   */
/* -------------------------------------------------------------------------- */

export type TipoDescuento = "porcentaje" | "monto";

/**
 * Cuánta plata se descuenta.
 *
 * Nunca más que el total: un descuento mayor a la venta daría un total negativo
 * y eso no es un descuento, es un error de tipeo. Nunca negativo tampoco, que
 * sería un recargo disfrazado.
 */
export function montoDelDescuento(
  total: number,
  tipo: TipoDescuento,
  valor: number,
): number {
  if (!Number.isFinite(valor) || valor <= 0) return 0;

  const bruto = tipo === "porcentaje" ? (total * valor) / 100 : valor;
  return aCentavos(Math.min(Math.max(bruto, 0), total));
}

/**
 * Aplica el descuento repartiéndolo entre las líneas.
 *
 * Devuelve las líneas con el precio unitario ya rebajado **y el descuento que
 * efectivamente quedó**, que puede diferir del pedido en unos centavos.
 *
 * Eso último no es un descuido, es la única salida honesta. Cada línea vale
 * `cantidad × precio unitario`, las dos con dos decimales, así que hay totales
 * que sencillamente no se pueden expresar: pedir 13% sobre tres líneas raras da
 * un número que ninguna combinación de precios unitarios alcanza. Se puede
 * perseguir con parches de centavos —lo intenté— y el resultado es un total que
 * no coincide con la suma de sus renglones, que es peor.
 *
 * Así que manda la suma de las líneas: se cobra exactamente eso, y el descuento
 * que se anuncia es el que de verdad se hizo.
 *
 * **Por qué se prorratea y no se agrega un renglón negativo.** El renglón
 * negativo se lee más fácil, pero la base imponible de la factura tiene que
 * reflejar lo que efectivamente se cobró por cada cosa: si una placa se vendió
 * con 10% menos, el IVA va sobre el precio con el 10% menos. El ticket sí lo
 * muestra aparte, que es donde importa que se entienda.
 */
export function aplicarDescuento(
  lineas: LineaDeVenta[],
  descuentoPedido: number,
): { lineas: LineaDeVenta[]; descuento: number } {
  const total = totalDeLaVenta(lineas);

  if (descuentoPedido <= 0 || total <= 0) {
    return { lineas, descuento: 0 };
  }

  const factor = Math.max(0, (total - descuentoPedido) / total);

  const rebajadas = alCentavo(
    lineas.map((l) => ({
      ...l,
      precioUnitario: aCentavos(l.precioUnitario * factor),
    })),
    aCentavos(Math.max(0, total - descuentoPedido)),
  );

  return {
    lineas: rebajadas,
    descuento: aCentavos(total - totalDeLaVenta(rebajadas)),
  };
}

/**
 * Lleva la suma de los renglones a `objetivo` (mes simulado, H425): el
 * reparto redondea cada precio, y un descuento de $5.000 quedaba en
 * $5.000,01. Lo que sobra o falta lo toma un renglón de a uno; si no hay,
 * uno cuya cantidad divida la diferencia; si tampoco, uno de cantidad entera
 * se parte en dos (q − 1 al precio repartido y 1 con el centavo). Es
 * `alCentavo` de Go, paso por paso.
 */
function alCentavo(ls: LineaDeVenta[], objetivo: number): LineaDeVenta[] {
  const r = aCentavos(objetivo - totalDeLaVenta(ls));
  if (r === 0 || objetivo <= 0) return ls;
  for (const deAUno of [true, false]) {
    for (let i = 0; i < ls.length; i++) {
      const l = ls[i];
      if ((l.cantidad === 1) !== deAUno || !(l.cantidad > 0)) continue;
      const nuevo = aCentavos(l.precioUnitario + r / l.cantidad);
      if (nuevo <= 0) continue;
      const prueba = ls.map((x, j) => (j === i ? { ...x, precioUnitario: nuevo } : x));
      if (totalDeLaVenta(prueba) === objetivo) return prueba;
    }
  }
  for (let i = 0; i < ls.length; i++) {
    const l = ls[i];
    if (l.cantidad < 2 || l.cantidad !== Math.trunc(l.cantidad)) continue;
    const uno = { ...l, cantidad: 1, precioUnitario: aCentavos(l.precioUnitario + r) };
    if (uno.precioUnitario <= 0) continue;
    const prueba = [...ls.slice(0, i), { ...l, cantidad: l.cantidad - 1 }, uno, ...ls.slice(i + 1)];
    if (totalDeLaVenta(prueba) === objetivo) return prueba;
  }
  return ls;
}

/* -------------------------------------------------------------------------- */

/** Lo que el vendedor tipeó en el buscador, separado en cantidad y búsqueda. */
export interface TipeoDelBuscador {
  cantidad: number;
  consulta: string;
  /** Si la cantidad estaba escrita: sirve para mostrarla mientras se tipea. */
  explicita: boolean;
}

/**
 * La cantidad adelante, como en los sistemas de mostrador de toda la vida.
 *
 * «3*pino» son tres tablas de pino. Es el ahorro de clics más grande de la
 * pantalla: sin esto, cada línea que no sea de uno obliga a soltar el teclado,
 * ir hasta el campo de cantidad y volver.
 *
 * **La trampa está en las medidas.** En una maderera se busca «2x4» todo el
 * día, y leído como cantidad eso serían dos unidades de algo llamado «4». Por
 * eso la `x` solo cuenta con espacios de los dos lados —«3 x pino»— y el
 * asterisco, que nadie usa para medir, vale pegado. Un código de catálogo como
 * «18x2750» entra intacto.
 */
export function leerTipeo(texto: string): TipeoDelBuscador {
  const limpio = texto.trim();
  const m = /^(\d+(?:[.,]\d+)?)(?:\s*\*\s*|\s+x\s+)(.+)$/i.exec(limpio);

  if (!m) return { cantidad: 1, consulta: limpio, explicita: false };

  // Dos decimales, como se guarda el renglón: "2,375 x" sería 2,38 en el
  // papel y el servidor lo rechaza.
  const cantidad = Math.round(Number(m[1].replace(",", ".")) * 100) / 100;
  // Cero unidades no es una venta; se lee como si no hubiera prefijo.
  if (!(cantidad > 0)) {
    return { cantidad: 1, consulta: limpio, explicita: false };
  }

  return { cantidad, consulta: m[2].trim(), explicita: true };
}

/**
 * «Mitad efectivo, mitad tarjeta» (objeciones de los empleados, E-03): la
 * primera mitad en pesos redondos, que es la que se cuenta en billetes, y la
 * segunda lo que queda hasta el total, con los centavos.
 */
export function mitadYMitad(total: number): [number, number] {
  if (!(total > 0)) return [0, 0];
  const primera = Math.round(total / 2);
  return [primera, Math.round((total - primera) * 100) / 100];
}
