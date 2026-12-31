import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, CheckCircle2, ClipboardList, Map as Mapa, MessageSquareWarning, Navigation, Phone, Printer } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaff } from "@/lib/dal/session";
import { MANEJAN_PLATA, puedeEntrar } from "@/lib/roles";
import { giraDelViaje } from "@/lib/dal/admin/gira";
import { cantidadConUnidad, formatearMonto, plural, telefonoLegible } from "@/lib/formato";
import { comoLlegar, recorridoEnMaps } from "@/lib/recorrido";
import { AccionesPedido } from "../../../pedidos/acciones";
import { cobroDelPedido } from "../../../pedidos/cobro";
import { PantallaPrendida } from "@/components/pantalla-prendida";
import { mismaDireccionQue } from "@/lib/reparto/misma-direccion";
import { NoSeEntrego } from "./no-se-entrego";
import { loQueLleva } from "@/lib/reparto/carga";

import { boton } from "@/components/ui/boton";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Gira del camión" };

const MEDIO: Record<string, string> = {
  efectivo: "efectivo",
  transferencia: "transferencia",
  debito: "débito",
  credito: "crédito",
  mercado_pago: "Mercado Pago",
  cheque: "cheque",
};

const diaLargo = new Intl.DateTimeFormat("es-AR", { weekday: "long", day: "numeric", month: "long", timeZone: "UTC" });

/**
 * La gira del camión en el teléfono (casos de la cuarta tanda, 67).
 *
 * Arriba, lo que hay que cargar sumado entre todas las paradas; abajo, cada
 * parada en orden con lo que lleva, lo que hay que cobrar y los botones de
 * siempre del pedido: «Cobrar y entregar», «Marcar entregado» y «Cobrar».
 * Lo entregado queda tildado en su lugar.
 */
export default async function GiraPage({ params }: { params: Promise<{ id: string }> }) {
  const usuario = await requireStaff();
  if (!puedeEntrar("/admin/reparto", usuario.staffRole)) notFound();
  const { id } = await params;
  const gira = await giraDelViaje(id);
  if (!gira) notFound();
  const cobra = Boolean(usuario.staffRole && MANEJAN_PLATA.includes(usuario.staffRole));
  const direcciones = gira.paradas.map((p) => (p.activa ? p.activa.direccionEntrega : p.hecha.direccionEntrega) ?? "");
  const mapa = recorridoEnMaps(direcciones);
  const hechas = gira.paradas.filter((p) => p.hecha || p.activa?.estado === "entregado").length;
  const faltan = gira.paradas.filter((p) => p.activa && p.activa.estado !== "entregado" && p.activa.estado !== "cancelado").length;
  // «No se entregó» es de lo que salió: con el camión todavía en el depósito
  // dejaba «No se entregó en el viaje del 30/12» en pedidos que nunca
  // salieron (recorrido del reparto, 29/12/2026). Para sacarlo del viaje
  // antes de salir está la cruz en Reparto.
  const salio = gira.paradas.some((p) => p.activa?.estado === "en-camino");
  // Dos pedidos a la misma puerta: la segunda dice cuál es la primera (20).
  const mismaDireccion = mismaDireccionQue(direcciones);
  const dia = diaLargo.format(new Date(`${gira.fecha}T00:00:00Z`));
  const resumen = [
    gira.chofer || null,
    gira.vehiculo || null,
    `${hechas} de ${plural(gira.paradas.length, "parada", "paradas")}`,
    gira.aCobrar > 0 ? `${formatearMonto(gira.aCobrar)} a cobrar` : null,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="space-y-6">
      {/* Entre parada y parada el teléfono no se apaga (E-09). */}
      <PantallaPrendida />
      <Link
        href="/admin/reparto"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden="true" />
        Volver a reparto
      </Link>

      <EncabezadoPanel titulo={`Gira del ${dia}`} resumen={resumen}>
        <div className="flex flex-wrap gap-2">
          <a
            href={`/hoja-de-carga/${gira.id}`}
            target="_blank"
            className={boton({ tono: "secundario", tamano: "grande" })}
          >
            <ClipboardList className="h-5 w-5" aria-hidden="true" />
            Imprimir la planilla de carga
          </a>
          <a
            href={`/hoja-de-ruta/${gira.id}`}
            target="_blank"
            className={boton({ tono: "secundario", tamano: "grande" })}
          >
            <Printer className="h-5 w-5" aria-hidden="true" />
            Imprimir la hoja de ruta
          </a>
          {mapa && (
            <a
              href={mapa}
              target="_blank"
              rel="noopener noreferrer"
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              <Mapa className="h-5 w-5" aria-hidden="true" />
              Ver el recorrido
            </a>
          )}
          {/* El camión se rompió o no llega: vuelve todo lo que falta (16). */}
          {salio && faltan > 0 && <NoSeEntrego viaje={gira.id} pendientes={faltan} />}
        </div>
      </EncabezadoPanel>

      <section className="tarjeta" aria-labelledby="para-cargar">
        <h2 id="para-cargar" className="tarjeta-cabecera px-5 py-4 text-lg font-bold">
          Para cargar
        </h2>
        {gira.carga.length === 0 ? (
          <Vacio icono={CheckCircle2} titulo="No queda nada para cargar" />
        ) : (
          <ul className="divide-y">
            {gira.carga.map((r) => (
              <li key={`${r.descripcion}-${r.unidad}`} className="flex items-baseline justify-between gap-4 px-5 py-3">
                <span className="min-w-0 text-base">
                  {r.descripcion}
                  {r.paradas > 1 && <span className="text-muted-foreground"> · {r.paradas} paradas</span>}
                </span>
                <span className="tabular shrink-0 text-lg font-bold">{cantidadConUnidad(r.cantidad, r.unidad, r.descripcion)}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="paradas">
        <h2 id="paradas" className="mb-3 text-lg font-bold">
          Paradas
        </h2>
        <ol className="space-y-3">
          {gira.paradas.map((parada, i) => {
            const p = parada.activa;
            const h = parada.hecha;
            const entregada = Boolean(h) || p?.estado === "entregado";
            const direccion = (p ? p.direccionEntrega : h!.direccionEntrega) ?? null;
            const sinCobrar = p ? p.sinCobrar : h!.sinCobrar;
            const telefono = p?.telefono ?? null;
            const pedidoId = p ? p.id : h!.id;
            return (
              <li key={pedidoId} className={`tarjeta p-4 ${entregada ? "opacity-80" : ""}`}>
                <div className="flex items-start gap-3">
                  <span
                    className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-lg font-bold ${
                      entregada ? "estado-ok bg-[var(--estado-fondo)] text-[var(--estado-tinta)]" : "bg-foreground text-background"
                    }`}
                    aria-label={entregada ? `Parada ${i + 1}, entregada` : `Parada ${i + 1}`}
                  >
                    {entregada ? <CheckCircle2 className="h-5 w-5" aria-hidden="true" /> : i + 1}
                  </span>
                  <div className="min-w-0 flex-1">
                    <Link
                      href={`/admin/pedidos/${pedidoId}`}
                      className="-my-1 inline-flex min-h-11 items-center text-lg font-semibold leading-tight hover:text-acento-texto"
                    >
                      {p ? p.cliente : h!.cliente}
                    </Link>
                    {/* La dirección en el color del texto y más grande: en gris,
                        al sol y en la camioneta no se leía (E-17). El número
                        del pedido, que se mira menos, queda en gris. */}
                    <p className={`text-lg leading-snug ${entregada ? "text-muted-foreground" : "font-medium"}`}>
                      {direccion ?? "Sin dirección"}
                    </p>
                    <p className="text-base text-muted-foreground">
                      <span className="tabular">{p ? p.numero : h!.numero}</span>
                      {p?.mayorista && " · Mayorista"}
                    </p>
                    {mismaDireccion[i] !== null && !entregada && (
                      <p className="mt-1 text-base font-semibold text-brand-orange-dark">
                        Misma dirección que la parada {mismaDireccion[i]}
                      </p>
                    )}
                  </div>
                </div>

                {/* Lo que el cliente pidió desde el seguimiento y nadie
                    resolvió: el chofer salía con la dirección vieja (19). */}
                {p && !entregada && (gira.pidioElCliente[p.id]?.length ?? 0) > 0 && (
                  <Link
                    href={`/admin/pedidos/${p.id}`}
                    className="tarjeta-atencion mt-3 flex items-start gap-2 rounded-[10px] px-3 py-2.5 text-base font-medium"
                  >
                    <MessageSquareWarning className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
                    <span>
                      {gira.pidioElCliente[p.id].map((s) =>
                        s.tipo === "direccion" ? `El cliente pidió llevarlo a ${s.direccion ?? "otra dirección"}` : "El cliente pidió cancelarlo",
                      ).join(" · ")}
                      <span className="block text-sm font-normal text-muted-foreground">Resolvelo en el pedido</span>
                    </span>
                  </Link>
                )}

                {p && !entregada && loQueLleva(p).length > 0 && (
                  <ul className="mt-3 space-y-1 rounded-[10px] bg-hundida px-3 py-2 text-base">
                    {loQueLleva(p).map((r, k) => (
                      <li key={k} className="flex justify-between gap-3">
                        <span className="min-w-0">{r.descripcion}</span>
                        <span className="tabular shrink-0 font-semibold">{cantidadConUnidad(r.pendiente, r.unidad, r.descripcion)}</span>
                      </li>
                    ))}
                  </ul>
                )}

                <div className="mt-3 flex flex-wrap items-center gap-2">
                  {sinCobrar != null && sinCobrar > 0 ? (
                    <p className="mr-auto text-lg font-bold">
                      Cobrar <span className="tabular">{formatearMonto(sinCobrar)}</span>
                      {p?.medioPago && MEDIO[p.medioPago] ? ` en ${MEDIO[p.medioPago]}` : ""}
                    </p>
                  ) : (
                    <p className="mr-auto text-base text-muted-foreground">
                      {entregada ? "Entregado y cobrado" : p?.medioPago === "cuenta_corriente" ? "Cuenta corriente" : "Pagado"}
                    </p>
                  )}
                  {direccion && !entregada && (
                    <a
                      href={comoLlegar(direccion)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={boton({ tono: "secundario", tamano: "grande" })}
                    >
                      <Navigation className="h-4 w-4" aria-hidden="true" />
                      Cómo llegar
                    </a>
                  )}
                  {telefono && !entregada && (
                    // Con la palabra: el teléfono solo era un dibujito al lado
                    // de «Cómo llegar» (E-18).
                    <a
                      href={`tel:${telefono.replace(/[^\d+]/g, "")}`}
                      aria-label={`Llamar al ${telefonoLegible(telefono)}`}
                      className={boton({ tono: "secundario", tamano: "grande" })}
                    >
                      <Phone className="h-4 w-4" aria-hidden="true" />
                      Llamar
                    </a>
                  )}
                  {p && !entregada && p.estado === "en-camino" && (
                    <NoSeEntrego viaje={gira.id} pedido={p.id} numero={p.numero} />
                  )}
                </div>

                {p && p.estado !== "entregado" && (
                  <div className="mt-3 border-t pt-3">
                    <AccionesPedido
                      id={p.id}
                      estado={p.estado}
                      estadoPago={p.estadoPago}
                      tipoEntrega={p.tipoEntrega}
                      pedido={{ numero: p.numero, nombre: p.receptorSugerido }}
                      cobro={cobra && p.sinCobrar != null ? cobroDelPedido(p) : null}
                      sinCobrar={p.sinCobrar != null ? { numero: p.numero, monto: p.sinCobrar } : null}
                      cortesSinTerminar={p.cortesSinTerminar}
                      corteSinOrden={p.corteSinOrden}
                      porLlevar={p.porEntregar.length > 0}
                      fleteSinCotizar={p.fleteACotizar}
                      firmar={
                        p.enElCamion?.[0]?.firmaToken
                          ? `/firmar/${p.enElCamion[0].firmaToken}?volver=${encodeURIComponent(`/admin/reparto/viaje/${gira.id}`)}`
                          : null
                      }
                    />
                  </div>
                )}
                {entregada && sinCobrar != null && sinCobrar > 0 && cobra && (
                  <div className="mt-3 border-t pt-3">
                    <Link
                      href={`/admin/pedidos/${pedidoId}`}
                      className="boton-accion inline-flex h-11 items-center rounded-[10px] px-4 text-base font-semibold"
                    >
                      Cobrar en el pedido
                    </Link>
                  </div>
                )}
              </li>
            );
          })}
        </ol>
      </section>
    </div>
  );
}
