import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import { BookOpen, CircleAlert, Settings } from "lucide-react";
import { CifraGrande } from "@/components/admin/cifra-grande";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { formatearMontoContable, hoyEnArgentina, plural } from "@/lib/formato";

/**
 * Los impuestos van con centavos, como el libro IVA y ARCA: con la moneda del
 * panel decía $ 97.433 donde el libro dice 97.433,06 (panel sin objeciones,
 * 17/12/2026).
 */
import { leerPeriodoMensual, mesADeclarar } from "@/lib/periodos";
import {
  configuracionFiscalActual,
  estadoArca,
  libroIvaVentas,
  resumenFacturacion,
} from "@/lib/dal/admin/facturacion";
import { libroIvaCompras } from "@/lib/dal/admin/compras-fiscal";
import { requireStaff } from "@/lib/dal/session";
import { puedeModificar } from "@/lib/roles";
import { creditoPorRetenciones } from "@/lib/dal/admin/retenciones-sufridas";
import { resumenDelMes } from "@/lib/dal/admin/cierre-mensual";
import { daCreditoFiscal } from "@/lib/fiscal/comprobantes-compra";

import { nombreDelMesDe } from "@/lib/mes";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "ARCA e impuestos" };

const REGIMENES: Record<string, string> = {
  local: "Local",
  convenio_multilateral: "Convenio Multilateral",
  exento: "Exento",
  no_inscripto: "No inscripto",
};

const IMPUESTOS: Record<string, string> = {
  ganancias: "Ganancias",
  iva: "IVA",
  suss: "SUSS",
  iibb: "Ingresos Brutos",
};

/**
 * Los impuestos del mes.
 *
 * Antes la pantalla mostraba siempre el mes en curso, sin forma de cambiarlo,
 * y el IVA se declara del mes anterior: el número que se buscaba no estaba.
 * Además arrancaba con la configuración (emisor, puntos de venta, la conexión)
 * que se toca una vez por año; eso pasó a /admin/arca/configuracion, detrás
 * de un botón. Acá queda lo de todos los meses: la posición de IVA, lo
 * percibido de Ingresos Brutos, las retenciones sufridas y los libros, todo
 * del mes elegido con el mismo selector que los libros y el cierre.
 *
 * La posición es débito menos crédito computable: solo dan crédito los
 * comprobantes que discriminan IVA (la B y la C lo llevan adentro y sumarlas
 * infla la posición contra un papel que no la respalda). Lo que queda por
 * depositar es el número del Cierre (PosicionDeIvaDelMes en Go), con las
 * percepciones y retenciones de IVA; las retenciones de cada impuesto se
 * listan aparte.
 */
export default async function ArcaPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string }>;
}) {
  // El mes por omisión depende del reloj: con Cache Components, leerlo sin
  // haber leído antes algo del pedido es un error de compilación.
  await connection();
  // El contador mira los impuestos del mes y no configura ARCA (17/12/2026).
  const editable = puedeModificar("/admin/arca", (await requireStaff()).staffRole);
  const { periodo: crudo } = await searchParams;
  const periodo = leerPeriodoMensual(crudo ?? mesADeclarar(), new Date());

  const [emisor, estado, resumen, libro, compras, retenciones, delMes] =
    await Promise.all([
      configuracionFiscalActual(),
      estadoArca(),
      resumenFacturacion(),
      libroIvaVentas(periodo.clave),
      libroIvaCompras(periodo.desde, periodo.hasta),
      creditoPorRetenciones(periodo.desde, periodo.hasta),
      resumenDelMes(periodo.clave),
    ]);

  const etiqueta = nombreDelMesDe(periodo.anio, periodo.mes);
  const debito = libro.totales.iva21 + libro.totales.iva105 + libro.totales.iva27;
  const credito = compras.filas
    .filter((f) => daCreditoFiscal(f.tipo))
    .reduce((s, f) => s + f.iva21 + f.iva105 + f.iva27, 0);
  // Lo que queda del mes sale de la misma cuenta que el Cierre (con las
  // percepciones y retenciones de IVA y los saldos de la DDJJ anterior): acá
  // decía «IVA a pagar» débito menos crédito, y el mismo mes daba otro número
  // que el Cierre (recorrido del contador, 2/1/2027).
  const iva = delMes.iva;
  const aFavor = iva.saldoTecnico + iva.saldoLibre;
  const conMes = (ruta: string) => `${ruta}?periodo=${periodo.clave}`;
  // Qué mes es el que se ve: abre en el que se declara (el anterior), y el
  // crédito en $ 0 de un mes vacío se leía como el de noviembre (M2S1-122).
  const hoy = hoyEnArgentina().slice(0, 7);
  const queMes = periodo.clave === mesADeclarar() ? " · a declarar" : periodo.clave === hoy ? " · en curso" : "";

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="ARCA e impuestos" resumen={etiqueta + queMes}>
        <SelectorDeMes actual={periodo.clave} />
        {editable && (
          <Link
            href="/admin/arca/configuracion"
            className="tarjeta inline-flex h-11 items-center gap-2 px-3.5 text-base font-medium transition-colors hover:text-acento-texto"
          >
            <Settings className="h-5 w-5" />
            Configuración
          </Link>
        )}
      </EncabezadoPanel>

      {(!estado.operativo || resumen.pendientesDeAutorizar > 0) && (
        <section className="tarjeta-atencion flex flex-wrap items-center gap-3 p-4">
          <CircleAlert className="h-5 w-5 shrink-0 text-acento-texto" />
          <p className="flex-1 text-base font-medium">
            {estado.id === "arca" && estado.servicioArriba === false
              ? `ARCA no responde${resumen.pendientesDeAutorizar > 0 ? ` · ${plural(resumen.pendientesDeAutorizar, "comprobante")} sin autorizar, se autorizan solos cuando vuelva` : ""}`
              : !estado.operativo
                ? "Sin conexión con ARCA"
                : `${plural(resumen.pendientesDeAutorizar, "comprobante")} sin autorizar`}
          </p>
          {(estado.operativo || (editable && !(estado.id === "arca" && estado.servicioArriba === false))) && (
            <Link
              href={estado.operativo ? "/admin/facturacion" : "/admin/arca/configuracion"}
              className="tarjeta inline-flex h-11 items-center px-3.5 text-base font-medium"
            >
              {estado.operativo ? "Ir a facturación" : "Configurar ARCA"}
            </Link>
          )}
        </section>
      )}

      <section className="grid gap-4 lg:grid-cols-3">
        <Cifra titulo="IVA débito" valor={debito} />
        <Cifra titulo="IVA crédito computable" valor={credito} />
        {iva.sinArranque ? (
          <div className="tarjeta p-5">
            <p className="text-base font-semibold text-texto-2">A depositar</p>
            {editable ? (
              <Link
                href="/admin/arca/configuracion"
                className="mt-1 inline-flex min-h-11 items-center text-base font-medium text-acento-texto underline underline-offset-4"
              >
                Falta la última DDJJ
              </Link>
            ) : (
              <p className="estado-espera mt-2 text-base font-medium">Falta la última DDJJ</p>
            )}
          </div>
        ) : (
          <Cifra
            titulo={iva.aDepositar > 0 ? "A depositar" : aFavor > 0.005 ? "Saldo a favor" : "Sin IVA a depositar"}
            valor={iva.aDepositar > 0 ? iva.aDepositar : aFavor}
            destacado
          />
        )}
      </section>

      <div className="grid gap-4 lg:grid-cols-2">
        <section className="tarjeta p-5">
          <h2 className="text-lg font-semibold">IVA por alícuota</h2>
          <table className="mt-3 w-full text-left text-base">
            <tbody className="divide-y divide-linea-suave">
              <Fila titulo="Neto gravado" valor={libro.totales.neto} />
              <Fila titulo="IVA 21 %" valor={libro.totales.iva21} />
              <Fila titulo="IVA 10,5 %" valor={libro.totales.iva105} />
              <Fila titulo="Exento" valor={libro.totales.exento} />
              <Fila titulo="Total facturado" valor={libro.totales.total} fuerte />
            </tbody>
          </table>
        </section>

        <section className="tarjeta p-5">
          <h2 className="text-lg font-semibold">Ingresos Brutos</h2>
          <table className="mt-3 w-full text-left text-base">
            <tbody className="divide-y divide-linea-suave">
              <tr>
                <td className="py-2.5 text-muted-foreground">Régimen</td>
                <td className="py-2.5 text-right">
                  {REGIMENES[emisor.regimenIibb] ?? emisor.regimenIibb}
                </td>
              </tr>
              <tr>
                <td className="py-2.5 text-muted-foreground">Percibe a clientes</td>
                <td className="py-2.5 text-right">
                  {emisor.percibeIibb ? "Sí, por padrón" : "No"}
                </td>
              </tr>
              <Fila titulo="Percibido" valor={libro.totales.tributos} />
              <Fila
                titulo="Percepciones sufridas en compras"
                valor={delMes.percepcionesIibb.total}
              />
            </tbody>
          </table>
        </section>
      </div>

      <section className="tarjeta p-5">
        <div className="flex flex-wrap items-baseline justify-between gap-3">
          <h2 className="text-lg font-semibold">Retenciones sufridas</h2>
          <Link
            href={conMes("/admin/arca/retenciones")}
            className="-my-2 inline-flex min-h-11 items-center text-base font-medium text-acento-texto underline-offset-4 hover:underline"
          >
            Ver y cargar
          </Link>
        </div>
        {retenciones.length === 0 ? (
          <p className="mt-2 text-base text-muted-foreground">
            Ninguna en {etiqueta}.
          </p>
        ) : (
          <div className="mt-3 grid gap-3 sm:grid-cols-3">
            {retenciones.map((r) => (
              <div key={r.impuesto} className="tarjeta-hundida p-4">
                <p className="text-base text-muted-foreground">
                  {IMPUESTOS[r.impuesto] ?? r.impuesto}
                </p>
                <p className="tabular text-xl font-semibold">
                  {formatearMontoContable(Number(r.total))}
                </p>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="flex flex-wrap gap-3">
        <Link
          href={conMes("/admin/arca/libro-iva")}
          className="tarjeta inline-flex h-11 items-center gap-2 px-4 text-base font-medium transition-colors hover:text-acento-texto"
        >
          <BookOpen className="h-5 w-5" />
          Libro IVA ventas · {plural(libro.filas.length, "comprobante")}
        </Link>
        <Link
          href={conMes("/admin/arca/libro-iva-compras")}
          className="tarjeta inline-flex h-11 items-center gap-2 px-4 text-base font-medium transition-colors hover:text-acento-texto"
        >
          <BookOpen className="h-5 w-5" />
          Libro IVA compras · {plural(compras.filas.length, "comprobante")}
        </Link>
        <Link
          href={conMes("/admin/cierre")}
          className="tarjeta inline-flex h-11 items-center gap-2 px-4 text-base font-medium transition-colors hover:text-acento-texto"
        >
          Cierre del mes
        </Link>
      </section>
    </div>
  );
}

function Cifra({
  titulo,
  valor,
  destacado = false,
}: {
  titulo: string;
  valor: number;
  destacado?: boolean;
}) {
  return (
    <div className={destacado ? "tarjeta p-5" : "tarjeta-hundida p-5"}>
      <p className="text-base font-semibold text-texto-2">{titulo}</p>
      <p className="mt-1">
        <CifraGrande className="font-bold tracking-[-0.03em]">{formatearMontoContable(valor)}</CifraGrande>
      </p>
    </div>
  );
}

function Fila({
  titulo,
  valor,
  fuerte = false,
}: {
  titulo: string;
  valor: number;
  fuerte?: boolean;
}) {
  return (
    <tr className={fuerte ? "font-semibold" : ""}>
      <td className={`py-2.5 ${fuerte ? "" : "text-muted-foreground"}`}>{titulo}</td>
      <td className="tabular py-2.5 text-right">{formatearMontoContable(valor)}</td>
    </tr>
  );
}
