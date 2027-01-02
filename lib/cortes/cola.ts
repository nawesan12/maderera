import { hoyEnArgentina } from "@/lib/formato";

/**
 * Dónde está un corte en la cola de su taller, dicho como se lo dice al
 * cliente por teléfono (casos de la dueña, 18: «¿cuándo sale el corte de
 * Pérez?»). Lo calcula Go (backend/internal/cortes/cola.go).
 */
export interface EnLaCola {
  antes: number;
  saleAprox?: string | null;
  /** De dónde sale el día (placas, pasadas, horas de máquina): solo al personal. */
  porque?: string;
}

const DIAS = ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"];

/** «Hay 3 antes», «Es el próximo», «Está en la máquina». */
export function queTieneAdelante(estado: string, cola: EnLaCola): string {
  if (estado === "en-proceso") return "Está en la máquina";
  if (cola.antes === 0) return "Es el próximo";
  return cola.antes === 1 ? "Hay 1 antes" : `Hay ${cola.antes} antes`;
}

/** «Sale hoy», «Sale mañana», «Sale el jueves 24/12», o null sin estimación. */
export function cuandoSale(cola: EnLaCola, ahora: Date = new Date()): string | null {
  if (!cola.saleAprox) return null;
  const hoy = Date.parse(`${hoyEnArgentina(ahora)}T00:00:00Z`);
  const dia = Date.parse(`${cola.saleAprox}T00:00:00Z`);
  const faltan = Math.round((dia - hoy) / 86_400_000);
  if (faltan <= 0) return "Sale hoy, más o menos";
  if (faltan === 1) return "Sale mañana, más o menos";
  const fecha = new Date(dia);
  const dd = String(fecha.getUTCDate()).padStart(2, "0");
  const mm = String(fecha.getUTCMonth() + 1).padStart(2, "0");
  return `Sale el ${DIAS[fecha.getUTCDay()]} ${dd}/${mm}, más o menos`;
}

const DIAS_CORTOS = ["dom", "lun", "mar", "mié", "jue", "vie", "sáb"];

/**
 * El día estimado en corto, para una cifra: «hoy», «mañana», «jue 07/01», o
 * null sin estimación. Las palabras de hoy y mañana las pone quien llama
 * (en el sitio son textos editables).
 */
export function diaCorto(
  cola: EnLaCola | null,
  palabras: { hoy: string; manana: string },
  ahora: Date = new Date(),
): string | null {
  if (!cola?.saleAprox) return null;
  const hoy = Date.parse(`${hoyEnArgentina(ahora)}T00:00:00Z`);
  const dia = Date.parse(`${cola.saleAprox}T00:00:00Z`);
  const faltan = Math.round((dia - hoy) / 86_400_000);
  if (faltan <= 0) return palabras.hoy;
  if (faltan === 1) return palabras.manana;
  const f = new Date(dia);
  return `${DIAS_CORTOS[f.getUTCDay()]} ${String(f.getUTCDate()).padStart(2, "0")}/${String(f.getUTCMonth() + 1).padStart(2, "0")}`;
}
