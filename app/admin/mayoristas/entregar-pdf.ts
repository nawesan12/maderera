import { redirect } from "next/navigation";
import { mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * Pasa al navegador el PDF de Moldava que armó Go, o lo lleva a donde
 * corresponde si no pudo (sin sesión, a entrar; sin permiso, al panel).
 */
export function entregarPdf(r: { data?: ReadableStream | null; error?: unknown; response: Response }): Response {
  if (!r.data) {
    const estado = r.response.status;
    if (estado === 401) redirect("/ingresar");
    if (estado === 403) redirect("/admin");
    return new Response(mensajeDe(r.error as Problema | undefined, "No se pudo armar el PDF."), {
      status: estado === 404 ? 404 : estado === 422 ? 422 : 500,
    });
  }
  return new Response(r.data, {
    headers: {
      "Content-Type": "application/pdf",
      "Content-Disposition": r.response.headers.get("Content-Disposition") ?? "inline",
      "Cache-Control": "private, no-store",
    },
  });
}
