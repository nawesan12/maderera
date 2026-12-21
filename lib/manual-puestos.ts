import type { RolStaff } from "@/lib/roles";

/**
 * Cómo se llama cada puesto en el manual impreso (casos de la cuarta tanda,
 * 71): «el del mostrador» es el de ventas. Son los nombres que se dicen en la
 * maderera, no los del sistema.
 */
export const NOMBRE_DEL_PUESTO: Record<RolStaff, string> = {
  admin: "Administración",
  vendedor: "Mostrador y ventas",
  deposito: "Depósito",
  aserradero: "Aserradero",
  contador: "Contador",
};

/**
 * El puesto cuyo manual se imprime desde una página: el de quien la mira, o
 * para el admin el primero que la usa (la del mostrador es de ventas).
 */
export function puestoParaImprimir(rol: RolStaff | null, para: readonly RolStaff[] | null): RolStaff | null {
  if (rol && rol !== "admin") return rol;
  return para?.find((r) => r !== "admin") ?? null;
}
