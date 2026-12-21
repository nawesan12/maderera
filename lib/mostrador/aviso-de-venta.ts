import { formatearMonto } from "@/lib/formato";
import type { MedioDeMostrador } from "@/lib/mostrador/importes";

const NOMBRE: Record<MedioDeMostrador, string> = {
  efectivo: "efectivo",
  debito: "débito",
  credito: "crédito",
  transferencia: "transferencia",
  cheque: "cheque",
  cuenta_corriente: "cuenta corriente",
};

/**
 * Lo que dice el mostrador cuando la venta quedó hecha.
 *
 * Decía «Venta PED-1121 registrada.» para todo, y con la cola del sábado el
 * vendedor preguntaba «¿se cobró o no?»: registrada no dice si entró plata,
 * cuánta ni por dónde. Ahora dice cobrada o anotada a la cuenta, con el total
 * que guardó Go y los medios (objeciones del sábado, S-04).
 */
export function avisoDeVentaHecha(v: {
  numero: string;
  total: number;
  nueva: boolean;
  pagos: { medio: MedioDeMostrador; importe: number }[];
  cliente: string;
}): string {
  if (!v.nueva) return `Esa venta ya estaba hecha: es la ${v.numero}. No se cobró dos veces.`;
  const medios = [...new Set(v.pagos.filter((p) => p.importe > 0).map((p) => p.medio))];
  const importe = formatearMonto(v.total);
  if (medios.length === 1 && medios[0] === "cuenta_corriente") {
    return `${v.numero} anotada a la cuenta de ${v.cliente}: ${importe}.`;
  }
  if (medios.length === 0) return `${v.numero} hecha: ${importe}.`;
  return `${v.numero} cobrada: ${importe} en ${medios.map((m) => NOMBRE[m]).join(" + ")}.`;
}
