"use client";

import { laLista } from "@/lib/precios/nombre-de-lista";
import { sobreQuePlaca } from "@/lib/cortes/placa";
import { descripcionEnMetros } from "@/lib/cortes/metros";
import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import {
  AlertTriangle,
  ArrowRight,
  Minus,
  Plus,
  RefreshCw,
  Scissors,
  ShoppingCart,
  Trash2,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { useCarrito } from "@/lib/carrito-context";
import { actualizarPrecios } from "@/app/(public)/carrito-actions";
import { formatearPrecio, formatearUnidad, unidadDeVenta, medidasEnMetros } from "@/lib/formato";
import { admiteDecimales, formatearCantidad, leerCantidad } from "@/lib/unidades";
import { nombreDePresentacion } from "@/lib/ventas/forma-de-venta";
import { renglonParaWhatsapp } from "@/lib/carrito-mensaje";
import { PrecioSecundario } from "@/components/precio";
import { montoEnVista, type VistaDePrecio } from "@/lib/precios/vista";
import { PedirPresupuesto, type SucursalElegible } from "./pedir";
import { quitarCorteDelCarrito } from "@/app/(public)/corte/actions";
import type { CorteEnCarrito } from "@/lib/dal/carrito";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { CARRITO, PEDIR_PRESUPUESTO } from "@/lib/sitio/editables/carrito";
import { rellenar } from "@/lib/sitio/editables/rellenar";

/** Los textos del carrito (Textos y fotos del sitio › Carrito). */
export type TextosDelCarrito = TextosDe<typeof CARRITO>;

/**
 * La pantalla del carrito.
 *
 * Se llamaba «presupuesto» y la barra de arriba decía «Carrito»: dos nombres
 * para lo mismo, y el que la gente usa es el segundo. El pedido de presupuesto
 * por escrito sigue estando, pero es una de las tres salidas del carrito, no el
 * nombre de la pantalla.
 *
 * Es un componente de cliente porque todo acá es interacción: subir y bajar
 * cantidades con respuesta inmediata. Los datos que necesita del servidor
 * —sucursales, quién está mirando— los recibe de `page.tsx`.
 */
export function VistaDelCarrito({
  presupuestoPedido,
  sucursales,
  contacto,
  esProfesional,
  whatsapp,
  cortes,
  vista = "final",
  textos: tx,
  textosPedir,
}: {
  /**
   * Con IVA o sin IVA, la misma de la ficha (`vistaDePrecio`). Sin IVA, cada
   * renglón dice «+ IVA» y el resumen suma el IVA al final: el profesional
   * veía la ficha sin IVA y el carrito con IVA, sin que lo dijera (2/1/2027).
   * Lo que se cobra es siempre el final.
   */
  vista?: VistaDePrecio;
  textos: TextosDelCarrito;
  textosPedir: TextosDe<typeof PEDIR_PRESUPUESTO>;
  /** El número del presupuesto recién pedido: el carrito ya se vació. */
  presupuestoPedido?: string;
  sucursales: SucursalElegible[];
  /**
   * Los cortes a medida que hay en el carrito.
   *
   * Vienen del servidor y no del contexto: no tienen cantidad que subir ni
   * bajar —un despiece es lo que es— así que no hay nada que actualizar de
   * forma optimista. Quitar uno recarga la página.
   */
  cortes: CorteEnCarrito[];
  contacto: { nombre?: string | null; email?: string | null; telefono?: string | null };
  esProfesional: boolean;
  /** Número del negocio, en dígitos: es editable desde el panel. */
  whatsapp: string;
}) {
  const {
    items,
    subtotal,
    conPrecioDesactualizado,
    ahorroPorVolumen,
    listaDiferenciada,
    cambiar,
    quitar,
    vaciar,
    guardando,
  } = useCarrito();

  const [actualizando, setActualizando] = useState(false);
  const [quitandoCorte, setQuitandoCorte] = useState<string | null>(null);
  const router = useRouter();

  // El contexto solo conoce los productos: los cortes se suman acá.
  const subtotalCortes = cortes.reduce((total, c) => total + c.total, 0);
  const totalGeneral = subtotal + subtotalCortes;

  // En la vista de quien mira: el neto de cada renglón con su alícuota, la
  // misma cuenta que la ficha y que /corte.
  const sinIva = vista === "neto";
  const enVista = (final: number, alicuota?: number | null) => montoEnVista(final, alicuota || 21, vista);
  const subtotalEnVista = items.reduce((t, i) => t + enVista(i.subtotal, i.alicuotaIva), 0);
  const cortesEnVista = cortes.reduce((t, c) => t + enVista(c.total, c.alicuotaIva), 0);
  const ivaDelCarrito = Math.round((totalGeneral - subtotalEnVista - cortesEnVista) * 100) / 100;
  // El ahorro se reparte como el subtotal: exacto con una sola alícuota.
  const ahorroEnVista = sinIva && subtotal > 0 ? (ahorroPorVolumen * subtotalEnVista) / subtotal : ahorroPorVolumen;
  const masIva = sinIva ? ` ${tx.masIva}` : "";

  // Los cortes van también: antes el mensaje solo listaba los productos, y
  // quien pedía un corte a medida mandaba «quiero un presupuesto por:» y nada.
  const mensajeWhatsapp = encodeURIComponent(
    rellenar(tx.mensajeWhatsapp, { detalle: [
      ...items.map(renglonParaWhatsapp),
      ...cortes.map(
        (c) =>
          `· Corte a medida en ${c.material}: ${c.piezas} ${c.piezas === 1 ? "pieza" : "piezas"} (${c.placas} ${c.placas === 1 ? "placa" : "placas"})${c.cantoDescripcion ? `, canto ${c.cantoDescripcion}` : ""}`,
      ),
    ].join("\n") }),
  );

  if (items.length === 0 && cortes.length === 0) {
    return (
      <div className="min-h-screen bg-sitio-alt">
        <Encabezado productos={0} cortes={0} tx={tx} />
        <div className="contenedor py-16">
          <Card className="mx-auto max-w-lg rounded-[14px] border border-linea shadow-[0_1px_2px_rgb(60_50_40_/_0.05)]">
            <CardContent className="p-12 text-center">
              <div className="mx-auto mb-6 flex h-20 w-20 items-center justify-center rounded-[18px] bg-naranja-claro">
                <ShoppingCart className="h-9 w-9 text-acento-texto" />
              </div>
              {presupuestoPedido ? (
                <h2 className="mb-6 text-xl font-bold">
                  {rellenar(tx.recibido, { numero: presupuestoPedido })}
                </h2>
              ) : (
                <>
                  <h2 className="mb-2 text-xl font-bold">
                    {tx.vacioTitulo}
                  </h2>
                  <p className="mb-6 text-muted-foreground">
                    {tx.vacioTexto}
                  </p>
                </>
              )}
              <div className="flex flex-wrap justify-center gap-3">
                <Button
                  render={<Link href={tx.verCatalogoEnlace} />}
                  className="h-11 rounded-[10px] bg-accion px-5 font-semibold text-white hover:bg-accion-hover"
                >
                  {tx.verCatalogo}
                </Button>
              </div>
            </CardContent>
          </Card>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-sitio-alt">
      <Encabezado productos={items.length} cortes={cortes.length} tx={tx} />

      <div className="contenedor pb-[150px] pt-6 lg:pb-[70px]">
        <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_344px] lg:items-start">
          {/* Ítems */}
          <div>
            {listaDiferenciada && (
              <p className="mb-4 rounded-xl border border-brand-green/30 bg-brand-green/5 px-4 py-3 text-sm">
                {rellenar(tx.lista, { lista: `${laLista(listaDiferenciada).antes}${laLista(listaDiferenciada).nombre}` })}
                {ahorroPorVolumen > 0 && (
                  <>
                    {" "}
                    {rellenar(tx.ahorro, { monto: `${formatearPrecio(String(Math.round(ahorroEnVista)))}${masIva}` })}
                  </>
                )}
                .
              </p>
            )}

            {conPrecioDesactualizado > 0 && (
              <div className="mb-4 flex flex-wrap items-center justify-between gap-3 estado-espera rounded-xl bg-[var(--estado-fondo)] px-4 py-3">
                <p className="flex items-start gap-2 text-sm text-[var(--estado-tinta)]">
                  <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                  {conPrecioDesactualizado === 1
                    ? tx.precioCambio
                    : rellenar(tx.preciosCambiaron, { n: conPrecioDesactualizado })}
                </p>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={actualizando}
                  onClick={async () => {
                    setActualizando(true);
                    await actualizarPrecios();
                    setActualizando(false);
                  }}
                >
                  <RefreshCw
                    className={`h-4 w-4 ${actualizando ? "animate-spin" : ""}`}
                  />
                  {tx.actualizar}
                </Button>
              </div>
            )}

            {/* Los cortes a medida, arriba de los productos.

                Van en su propia tarjeta porque no son un producto con cantidad:
                cada uno es una placa, un despiece y un acomodo, y lo que hay
                que poder leer de un vistazo es de qué placa sale y cuántas
                piezas tiene. Se quitan enteros; para cambiar una medida se
                arma de nuevo, que es más rápido que editar renglones. */}
            {cortes.length > 0 && (
              <Card className="superficie overflow-hidden rounded-[16px] border-0">
                <CardContent className="p-0">
                  <ul className="divide-y divide-linea-tenue">
                    {cortes.map((corte) => (
                      <li
                        key={corte.id}
                        className="flex flex-wrap items-center gap-3 px-4 py-3.5 sm:px-5"
                      >
                        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] bg-naranja-claro text-acento-sobre-claro">
                          <Scissors className="h-5 w-5" />
                        </span>

                        {/* En el teléfono el texto ocupa el renglón y el
                            precio baja: al lado del precio y del tacho, a 375
                            quedaba una columna de 65 px con una palabra por
                            renglón. */}
                        <div className="min-w-0 flex-1 basis-[calc(100%-3.5rem)] sm:basis-0">
                          <p className="text-[15.5px] font-semibold leading-snug">
                            {rellenar(tx.corte, { material: descripcionEnMetros(corte.material) })}
                          </p>
                          <p className="mt-0.5 text-sm text-texto-2">
                            {/* «Sobre», no «Placa de»: con la regla de la
                                media placa un corte chico cobra las pasadas y
                                no la placa, y el renglón parecía incluirla
                                (mes simulado, M3S1-008). */}
                            {sobreQuePlaca(corte)}
                            {" · "}
                            {corte.piezas}{" "}
                            {corte.piezas === 1 ? tx.pieza : tx.piezas}
                            {corte.pasadas > 0 &&
                              ` · ${corte.pasadas} ${corte.pasadas === 1 ? "pasada" : "pasadas"}`}
                            {corte.cantoDescripcion &&
                              ` · canto ${corte.cantoDescripcion}`}
                          </p>
                        </div>

                        <p className="tabular ml-auto w-[110px] text-right text-base font-semibold sm:ml-0">
                          {formatearPrecio(String(enVista(corte.total, corte.alicuotaIva)))}
                          {sinIva && <span className="block text-[12.5px] font-normal text-texto-3">{tx.masIva}</span>}
                        </p>

                        <button
                          onClick={() => {
                            setQuitandoCorte(corte.id);
                            quitarCorteDelCarrito(corte.id).then(() => {
                              setQuitandoCorte(null);
                              router.refresh();
                            });
                          }}
                          disabled={quitandoCorte === corte.id}
                          className="flex h-[38px] w-[38px] shrink-0 items-center justify-center rounded-[9px] border border-linea-suave text-texto-3 transition-colors hover:text-rojo-oferta disabled:opacity-50"
                          aria-label={`Sacar el corte de ${corte.material} del carrito`}
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </li>
                    ))}
                  </ul>
                </CardContent>
              </Card>
            )}

            {items.length > 0 && (
            <Card className="superficie overflow-hidden rounded-[16px] border-0">
              <CardContent className="p-0">
                <ul className="divide-y divide-linea-tenue">
                  {items.map((item) => {
                    // La lata de 4 litros se cuenta por unidad: decía «l ·
                    // $ 68.900 por l» y 2 latas parecían 2 litros (M2S3-080).
                    const unidad = unidadDeVenta(item.unidad, item.descripcion) ?? item.unidad;
                    return (
                    <li
                      key={item.id}
                      // A 375 el tacho quedaba solo en un tercer renglón: va
                      // arriba a la derecha, junto al nombre, y la cantidad y
                      // el importe en el renglón de abajo (M2S4-077).
                      className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3.5 gap-y-3 px-5 py-4 sm:flex sm:flex-wrap"
                    >
                      <div className="min-w-0 sm:min-w-48 sm:flex-1">
                        {item.slug ? (
                          <Link
                            href={`/catalogo/${item.slug}`}
                            className="font-medium hover:text-brand-orange"
                          >
                            {medidasEnMetros(item.descripcion)}
                          </Link>
                        ) : (
                          <p className="font-medium">{medidasEnMetros(item.descripcion)}</p>
                        )}
                        <p className="tabular mt-0.5 text-[13px] text-texto-3">
                          {item.presentacion
                            ? nombreDePresentacion(item.presentacion)
                            : formatearUnidad(unidad)}
                          {item.precioActual !== null &&
                            ` · ${formatearPrecio(String(enVista(item.precioActual, item.alicuotaIva)))}${masIva} ${
                              item.presentacion ? "cada una" : `por ${formatearUnidad(unidad)}`
                            }`}
                        </p>
                        {/* Que se cotiza a mano se dice acá, en el renglón, y
                            no recién en el carrito: es lo que explica por qué
                            este producto no suma al total. */}
                        {(item.precioActual ?? item.precioUnitario ?? 0) <= 0 && (
                          <p className="mt-1 inline-flex rounded-full bg-naranja-claro px-2 py-0.5 text-[12.5px] font-medium text-acento-texto">
                            {tx.aCotizar}
                          </p>
                        )}

                        {/* «Del catálogo» no distinguía nada cuando todo viene
                            del catálogo: solo lo que viene de otro lado. */}
                        {item.origen !== "catalogo" && <ChipOrigen origen={item.origen} tx={tx} />}

                        {/* El descuento por volumen se muestra en el renglón que
                            lo generó: enterarse recién en el total no explica
                            por qué conviene llevar más. */}
                        {item.descuento > 0 && item.precioSinDescuento && (
                          <p className="mt-0.5 text-sm">
                            <span className="rounded-full bg-brand-green/10 px-2 py-0.5 font-medium text-brand-green">
                              {rellenar(tx.porCantidad, { porcentaje: item.descuento })}
                            </span>{" "}
                            <span className="text-muted-foreground line-through">
                              {formatearPrecio(String(enVista(item.precioSinDescuento, item.alicuotaIva)))}
                            </span>
                          </p>
                        )}
                      </div>

                      <button
                        onClick={() => quitar(item.id)}
                        disabled={guardando}
                        className="flex h-[38px] w-[38px] shrink-0 items-center justify-center self-start justify-self-end rounded-[9px] border border-linea-suave text-texto-3 transition-colors hover:text-rojo-oferta disabled:opacity-50 sm:order-last sm:self-center"
                        aria-label={`Sacar ${item.descripcion} del carrito`}
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>

                      <div className="col-span-2 flex items-center justify-between gap-3.5 sm:contents">
                      <div className="flex h-11 items-center overflow-hidden rounded-[9px] border border-linea bg-card">
                        {/* Sin `disabled` mientras guarda: el botón perdía el
                            foco y con el teclado había que volver a buscarlo
                            después de cada toque (clientes del sitio, 2/1). */}
                        <button
                          onClick={() => !guardando && cambiar(item.id, item.cantidad - 1)}
                          aria-disabled={guardando || undefined}
                          className="flex h-full w-10 items-center justify-center transition-colors hover:bg-chip aria-disabled:opacity-50"
                          aria-label={`Quitar uno de ${item.descripcion}`}
                        >
                          <Minus className="h-4 w-4" />
                        </button>
                        {/* La cantidad se tipea: con ±1 no se llega a 3,7
                            metros, ni a 40 placas sin 39 toques. Lo que se
                            vende entero redondea. */}
                        {(() => {
                          const decimales = admiteDecimales(unidad) && unidad !== "placa";
                          return (
                          <input
                            key={item.cantidad}
                            defaultValue={formatearCantidad(item.cantidad)}
                            inputMode={decimales ? "decimal" : "numeric"}
                            aria-label={`Cantidad de ${item.descripcion}, en ${formatearUnidad(unidad)}`}
                            disabled={guardando}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") e.currentTarget.blur();
                            }}
                            onFocus={(e) => e.currentTarget.select()}
                            onBlur={(e) => {
                              const leida = leerCantidad(e.currentTarget.value);
                              const n = decimales ? Math.round(leida * 100) / 100 : Math.round(leida);
                              if (Number.isFinite(n) && n > 0 && n !== item.cantidad) {
                                cambiar(item.id, n);
                              } else {
                                e.currentTarget.value = formatearCantidad(item.cantidad);
                              }
                            }}
                            className="tabular h-full w-14 bg-transparent text-center text-[16px] font-semibold outline-none"
                          />
                          );
                        })()}
                        <button
                          onClick={() => !guardando && cambiar(item.id, item.cantidad + 1)}
                          aria-disabled={guardando || undefined}
                          className="flex h-full w-10 items-center justify-center transition-colors hover:bg-chip aria-disabled:opacity-50"
                          aria-label={`Agregar uno de ${item.descripcion}`}
                        >
                          <Plus className="h-4 w-4" />
                        </button>
                      </div>

                      <p className="tabular w-[110px] text-right text-base font-semibold">
                        {item.subtotal > 0
                          ? formatearPrecio(String(enVista(item.subtotal, item.alicuotaIva)))
                          : tx.aConsultar}
                        {sinIva && item.subtotal > 0 && (
                          <span className="block text-[12.5px] font-normal text-texto-3">{tx.masIva}</span>
                        )}
                      </p>
                      </div>
                    </li>
                    );
                  })}
                </ul>
              </CardContent>
            </Card>
            )}

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2.5">
              <Link
                href="/catalogo"
                className="flex h-11 items-center rounded-[9px] border border-linea bg-card px-4 text-[14.5px] font-semibold transition-colors hover:bg-sitio-alt"
              >
                {tx.seguir}
              </Link>
              <Button
                variant="ghost"
                onClick={vaciar}
                disabled={guardando}
                className="h-11 rounded-[9px] px-4 text-[14.5px] text-texto-2 hover:text-destructive"
              >
                {tx.vaciar}
              </Button>
            </div>
          </div>

          {/* Resumen */}
          <aside className="flex flex-col gap-3 lg:sticky lg:top-[92px] lg:self-start">
            <Card className="superficie rounded-[16px] border-0">
              <CardContent className="p-6">
                <h2 className="text-[17px] font-bold tracking-[-0.01em]">
                  {tx.resumen}
                </h2>
                {sinIva && <p className="mt-0.5 text-[13.5px] text-texto-2">{tx.preciosSinIva}</p>}

                <dl className="mt-3.5 flex flex-col gap-2.5 text-[15px]">
                  {items.length > 0 && (
                    <div className="flex justify-between gap-3">
                      <dt className="text-texto-2">
                        {items.length === 1
                          ? tx.unProducto
                          : rellenar(tx.productos, { n: items.length })}
                      </dt>
                      <dd className="tabular font-semibold">
                        {formatearPrecio(String(subtotalEnVista))}
                      </dd>
                    </div>
                  )}
                  {cortes.length > 0 && (
                    <div className="flex justify-between gap-3">
                      <dt className="text-texto-2">
                        {cortes.length === 1
                          ? tx.unCorte
                          : rellenar(tx.cortes, { n: cortes.length })}
                      </dt>
                      <dd className="tabular font-semibold">
                        {formatearPrecio(String(cortesEnVista))}
                      </dd>
                    </div>
                  )}
                  {sinIva && (
                    <div className="flex justify-between gap-3">
                      <dt className="text-texto-2">{tx.iva}</dt>
                      <dd className="tabular font-semibold">{formatearPrecio(String(ivaDelCarrito))}</dd>
                    </div>
                  )}
                  <div className="flex justify-between gap-3">
                    <dt className="text-texto-2">{tx.envio}</dt>
                    <dd className="text-sm text-texto-3">
                      {tx.envioDetalle}
                    </dd>
                  </div>
                </dl>

                {/* El WhatsApp flotante se corre mientras tapa el total. */}
                <div className="mt-3 flex items-baseline justify-between gap-3 border-t border-linea-suave pt-3" data-no-tapar>
                  <span className="text-[17px] font-semibold">
                    {sinIva ? tx.totalConIva : tx.total}
                  </span>
                  <span className="tabular text-[22px] font-bold tracking-[-0.02em]">
                    {formatearPrecio(String(totalGeneral))}
                  </span>
                </div>

                {/* Ley 27.743: el neto también acá, que es donde se mira el
                    número que se va a pagar. */}
                {!sinIva && <PrecioSecundario precioFinal={totalGeneral} className="mt-2" />}

                <div className="mt-4 space-y-2.5">
                  <Button
                    data-no-tapar
                    render={<Link href="/carrito/confirmar" />}
                    className="h-[52px] w-full rounded-[10px] bg-accion text-base font-semibold text-white hover:bg-accion-hover"
                  >
                    {tx.continuar}
                    <ArrowRight className="h-4 w-4" />
                  </Button>

                  {/* Dos caminos y los dos hacen falta: por escrito queda
                      registrado con número y cae en el panel; por WhatsApp es
                      lo que la gente hace igual, y forzarla al formulario
                      pierde el pedido. */}
                  {textosPedir.mostrar !== "no" && (
                  <PedirPresupuesto
                    textos={textosPedir}
                    sucursales={sucursales}
                    nombre={contacto.nombre}
                    email={contacto.email}
                    telefono={contacto.telefono}
                    esProfesional={esProfesional}
                  />
                  )}

                  <a
                    href={`https://wa.me/${whatsapp}?text=${mensajeWhatsapp}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="block"
                  >
                    <Button
                      variant="ghost"
                      className="h-11 w-full rounded-[10px] font-semibold"
                    >
                      {tx.whatsapp}
                    </Button>
                  </a>
                </div>

                <p className="mt-3.5 text-xs leading-relaxed text-texto-3">
                  {tx.letraChica}
                </p>
              </CardContent>
            </Card>

            {/* El aviso solo tiene sentido para quien todavía no tiene la
                cuenta: a un profesional aprobado la lista ya se le aplicó, y se
                lo dice el cartel de arriba de la lista. */}
            {/* No hay escala de descuento por cantidad: la cuenta habilitada
                da la lista de precios (M2S2-141). */}
            {/* Tampoco a quien ya compra con una lista propia sin ser
                profesional aprobado: arriba dice «Estás viendo la Lista
                profesional» y acá se le ofrecía tenerla. */}
            {!esProfesional && !listaDiferenciada && tx.profesionalMostrar !== "no" && (
              <section className="rounded-xl border border-[#f5d9b8] bg-naranja-claro px-[18px] py-4 dark:border-brand-orange/25">
                <p className="text-[14.5px] font-semibold text-acento-sobre-claro">
                  {tx.profesionalTitulo}
                </p>
                <p className="mt-1.5 text-[13.5px] leading-normal text-acento-sobre-claro">
                  {tx.profesionalTexto}
                </p>
              </section>
            )}
          </aside>
        </div>
      </div>

      {/* En el teléfono, el total y el paso siguiente quedan fijos abajo,
          como en la compra: el resumen está al final de la lista y el
          WhatsApp flotante tapaba el total (el rediseño del checkout,
          26/12/2026). El flotante sube encima de la barra. */}
      <div className="fixed inset-x-0 bottom-0 z-40 lg:hidden" data-sin-flotantes>
        <div className="superficie flex items-center gap-3 rounded-t-[18px] px-4 pb-[calc(0.875rem+env(safe-area-inset-bottom))] pt-3 shadow-[0_-12px_30px_-18px_rgb(60_50_40_/_0.45)]">
          <div className="min-w-0 flex-1">
            <p className="text-[13.5px] text-texto-2">{sinIva ? tx.totalConIva : tx.total}</p>
            <p className="tabular text-[20px] font-bold leading-tight">{formatearPrecio(String(totalGeneral))}</p>
          </div>
          <Link
            href="/carrito/confirmar"
            className="boton-accion inline-flex h-[52px] shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-[12px] px-4 text-[15px] font-semibold"
          >
            {tx.continuar}
            <ArrowRight className="h-4 w-4" aria-hidden="true" />
          </Link>
        </div>
      </div>
    </div>
  );
}

/**
 * Etiqueta de dónde salió cada renglón.
 *
 * Un ítem de la calculadora es una estimación a partir de medidas y uno del
 * catálogo es un producto elegido: cuando hay que revisar el carrito,
 * saber cuál es cuál cambia qué se mira.
 */
function ChipOrigen({ origen, tx }: { origen: string; tx: TextosDelCarrito }) {
  const texto =
    origen === "calculadora"
      ? tx.deLaCalculadora
      : origen === "repetido"
        ? tx.deUnPedido
        : tx.aMedida;

  return (
    <span className="mt-1.5 inline-flex items-center rounded-md bg-naranja-claro px-2 py-0.5 text-[11.5px] font-medium text-acento-sobre-claro">
      {texto}
    </span>
  );
}

/**
 * Lo que hay en el carrito, contando los cortes: con solo un corte decía
 * «Todavía no agregaste nada» arriba del corte y del total (M3S1-074).
 */
function Encabezado({ productos, cortes, tx }: { productos: number; cortes: number; tx: TextosDelCarrito }) {
  const partes = [
    productos > 0 && (productos === 1 ? tx.unProducto : rellenar(tx.productos, { n: productos })),
    cortes > 0 && (cortes === 1 ? tx.unCorte : rellenar(tx.cortes, { n: cortes })),
  ].filter(Boolean);
  return (
    <div className="contenedor pt-10">
      <h1 className="text-[34px] font-bold tracking-[-0.03em]">
        {tx.titulo}
      </h1>
      <p className="mt-1.5 text-base text-texto-2">
        {partes.length === 0
          ? tx.nada
          : partes.join(" y ")}
      </p>
    </div>
  );
}
