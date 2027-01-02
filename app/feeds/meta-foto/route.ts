import { fotoCuadrada, respuestaJpeg } from "@/app/og/recorte";
import { apiPublicaDelVisitante } from "@/lib/api/servidor";
import { leerPedidoDeFoto } from "./parametros";

/**
 * La foto de un producto como la acepta Meta para el catálogo: JPEG, un
 * cuadrado de 1080 (pide JPEG o PNG de 500 × 500 o más, y las del sitio son
 * WebP). `?src=/subidas/…`: solo fotos subidas en el propio sitio, y solo esa
 * forma (`parametros.ts`). Lo convertido queda en disco; convertir una foto
 * nueva pasa por el freno por IP de Go (`limites.FotoConvertida`).
 */
export async function GET(pedido: Request) {
  const url = new URL(pedido.url);
  const leido = leerPedidoDeFoto(url);
  if (leido.tipo === "invalido") return new Response("Pedido inválido", { status: 400 });
  // Relativa: detrás de Caddy, el host que ve Next puede no ser el público.
  if (leido.tipo === "redirigir") return new Response(null, { status: 308, headers: { Location: leido.a } });

  const foto = await fotoCuadrada(leido.src, permitirConversion);
  if (foto.tipo === "no-existe") return new Response("No existe", { status: 404 });
  if (foto.tipo === "frenada") {
    return new Response("Demasiados pedidos: probá en unos minutos.", { status: 429, headers: { "Retry-After": "600" } });
  }
  // La dirección cambia con la foto (las subidas llevan un UUID).
  return respuestaJpeg(foto.jpeg, 7 * 86400);
}

/**
 * Si Go deja convertir una más a quien pide. Si Go no contesta, se convierte
 * igual: es una foto por pedido, y lo convertido ya no vuelve a preguntar.
 */
async function permitirConversion(): Promise<boolean> {
  try {
    const { response } = await (await apiPublicaDelVisitante()).POST("/api/v1/catalogo/fotos/conversion");
    return response.status !== 429;
  } catch {
    return true;
  }
}
