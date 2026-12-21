import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { cabecerasDeArchivo } from "@/lib/csv-excel";

/**
 * La cartera de cheques en CSV o Excel (objeciones de los empleados, E-21):
 * el contador la llevaba a mano en su planilla. La arma Go
 * (internal/cobros/planilla.go), que también decide qué ve el contador.
 */
export async function GET(request: NextRequest) {
  const excel = request.nextUrl.searchParams.get("formato") === "xlsx";
  const r = await (await api()).GET("/api/v1/admin/cheques/planilla", {
    params: { query: excel ? { formato: "xlsx" as const } : {} },
    parseAs: "arrayBuffer",
  });
  if (!r.response.ok || !r.data) {
    return new NextResponse("No se pudo armar el archivo.", { status: r.response.status === 403 ? 403 : 500 });
  }
  const hoy = new Date().toLocaleDateString("en-CA", { timeZone: "America/Argentina/Buenos_Aires" });
  return new NextResponse(r.data, { headers: cabecerasDeArchivo(`cheques-${hoy}.csv`, excel) });
}
