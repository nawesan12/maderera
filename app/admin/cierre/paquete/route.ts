import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { leerPeriodoMensual } from "@/lib/periodos";
import { volverAlCierre } from "../archivo-fallido";

/**
 * Todo el mes para el contador en un .zip de planillas de Excel (casos de la
 * dueña, 20): ventas, libros IVA, cheques, cajas, asientos, deudores y
 * cuentas a pagar. Lo arma la API de Go (backend/internal/reportes/paquete.go).
 */
export async function GET(request: NextRequest) {
  const crudo = request.nextUrl.searchParams.get("periodo");
  const r = await (await api()).GET("/api/v1/admin/cierre/paquete", {
    params: { query: crudo ? { periodo: crudo } : {} },
    parseAs: "arrayBuffer",
  }).catch(() => null);
  if (r?.response.status === 403) return new NextResponse("No se pudo armar el archivo.", { status: 403 });
  if (!r || !r.response.ok || !r.data) return volverAlCierre(request, crudo);
  const periodo = leerPeriodoMensual(crudo, new Date());
  return new NextResponse(r.data, {
    headers: {
      "Content-Type": "application/zip",
      // El nombre lo pone Go: el de un mes cerrado sin paquete guardado dice
      // que se armó con la versión actual.
      "Content-Disposition":
        r.response.headers.get("content-disposition") ?? `attachment; filename="mes-${periodo.clave}-para-el-contador.zip"`,
      "Cache-Control": "private, no-store",
    },
  });
}
