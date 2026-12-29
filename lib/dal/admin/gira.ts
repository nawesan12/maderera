import "server-only";

import { api, datos } from "@/lib/api/servidor";
import { listarPedidos, obtenerPedido, type PedidoListado } from "@/lib/dal/admin/ventas";
import { loQueLleva, planillaDeCarga, type RenglonDeCarga } from "@/lib/reparto/carga";

/**
 * La gira del camión (casos de la cuarta tanda, 67): un viaje del reparto con
 * sus paradas en orden, lo que hay que cargar sumado y lo que hay que cobrar.
 * Las paradas que ya se entregaron siguen en la lista, tildadas.
 */

export interface ParadaEntregada {
  id: string;
  numero: string;
  cliente: string;
  direccionEntrega: string | null;
  estado: string;
  /** Lo que quedó sin cobrar fuera de la cuenta corriente. */
  sinCobrar: number | null;
}

export type Parada = { activa: PedidoListado; hecha?: undefined } | { activa?: undefined; hecha: ParadaEntregada };

export interface Gira {
  id: string;
  fecha: string;
  chofer: string;
  vehiculo: string;
  paradas: Parada[];
  carga: RenglonDeCarga[];
  aCobrar: number;
  /**
   * Lo que el cliente pidió desde el seguimiento y nadie resolvió todavía,
   * por pedido (casos del portal y el reparto, 19): «llevarlo a Colón 50» o
   * «cancelarlo». El chofer salía con la dirección vieja.
   */
  pidioElCliente: Record<string, { tipo: string; direccion: string | null }[]>;
}

export async function giraDelViaje(id: string): Promise<Gira | null> {
  const [viajes, pedidos] = await Promise.all([
    (await api()).GET("/api/v1/admin/reparto/viajes").then(datos),
    listarPedidos({ vista: "tablero" }),
  ]);
  const viaje = viajes.find((v) => v.id === id);
  if (!viaje) return null;
  const porId = new Map(pedidos.map((p) => [p.id, p]));
  const paradas = await Promise.all(
    viaje.pedidos.map(async (pid): Promise<Parada | null> => {
      const activa = porId.get(pid);
      if (activa) return { activa };
      const f = await obtenerPedido(pid);
      if (!f) return null;
      return {
        hecha: {
          id: f.id,
          numero: f.numero,
          cliente: f.cliente,
          direccionEntrega: f.direccionEntrega ?? null,
          estado: f.estado,
          sinCobrar: f.sinCobrar ?? null,
        },
      };
    }),
  );
  // Un pedido cancelado no es una parada: Go lo saca del viaje al cancelarlo,
  // pero los viajes de antes lo tienen, y la gira lo mostraba «Pagado» con
  // «Cómo llegar» (recorrido del reparto, 29/12/2026).
  const todas = paradas.filter(
    (p): p is Parada => p !== null && (p.activa ? p.activa.estado : p.hecha.estado) !== "cancelado",
  );
  const activas = todas.flatMap((p) => (p.activa ? [p.activa] : []));
  const cliente = await api();
  const pidioElCliente = Object.fromEntries(
    await Promise.all(
      activas
        .filter((p) => p.estado !== "entregado" && p.estado !== "cancelado")
        .map(async (p) => {
          const r = await cliente.GET("/api/v1/admin/pedidos/{id}/solicitudes", { params: { path: { id: p.id } } });
          const pendientes = (r.data ?? [])
            .filter((s) => s.estado === "pendiente")
            .map((s) => ({ tipo: s.tipo, direccion: s.direccion ?? null }));
          return [p.id, pendientes] as const;
        }),
    ),
  );
  return {
    id: viaje.id,
    fecha: viaje.fecha,
    chofer: viaje.chofer,
    vehiculo: viaje.vehiculo,
    paradas: todas,
    carga: planillaDeCarga(
      activas.filter((p) => p.estado !== "entregado" && p.estado !== "cancelado").map((p) => ({ aLlevar: loQueLleva(p) })),
    ),
    pidioElCliente,
    aCobrar: Math.round(todas.reduce((t, p) => t + ((p.activa ? p.activa.sinCobrar : p.hecha.sinCobrar) ?? 0), 0) * 100) / 100,
  };
}
