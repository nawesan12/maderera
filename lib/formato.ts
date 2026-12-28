/**
 * Formatos compartidos por todo el sitio: importes, fechas, CUIT, plurales.
 *
 * Los precios llegan desde la base como string (columna `numeric`), no como
 * number: convertirlos a punto flotante para mostrarlos abre la puerta a que
 * alguien los sume así, y los importes que terminan en una factura no se calculan
 * con floats.
 *
 * Vive en `lib/` y no en `components/admin/` porque el portal del cliente
 * necesita exactamente los mismos formatos que el panel: una fecha que se lee
 * distinto de un lado y del otro es un error que nadie reporta pero todos notan.
 */

import { aWaId } from "@/lib/whatsapp/numeros";

export const moneda = new Intl.NumberFormat("es-AR", {
  style: "currency",
  currency: "ARS",
  maximumFractionDigits: 0,
});

export function formatearPrecio(valor: string | number | null): string {
  if (valor === null) return "A consultar";

  const numero = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(numero) || numero <= 0) return "A consultar";

  return moneda.format(numero);
}

/**
 * Formatea un importe cualquiera, incluidos el cero y los negativos.
 *
 * `formatearPrecio` está pensado para el catálogo, donde un precio en cero
 * significa "todavía no lo cargamos" y por eso se lee "A consultar". Un saldo
 * de cuenta corriente es otra cosa: cero quiere decir que no se debe nada, y un
 * negativo es plata a favor del cliente. Confundir las dos cosas hacía que la
 * cuenta saldada apareciera como "A consultar".
 */
export function formatearMonto(valor: string | number | null): string {
  if (valor === null) return "—";

  const numero = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(numero)) return "—";

  // Con centavos, los centavos (mes simulado): el mostrador decía «$ 203.567»
  // y la cuenta del cliente «$ 203.566,50» para la misma venta. Lo que
  // redondea a cero es «$ 0»: Intl dice «-$ 0» (mes simulado, H148).
  const centavos = Math.round(numero * 100);
  if (centavos === 0) return moneda.format(0);
  return centavos % 100 !== 0 ? monedaConCentavos.format(numero) : moneda.format(numero);
}

/**
 * El precio unitario de un renglón, con los decimales que hagan falta (de
 * dos a seis) para que cantidad × unitario dé el subtotal, a centavos. Con el
 * unitario redondeado no cerraba: «13 cortes × $ 823» daba 10.699 y el
 * renglón decía 10.701 (mes simulado, M3S2-063). Gemelo de
 * pdf.UnitarioQueCierra en Go.
 */
export function unitarioQueCierra(subtotal: number, cantidad: number): string {
  if (!(cantidad > 0) || !Number.isFinite(subtotal)) return formatearMonto(subtotal);
  const objetivo = Math.round(subtotal * 100);
  const exacto = subtotal / cantidad;
  for (let d = 2; d <= 6; d++) {
    const f = 10 ** d;
    const u = Math.round(exacto * f) / f;
    if (Math.round(u * cantidad * 100) === objetivo) {
      return d === 2 ? formatearMonto(u) : conDecimales(u, d);
    }
  }
  return conDecimales(Math.round(exacto * 1e6) / 1e6, 6);
}

/** Los decimales (de dos a seis) que necesita el unitario para cerrar. */
export function decimalesQueCierran(subtotal: number, cantidad: number): number {
  if (!(cantidad > 0) || !Number.isFinite(subtotal)) return 2;
  const objetivo = Math.round(subtotal * 100);
  const exacto = subtotal / cantidad;
  for (let d = 2; d <= 6; d++) {
    const f = 10 ** d;
    if (Math.round((Math.round(exacto * f) / f) * cantidad * 100) === objetivo) return d;
  }
  return 6;
}

/**
 * Los decimales de la columna del unitario de un comprobante: los del
 * renglón que más necesita, así todos van con la misma precisión. Antes cada
 * renglón llevaba los suyos y el papel fiscal decía «$ 58.857,02»,
 * «$ 36.033,058» y «$ 23.884,2975» (recorrido M4-018 y M4-031). Gemelo de
 * pdf.decimalesDeLaColumna en Go.
 */
export function decimalesDeLaColumna(renglones: { subtotal: number; cantidad: number }[]): number {
  return renglones.reduce((d, r) => Math.max(d, decimalesQueCierran(r.subtotal, r.cantidad)), 2);
}

/** El unitario con exactamente `decimales` decimales (UnitarioConDecimales en Go). */
export function unitarioConDecimales(subtotal: number, cantidad: number, decimales: number): string {
  if (!(cantidad > 0) || !Number.isFinite(subtotal)) return formatearMontoContable(subtotal);
  const f = 10 ** decimales;
  const u = Math.round((subtotal / cantidad) * f) / f;
  return new Intl.NumberFormat("es-AR", {
    style: "currency",
    currency: "ARS",
    minimumFractionDigits: decimales,
    maximumFractionDigits: decimales,
  }).format(u);
}

function conDecimales(valor: number, decimales: number): string {
  return new Intl.NumberFormat("es-AR", {
    style: "currency",
    currency: "ARS",
    minimumFractionDigits: 2,
    maximumFractionDigits: decimales,
  }).format(valor);
}

/**
 * La plata de la caja: los pesos enteros como `formatearMonto` y los
 * centavos solo cuando los hay («$ 50.000», «-$ 0,40»). El efectivo con el
 * descuento del 10 % deja centavos, y redondeados a pesos el arqueo escondía
 * diferencias («-$ 0» en rojo de 40 centavos que faltaban; mes simulado,
 * H164, H263 y H363). Es `formato.Importe` de Go.
 */
export function formatearImporte(valor: string | number | null): string {
  if (valor === null) return "—";
  const numero = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(numero)) return "—";
  const centavos = Math.round(numero * 100);
  if (centavos === 0) return moneda.format(0);
  return centavos % 100 === 0 ? moneda.format(centavos / 100) : monedaConCentavos.format(centavos / 100);
}

/**
 * Un importe contable: siempre con centavos («$ 1.744.020,00»), como los
 * archivos para el estudio y los avisos del cierre. En una columna de cifras
 * del cierre, unas con ,00 y otras sin, quedaban desalineadas (mes simulado,
 * M3S3-034 y M2S4-013). Lo que redondea a cero es «$ 0,00», nunca «-$ 0,00».
 */
export function formatearMontoContable(valor: string | number | null): string {
  if (valor === null) return "—";
  const numero = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(numero)) return "—";
  const centavos = Math.round(numero * 100);
  return monedaConCentavos.format(centavos === 0 ? 0 : centavos / 100);
}

const monedaConCentavos = new Intl.NumberFormat("es-AR", {
  style: "currency",
  currency: "ARS",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

/**
 * Un importe corto para el eje de un gráfico: «$ 9,2 M», «$ 450 mil», «$ 800».
 * Los dos gráficos del panel tenían cada uno el suyo, sin el espacio que
 * `moneda` pone después del signo («$9,2 M» al lado de «$ 9.200.000»).
 */
export function montoAbreviado(valor: number): string {
  if (Math.abs(valor) >= 1_000_000) return `$ ${UN_DECIMAL_SI_HACE_FALTA.format(valor / 1_000_000)} M`;
  if (Math.abs(valor) >= 1_000) return `$ ${Math.round(valor / 1_000)} mil`;
  return moneda.format(valor);
}

const UN_DECIMAL_SI_HACE_FALTA = new Intl.NumberFormat("es-AR", { maximumFractionDigits: 1 });

const UN_DECIMAL = new Intl.NumberFormat("es-AR", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

/**
 * «12,5%»: un porcentaje con coma decimal y un decimal. `toFixed` ponía el
 * punto («12.5%») en Reportes y en la ficha del pedido (comité final).
 */
export function formatearPorcentaje(valor: number): string {
  return `${UN_DECIMAL.format(valor)}%`;
}

const DECIMALES = new Map<number, Intl.NumberFormat>();

/**
 * Un número con coma decimal y una cantidad fija de decimales: «4,5»,
 * «21,00». Es el `toFixed` para mostrar (hallazgo 32): `toFixed` pone el
 * punto, y en pantalla «4.5» se lee como cuatro mil quinientos.
 */
export function formatearDecimal(valor: number, decimales: number): string {
  let f = DECIMALES.get(decimales);
  if (!f) {
    f = new Intl.NumberFormat("es-AR", { minimumFractionDigits: decimales, maximumFractionDigits: decimales });
    DECIMALES.set(decimales, f);
  }
  return f.format(valor);
}

/**
 * El peso de un archivo: «340 KB», «1,5 MB». Nunca «0 KB»: un archivo chico
 * es «1 KB». Sin tamaño, nada.
 */
export function formatearPeso(bytes: number | null): string {
  if (!bytes) return "";
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${formatearDecimal(bytes / 1024 / 1024, 1)} MB`;
}

/**
 * Un importe de la base, listo para meter en un campo editable.
 *
 * No es lo mismo que `formatearMonto`: ese arma "$ 44.992,56" para leer, y eso
 * adentro de un `<input type="number">` no entra. Acá hace falta el número
 * pelado, con punto decimal y **como mucho dos decimales**.
 *
 * Existe porque los costos se guardan en `numeric(12,4)` —un costo promedio
 * ponderado necesita esa precisión para no derivar redondeo tras redondeo— y
 * el driver los devuelve tal cual: el campo mostraba `44992.5600`, que hay que
 * leer dos veces para saber si dice cuarenta y cuatro mil o cuatro millones, y
 * que invita a borrar de más al corregirlo.
 *
 * El cero de más también se saca: `19200.0000` es `19200`, no `19200.00`.
 */
export function importeParaEditar(valor: string | number | null): string {
  if (valor === null || valor === "") return "";

  const numero = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(numero)) return "";

  // `toFixed` y no un redondeo a mano: con dos decimales el error de coma
  // flotante no llega a cambiar el centavo.
  return String(Number(numero.toFixed(2)));
}

/* -------------------------------------------------------------------------- */
/* Fechas                                                                      */
/* -------------------------------------------------------------------------- */

/**
 * La zona de las horas que se muestran. El contenedor de Next corre en UTC, y
 * sin zona explícita toda hora armada en el servidor salía 3 h adelantada (y
 * distinta de la que arma el navegador al hidratar). `fechaHora` y `hora`
 * siempre son instantes; `fechaCorta` y `fechaLarga` distinguen los días
 * guardados a medianoche UTC (ver `fechaSegunTipo`).
 */
export const ZONA = "America/Argentina/Buenos_Aires";

/**
 * Un día guardado como día: medianoche UTC exacta (así guardan las fechas que
 * se cargan en un formulario, «2026-10-15»). Un instante real no cae nunca
 * justo ahí.
 */
function esDia(fecha: Date): boolean {
  return (
    fecha.getUTCHours() === 0 &&
    fecha.getUTCMinutes() === 0 &&
    fecha.getUTCSeconds() === 0 &&
    fecha.getUTCMilliseconds() === 0
  );
}

/**
 * Una fecha que sale bien sea un día o un instante: el día se lee en UTC (si
 * no, en la Argentina sale el anterior) y el instante en hora argentina (si
 * no, el servidor, que corre en UTC, ponía mañana a todo lo de después de las
 * 21).
 */
function fechaSegunTipo(opciones: Intl.DateTimeFormatOptions) {
  const comoDia = new Intl.DateTimeFormat("es-AR", { ...opciones, timeZone: "UTC" });
  const comoInstante = new Intl.DateTimeFormat("es-AR", { ...opciones, timeZone: ZONA });
  return {
    format: (fecha: Date | number) => {
      const d = typeof fecha === "number" ? new Date(fecha) : fecha;
      return (esDia(d) ? comoDia : comoInstante).format(d);
    },
  };
}

export const fechaCorta = fechaSegunTipo({ day: "2-digit", month: "2-digit", year: "2-digit" });

/** «26/11» de un instante, en hora argentina (los movimientos de la cuenta). */
export const diaYMesAR = fechaSegunTipo({ day: "2-digit", month: "2-digit" });

/** «noviembre de 2026» de un instante, en hora argentina. */
export const mesYAnioAR = fechaSegunTipo({ month: "long", year: "numeric" });

/**
 * La clave del mes argentino de un instante («2026-10»): lo de las 22 h del
 * 30/11 es de noviembre, no de diciembre (M2S2-023). El servidor corre en UTC
 * y `getMonth()` daba el mes siguiente.
 */
export function claveDeMesAR(fecha: Date): string {
  return mesYAnioAR.format(fecha);
}

export const fechaLarga = fechaSegunTipo({ day: "numeric", month: "long", year: "numeric" });

/** «30/11»: la fecha prometida de una orden decía «29/11» en Stock (M3S2-025). */
export const diaCorto = fechaSegunTipo({ day: "2-digit", month: "2-digit" });

const diaDeLaSemana = fechaSegunTipo({ weekday: "short" });

/**
 * «lun 30/11»: el día de la semana y el día con barra, como el resto del
 * panel. Pedido junto, Intl de es-AR escribe «lun 30-11» (mes 23, el
 * reparto).
 */
export const diaConSemana = {
  format: (fecha: Date | number) => `${diaDeLaSemana.format(fecha)} ${diaCorto.format(fecha)}`,
};

export const fechaHora = new Intl.DateTimeFormat("es-AR", {
  timeZone: ZONA,
  day: "2-digit",
  month: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

/**
 * El día y la hora de un instante, o solo el día si lo guardado es un día
 * (un gasto): «04/11, 21:00» para algo del 5/11 era la medianoche UTC leída
 * en hora argentina.
 */
export const fechaHoraODia = {
  format: (fecha: Date) => (esDia(fecha) ? diaYMes.format(fecha) : fechaHora.format(fecha)),
};
const diaYMes = new Intl.DateTimeFormat("es-AR", { timeZone: "UTC", day: "2-digit", month: "2-digit" });

export const hora = new Intl.DateTimeFormat("es-AR", {
  timeZone: ZONA,
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

/**
 * Lo hecho en la última media hora: encabeza la lista de presupuestos que
 * esperan y se marca «Recién hecho». Es `MinutosDeRecienHecho` de Go
 * (backend/internal/pedidos/lecturas.go), que ordena.
 */
export const MINUTOS_DE_RECIEN_HECHO = 30;

export function esRecienHecho(fecha: Date | null, ahora: number = Date.now()): boolean {
  if (!fecha) return false;
  const minutos = (ahora - fecha.getTime()) / 60000;
  return minutos >= -1 && minutos < MINUTOS_DE_RECIEN_HECHO;
}

/** "hace 3 días", para listados donde la fecha exacta no aporta. */
export function haceCuanto(fecha: Date | null): string {
  if (!fecha) return "—";

  const minutos = Math.round((Date.now() - fecha.getTime()) / 60000);
  if (minutos < 1) return "recién";
  if (minutos < 60) return `hace ${minutos} min`;

  const horas = Math.round(minutos / 60);
  if (horas < 24) return `hace ${horas} h`;

  const dias = Math.round(horas / 24);
  if (dias === 1) return "ayer";
  if (dias < 30) return `hace ${dias} días`;

  const meses = Math.round(dias / 30);
  return meses === 1 ? "hace un mes" : `hace ${meses} meses`;
}

/**
 * Días que faltan para una fecha. Negativo si ya pasó.
 *
 * Un día guardado como día (un vencimiento: medianoche UTC) se cuenta contra
 * el día de hoy en la Argentina, no contra la hora: restando horas, una
 * factura que vencía hoy pasaba a «hace 1 día» desde las 21.
 */
export function diasHasta(fecha: Date | null, ahora: Date = new Date()): number | null {
  if (!fecha) return null;
  const hoy = Date.parse(`${hoyEnArgentina(ahora)}T00:00:00Z`);
  if (esDia(fecha)) {
    return Math.round((fecha.getTime() - hoy) / 86_400_000);
  }
  // Un instante, por el día argentino en que cae: el cheque con fecha de
  // pago de hoy al mediodía decía «26/11/26 · en 1 día» (mes simulado).
  const dia = Date.parse(`${hoyEnArgentina(fecha)}T00:00:00Z`);
  return Math.round((dia - hoy) / 86_400_000);
}

/* -------------------------------------------------------------------------- */
/* Texto                                                                       */
/* -------------------------------------------------------------------------- */

/** CUIT guardado sin guiones, mostrado como se lee. */
export function formatearCuit(cuit: string | null): string {
  if (!cuit) return "—";
  const limpio = cuit.replace(/\D/g, "");
  if (limpio.length !== 11) return cuit;
  return `${limpio.slice(0, 2)}-${limpio.slice(2, 10)}-${limpio.slice(10)}`;
}

/**
 * El documento con su nombre: «CUIT 30-71234567-8», «DNI 30.111.222».
 *
 * Se decidía por el largo del texto guardado, y un CUIT con guiones (13
 * caracteres) salía «DNI 30-71234567-8», al lado de otro sin guiones
 * («CUIT 20301112220»; mes simulado). Se cuentan los dígitos.
 */
export function documentoConTipo(documento: string): string {
  const digitos = documento.replace(/\D/g, "");
  if (digitos.length === 11) return `CUIT ${formatearCuit(digitos)}`;
  if (digitos.length >= 7 && digitos.length <= 8) return `DNI ${Number(digitos).toLocaleString("es-AR")}`;
  return documento;
}

/**
 * Unidad de venta como se dice en el mostrador.
 *
 * En la base se guarda `metro_cuadrado` porque la calculadora, el carrito y la
 * factura tienen que hablar el mismo idioma sin ambigüedad. Pero al cliente se
 * le muestra "m²": nadie pide quince metro_cuadrado de machimbre.
 *
 * **Tiene que cubrir todo `unitOfSale` de `lib/db/schema/catalog.ts`.** Le
 * faltaban cuatro —entre ellas **tabla**, la del deck— y la del kilo estaba
 * escrita `kilo` cuando el enum dice `kg`: las cinco caían al respaldo y salían
 * a la pantalla como las guarda la base. `tests/formato.test.ts` lo vigila.
 * Tenía además `metro_cubico` y `bolsa`, que no existen en el enum: se sacaron
 * el 1/10/2026 para que este mapa diga exactamente lo mismo que la base.
 */
export const ABREVIATURA_UNIDAD: Record<string, string> = {
  unidad: "u.",
  // «m» y no «ml»: «12 ml» se leía como mililitros (mes simulado).
  metro_lineal: "m",
  metro_cuadrado: "m²",
  tabla: "tabla",
  placa: "placa",
  rollo: "rollo",
  par: "par",
  juego: "juego",
  kg: "kg",
  litro: "l",
  tira: "tira",
};

export function formatearUnidad(unidad: string | null): string {
  if (!unidad) return "u.";
  return ABREVIATURA_UNIDAD[unidad] ?? unidad.replace(/_/g, " ");
}

/** La unidad en plural: «placas», «rollos», «pares»; lo abreviado no cambia. */
export function unidadEnPlural(unidad: string): string {
  if (unidad === "media placa") return "medias placas";
  if (/[.²\s]/.test(unidad) || unidad.length <= 2 || /s$/i.test(unidad)) return unidad;
  return /[aeiouáéíóú]$/i.test(unidad) ? `${unidad}s` : `${unidad}es`;
}

const cantidadLegible = new Intl.NumberFormat("es-AR", { maximumFractionDigits: 3 });

/**
 * La unidad en que se cuenta lo que se vende. Un producto en litros o en
 * kilos que trae su envase en el nombre («Laca Poliuretánica — 4 litros»)
 * se vende y se cuenta por envase: «2 l» eran dos latas de cuatro litros, y
 * el stock decía «41 l» de 41 latas (mes simulado, H110). Ahí es «unidad».
 * Una sola regla para la ficha, el remito, la firma, el stock y el mostrador.
 */
export function unidadDeVenta(unidad: string | null, descripcion: string | null | undefined = ""): string | null {
  if ((unidad === "litro" || unidad === "kg") && /\d\s*(l|lts?|litros?|kg|kilos?)\b/i.test(descripcion ?? "")) {
    return "unidad";
  }
  // La media placa se cuenta en medias: el remito firmado decía «1 placa» de
  // una media (mes simulado 2). La descripción la nombra
  // (ventas.DescripcionConPresentacion).
  if (unidad === "placa" && /\bmedia placa\b/i.test(descripcion ?? "")) return "media_placa";
  return unidad;
}

/**
 * La cantidad con su unidad, concordada: «1 placa», «25 placas», «20 u.»,
 * «2,5 m²». Se leía «Quedan 25 placa» y «4 rollo» en las entregas y «3 placa»
 * en el papel del cliente (mes simulado, H095). Sin unidad, la cifra sola.
 */
const MEDIA_PLACA = /media placa/i;

export function cantidadConUnidad(cantidad: number, unidad: string | null, descripcion = ""): string {
  const n = cantidadLegible.format(cantidad);
  unidad = unidadDeVenta(unidad, descripcion);
  if (!unidad) return n;
  // La línea del corte se cobra por pasada de la sierra; en el papel del
  // cliente es «4 cortes», al lado de «Corte a medida · 3 piezas»: la
  // cantidad sola no se entendía (simulación del mes, H145).
  if (unidad === "pasada") return `${n} ${cantidad === 1 ? "corte" : "cortes"}`;
  // La media placa se cuenta por medias: «1 media», no «1 placa» al lado de
  // «— Media placa, al largo» (mes simulado, M2S3-096). unidadDeVenta ya la
  // pasó a «media_placa»; como UnidadPara en Go.
  if (unidad === "media_placa" || (unidad === "placa" && MEDIA_PLACA.test(descripcion))) {
    return `${n} ${cantidad === 1 ? "media" : "medias"}`;
  }
  const u = formatearUnidad(unidad);
  return `${n} ${cantidad === 1 ? u : unidadEnPlural(u)}`;
}

/**
 * La unidad sola, concordada con la cantidad que va al lado en otro estilo:
 * «119 placas», «2,5 placas», «22 rollos» (el traslado decía «119 placa»).
 */
export function unidadConcordada(cantidad: number, unidad: string | null, descripcion = ""): string {
  return cantidadConUnidad(cantidad, unidad, descripcion).replace(/^\S+\s?/, "");
}

/** Pluraliza sin que quede "1 ítems". */
export function plural(
  cantidad: number,
  singular: string,
  pluralForma?: string,
): string {
  return `${cantidad} ${cantidad === 1 ? singular : (pluralForma ?? singular + "s")}`;
}

/** `plural` con el número con puntos de miles: «1 creado», «1.250 creados». */
export function contar(cantidad: number, singular: string, pluralForma?: string): string {
  return `${cantidad.toLocaleString("es-AR")} ${cantidad === 1 ? singular : (pluralForma ?? singular + "s")}`;
}

/**
 * Fecha sin hora, formateada en UTC.
 *
 * Para fechas que representan un día y no un instante —inicio de actividades,
 * vencimiento del CAE— hay que leerlas en UTC. Con el formateador local, un
 * `1981-03-01` guardado a medianoche UTC se muestra como 28/02 en Argentina,
 * que está tres horas atrás.
 */
export const fechaSolaCorta = new Intl.DateTimeFormat("es-AR", {
  day: "2-digit",
  month: "2-digit",
  year: "2-digit",
  timeZone: "UTC",
});

/**
 * El día de hoy en Argentina, como `aaaa-mm-dd` (el valor de un `<input
 * type="date">`). `new Date().toISOString().slice(0, 10)` da el día UTC:
 * desde las 21 dice mañana, y un gasto cargado a la noche quedaba fechado
 * al día siguiente.
 */
export function hoyEnArgentina(ahora: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    timeZone: "America/Argentina/Buenos_Aires",
  }).format(ahora);
}

/**
 * Convierte a número un importe tipeado por una persona.
 *
 * Hay que aceptar las formas en que se escribe un precio, porque todas llegan:
 * "528300.00" desde un campo numérico del navegador, "528.300,50" como lo
 * escribe alguien en Argentina, y "1.500.000" cuando se tipea a mano sin
 * decimales.
 *
 * Tres reglas, en orden:
 *
 * 1. **Con coma**, la coma es el decimal y los puntos son de miles.
 * 2. **Sin coma y con más de un punto**, todos los puntos son de miles: no hay
 *    ninguna notación decimal con dos puntos.
 * 3. **Sin coma, con un solo punto y exactamente tres cifras después**, el
 *    punto es de miles: «250.000» son doscientos cincuenta mil pesos.
 * 4. **Sin coma y con un solo punto**, en cualquier otro caso, el punto es
 *    decimal y se deja como está.
 *
 * La cuarta regla es la que no se puede relajar: el error opuesto ya ocurrió,
 * y quitar todos los puntos siempre convertía un cobro de $528.300 en uno de
 * $52.830.000, con la factura dada por cobrada de más. Lo que llega del
 * navegador —«528300.00», «1234.5»— nunca trae tres decimales: un importe en
 * pesos tiene dos. La tercera regla se agregó el 1/10/2026, cuando un cheque
 * de «250.000» tipeado a mano se cargó por $250 en el cobro multimedio.
 */
export function parsearImporte(texto: string): number {
  // El signo y la moneda se escriben («$ 420.000,50», «ARS 20.000») y no
  // cambian el número: se sacan antes de leer.
  const limpio = texto
    .replace(/\$|\bars\b/gi, "")
    .trim()
    .replace(/\s/g, "");
  if (!limpio) return NaN;

  if (limpio.includes(",")) {
    return Number(limpio.replace(/\./g, "").replace(",", "."));
  }

  const puntos = (limpio.match(/\./g) ?? []).length;
  if (puntos > 1) return Number(limpio.replace(/\./g, ""));
  if (puntos === 1 && /^-?\d{1,3}\.\d{3}$/.test(limpio)) {
    return Number(limpio.replace(".", ""));
  }

  return Number(limpio);
}

/**
 * Un porcentaje escrito en un campo, listo para mandarle a Go: «8,5», «8,5 %»
 * o «-3» pasan a «8.5» y «-3». Go lee el punto decimal y rechazaba la coma
 * («Porcentaje: tiene que ser un número» con «8,5», que es como se escribe
 * acá). Lo que no se entiende va como está, para que Go diga qué falla.
 */
export function porcentajeParaMandar(texto: string): string {
  const limpio = texto.replace(/%/g, "").trim();
  if (!limpio) return "";
  const n = parsearImporte(limpio);
  return Number.isFinite(n) ? String(n) : texto;
}

/**
 * Lo que vale un campo de plata (`type="text"` con `inputMode="decimal"`),
 * leído con `parsearImporte`: «15.000» son quince mil y «1.234,56», mil
 * doscientos treinta y cuatro con cincuenta y seis. Vacío o ilegible es 0,
 * como el `Number(x) || 0` que reemplaza (comité final, M13: con
 * `type="number"` y `Number()`, «15.000» se guardaba como $15).
 */
export function importeDelCampo(texto: string | null | undefined): number {
  const n = parsearImporte(texto ?? "");
  return Number.isFinite(n) ? n : 0;
}

/**
 * Si lo escrito en un campo de plata no se entiende como importe. Vacío no es
 * ilegible (es cero); «12,5,3» o «abc» sí. El formulario lo marca con
 * `aria-invalid`, lo dice junto al campo y no deja mandar: antes se tomaba
 * como $0 sin avisar.
 */
export function importeIlegible(texto: string | null | undefined): boolean {
  if (!texto || !texto.trim()) return false;
  const n = parsearImporte(texto);
  return !Number.isFinite(n);
}

const IMPORTE_DEL_CAMPO = new Intl.NumberFormat("es-AR", {
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
  useGrouping: true,
});

/**
 * Un importe listo para precargar un campo de plata, como lo escribe una
 * persona: 15000 → «15.000», 1234.5 → «1.234,50». `importeDelCampo` lo lee
 * de vuelta igual. Antes se precargaba con `toFixed(2)` («1234.50», con
 * punto), y después con un solo decimal («1.477.899,5», mes simulado): con
 * centavos, van los dos.
 */
export function importeParaElCampo(valor: number | string | null | undefined): string {
  if (valor === null || valor === undefined || valor === "") return "";
  const n = typeof valor === "string" ? Number(valor) : valor;
  if (!Number.isFinite(n)) return "";
  const redondo = Number(n.toFixed(2));
  return (Math.round(redondo * 100) % 100 === 0 ? IMPORTE_DEL_CAMPO : IMPORTE_CON_CENTAVOS).format(redondo);
}

const IMPORTE_CON_CENTAVOS = new Intl.NumberFormat("es-AR", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
  useGrouping: true,
});

/**
 * El nombre de pila, para saludar.
 *
 * Salta el título profesional. Las fichas del mostrador vienen cargadas como
 * "Arq. Carolina Méndez" o "Ing. Silvia Roldán", y quedarse con la primera
 * palabra saludaba "Hola, Arq.". Se veía en el portal, en el navbar y —lo peor—
 * en las plantillas de WhatsApp, que son mensajes que salen para afuera.
 *
 * Si después del título no queda nada, devuelve el nombre entero: es preferible
 * un saludo formal a uno vacío.
 */
const TITULOS = new Set([
  "arq", "ing", "lic", "dr", "dra", "sr", "sra", "srta", "cont", "tec", "téc",
  "prof", "mg", "esc", "cr", "cra",
]);

export function primerNombre(nombre: string): string {
  const partes = nombre.trim().split(/\s+/).filter(Boolean);
  if (partes.length === 0) return "";

  const sinTitulo = partes.filter(
    (p) => !TITULOS.has(p.replace(/\.$/, "").toLowerCase()),
  );

  return sinTitulo[0] ?? partes[0];
}

/**
 * Un teléfono listo para un enlace `tel:`.
 *
 * Deja solo dígitos y el `+` inicial: "(0223) 474-3328" queda "02234743328".
 * Estaba repetido como `.replace(/[^\d+]/g, "")` en el menú, el pie, contacto,
 * sucursales y el portal de profesionales, que es la clase de duplicación que
 * después hace que uno de los cinco quede sin arreglar.
 */
export function telefonoParaMarcar(telefono: string): string {
  return telefono.replace(/[^\d+]/g, "");
}

/**
 * Un horario listo para leer: «Sáb 8:00-12:00» no se parte en el guion.
 *
 * Con el guion común, en el teléfono quedaba «Sáb 8:00-» en un renglón y
 * «12:00» en el otro (la portada, la ficha de cada sucursal, contacto). El
 * guion que no corta (U+2011) se ve igual. Solo para mostrar: el marcado de
 * Google lee el horario tal cual está cargado.
 */
export function horarioParaLeer(horario: string): string {
  return horario.replace(/(\d)-(\d)/g, "$1‑$2");
}

/**
 * Un teléfono argentino como se lee: «5492235903118» → «223 590-3118». El
 * WhatsApp del ticket salía como lo guarda `wa.me`, con el 54 y el 9 (mes
 * simulado, M2S1-186). Sin el 54 y el 9, el área es de tres cifras salvo la
 * de Buenos Aires (11); lo que no tiene diez cifras queda como vino.
 */
export function telefonoLegible(telefono: string): string {
  let d = telefono.replace(/\D/g, "");
  if (d.startsWith("54")) d = d.slice(2);
  if (d.startsWith("9") && d.length === 11) d = d.slice(1);
  if (d.startsWith("0")) d = d.slice(1);
  if (d.length !== 10) return telefono.trim();
  const area = d.startsWith("11") ? 2 : 3;
  const resto = d.slice(area);
  return `${d.slice(0, area)} ${resto.slice(0, resto.length - 4)}-${resto.slice(-4)}`;
}

/**
 * El número como lo quiere `wa.me`: internacional, sin signos, con el 9.
 *
 * **El 9 es el detalle que rompe todo.** Argentina exige `54` + `9` + área +
 * número para los celulares; sin el nueve, WhatsApp abre una conversación con
 * un número que no existe y el aviso nunca llega. Los teléfonos se cargan como
 * los dicta la gente —"0223 15-5544332", "223 554-4332"— así que hay que sacar
 * el cero de larga distancia y el quince, que son notación local y no parte del
 * número.
 *
 * Estaba escrito en dos lugares y en los dos mal de distinta manera: la ficha
 * del cliente ponía `54` sin el nueve, y la lista no ponía prefijo ninguno. Es
 * la misma clase de error que este proyecto ya tuvo con las reglas de acceso:
 * una regla en dos lados y uno de los dos atrasado.
 */
export function whatsappDestino(telefono: string): string {
  // La regla completa vive en `lib/whatsapp/numeros.ts` (la usan la bandeja y
  // el botón «Avisar por WhatsApp»): este enlace tiene que dar el mismo número.
  // Lo de abajo queda para lo que esa regla no reconoce.
  const reconocido = aWaId(telefono);
  if (reconocido) return reconocido;

  let n = telefono.replace(/\D/g, "");

  if (n.startsWith("549")) return n;
  // Ya trae el país pero no el nueve de celular.
  if (n.startsWith("54")) return `549${n.slice(2)}`;

  // Notación local: el 0 de larga distancia y el 15 del celular no viajan.
  if (n.startsWith("0")) n = n.slice(1);
  n = n.replace(/^(\d{2,4})15(\d{6,8})$/, "$1$2");

  return `549${n}`;
}

/** El enlace completo, con el mensaje ya escrito si se le pasa uno. */
export function enlaceDeWhatsapp(telefono: string, mensaje?: string): string {
  const base = `https://wa.me/${whatsappDestino(telefono)}`;
  return mensaje ? `${base}?text=${encodeURIComponent(mensaje)}` : base;
}

/** Días enteros desde una fecha hasta hoy. */
export function diasDesde(fecha: Date): number {
  return Math.max(0, Math.floor((Date.now() - fecha.getTime()) / 86_400_000));
}

/**
 * Si la lista se está mirando con un filtro o una búsqueda (lo que no es la
 * página ni un «todos»). Sirve para separar «ningún resultado coincide» del
 * vacío de verdad, que tiene que decir cómo empezar.
 */
export function hayFiltro(params: Record<string, string | string[] | undefined>): boolean {
  return Object.entries(params).some(
    ([clave, valor]) =>
      clave !== "pagina" &&
      typeof valor === "string" &&
      valor.trim() !== "" &&
      valor !== "todos" &&
      valor !== "todas",
  );
}

/**
 * Una medida en metros, como se le muestra al cliente (la clienta, 8/12/2026:
 * «para los usuarios finales, las medidas en metros»): 2600 → «2,60», 3050 →
 * «3,05», 610 → «0,61», 3000 → «3», 2155 → «2,155». Hasta tres decimales,
 * con coma, y los centímetros siempre escritos («2,60», no «2,6»), que es
 * como se dice en el corralón. El panel, el mostrador y el taller siguen en
 * milímetros; en la base todo es mm. El espesor no pasa por acá: va en mm.
 */
export function metros(mm: number): string {
  const m = Math.round(mm) / 1000;
  if (Number.isInteger(m)) return String(m);
  if (Math.round(m * 100) / 100 === m) return m.toFixed(2).replace(".", ",");
  return String(m).replace(".", ",");
}

/** «2,60 × 1,83 m», o «3,05 m» si hay una sola. */
export function medidaEnMetros(largoMm?: number | null, anchoMm?: number | null): string {
  const partes = [largoMm, anchoMm].filter((n): n is number => typeof n === "number" && n > 0).map(metros);
  return partes.length ? `${partes.join(" × ")} m` : "";
}

const RE_PLANO_MM = /(\d{3,5})\s*[x×]\s*(\d{3,5})\s*mm\b/gi;
const RE_LARGO_MM = /(^|[^\d.,])(\d{3,5})\s*mm\b/gi;

/**
 * Un texto escrito en milímetros, pasado a metros para el cliente: «2600 x
 * 1830 mm · 18 mm» → «2,60 × 1,83 m · 18 mm». Pasa las medidas de 100 mm para
 * arriba y deja las chicas, que son espesores («18 mm», «50 mm»). Para las
 * etiquetas de variante que se escribieron a mano y las líneas de un pedido
 * hecho en el mostrador; lo que sale de los atributos usa `metros` directo.
 */
export function medidasEnMetros(texto: string): string {
  return texto
    .replace(RE_PLANO_MM, (_, l: string, a: string) => `${metros(Number(l))} × ${metros(Number(a))} m`)
    .replace(RE_LARGO_MM, (_, antes: string, n: string) => `${antes}${metros(Number(n))} m`);
}
