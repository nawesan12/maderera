import { NextResponse, type NextRequest } from "next/server";
import { api } from "@/lib/api/servidor";
import { cabecerasDeArchivo } from "@/lib/csv-excel";
import { leerPeriodoMensual } from "@/lib/periodos";
import { volverAlCierre } from "../archivo-fallido";

/**
 * Los asientos del mes, para que el estudio los importe: un renglón por línea,
 * con el número de asiento repetido, el código y el nombre de cada cuenta. El
 * archivo lo arma la API de Go (backend/internal/reportes/asientos.go); un
 * asiento que no cierra dice «NO CIERRA» en el archivo y no solo en la
 * pantalla.
 */
export async function GET(request: NextRequest) {
  const crudo = request.nextUrl.searchParams.get("periodo");
  // El del circuito B es otro archivo y lleva la B en el nombre: que nunca
  // se confunda con el del estudio.
  const negro = request.nextUrl.searchParams.get("circuito") === "negro";
  const excel = request.nextUrl.searchParams.get("formato") === "xlsx";
  const r = await (await api()).GET("/api/v1/admin/cierre/asientos-csv", {
    params: {
      query: {
        ...(crudo ? { periodo: crudo } : {}),
        ...(negro ? { circuito: "negro" as const } : {}),
        ...(excel ? { formato: "xlsx" as const } : {}),
      },
    },
    parseAs: "arrayBuffer",
  }).catch(() => null);
  if (r?.response.status === 403) return new NextResponse("No se pudo armar el archivo.", { status: 403 });
  if (!r || !r.response.ok || !r.data) return volverAlCierre(request, crudo);
  const periodo = leerPeriodoMensual(crudo, new Date());
  const nombre = negro ? `asientos-B-${periodo.clave}.csv` : `asientos-${periodo.clave}.csv`;
  return new NextResponse(r.data, { headers: cabecerasDeArchivo(nombre, excel) });
}
