import { degradar } from "@/lib/degradar";
import { AlertTriangle, ChevronDown, Download, Info, Lock, LockOpen } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { requireStaffRole } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { CifraGrande } from "@/components/admin/cifra-grande";
import {
  asientosDelPeriodo,
  asientosDesbalanceados,
  pendientesDelCierre,
  resumenDelMes,
} from "@/lib/dal/admin/cierre-mensual";
import { leerPeriodoMensual, mesADeclarar } from "@/lib/periodos";
import { fechaCorta, formatearMontoContable as formatearMonto, hoyEnArgentina, plural } from "@/lib/formato";
import { ExportarAsientos } from "./exportar-asientos";
import { BotonDeDescarga, Descarga } from "@/components/admin/descarga";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { AccionesDelMes } from "./acciones-del-mes";
import { cabeceraDeLosAvisos } from "./avisos";
import { LiquidarTarjetas } from "./liquidar-tarjetas";
import { nombreDelCircuito } from "@/lib/dal/circuito";
import { etiquetasDelCircuito, rotuloDelCircuito } from "@/lib/circuito";

import { boton } from "@/components/ui/boton";
import { nombreDelMesDe, soloElMes } from "@/lib/mes";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cierre del mes" };

/** Cuántos casos de cada aviso del cierre se listan; el resto se cuenta. */
const CASOS_A_LA_VISTA = 30;

/**
 * El cierre del mes.
 *
 * Junta en una pantalla lo que estaba repartido en cinco y agrega lo único que
 * el sistema no podía dar: los asientos para que el estudio los importe.
 *
 * **Lo que no hace, dicho de frente:** libro diario, mayor, balance y plan de
 * cuentas. Eso es contabilidad registrada y la lleva el estudio con su sistema;
 * lo que faltaba era que pudiera importar sin volver a tipear.
 */
export default async function CierrePage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string; archivo?: string }>;
}) {
  const usuario = await requireStaffRole("admin", "contador");
  // El contador ve lo del estudio: Go ya le saca lo del circuito B, y la
  // pantalla no le muestra lo que mezcla los dos (repasada contable, 25/11).
  const esContador = usuario.staffRole === "contador";
  const entra = (ruta: string) => puedeEntrar(ruta.split("?")[0], usuario.staffRole);

  const { periodo: crudo, archivo } = await searchParams;
  // El contador entra acá y viene a cerrar el mes que pasó: con el mes en
  // curso, su inicio era todo en cero (panel sin objeciones, 17/12/2026).
  const periodo = leerPeriodoMensual(crudo ?? (esContador ? mesADeclarar() : undefined), new Date());

  /*
   * La dueña entra por «Ganancia del mes» y ve el mes en curso, que no se
   * cierra: «Cerrar noviembre» no estaba en ningún lado hasta elegir
   * noviembre en el selector (la tarde de la dueña). Si el mes anterior
   * sigue abierto, se ofrece ir a cerrarlo.
   */
  const aCerrar = !esContador && !crudo ? mesADeclarar() : null;
  const [resumen, pendientes, asientos, asientosB, circuito, anterior] = await Promise.all([
    resumenDelMes(periodo.clave),
    pendientesDelCierre(periodo.clave),
    asientosDelPeriodo(periodo.clave),
    esContador ? Promise.resolve([]) : asientosDelPeriodo(periodo.clave, "negro"),
    // Que el circuito no se pueda leer no tira la pantalla del contador.
    degradar("el nombre del circuito", nombreDelCircuito, "b" as const),
    aCerrar ? degradar("el cierre del mes anterior", () => resumenDelMes(aCerrar), null) : Promise.resolve(null),
  ]);
  const anteriorAbierto = aCerrar && anterior && !anterior.cerrado.cerrado ? aCerrar : null;
  // Lo que es de otros meses va aparte, a la vista y arriba (la jornada del
  // contador, 29/12/2026): un mes cerrado que esta versión calcula distinto,
  // y los meses de antes que siguen abiertos (sin cerrarlos en orden, lo
  // cerrado no queda protegido). Plegados entre los «antes de cerrar» de
  // este mes, no se veían.
  const deOtrosMeses = (clave: string) => clave === "meses-abiertos" || clave.startsWith("mes-cerrado-distinto");
  const aparte = pendientes.filter((p) => deOtrosMeses(p.clave));
  const avisos = pendientes.filter((p) => !deOtrosMeses(p.clave));
  // «Resolver» lleva a otra pantalla, o a otro mes de esta (el mes de antes
  // que sigue abierto); a este mismo, no resuelve nada.
  const esEstaPantalla = (donde: string) => {
    const [ruta, query] = donde.split("?");
    return ruta === "/admin/cierre" && (new URLSearchParams(query).get("periodo") ?? periodo.clave) === periodo.clave;
  };
  // Un mes terminado y abierto: el botón naranja es «Cerrar <mes>».
  const cerrable = !resumen.cerrado.cerrado && periodo.clave < hoyEnArgentina().slice(0, 7);

  const etiqueta = nombreDelMesDe(periodo.anio, periodo.mes);

  const resultado = resumen.resultado;
  const etiquetaAnterior = soloElMes(periodo.anio, periodo.mes - 1);

  // Debería ser siempre cero: un asiento que no cierra hace que el estudio
  // rechace el archivo entero.
  const rotos = asientosDesbalanceados(asientos);
  // Las notas se ven y no cuentan como aviso (la diferencia de un mes
  // cerrado ya absorbida, el paquete armado de nuevo), y lo de otros meses
  // de arriba tampoco: «Cerrar con N avisos» cuenta lo de este mes.
  const cuentan = avisos.filter((p) => !p.nota).length;
  const cabecera = cabeceraDeLosAvisos({ total: avisos.length, cuentan, cerrado: resumen.cerrado.cerrado });

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-[26px] font-bold tracking-tight">
            Cierre del mes
          </h1>
          <p className="mt-1 text-base text-muted-foreground">
            {etiqueta} · {asientos.length} asientos
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <SelectorDeMes actual={periodo.clave} etiqueta="Mes del cierre" desde={resumen.primerMes || undefined} />

          {/* «El contador me pide todo el mes» (casos de la dueña, 20): un
              .zip con las planillas de Excel, en un toque. */}
          {/* El paquete y cerrar/reabrir, juntos: el naranja es de la
              acción en curso (tonoDelPaquete). */}
          <AccionesDelMes
            periodo={periodo.clave}
            otraAccionPrincipal={Boolean(anteriorAbierto) || cerrable}
            cerrar={{
              nombre: soloElMes(periodo.anio, periodo.mes),
              cerrado: resumen.cerrado.cerrado,
              cuando: resumen.cerrado.at
                ? `${fechaCorta.format(new Date(resumen.cerrado.at))}${resumen.cerrado.por ? ` · ${resumen.cerrado.por}` : ""}`
                : null,
              terminado: periodo.clave < hoyEnArgentina().slice(0, 7),
              pendientes: cuentan,
              puedeReabrir: !esContador,
            }}
          />
          {/* El naranja va al final, como «Cerrar <mes>» de un mes terminado:
              en el mes en curso iba antes del paquete y en el anterior
              después (recorrido del 29/12/2026). */}
          {anteriorAbierto && (
            <Link href={`/admin/cierre?periodo=${anteriorAbierto}`} className={boton({ tamano: "grande" })}>
              <Lock className="h-4 w-4" aria-hidden="true" />
              Cerrar {nombreDelMes(anteriorAbierto)}
            </Link>
          )}
        </div>
      </header>

      {/* Lo devuelve acá la descarga que falló (archivo-fallido.ts). */}
      {archivo === "fallo" && (
        <p
          role="alert"
          className="estado-problema rounded-xl bg-[var(--estado-fondo)] px-5 py-3.5 text-base font-medium text-[var(--estado-tinta)]"
        >
          No se pudo armar el archivo de {etiqueta}. Probá de nuevo en un rato; si sigue, avisale a quien lleva el sistema.
        </p>
      )}

      {aparte.map((p) => (
        // Una nota (la diferencia ya asentada en un mes cerrado) se ve, sin
        // color de alerta: no hay nada que hacer.
        <section
          key={p.clave}
          className={p.nota ? "tarjeta p-5" : "tarjeta-atencion p-5"}
          aria-labelledby={`aviso-${p.clave}`}
        >
          <h2 id={`aviso-${p.clave}`} className="flex items-start gap-2 text-base font-semibold">
            {p.nota ? (
              <Info className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />
            ) : p.clave === "meses-abiertos" ? (
              <LockOpen className="estado-espera mt-0.5 h-5 w-5 shrink-0 text-[var(--estado-tinta)]" aria-hidden />
            ) : (
              <AlertTriangle className="estado-problema mt-0.5 h-5 w-5 shrink-0 text-[var(--estado-tinta)]" aria-hidden />
            )}
            {/* Al contador, «revisalo con el contador» le hablaba de él; y
                ya asentada, no hay nada que revisar. */}
            {esContador || p.nota ? p.titulo.replace(/: revisalos? con el contador$/, "") : p.titulo}
          </h2>
          {p.detalle && <p className="mt-1 text-sm text-muted-foreground sm:pl-7">{p.detalle}</p>}
          {/* Cada mes abierto es una acción: ir a cerrarlo. */}
          {p.clave === "meses-abiertos" && p.casos && (
            <div className="mt-3 flex flex-wrap gap-2 sm:pl-7">
              {p.casos.map((c) => (
                <Link key={c.donde} href={c.donde} className={boton({ tono: "secundario" })}>
                  <Lock className="h-4 w-4" aria-hidden />
                  {c.nombre}
                </Link>
              ))}
            </div>
          )}
          {p.clave !== "meses-abiertos" && p.casos && p.casos.length > 0 && (
            <ul className="mt-3 divide-y divide-linea sm:pl-7">
              {p.casos.map((c, i) => (
                <li key={`${c.nombre}-${i}`}>
                  <Link
                    href={c.donde}
                    className="flex min-h-11 items-center justify-between gap-3 rounded-lg px-2 text-sm hover:bg-hundida"
                  >
                    <span className="min-w-0">{c.nombre}</span>
                    {c.importe !== undefined && (
                      <span className="tabular shrink-0 font-semibold">
                        {c.importe > 0 ? "+" : ""}
                        {formatearMonto(c.importe)}
                      </span>
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}

      {rotos.length > 0 && (
        <section className="tarjeta overflow-hidden border-[var(--estado-borde)]">
          <header className="estado-problema border-b border-linea bg-[var(--estado-fondo)] px-5 py-3.5">
            <h2 className="text-base font-semibold">
              <AlertTriangle className="mr-2 inline h-4 w-4" />
              {rotos.length === 1
                ? "Un asiento no cierra"
                : `${rotos.length} asientos no cierran`}
            </h2>
            <p className="text-sm">
              Si se exporta así, el estudio rechaza el archivo entero.
            </p>
          </header>
          <ul className="divide-y divide-linea">
            {rotos.map((asiento, i) => {
              const debe = asiento.renglones.reduce((t, r) => t + r.debe, 0);
              const haber = asiento.renglones.reduce((t, r) => t + r.haber, 0);
              return (
                <li
                  key={`${asiento.concepto}-${i}`}
                  className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3.5"
                >
                  <p className="min-w-0 flex-1 text-base font-medium">
                    {asiento.concepto}
                  </p>
                  <p className="tabular text-sm text-muted-foreground">
                    {fechaCorta.format(asiento.fecha)}
                  </p>
                  <p className="tabular text-sm text-muted-foreground">
                    Debe {formatearMonto(debe)} · Haber {formatearMonto(haber)}
                  </p>
                  <p className="tabular estado-problema text-base font-semibold">
                    Diferencia {formatearMonto(debe - haber)}
                  </p>
                </li>
              );
            })}
          </ul>
        </section>
      )}

      {/*
        El resultado del mes junto a la posición de IVA: son las dos
        preguntas del dueño al cerrar —cuánto gané y cuánto tengo que pagar—.
        Ventas netas sin IVA y su costo salen de los pedidos (el mismo cálculo
        que Reportes y que el inicio), los gastos de lo anotado en Gastos;
        se compara con el mes anterior entero. Lo vendido sin costo cargado
        queda afuera, en su propio renglón, igual que en el margen de
        Reportes: los renglones suman el resultado.

        Debajo de lo vendido, la misma cifra partida según su factura (con
        factura, ticket interno y sin factura), de la misma base: suma exacto.
        «Facturado neto», más abajo, es lo fiscal del mes: va por la fecha de
        la factura y lleva el envío.
      */}
      <section className={`grid gap-3 ${esContador ? "" : "lg:grid-cols-2"}`}>
        {!esContador && (
        <article className="tarjeta p-5">
          <div className="flex flex-wrap items-baseline justify-between gap-3">
            <h2 className="text-lg font-semibold">Resultado del mes</h2>
            {resultado.variacion !== null && !resultado.actual.sinCostosCargados && (
              <span
                className={`tabular text-base font-semibold ${
                  resultado.variacion >= 0 ? "text-saldo-favor" : "text-saldo-debe"
                }`}
              >
                {resultado.variacion > 0 ? "+" : ""}
                {resultado.variacion.toLocaleString("es-AR")}% vs. {etiquetaAnterior}
              </span>
            )}
          </div>
          {/* Con más de la mitad de lo vendido sin costo, la cifra no es el
              resultado del mes: va el motivo en grande y la cifra abajo. */}
          {resultado.actual.sinCostosCargados ? (
            <p className="estado-problema mt-2 text-[24px] font-bold leading-none tracking-[-0.03em]">
              {resultado.actual.costo > 0 ? "Faltan costos" : "Sin costos cargados"}
            </p>
          ) : (
            <p className="mt-2">
              <CifraGrande
                className={`font-bold tracking-[-0.03em] ${resultado.actual.resultado < 0 ? "text-saldo-debe" : ""}`}
              >
                {formatearMonto(resultado.actual.resultado)}
              </CifraGrande>
            </p>
          )}
          <dl className="mt-4 space-y-1.5 text-base">
            {/* Lo vendido con costo, que es lo que entra al resultado: lo
                vendido sin costo cargado va al lado, en gris y con su enlace,
                y no como un renglón en rojo que se leía como una pérdida
                (mes simulado, M3S1-020). Abajo, la misma cifra según su
                factura, con la palabra de la regla para el circuito sin
                factura (M2S1-062). */}
            <Linea
              // «con costo»: lo que entra al resultado. Reportes da todo lo
              // vendido y las dos cifras no coincidían (manual, 28/11).
              titulo={resultado.actual.conDescuento ? "Vendido con costo, sin IVA ni descuentos" : "Vendido con costo, sin IVA"}
              valor={resultado.actual.ventasNetas - resultado.actual.ventasSinCosto}
            />
            {(resumen.vendido.total !== 0 || resultado.actual.ventasSinCosto > 0) && (
              <div className="pl-3 text-sm text-muted-foreground">
                <dt className="sr-only">Según su factura</dt>
                <dd className="flex flex-wrap gap-x-3 gap-y-0.5 [font-variant-numeric:tabular-nums]">
                  {resumen.vendido.facturado.cantidad > 0 && (
                    <span className="whitespace-nowrap">con CAE {formatearMonto(resumen.vendido.facturado.total)}</span>
                  )}
                  {resumen.vendido.sinCae.cantidad > 0 && (
                    <span className="estado-espera whitespace-nowrap font-medium">
                      sin CAE {formatearMonto(resumen.vendido.sinCae.total)}
                    </span>
                  )}
                  {resumen.vendido.interno.cantidad + resumen.vendido.sinFactura.cantidad > 0 && (
                    <span className="whitespace-nowrap">
                      {etiquetasDelCircuito(circuito).negro}{" "}
                      {formatearMonto(resumen.vendido.interno.total + resumen.vendido.sinFactura.total)}
                    </span>
                  )}
                  {resultado.actual.ventasSinCosto > 0 && (
                    <Link
                      href="/admin/reportes?corte=producto#ventas"
                      className="-my-3 inline-block whitespace-nowrap py-3 underline decoration-current/30 underline-offset-4 hover:decoration-current"
                    >
                      {plural(resultado.actual.lineasSinCosto, "renglón", "renglones")} sin costo{" "}
                      {formatearMonto(resultado.actual.ventasSinCosto)}
                    </Link>
                  )}
                </dd>
              </div>
            )}
            <Linea titulo="Costo de lo vendido" valor={-resultado.actual.costo} />
            {resultado.actual.envios > 0 && (
              <Linea titulo="Envíos cobrados sin IVA" valor={resultado.actual.envios} />
            )}
            <Linea titulo="Gastos" valor={-resultado.actual.gastos} />
            {resultado.actual.sinCostosCargados && (
              <Linea titulo="Resultado" valor={resultado.actual.resultado} />
            )}
            <Linea
              titulo={`Resultado de ${etiquetaAnterior}`}
              valor={resultado.anterior.resultado}
              apagado
            />
          </dl>
        </article>
        )}

        {/* Lo primero que se mira es cuánto hay que depositar: grande. Si no
            hay nada, el saldo a favor que pasa al mes que viene. Abajo, más
            chico, de dónde sale. */}
        <article className="tarjeta p-5">
          <h2 className="text-lg font-semibold">IVA</h2>
          {/* Sin los saldos de la última DDJJ el número no parte de lo
              presentado: no se muestra uno inventado. */}
          {resumen.iva.sinArranque && esContador ? (
            <p className="estado-espera mt-2 text-base font-medium">Falta la última DDJJ</p>
          ) : resumen.iva.sinArranque ? (
            <Link
              href="/admin/arca/configuracion"
              className="mt-1 inline-flex min-h-11 items-center text-base font-medium text-acento-texto underline underline-offset-4"
            >
              Falta la última DDJJ
            </Link>
          ) : (
            <>
              <p className="mt-2">
                <CifraGrande
                  className={`font-bold tracking-[-0.03em] ${
                    resumen.iva.aDepositar > 0
                      ? "text-saldo-debe"
                      : resumen.iva.saldoTecnico + resumen.iva.saldoLibre > 0.005
                        ? "text-saldo-favor"
                        : ""
                  }`}
                >
                  {formatearMonto(
                    resumen.iva.aDepositar > 0
                      ? resumen.iva.aDepositar
                      : resumen.iva.saldoTecnico + resumen.iva.saldoLibre,
                  )}
                </CifraGrande>
              </p>
              <p className="mt-2 text-base text-muted-foreground">
                {resumen.iva.aDepositar > 0
                  ? "A depositar"
                  : resumen.iva.saldoTecnico + resumen.iva.saldoLibre > 0.005
                    ? "Saldo a favor"
                    : "Sin IVA a depositar"}
              </p>
            </>
          )}
          <dl className="mt-4 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1.5 text-sm text-muted-foreground">
            {(
              [
                ["Débito", resumen.iva.debito],
                ["Crédito", -resumen.iva.credito],
                ["Saldo técnico anterior", -resumen.iva.saldoTecnicoAnterior],
                ["Percepciones", -resumen.iva.percepciones],
                ["Retenciones", -resumen.iva.retenciones],
                ["Libre disponibilidad anterior", -resumen.iva.saldoLibreAnterior],
              ] as const
            )
              .filter(([, v]) => Math.abs(v) > 0.005)
              .map(([k, v]) => (
                <div key={k} className="contents">
                  <dt>{k}</dt>
                  <dd className="tabular text-right">{formatearMonto(v)}</dd>
                </div>
              ))}
            {/* Lo que queda a favor dice a favor de quién en el rótulo y en
                el color: el importe va sin signo. Con el menos además del «a
                favor» era un doble negativo (mes simulado, M2S1-139). */}
            {resumen.iva.saldoTecnico > 0.005 && (
              <div className="contents font-medium text-saldo-favor">
                <dt>Saldo técnico a favor</dt>
                <dd className="tabular text-right">{formatearMonto(resumen.iva.saldoTecnico)}</dd>
              </div>
            )}
            {resumen.iva.saldoLibre > 0.005 && (
              <div className="contents font-medium text-saldo-favor">
                <dt>Libre disponibilidad a favor</dt>
                <dd className="tabular text-right">{formatearMonto(resumen.iva.saldoLibre)}</dd>
              </div>
            )}
            {/* El IVA de lo emitido que espera el CAE: no es débito hasta que
                ARCA lo autorice, pero va a estar. Sin esto la tarjeta decía
                «a favor» con 22 facturas esperando (M4-117). */}
            {Math.abs(resumen.ventasSinCae.iva) > 0.005 && (
              <div className="estado-espera contents font-medium">
                <dt>Débito sin CAE</dt>
                <dd className="tabular text-right">{formatearMonto(resumen.ventasSinCae.iva)}</dd>
              </div>
            )}
          </dl>
        </article>
      </section>

      {/* Lo que conviene mirar antes de cerrar, después de las dos cifras
          del mes y plegado en un renglón por aviso: cada uno abre su
          detalle y sus casos uno por uno, con el importe y el enlace a
          cada uno (mes simulado, M2S4-013 y M2S3-045). */}
      {avisos.length > 0 && (
        // Todas notas: el estilo de nota, sin el color de advertencia
        // (como las notas de arriba). Con algún aviso, la franja de espera.
        <details
          className={`tarjeta group/pendientes overflow-hidden ${cabecera.soloNotas ? "" : "border-[var(--estado-borde)]"}`}
        >
          <summary
            className={`${cabecera.soloNotas ? "" : "estado-espera bg-[var(--estado-fondo)]"} flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 px-5 py-3 [&::-webkit-details-marker]:hidden`}
          >
            <h2 className="flex items-center gap-2 text-base font-semibold">
              {cabecera.soloNotas && <Info className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden />}
              {cabecera.titulo}
            </h2>
            <ChevronDown className="h-5 w-5 shrink-0 transition-transform group-open/pendientes:rotate-180" aria-hidden />
          </summary>
          <ul className="divide-y divide-linea border-t border-linea">
            {avisos.map((p) => (
              <li key={p.clave} className="flex items-start gap-3 px-5 py-3">
                <details className="group/aviso min-w-0 flex-1">
                  <summary className="flex min-h-10 cursor-pointer list-none items-center gap-2 [&::-webkit-details-marker]:hidden">
                    <span className="tabular inline-flex min-w-7 justify-center rounded-md bg-hundida px-1.5 text-sm font-semibold">
                      {p.cantidad}
                    </span>
                    <span className="min-w-0 text-base font-semibold">{p.titulo}</span>
                    <ChevronDown
                      className="h-4 w-4 shrink-0 text-muted-foreground transition-transform group-open/aviso:rotate-180"
                      aria-hidden
                    />
                  </summary>
                  {p.detalle && <p className="mt-1 text-sm text-muted-foreground">{p.detalle}</p>}
                  {p.casos && p.casos.length > 0 && (
                    <ul className="mt-2 space-y-0.5">
                      {/* Los primeros CASOS_A_LA_VISTA: con un año, «ventas
                          sin facturar» eran 1.400 renglones plegados y la
                          pantalla tardaba 6 s en armarse. El resto lo
                          muestra «Resolver». */}
                      {p.casos.slice(0, CASOS_A_LA_VISTA).map((c, i) => (
                        <li key={`${c.donde}-${i}`}>
                          {/* A donde no entra (el contador), el caso sin enlace. */}
                          {entra(c.donde) ? (
                            <Link
                              href={c.donde}
                              className="flex min-h-11 items-center justify-between gap-3 rounded-lg px-2 text-sm hover:bg-hundida sm:min-h-9"
                            >
                              <span className="min-w-0 truncate">{c.nombre}</span>
                              {c.importe !== undefined && (
                                <span className="tabular shrink-0 font-medium">{formatearMonto(c.importe)}</span>
                              )}
                            </Link>
                          ) : (
                            <p className="flex min-h-9 items-center justify-between gap-3 px-2 text-sm">
                              <span className="min-w-0 truncate">{c.nombre}</span>
                              {c.importe !== undefined && (
                                <span className="tabular shrink-0 font-medium">{formatearMonto(c.importe)}</span>
                              )}
                            </p>
                          )}
                        </li>
                      ))}
                      {p.casos.length > CASOS_A_LA_VISTA && (
                        <li className="px-2 py-1.5 text-sm text-muted-foreground">
                          Y {(p.casos.length - CASOS_A_LA_VISTA).toLocaleString("es-AR")} más.
                        </li>
                      )}
                    </ul>
                  )}
                </details>
                {/* Un «Resolver» que vuelve a esta misma pantalla no
                    resuelve nada: sin otro lugar, el aviso queda solo. */}
                {!esEstaPantalla(p.donde) && entra(p.donde) && (
                  <Link
                    href={p.donde}
                    className={boton({ tono: "secundario" })}
                  >
                    Resolver
                  </Link>
                )}
                {/* El contador mira y no cambia: sin «Resolver», el aviso no
                    decía quién lo arregla (la jornada del contador, 27/12). */}
                {esContador && !esEstaPantalla(p.donde) && !entra(p.donde) && (
                  <span className="mt-3 shrink-0 text-sm text-muted-foreground">Lo arregla administración</span>
                )}
              </li>
            ))}
          </ul>
        </details>
      )}

      <section className={`grid gap-3 sm:grid-cols-2 ${esContador ? "lg:grid-cols-3" : "lg:grid-cols-4"}`}>
        {/* Lo facturado, no lo vendido: con el mismo nombre que el
            «Vendido sin IVA» de arriba, «Ventas netas $0» parecía un error.
            Lo vendido sin factura va arriba, partiendo lo vendido: acá se
            sumaba con una cifra de otra base y no cerraba. */}
        <Tarjeta
          titulo="Facturado neto"
          valor={resumen.ventas.neto}
          detalle={`${plural(resumen.ventas.cantidad, "comprobante")}${
            resumen.ventasSinCae.cantidad > 0 ? ` · ${resumen.ventasSinCae.cantidad} sin CAE` : ""
          }`}
          href={`/admin/arca/libro-iva?periodo=${periodo.clave}`}
        />
        <Tarjeta
          titulo="Compras netas"
          valor={resumen.compras.neto}
          detalle={plural(resumen.compras.cantidad, "comprobante")}
          href={`/admin/arca/libro-iva-compras?periodo=${periodo.clave}`}
        />
        <Tarjeta
          titulo="Gastos"
          valor={resumen.gastos.total}
          detalle={plural(resumen.gastos.cantidad, "anotado")}
          href={esContador ? undefined : `/admin/compras/gastos?periodo=${periodo.clave}`}
        />
        {!esContador && <LiquidarTarjetas saldo={resumen.tarjetasSinLiquidar} hoy={hoyEnArgentina()} />}
      </section>

      <section className="tarjeta overflow-hidden">
        <header className="border-b border-linea px-5 py-3.5">
          <h2 className="text-base font-semibold">Impuestos del período</h2>
        </header>
        <dl className="divide-y divide-linea">
          <Renglon
            titulo="IVA débito fiscal"
            detalle={plural(resumen.ventas.cantidad, "comprobante")}
            valor={resumen.ventas.iva}
          />
          <Renglon
            titulo="IVA crédito fiscal computable"
            detalle={plural(resumen.compras.cantidad, "comprobante")}
            valor={-resumen.compras.iva}
          />
          <Renglon
            titulo="Retenciones practicadas"
            detalle={plural(resumen.retencionesPracticadas.cantidad, "certificado entregado", "certificados entregados")}
            valor={resumen.retencionesPracticadas.total}
            // El CSV del mes elegido, para el estudio (M4-120).
            descarga={esContador ? undefined : `/admin/compras/pagos/exportar?periodo=${periodo.clave}`}
          />
          <Renglon
            titulo="Retenciones sufridas"
            detalle={plural(resumen.retencionesSufridas.cantidad, "certificado recibido", "certificados recibidos")}
            valor={-resumen.retencionesSufridas.total || 0}
          />
          <Renglon
            titulo="Percepciones de IIBB sufridas"
            detalle={plural(resumen.percepcionesIibb.cantidad, "factura de compra", "facturas de compra")}
            valor={-resumen.percepcionesIibb.total || 0}
          />
        </dl>
      </section>

      {/* La exportación trae los asientos de ventas, cobros (los recibos, sus
          anulaciones y las ventas facturadas que se cobraron en el mostrador
          o en línea), compras, pagos a proveedores y gastos, con código y
          nombre de cuenta para que el estudio los remapee al plan que usa. El
          libro diario, el mayor y el balance los lleva el estudio.

          Solo el circuito blanco: lo marcado «en negro» y la parte de los
          recibos que paga ventas sin factura van en otro archivo, abajo de
          todo y lejos del botón del estudio, con la B en el nombre. Que un
          día se mande el equivocado tiene que costar. */}
      {/* Cada planilla suelta, abajo: el .zip de arriba ya las lleva, y en
          el teléfono eran tres renglones de botones antes del primer número
          (la jornada del contador, 29/12/2026). Deudores y cuentas a pagar
          son de hoy; los del .zip, del último día del mes. */}
      <section className="tarjeta-hundida flex flex-wrap items-center justify-between gap-3 rounded-xl px-5 py-4">
        <h2 className="text-base font-semibold">Cada planilla por separado</h2>
        <div className="flex flex-wrap gap-2">
          <ExportarAsientos periodo={periodo.clave} rotos={rotos.length} secundario />
          {/* El mes va para la vuelta con aviso si falla: el archivo es de hoy. */}
          <Descarga href={`/admin/cierre/deudores?periodo=${periodo.clave}`} texto="Deudores de hoy" />
          <Descarga href={`/admin/cierre/cuentas-a-pagar?periodo=${periodo.clave}`} texto="Cuentas a pagar de hoy" />
        </div>
      </section>

      {asientosB.length > 0 && (
        <section className="tarjeta-hundida flex flex-wrap items-center justify-between gap-3 rounded-xl px-5 py-4">
          <div>
            <h2 className="text-base font-semibold">{rotuloDelCircuito(circuito)}</h2>
            <p className="text-sm text-muted-foreground">
              {asientosB.length === 1 ? "1 asiento" : `${asientosB.length} asientos`}
              {resumen.gastosB.cantidad > 0 && (
                <>
                  {" · "}
                  <Link
                    href={`/admin/compras/gastos?periodo=${periodo.clave}`}
                    className="underline decoration-current/30 underline-offset-4 hover:decoration-current"
                  >
                    Gastos <span className="tabular">{formatearMonto(resumen.gastosB.total)}</span>
                  </Link>
                </>
              )}
            </p>
          </div>
          <BotonDeDescarga
            href={`/admin/cierre/exportar?periodo=${periodo.clave}&circuito=negro`}
            className={boton({ tono: "secundario", tamano: "grande" })}
            texto={circuito === "sin_factura" ? "Asientos sin factura" : `Asientos ${etiquetasDelCircuito(circuito).negro}`}
          />
        </section>
      )}
    </div>
  );
}

/**
 * Una cifra del cierre.
 *
 * Con `href` lleva a la lista de la que sale. Mirando el cierre la pregunta
 * que siempre viene después de un número es "¿de dónde salió?", y hasta acá
 * había que ir a buscar el libro a mano por el menú.
 */
function Tarjeta({
  titulo,
  valor,
  detalle,
  destacado,
  href,
}: {
  titulo: string;
  valor: number;
  detalle: string;
  destacado?: boolean;
  href?: string;
}) {
  const cuerpo = (
    <>
      <p className="text-sm text-muted-foreground">{titulo}</p>
      {/* Con un año de datos, «$ 3.981.616.620,00» en 24 px se salía de la
          cuarta tarjeta y daba scroll lateral a 1280 (la tarde de la dueña). */}
      <p className="mt-0.5">
        <CifraGrande
          tope={24}
          className={`font-bold ${destacado ? (valor >= 0 ? "text-saldo-debe" : "text-saldo-favor") : ""}`}
        >
          {formatearMonto(valor)}
        </CifraGrande>
      </p>
      <p className="text-sm text-muted-foreground">{detalle}</p>
    </>
  );

  if (!href) return <article className="tarjeta p-4">{cuerpo}</article>;

  return (
    <Link
      href={href}
      className="tarjeta block p-4 transition-colors hover:border-brand-orange/40 hover:bg-hundida"
    >
      {cuerpo}
    </Link>
  );
}

function Renglon({
  titulo,
  detalle,
  valor,
  descarga,
}: {
  titulo: string;
  detalle: string;
  valor: number;
  /** Un archivo que baja lo del renglón: el título es el enlace. */
  descarga?: string;
}) {
  return (
    <div className="flex flex-wrap items-baseline gap-3 px-5 py-3">
      {/* Un solo nivel adentro del <dl>: el detalle va dentro del <dt>. */}
      <dt className="min-w-0 flex-1">
        {descarga ? (
          <BotonDeDescarga
            href={descarga}
            className="-my-2.5 inline-flex min-h-11 items-center gap-1.5 text-base underline decoration-current/30 underline-offset-4 hover:decoration-current"
            texto={titulo}
            icono={<Download className="h-4 w-4 text-muted-foreground" aria-hidden />}
            iconoAlFinal
          />
        ) : (
          <span className="block text-base">{titulo}</span>
        )}
        <span className="block text-sm text-muted-foreground">{detalle}</span>
      </dt>
      <dd className="tabular shrink-0 text-base font-semibold">
        {formatearMonto(valor)}
      </dd>
    </div>
  );
}

function Linea({
  titulo,
  valor,
  apagado = false,
  problema = false,
  href,
}: {
  titulo: string;
  valor: number;
  apagado?: boolean;
  problema?: boolean;
  href?: string;
}) {
  return (
    <div
      className={`flex justify-between gap-3 ${apagado ? "text-muted-foreground" : ""} ${problema ? "estado-problema font-medium" : ""}`}
    >
      <dt>
        {href ? (
          <Link href={href} className="underline decoration-current/30 underline-offset-4 hover:decoration-current">
            {titulo}
          </Link>
        ) : (
          titulo
        )}
      </dt>
      <dd className="tabular font-medium">{formatearMonto(valor)}</dd>
    </div>
  );
}

/** «noviembre» de «2026-11». */
function nombreDelMes(clave: string): string {
  const [anio, mes] = clave.split("-").map(Number);
  return soloElMes(anio, mes);
}
