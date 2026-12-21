import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { redirect } from "next/navigation";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { api, datos } from "@/lib/api/servidor";
import { FORMATOS_DE_ETIQUETA, formatoDeEtiqueta } from "@/lib/etiquetas-de-medidas";
import { medidaDeRetazo } from "@/lib/retazos";
import { esUuid } from "@/lib/uuid";
import { CodigoDeBarras } from "@/components/admin/codigo-de-barras";
import { BotonImprimir } from "@/app/(impresion)/ticket/[id]/boton";
import { EscalaDeLaHoja } from "../etiquetas-de-medidas/escala";

export const metadata: Metadata = {
  title: "Etiquetas de retazos",
  robots: { index: false, follow: false },
};

/**
 * Las etiquetas de los retazos (casos de la cuarta tanda, 76): el código
 * grande, la medida, el material y las barras de «R12», que el lector del
 * mostrador escribe y suma a la venta. Los mismos dos formatos que las de
 * las medidas: plancha A4 de 3 × 7 o rollo de 50 × 25 mm.
 */
export default function EtiquetasDeRetazosPage({
  searchParams,
}: {
  searchParams: Promise<{ r?: string; formato?: string }>;
}) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-[50vh] items-center justify-center p-8" aria-busy="true">
          <span className="text-base text-muted-foreground">Preparando la hoja…</span>
        </div>
      }
    >
      <Contenido searchParams={searchParams} />
    </Suspense>
  );
}

async function Contenido({ searchParams }: { searchParams: Promise<{ r?: string; formato?: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/retazos", usuario.staffRole)) redirect("/admin");
  const params = await searchParams;
  const ids = (params.r ?? "").split(",").filter(esUuid).slice(0, 300);
  if (ids.length === 0) redirect("/admin/retazos");
  const formato = formatoDeEtiqueta(params.formato);
  const medidas = FORMATOS_DE_ETIQUETA[formato];
  const etiquetas = datos(
    await (await api()).GET("/api/v1/admin/retazos/etiquetas", { params: { query: { ids: ids.join(",") } } }),
  );
  const hojas: (typeof etiquetas)[] = [];
  for (let i = 0; i < etiquetas.length; i += medidas.porHoja) hojas.push(etiquetas.slice(i, i + medidas.porHoja));
  const otro = formato === "a4" ? "rollo" : "a4";

  const pagina =
    formato === "a4"
      ? "@page { size: A4; margin: 15.1mm 7.2mm; }"
      : `@page { size: ${medidas.ancho}mm ${medidas.alto}mm; margin: 0; }`;

  return (
    <div className="etiquetas-retazos">
      <EscalaDeLaHoja />
      <style>{`
        ${pagina}
        .etiquetas-retazos { font-family: var(--font-sans, sans-serif); color: #000; background: #e9e6e1; min-height: 100vh; padding-bottom: 12mm; }
        .etiquetas-retazos .barra { position: sticky; top: 0; z-index: 10; display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: 0.75rem 1rem; background: #1a1a1a; color: #fff; padding: 0.75rem 1rem; font-size: 1rem; }
        .etiquetas-retazos .barra a.formato { display: inline-flex; align-items: center; min-height: 44px; padding: 0 0.75rem; border-radius: 0.5rem; border: 1px solid #fff6; color: #fff; }
        .etiquetas-retazos .boton-imprimir { display: inline-flex; align-items: center; gap: 0.5rem; min-height: 44px; border-radius: 0.5rem; background: oklch(0.68 0.19 48); padding: 0.5rem 1.25rem; font-weight: 600; color: #fff; }
        .etiquetas-retazos .hoja { background: #fff; margin: 8mm auto; box-shadow: 0 2px 12px rgb(0 0 0 / 0.1); }
        .etiquetas-retazos .hoja.a4 { width: 210mm; padding: 15.1mm 7.2mm; display: grid; grid-template-columns: repeat(3, 63.5mm); grid-auto-rows: 38.1mm; column-gap: 2.5mm; }
        @media screen { .etiquetas-retazos .hoja.a4 { zoom: var(--escala-hoja, 1); } }
        @media screen and (max-width: 809px) { .etiquetas-retazos .hoja.a4 { zoom: var(--escala-hoja, 0.43); } }
        .etiquetas-retazos .hoja.rollo { width: 50mm; height: 25mm; }
        .etiquetas-retazos .etiqueta { overflow: hidden; display: flex; flex-direction: column; padding: 2mm 3mm; break-inside: avoid; }
        .etiquetas-retazos .rollo .etiqueta { width: 50mm; height: 25mm; padding: 1.5mm 2mm; }
        .etiquetas-retazos .a4 .etiqueta { width: 63.5mm; height: 38.1mm; }
        .etiquetas-retazos .arriba { display: flex; justify-content: space-between; align-items: baseline; gap: 2mm; }
        .etiquetas-retazos .codigo-grande { font-weight: 800; font-variant-numeric: tabular-nums; }
        .etiquetas-retazos .a4 .codigo-grande { font-size: 16pt; }
        .etiquetas-retazos .rollo .codigo-grande { font-size: 10pt; }
        .etiquetas-retazos .medida { font-weight: 700; white-space: nowrap; font-variant-numeric: tabular-nums; }
        .etiquetas-retazos .a4 .medida { font-size: 11pt; }
        .etiquetas-retazos .rollo .medida { font-size: 7.5pt; }
        .etiquetas-retazos .material { line-height: 1.15; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
        .etiquetas-retazos .a4 .material { font-size: 9pt; }
        .etiquetas-retazos .rollo .material { font-size: 6.5pt; }
        .etiquetas-retazos .barras { margin-top: auto; width: 100%; }
        .etiquetas-retazos .a4 .barras { height: 12mm; }
        .etiquetas-retazos .rollo .barras { height: 8mm; }
        :root { color-scheme: light; }
        html, body { background: #e9e6e1; }
        @media print {
          html, body { background: #fff !important; }
          .etiquetas-retazos { background: none; padding: 0; min-height: 0; }
          .etiquetas-retazos .barra { display: none; }
          .etiquetas-retazos .hoja { margin: 0; box-shadow: none; break-after: page; }
          .etiquetas-retazos .hoja:last-child { break-after: auto; }
          .etiquetas-retazos .hoja.a4 { padding: 0; width: auto; zoom: 1; }
        }
      `}</style>

      <div className="barra">
        <span className="tabular">
          {etiquetas.length === 1 ? "1 etiqueta" : `${etiquetas.length} etiquetas`} ·{" "}
          {formato === "a4" ? "A4, 21 por hoja" : "rollo de 50 × 25 mm"}
        </span>
        <Link className="formato" href={`/etiquetas-de-retazos?r=${ids.join(",")}&formato=${otro}`}>
          {otro === "a4" ? "Pasar a hoja A4" : "Pasar a rollo"}
        </Link>
        {etiquetas.length > 0 && <BotonImprimir />}
      </div>

      {hojas.map((hoja, h) => (
        <div key={h} className={`hoja ${formato}`}>
          {hoja.map((e) => (
            <article key={e.id} className="etiqueta">
              <div className="arriba">
                <p className="codigo-grande">{e.codigo}</p>
                <p className="medida">{medidaDeRetazo(e.largo, e.ancho)}</p>
              </div>
              <p className="material">{e.material}</p>
              {e.barras && <CodigoDeBarras modulos={e.barras.modulos} etiqueta={e.codigo} className="barras" />}
            </article>
          ))}
        </div>
      ))}
    </div>
  );
}
