"use server";

import { revalidatePath } from "next/cache";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/** El reenvío de un correo (casos de la cuarta tanda, 72). Lo hace Go, con su bitácora. */
export interface EstadoReenvio {
  error?: string;
  ok?: string;
}

const COMO_QUEDO: Record<string, string> = {
  enviado: "Reenviado a",
  de_prueba: "Anotado (el correo está en modo de prueba) para",
  apagado: "No salió: ese aviso está apagado en Avisos por correo. Era para",
  no_salio: "No salió otra vez. Era para",
};

export async function reenviarCorreo(id: string, para: string): Promise<EstadoReenvio> {
  const r = await (await api()).POST("/api/v1/admin/correos/{id}/reenviar", {
    params: { path: { id } },
    body: para.trim() ? { para: para.trim().slice(0, 200) } : {},
  });
  if (!r.data) return { error: mensajeDe(r.error as Problema | undefined, "No se pudo reenviar.") };
  revalidatePath("/admin/correos");
  const texto = `${COMO_QUEDO[r.data.estado] ?? "Listo:"} ${r.data.para}.`;
  return r.data.estado === "enviado" || r.data.estado === "de_prueba" ? { ok: texto } : { error: texto };
}
