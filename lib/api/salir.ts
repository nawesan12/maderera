"use server";

import { api, copiarCookies } from "@/lib/api/servidor";

/**
 * Cerrar la sesión: Go la borra de la base y devuelve las cookies vencidas,
 * que se le pasan al navegador. La usan el menú del panel, el mostrador y Mi
 * cuenta. Cada una, después, llama a `olvidarBorrador()` (lib/checkout/
 * borrador.ts): el borrador de la compra vive en el navegador y una acción
 * de servidor no lo alcanza.
 */
export async function cerrarSesion(): Promise<void> {
  const { response } = await (await api()).DELETE("/api/v1/sesion");
  await copiarCookies(response);
}
