import "server-only";

import { cache } from "react";
import { api, datos } from "@/lib/api/servidor";
import type { TamanoDeLetra } from "@/lib/letra";

/**
 * El tamaño de letra del panel de quien entró (casos de la cuarta tanda, 70).
 * Se guarda en su usuario (Go, `user.tamano_letra`): le sigue en la
 * computadora del mostrador y en su teléfono.
 */
export const miTamanoDeLetra = cache(async (): Promise<TamanoDeLetra> => {
  return datos(await (await api()).GET("/api/v1/admin/mi-letra")).tamano;
});
