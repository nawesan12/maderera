import { NextResponse, type NextRequest } from "next/server";
import { staffOrNull } from "@/lib/dal/session";
import { documentoParaElAgente } from "@/lib/dal/agente-meta";
import { documentoEnTexto } from "@/lib/meta/documento";
import { documentoParaElAgentePdf } from "@/lib/pdf/agente-meta";

/**
 * El documento para subirle al agente de IA de Meta: reglas de venta,
 * preguntas frecuentes, enlaces y la lista de precios de hoy. En PDF, o en
 * texto con `?formato=txt` por si la app no toma el PDF.
 *
 * Todo lo que lleva ya es público (la lista general y lo del sitio), pero lo
 * baja solo el admin: es el que lo sube a Meta. Nunca en caché: lleva la
 * fecha y los precios del momento.
 */
export async function GET(pedido: NextRequest) {
  const sesion = await staffOrNull();
  if (!sesion) return new NextResponse("Entrá al panel para bajarlo.", { status: 401 });
  if (sesion.staffRole !== "admin") return new NextResponse("Lo baja la administración.", { status: 403 });

  const bloques = await documentoParaElAgente();
  const dia = new Date().toLocaleDateString("sv-SE", { timeZone: "America/Argentina/Buenos_Aires" });
  const nombre = `maderera-para-el-agente-${dia}`;
  const sinCache = { "Cache-Control": "no-store, private" };

  if (pedido.nextUrl.searchParams.get("formato") === "txt") {
    return new NextResponse(documentoEnTexto(bloques), {
      headers: {
        ...sinCache,
        "Content-Type": "text/plain; charset=utf-8",
        "Content-Disposition": `attachment; filename="${nombre}.txt"`,
      },
    });
  }
  const pdf = await documentoParaElAgentePdf(bloques);
  return new NextResponse(new Uint8Array(pdf), {
    headers: {
      ...sinCache,
      "Content-Type": "application/pdf",
      "Content-Disposition": `attachment; filename="${nombre}.pdf"`,
    },
  });
}
