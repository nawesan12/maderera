import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { cabecerasDeArchivo } from "@/lib/csv-excel";

/**
 * Las sucursales lado a lado en planilla de Excel (o CSV): la arma Go de la
 * misma comparación que la pantalla, así no pueden decir cosas distintas.
 */
export async function GET(request: NextRequest) {
  const q = request.nextUrl.searchParams;
  const formato = q.get("formato") === "csv" ? "csv" : "xlsx";
  const periodo = q.get("periodo");
  const r = await (await api()).GET("/api/v1/admin/reportes/sucursales/archivo", {
    params: { query: { formato, ...(periodo ? { periodo } : {}) } },
    parseAs: "arrayBuffer",
  });
  if (!r.response.ok || !r.data) {
    return new NextResponse("No se pudo armar el archivo.", { status: r.response.status === 403 ? 403 : 500 });
  }
  const disposicion = r.response.headers.get("Content-Disposition") ?? "";
  const nombre = /filename="([^"]+)"/.exec(disposicion)?.[1] ?? `sucursales.${formato}`;
  return new NextResponse(r.data, { headers: cabecerasDeArchivo(nombre.replace(/\.xlsx$/, ".csv"), formato === "xlsx") });
}
