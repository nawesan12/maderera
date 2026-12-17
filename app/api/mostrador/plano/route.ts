import { NextResponse } from "next/server";
import { PDFDocument } from "pdf-lib";
import { staffOrNull } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { api } from "@/lib/api/servidor";
import { obtenerConfiguracionFiscal } from "@/lib/fiscal/emitir";
import { cortePdf } from "@/lib/pdf/corte";
import { hojaDeCortePdf } from "@/lib/pdf/hoja-de-corte";
import type { HojaDeCorte, PiezaFijada, PlanoDeCorte } from "@/lib/cortes/tipos";
import { fraccionesDelPlano } from "@/lib/cortes/de-quien";

/**
 * El plano que se está armando en el mostrador, en PDF, antes de cobrar.
 *
 * Quien atiende la caja tiene que poder bajarlo en el momento (pedido de
 * Nahuel, 18/11/2026): para dárselo al cliente que todavía lo está pensando,
 * o para pasarlo al taller. Hasta ahora el PDF existía solo para un corte ya
 * cobrado, desde el panel.
 *
 * Llega el despiece, no el plano: Go lo vuelve a calcular con la hoja de la
 * máquina (`hoja: true`, solo para el staff), así el papel sale de la misma
 * cuenta que el panel y no de lo que mande el navegador. Son dos documentos
 * pegados: el reporte (datos, piezas y sobrantes) y la hoja de cada placa con
 * su dibujo y los pasos en el orden de la máquina.
 */
interface Pedido {
  material: string;
  canto: string | null;
  deQueSale: string;
  metrosCanto: number;
  cliente: string | null;
  placaLargo: number;
  placaAncho: number;
  anchoSierra: number;
  piezas: {
    largoMm: number;
    anchoMm: number;
    cantidad: number;
    respetaVeta: number;
    cantoLargo: number;
    cantoAncho: number;
    etiqueta: string | null;
  }[];
  fijadas: PiezaFijada[];
  /** Qué se vende de cada placa (la compra de Go), para decir de quién es lo que sobra. */
  fracciones?: unknown;
}

const MAX_PLACAS = 60;

export async function POST(request: Request) {
  const usuario = await staffOrNull();
  if (!usuario || !puedeEntrar("/mostrador", usuario.staffRole)) {
    return new NextResponse("No autorizado", { status: 403 });
  }

  // Un despiece de mostrador son decenas de piezas: un cuerpo de más de
  // 512 KB no es un despiece.
  if (Number(request.headers.get("content-length") ?? 0) > 512 * 1024) {
    return new NextResponse("El despiece es demasiado grande.", { status: 413 });
  }
  const pedido = (await request.json().catch(() => null)) as Pedido | null;
  const texto = (v: unknown) => (typeof v === "string" ? v : "");
  if (!pedido || typeof pedido.material !== "string" || !Array.isArray(pedido.piezas) || pedido.piezas.length === 0) {
    return new NextResponse("Falta el despiece.", { status: 400 });
  }

  // El contrato de Go valida topes y tipos: lo que no pasa vuelve como 422.
  const r = await (await api()).POST("/api/v1/cortes/plano", {
    body: {
      piezas: pedido.piezas,
      placaLargo: pedido.placaLargo,
      placaAncho: pedido.placaAncho,
      anchoSierra: pedido.anchoSierra,
      fijadas: pedido.fijadas?.length ? pedido.fijadas : undefined,
      hoja: true,
    },
  });
  if (!r.data) return new NextResponse("No se pudo armar el plano.", { status: r.response.status === 422 ? 422 : 502 });
  const plano = r.data.plano as PlanoDeCorte;
  if (plano.placas.length === 0) return new NextResponse("El plano está vacío.", { status: 422 });
  // Cada placa es una hoja o más: un pedido de miles de placas armaría miles
  // de páginas en memoria. Un trabajo de mostrador no pasa de unas decenas.
  if (plano.placas.length > MAX_PLACAS) {
    return new NextResponse(`Son más de ${MAX_PLACAS} placas: partilo en varios planos.`, { status: 422 });
  }

  // Solo rótulos: claves cortas como las de Go («entera», «1/4-cruz»), y
  // solo si son las del plano.
  const fracciones = fraccionesDelPlano(
    Array.isArray(pedido.fracciones) && pedido.fracciones.every((f) => typeof f === "string" && /^(entera|[1-3]\/[2-4]-(largo|ancho|cruz))$/.test(f))
      ? (pedido.fracciones as string[])
      : null,
    plano.placas.length,
  );
  const datos = {
    numero: "BORRADOR",
    cliente: texto(pedido.cliente).trim().slice(0, 120) || "Mostrador",
    material: pedido.material.slice(0, 200),
    deQueSale: texto(pedido.deQueSale).slice(0, 60),
    createdAt: new Date(),
  };
  const reporte = await cortePdf(
    {
      ...datos,
      cantoDescripcion: texto(pedido.canto).slice(0, 200) || null,
      metrosCanto: Number(pedido.metrosCanto) || 0,
      superficieSierra: (r.data.superficies ?? []).reduce((t, x) => t + x, 0),
      fracciones,
    },
    plano,
    await obtenerConfiguracionFiscal(),
  );

  // Sin hoja (un plano que no se corta en guillotina) sale solo el reporte.
  let pdf = reporte;
  if (r.data.hoja) {
    const hoja = await hojaDeCortePdf({ ...datos, fracciones }, r.data.hoja as HojaDeCorte);
    const junto = await PDFDocument.load(reporte);
    const otro = await PDFDocument.load(hoja);
    for (const pagina of await junto.copyPages(otro, otro.getPageIndices())) junto.addPage(pagina);
    pdf = await junto.save();
  }

  return new NextResponse(pdf as BodyInit, {
    headers: {
      "Content-Type": "application/pdf",
      "Content-Disposition": `attachment; filename="plano-de-corte.pdf"`,
      "Cache-Control": "private, no-store",
    },
  });
}
