/**
 * Los envíos sin viaje, como los ve quien arma uno (jornada del depósito,
 * 4): primero los que ya se pueden cargar al camión, después los que todavía
 * se preparan o ni se empezaron. Dentro de cada grupo, por el día de entrega
 * (los sin día al final) y después por número, para que el orden no salte.
 */
export interface Suelto {
  numero: string;
  estado: string;
  entregarEl: string | null;
}

export function estaListo(p: { estado: string }): boolean {
  return p.estado === "listo";
}

export function agruparSueltos<T extends Suelto>(sueltos: T[]): { listos: T[]; resto: T[] } {
  const orden = (a: T, b: T) => {
    const fa = a.entregarEl ?? "9999-99-99";
    const fb = b.entregarEl ?? "9999-99-99";
    if (fa !== fb) return fa < fb ? -1 : 1;
    return a.numero.localeCompare(b.numero, "es", { numeric: true });
  };
  return {
    listos: sueltos.filter(estaListo).sort(orden),
    resto: sueltos.filter((p) => !estaListo(p)).sort(orden),
  };
}
