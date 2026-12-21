import { hoyEnArgentina } from "@/lib/formato";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { SEGUIMIENTO } from "@/lib/sitio/editables/compra";
import { rellenar } from "@/lib/sitio/editables/rellenar";

const DIAS = ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"];

/** Un corte del pedido como lo ve el cliente: su estado y su lugar en la cola. */
export interface CorteParaElCliente {
  estado: string;
  cola?: { antes: number; saleAprox?: string | null } | null;
}

/**
 * Dónde está un corte del pedido, como se lo dice al cliente (casos, 55):
 * «Hay 3 antes · Sale el jueves 24/12, más o menos». El día lo estima Go con
 * el ritmo del taller (backend/internal/cortes/cola.go); si el local sube
 * otro urgente, se corre solo. Null si no hay nada que decir.
 */
export function estadoDelCorte(
  c: CorteParaElCliente,
  tx: TextosDe<typeof SEGUIMIENTO>,
  ahora: Date = new Date(),
): string | null {
  if (c.estado === "terminado") return tx.corteListo;
  if (c.estado === "retirado") return tx.corteRetirado;
  if (!c.cola) return null;
  const lugar =
    c.estado === "en-proceso"
      ? tx.corteMaquina
      : c.cola.antes === 0
        ? tx.corteProximo
        : rellenar(tx.corteAntes, { antes: c.cola.antes });
  if (!c.cola.saleAprox) return lugar;
  const hoy = Date.parse(`${hoyEnArgentina(ahora)}T00:00:00Z`);
  const dia = Date.parse(`${c.cola.saleAprox}T00:00:00Z`);
  const faltan = Math.round((dia - hoy) / 86_400_000);
  const f = new Date(dia);
  const sale =
    faltan <= 0
      ? tx.corteSaleHoy
      : faltan === 1
        ? tx.corteSaleManana
        : rellenar(tx.corteSale, {
            dia: `${DIAS[f.getUTCDay()]} ${String(f.getUTCDate()).padStart(2, "0")}/${String(f.getUTCMonth() + 1).padStart(2, "0")}`,
          });
  return `${lugar} · ${sale}`;
}
