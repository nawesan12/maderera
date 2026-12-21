import { api } from "@/lib/api/servidor";
import { entregarPdf } from "../../entregar-pdf";

/** La lista de Moldava con los precios de la ficha de ese cliente. */
export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const r = await (await api()).GET("/api/v1/admin/mayoristas/clientes/{id}/pdf", {
    params: { path: { id } },
    parseAs: "stream",
  });
  return entregarPdf(r);
}
