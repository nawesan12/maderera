import { NextResponse, type NextRequest } from "next/server";

/**
 * Cuando el archivo del mes no se pudo armar, se vuelve al cierre de ese mes
 * con el aviso, en vez de dejar una página en blanco con «No se pudo armar
 * el archivo.» y sin forma de volver (la jornada del contador, 29/12/2026).
 */
export function volverAlCierre(request: NextRequest, periodo: string | null): NextResponse {
  const destino = request.nextUrl.clone();
  destino.pathname = "/admin/cierre";
  destino.search = "";
  if (periodo) destino.searchParams.set("periodo", periodo);
  destino.searchParams.set("archivo", "fallo");
  return NextResponse.redirect(destino, 303);
}
