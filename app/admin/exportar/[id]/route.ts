import { redirect } from "next/navigation";
import { api, mensajeDe, type Problema } from "@/lib/api/servidor";

/**
 * Baja el .zip de la exportación completa (casos de la cuarta tanda, 75).
 * Go decide quién (solo el admin) y lo anota en la bitácora.
 */
export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const r = await (await api()).GET("/api/v1/admin/exportaciones/{id}/archivo", {
    params: { path: { id } },
    parseAs: "stream",
  });
  if (!r.data) {
    const estado = r.response.status;
    if (estado === 401) redirect("/ingresar");
    if (estado === 403) redirect("/admin");
    return new Response(mensajeDe(r.error as Problema | undefined, "No se pudo bajar."), { status: estado === 404 ? 404 : 500 });
  }
  return new Response(r.data, {
    headers: {
      "Content-Type": "application/zip",
      "Content-Disposition": r.response.headers.get("Content-Disposition") ?? "attachment",
      "Cache-Control": "private, no-store",
    },
  });
}
