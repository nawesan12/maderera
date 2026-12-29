import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { cabecerasDeArchivo } from "@/lib/csv-excel";
import { volverAlCierre } from "../archivo-fallido";

/** Las facturas de compra con saldo, por vencimiento, en CSV para el contador. Lo arma la API de Go (internal/reportes). */
export async function GET(request: NextRequest) {
  const excel = request.nextUrl.searchParams.get("formato") === "xlsx";
  const r = await (await api()).GET("/api/v1/admin/contador/cuentas-a-pagar-csv", {
    params: { query: excel ? { formato: "xlsx" as const } : {} },
    parseAs: "arrayBuffer",
  }).catch(() => null);
  if (r?.response.status === 403) return new NextResponse("No se pudo armar el archivo.", { status: 403 });
  // Como el .zip y los asientos: vuelve al cierre del mes que se miraba, con el aviso.
  if (!r || !r.response.ok || !r.data) return volverAlCierre(request, request.nextUrl.searchParams.get("periodo"));
  const hoy = new Date().toLocaleDateString("en-CA", { timeZone: "America/Argentina/Buenos_Aires" });
  return new NextResponse(r.data, { headers: cabecerasDeArchivo(`cuentas-a-pagar-${hoy}.csv`, excel) });
}
