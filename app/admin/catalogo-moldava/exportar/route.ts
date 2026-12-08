import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { cabecerasDeArchivo } from "@/lib/csv-excel";
import { leerDias } from "@/lib/catalogo-moldava";

/**
 * Quiénes bajaron el catálogo de Moldava en esas fechas, en CSV o en Excel.
 * El archivo lo arma Go (backend/internal/contenido/catalogo_reporte.go), que
 * también controla quién lo puede bajar y lo anota en la bitácora: son
 * nombres y teléfonos de gente de afuera.
 */
export async function GET(request: NextRequest) {
  const p = request.nextUrl.searchParams;
  const dias = leerDias(p.get("desde") ?? undefined, p.get("hasta") ?? undefined);
  const excel = p.get("formato") === "xlsx";
  const r = await (await api()).GET("/api/v1/admin/catalogo-moldava/csv", {
    params: { query: { ...dias, ...(excel ? { formato: "xlsx" as const } : {}) } },
    parseAs: "arrayBuffer",
  });
  if (!r.response.ok || !r.data) {
    return new NextResponse("No se pudo armar el archivo.", { status: r.response.status === 403 ? 403 : 500 });
  }
  const nombre = dias.desde ? `catalogo-moldava-${dias.desde}-al-${dias.hasta}.csv` : "catalogo-moldava.csv";
  return new NextResponse(r.data, { headers: cabecerasDeArchivo(nombre, excel) });
}
