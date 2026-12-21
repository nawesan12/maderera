/**
 * La planilla de carga de una gira (casos de la cuarta tanda, 67): lo que
 * falta llevar de cada parada, sumado por producto, para cargar el camión
 * una sola vez. Lo que ya se entregó no se carga.
 */

export interface RenglonALlevar {
  descripcion: string;
  unidad: string;
  pendiente: number;
}

export interface RenglonDeCarga {
  descripcion: string;
  unidad: string;
  cantidad: number;
  /** Cuántas paradas lo llevan. */
  paradas: number;
}

/** Suma por descripción y unidad, de lo que más hay a lo que menos. */
export function planillaDeCarga(paradas: { aLlevar?: RenglonALlevar[] | null }[]): RenglonDeCarga[] {
  const suma = new Map<string, RenglonDeCarga>();
  for (const p of paradas) {
    const vistos = new Set<string>();
    for (const r of p.aLlevar ?? []) {
      if (!(r.pendiente > 0)) continue;
      const clave = `${r.descripcion.trim().toLowerCase()}\u0000${r.unidad}`;
      const fila = suma.get(clave) ?? { descripcion: r.descripcion.trim(), unidad: r.unidad, cantidad: 0, paradas: 0 };
      fila.cantidad = Math.round((fila.cantidad + r.pendiente) * 100) / 100;
      if (!vistos.has(clave)) fila.paradas += 1;
      vistos.add(clave);
      suma.set(clave, fila);
    }
  }
  return [...suma.values()].sort((a, b) => b.cantidad - a.cantidad || a.descripcion.localeCompare(b.descripcion, "es"));
}
