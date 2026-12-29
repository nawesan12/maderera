import type { Metadata } from "next";
import { Suspense } from "react";
import { notFound } from "next/navigation";
import { getSession } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { api, datos } from "@/lib/api/servidor";
import { listarPedidos } from "@/lib/dal/admin/ventas";
import { cantidadConUnidad, telefonoLegible } from "@/lib/formato";
import { moneda } from "@/components/admin/formato";
import { Logotipo } from "@/components/marca";
import { BotonImprimir } from "@/components/impresion/boton-imprimir";
import QRCode from "qrcode";
import { loQueLleva } from "@/lib/reparto/carga";
import { recorridoEnMaps } from "@/lib/recorrido";

export const metadata: Metadata = {
  title: "Hoja de ruta",
  robots: { index: false, follow: false },
};

const MEDIO: Record<string, string> = {
  efectivo: "efectivo",
  transferencia: "transferencia",
  debito: "débito",
  credito: "crédito",
  mercado_pago: "Mercado Pago",
  cheque: "cheque",
};

/**
 * La hoja de ruta del chofer (manual, 28/11/2026): las paradas del viaje en
 * orden, con la dirección, el teléfono, lo que lleva cada una, lo que hay que
 * cobrar y lugar para la firma. La abre quien entra a Reparto.
 */
export default function HojaDeRutaPage({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p className="p-8 text-base text-muted-foreground">Preparando la hoja…</p>}>
      <Contenido params={params} />
    </Suspense>
  );
}

async function Contenido({ params }: { params: Promise<{ id: string }> }) {
  const sesion = await getSession();
  if (!sesion || sesion.role !== "staff" || !puedeEntrar("/admin/reparto", sesion.staffRole)) notFound();
  const { id } = await params;
  const [viajes, pedidos] = await Promise.all([
    (await api()).GET("/api/v1/admin/reparto/viajes").then(datos),
    listarPedidos({ vista: "tablero" }),
  ]);
  const viaje = viajes.find((v) => v.id === id);
  if (!viaje) notFound();
  const porId = new Map(pedidos.map((p) => [p.id, p]));
  // Sin los cancelados: el chofer salía a una puerta que ya no esperaba nada.
  const paradas = viaje.pedidos.map((pid) => porId.get(pid)).filter((p): p is NonNullable<typeof p> => p !== undefined && p.estado !== "cancelado");
  const aCobrar = paradas.reduce((t, p) => t + (p.sinCobrar ?? 0), 0);
  // El recorrido en el teléfono del chofer: escanea y se abre Maps con las
  // paradas en orden (casos del equipo, 27).
  const mapa = recorridoEnMaps(paradas.map((p) => p.direccionEntrega ?? ""));
  const qr = mapa ? await QRCode.toString(mapa, { type: "svg", margin: 0, errorCorrectionLevel: "M" }) : null;
  const dia = new Date(`${viaje.fecha}T00:00:00Z`).toLocaleDateString("es-AR", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  });

  return (
    <div className="hoja-de-ruta min-h-screen bg-white text-[#1c1a17]">
      <style>{`
        .hoja-de-ruta .hoja { max-width: 190mm; margin: 0 auto; padding: 12mm 0; }
        .hoja-de-ruta .parada { break-inside: avoid; }
        @page { size: A4; margin: 12mm; }
        @media print { .hoja-de-ruta .hoja { padding: 0; } .hoja-de-ruta .no-imprimir { display: none; } }
      `}</style>
      <div className="no-imprimir sticky top-0 z-10 flex justify-end border-b bg-white/95 px-6 py-3">
        <BotonImprimir />
      </div>
      <div className="hoja space-y-6 px-4">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b-2 border-[#1c1a17] pb-4">
          <div>
            <Logotipo className="mb-3 h-10 w-auto text-[#505052]" />
            <h1 className="text-[26pt] font-bold leading-none">Hoja de ruta</h1>
            <p className="mt-1 text-[14pt] first-letter:uppercase">{dia}</p>
          </div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-[12pt]">
            <dt className="text-[#6b6660]">Chofer</dt>
            <dd className="min-w-40 border-b border-[#bbb] font-semibold">{viaje.chofer || " "}</dd>
            <dt className="text-[#6b6660]">Camión</dt>
            <dd className="border-b border-[#bbb] font-semibold">{viaje.vehiculo || " "}</dd>
            {/* El flete de afuera (80): quién lo lleva, para el que lo recibe. */}
            <dt className="text-[#6b6660]">Flete</dt>
            <dd className="font-semibold">{viaje.flete === "tercerizado" ? `De afuera${viaje.fletero ? `: ${viaje.fletero}` : ""}` : "Propio"}</dd>
            <dt className="text-[#6b6660]">Paradas</dt>
            <dd className="font-semibold">{paradas.length}</dd>
            {aCobrar > 0 && (
              <>
                <dt className="text-[#6b6660]">A cobrar</dt>
                <dd className="font-semibold">{moneda.format(aCobrar)}</dd>
              </>
            )}
          </dl>
          {qr && mapa && (
            <a href={mapa} target="_blank" rel="noopener noreferrer" className="flex items-center gap-3 text-[10pt] text-[#5c564f]">
              {/* El SVG sale de `qrcode` en el servidor, con la dirección de Maps adentro. */}
              <span className="block h-24 w-24" dangerouslySetInnerHTML={{ __html: qr }} />
              <span className="max-w-28 leading-tight">Escaneá para ver el recorrido en el mapa</span>
            </a>
          )}
        </header>

        <ol className="space-y-4">
          {paradas.map((p, i) => (
            <li key={p.id} className="parada rounded-lg border-2 border-[#d9d4cc] p-4">
              <div className="flex items-start gap-4">
                <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[#1c1a17] text-[18pt] font-bold text-white">
                  {i + 1}
                </span>
                <div className="min-w-0 flex-1">
                  <p className="text-[15pt] font-bold leading-tight">{p.cliente}</p>
                  <p className="text-[13pt]">{p.direccionEntrega ?? "Sin dirección"}</p>
                  <p className="text-[11pt] text-[#5c564f]">
                    {p.numero}
                    {p.telefono ? ` · Tel. ${telefonoLegible(p.telefono)}` : ""}
                  </p>
                </div>
                <div className="shrink-0 text-right text-[12pt]">
                  {p.sinCobrar != null ? (
                    <p className="font-bold">
                      Cobrar {moneda.format(p.sinCobrar)}
                      {p.medioPago ? <span className="block font-normal">en {MEDIO[p.medioPago] ?? p.medioPago}</span> : null}
                    </p>
                  ) : p.estadoPago === "pagado" ? (
                    <p className="font-semibold">Pagado</p>
                  ) : p.medioPago === "cuenta_corriente" ? (
                    <p className="font-semibold">Cuenta corriente</p>
                  ) : null}
                </div>
              </div>
              {loQueLleva(p).length > 0 && (
                <ul className="mt-3 space-y-0.5 border-t border-[#e8e5e0] pt-2 text-[12pt]">
                  {loQueLleva(p).map((r, k) => (
                    <li key={k} className="flex justify-between gap-4">
                      <span>☐ {r.descripcion}</span>
                      <span className="font-semibold tabular-nums">{cantidadConUnidad(r.pendiente, r.unidad, r.descripcion)}</span>
                    </li>
                  ))}
                </ul>
              )}
              <div className="mt-4 grid grid-cols-3 gap-4 text-[10pt] text-[#6b6660]">
                <p className="border-t border-[#999] pt-1">Firma</p>
                <p className="border-t border-[#999] pt-1">Aclaración y DNI</p>
                <p className="border-t border-[#999] pt-1">Hora</p>
              </div>
            </li>
          ))}
        </ol>
        {paradas.length < viaje.pedidos.length && (
          <p className="text-[11pt] text-[#6b6660]">
            {viaje.pedidos.length - paradas.length} pedido(s) del viaje ya se entregaron o se cancelaron.
          </p>
        )}
      </div>
    </div>
  );
}
