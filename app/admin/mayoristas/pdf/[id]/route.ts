import { api } from "@/lib/api/servidor";
import { entregarPdf } from "../../entregar-pdf";

/**
 * La lista de precios de Moldava con los precios de una lista y la fecha de
 * hoy (casos de la cuarta tanda, 68). La arma Go, que también decide quién
 * la baja.
 */
export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const r = await (await api()).GET("/api/v1/admin/mayoristas/listas/{id}/pdf", {
    params: { path: { id } },
    parseAs: "stream",
  });
  return entregarPdf(r);
}
