import { preguntasFrecuentes } from "@/lib/dal/agente-meta";
import { textoPlano } from "@/lib/meta/informacion";
import { enlacesParaElAgente } from "@/lib/meta/enlaces";
import { NOMBRE, urlSitio } from "@/lib/seo";
import { ANIO_FUNDACION } from "@/lib/empresa";

/**
 * `/llms.txt`: el negocio en un texto para una IA (llmstxt.org). Lo leen el
 * agente de Meta del WhatsApp y los asistentes que citan con enlace: quién es
 * la maderera, los enlaces que sirven y las preguntas frecuentes con los datos
 * de hoy, de la misma fuente que `/preguntas-frecuentes`.
 */
export async function GET() {
  const { grupos, datos } = await preguntasFrecuentes();
  const sitio = urlSitio();
  const enlaces = enlacesParaElAgente(sitio, datos.tiendaActiva);

  const texto = [
    `# ${NOMBRE}`,
    "",
    `> Maderera de Mar del Plata desde ${ANIO_FUNDACION}: placas (melamina, MDF, fenólico), madera, pisos y decks, construcción en seco, ferretería y Moldava, su línea propia de molduras en pino finger joint. Corte a medida con canto. Precios finales con IVA incluido.`,
    "",
    "## Sucursales",
    "",
    ...datos.sucursales.map((s) => `- ${s.titulo}: ${s.detalle}`),
    ...(datos.whatsapp ? [`- WhatsApp: ${datos.whatsapp}`] : []),
    "",
    "## Enlaces",
    "",
    ...enlaces.map((e) => `- [${e.titulo}](${e.url}): ${e.para}`),
    `- [Catálogo para Meta (RSS)](${sitio}/feeds/meta-catalogo.xml): productos, medidas, fracciones de placa y precios`,
    "",
    "## Preguntas frecuentes",
    "",
    ...grupos.flatMap((g) => [
      `### ${g.titulo}`,
      "",
      ...g.preguntas.flatMap((p) => [`**${p.pregunta}**`, "", textoPlano(p.respuesta), ""]),
    ]),
  ].join("\n");

  return new Response(texto, {
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": "public, max-age=3600",
    },
  });
}
