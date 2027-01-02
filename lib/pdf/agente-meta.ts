import "server-only";

import type { PDFFont } from "pdf-lib";
import { A4, LINEA, MARGEN, NARANJA, TINTA, TINTA_SUAVE, limpiar, mm, nuevaHoja, serializar, type Hoja } from "./hoja";
import type { Bloque } from "@/lib/meta/documento";

/**
 * El documento para el agente de Meta en PDF (ver `lib/meta/documento.ts`).
 *
 * Texto corrido en varias hojas A4, con la letra de las fuentes estándar: es
 * para que lo lea una IA, no para imprimir, así que va sin columnas ni
 * tablas que un lector de PDF pueda desordenar. Cada precio va en su renglón,
 * con el nombre y el importe juntos.
 */

const ANCHO = A4.ancho - MARGEN * 2;

function partir(texto: string, fuente: PDFFont, tamano: number, ancho: number): string[] {
  const renglones: string[] = [];
  for (const parrafo of texto.split("\n").map(limpiar)) {
    let actual = "";
    for (const palabra of parrafo.split(/\s+/).filter(Boolean)) {
      const tentativa = actual ? `${actual} ${palabra}` : palabra;
      if (fuente.widthOfTextAtSize(tentativa, tamano) > ancho && actual) {
        renglones.push(actual);
        actual = palabra;
      } else actual = tentativa;
    }
    renglones.push(actual);
  }
  return renglones;
}

export async function documentoParaElAgentePdf(bloques: Bloque[]): Promise<Uint8Array> {
  const hoja: Hoja = await nuevaHoja();
  let pagina = 1;

  const pie = () => {
    hoja.pagina.drawText(`Página ${pagina}`, { x: MARGEN, y: mm(8), size: 8, font: hoja.normal, color: TINTA_SUAVE });
  };
  const lugar = (alto: number) => {
    if (hoja.y - alto >= MARGEN + mm(6)) return;
    pie();
    hoja.pagina = hoja.doc.addPage([A4.ancho, A4.alto]);
    hoja.y = A4.alto - MARGEN;
    pagina++;
  };
  const renglones = (texto: string, fuente: PDFFont, tamano: number, color = TINTA, sangria = 0, primeraNegrita = false) => {
    const alto = tamano * 1.4;
    partir(texto, fuente, tamano, ANCHO - sangria).forEach((r, i) => {
      lugar(alto);
      hoja.y -= alto;
      hoja.pagina.drawText(r, {
        x: MARGEN + sangria,
        y: hoja.y,
        size: tamano,
        font: primeraNegrita && i === 0 ? hoja.negrita : fuente,
        color,
      });
    });
  };

  for (const b of bloques) {
    switch (b.tipo) {
      case "titulo":
        renglones(b.texto, hoja.negrita, 16);
        hoja.y -= 4;
        break;
      case "seccion":
        lugar(40);
        hoja.y -= 16;
        hoja.pagina.drawRectangle({ x: MARGEN, y: hoja.y, width: 28, height: 3, color: NARANJA });
        hoja.y -= 4;
        renglones(b.texto, hoja.negrita, 13);
        hoja.y -= 2;
        break;
      case "subtitulo":
        lugar(30);
        hoja.y -= 8;
        renglones(b.texto, hoja.negrita, 11);
        break;
      case "punto": {
        const antes = hoja.y;
        renglones(b.texto, hoja.normal, 9.5, TINTA, 10);
        hoja.pagina.drawText("•", { x: MARGEN, y: antes - 9.5 * 1.4, size: 9.5, font: hoja.normal, color: TINTA_SUAVE });
        hoja.y -= 2;
        break;
      }
      case "parrafo":
        // La primera línea de una pregunta va en negrita: es la pregunta.
        renglones(b.texto, hoja.normal, 9.5, TINTA, 0, b.texto.includes("\n") && b.texto.split("\n")[0]!.endsWith("?"));
        hoja.y -= 4;
        break;
      case "precio": {
        const alto = 9.5 * 1.4;
        lugar(alto + (b.detalle ? alto : 0));
        hoja.y -= alto;
        const precio = limpiar(b.precio);
        const anchoPrecio = hoja.negrita.widthOfTextAtSize(precio, 9.5);
        const nombre = partir(b.texto, hoja.normal, 9.5, ANCHO - anchoPrecio - 12)[0] ?? "";
        hoja.pagina.drawText(nombre, { x: MARGEN, y: hoja.y, size: 9.5, font: hoja.normal, color: TINTA });
        hoja.pagina.drawText(precio, { x: MARGEN + ANCHO - anchoPrecio, y: hoja.y, size: 9.5, font: hoja.negrita, color: TINTA });
        if (b.detalle) renglones(b.detalle, hoja.normal, 8.5, TINTA_SUAVE, 10);
        hoja.pagina.drawLine({
          start: { x: MARGEN, y: hoja.y - 3 },
          end: { x: MARGEN + ANCHO, y: hoja.y - 3 },
          thickness: 0.4,
          color: LINEA,
        });
        hoja.y -= 3;
        break;
      }
    }
  }
  pie();
  hoja.doc.setTitle("Información para el agente de WhatsApp");
  return serializar(hoja);
}
