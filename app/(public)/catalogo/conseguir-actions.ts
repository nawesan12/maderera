"use server";

import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * «Pedinos que lo consigamos» (casos de la cuarta tanda, 65): quien buscó y
 * no encontró deja su nombre, su WhatsApp o su correo y lo que busca. Go lo
 * valida, lo frena (el mismo freno de Contacto), lo anota en Consultas del
 * sitio con de dónde vino y le avisa al panel.
 */
export interface EstadoConseguir {
  error?: string;
  /** El campo del error; «contacto» es el par WhatsApp/correo. */
  campo?: string;
  /** Por dónde le van a contestar, cuando salió. */
  por?: "WhatsApp" | "correo";
  valores?: Record<string, string>;
}

export async function pedirQueLoConsigamos(_previo: EstadoConseguir, datos: FormData): Promise<EstadoConseguir> {
  const leer = (campo: string) => String(datos.get(campo) ?? "").trim();
  const valores = Object.fromEntries(["nombre", "telefono", "email", "busqueda", "mensaje"].map((c) => [c, leer(c)]));
  const { telefono, email, mensaje } = valores;
  const r = await (await api()).POST("/api/v1/sitio/conseguir", {
    body: {
      nombre: valores.nombre.slice(0, 120),
      busqueda: valores.busqueda.slice(0, 120),
      ...(telefono ? { telefono: telefono.slice(0, 40) } : {}),
      ...(email ? { email: email.slice(0, 200) } : {}),
      ...(mensaje ? { mensaje: mensaje.slice(0, 2000) } : {}),
    },
  });
  if (!r.data) {
    const problema = r.error as Problema | undefined;
    return {
      error: mensajeDe(problema, "Revisá los datos."),
      campo: problema?.errores ? Object.keys(problema.errores)[0] : undefined,
      valores,
    };
  }
  return { por: telefono ? "WhatsApp" : "correo" };
}
