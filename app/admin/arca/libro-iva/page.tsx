import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, Download } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { libroIvaVentas, listarComprobantesPagina } from "@/lib/dal/admin/facturacion";
import { fechaCorta, formatearCuit, moneda, plural } from "@/lib/formato";
import { leerPeriodoMensual } from "@/lib/periodos";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { nombreComprobante, numeroFormateado } from "@/lib/fiscal/comprobantes";
import { requireStaffRole } from "@/lib/dal/session";

export const metadata: Metadata = { title: "Libro IVA ventas" };

const MESES = [
  "enero", "febrero", "marzo", "abril", "mayo", "junio",
  "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
];

/**
 * Libro IVA ventas.
 *
 * Es lo que el contador pide todos los meses. Las notas de crédito aparecen en
 * negativo, así el total de cada columna es directamente lo que se declara, sin
 * tener que restar a mano.
 */
export default async function LibroIvaPage({
  searchParams,
}: {
  searchParams: Promise<{ periodo?: string }>;
}) {
  const { periodo } = await searchParams;
  // El contador lo abre desde el cierre: no entra a ARCA ni a Facturación.
  const esContador = (await requireStaffRole("admin", "contador")).staffRole === "contador";

  const hoy = new Date();
  // La misma lectura que usa la exportación: estaba escrita dos veces con la
  // fórmula copiada, que es como una arregla un borde y la otra no.
  const { anio, mes } = leerPeriodoMensual(periodo, hoy);

  // El mes lo corta Go en hora argentina (una factura de las 22 del último
  // día es de ese mes, no del siguiente).
  const actual = `${anio}-${String(mes).padStart(2, "0")}`;
  // Lo emitido en el mes que espera el CAE no entra al libro: se cuenta y se
  // lleva a Facturación. Antes decía «No hay comprobantes emitidos» con 133
  // emitidos sin CAE (simulación del mes, H421).
  const desde = new Date(`${actual}-01T00:00:00-03:00`);
  const hasta = new Date(new Date(`${anio + (mes === 12 ? 1 : 0)}-${String((mes % 12) + 1).padStart(2, "0")}-01T00:00:00-03:00`).getTime() - 1);
  const [libro, sinCae, rechazados] = await Promise.all([
    libroIvaVentas(actual),
    esContador ? { total: 0 } : listarComprobantesPagina({ estado: "emitida", desde, hasta }, 1, 1),
    esContador ? { total: 0 } : listarComprobantesPagina({ estado: "rechazada", desde, hasta }, 1, 1),
  ]);
  const sinAutorizar = sinCae.total + rechazados.total;

  return (
    <div className="space-y-5">
      <Link
        href={esContador ? `/admin/cierre?periodo=${actual}` : `/admin/arca?periodo=${actual}`}
        className="inline-flex items-center gap-2 text-base text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        {esContador ? "Volver al cierre" : "Volver a ARCA"}
      </Link>

      <EncabezadoPanel
        titulo="Libro IVA ventas"
        resumen={`${MESES[mes - 1]} de ${anio}`}
      >
        {/* El mismo selector de mes que el libro de compras, el cierre y los
            impuestos: antes era una tira de doce enlaces y no llegaba a un
            mes de hace dos años. */}
        <SelectorDeMes actual={actual} />
        <a
          href={`/admin/arca/libro-iva/exportar?periodo=${actual}`}
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Download className="h-5 w-5" />
          Exportar
        </a>
        {/* Los archivos de la RG 4597 (ventas y compras juntos) que el
            contador importa en el aplicativo de ARCA. */}
        <a
          href={`/admin/arca/libro-iva/digital?periodo=${actual}`}
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Download className="h-5 w-5" />
          {/* Sin ventas autorizadas, el archivo trae solo las compras
              (M2S4-045): el botón lo dice. */}
          {libro.filas.length === 0 ? "Libro IVA Digital · compras" : "Libro IVA Digital"}
        </a>
        {sinAutorizar > 0 && (
          <Link
            href="/admin/facturacion?estado=emitida"
            className="tarjeta-atencion inline-flex h-10 items-center rounded-lg px-3.5 text-base font-medium"
          >
            {plural(sinAutorizar, "comprobante")} sin CAE
          </Link>
        )}
      </EncabezadoPanel>

      {libro.filas.length === 0 ? (
        <section className="tarjeta px-6 py-14 text-center">
          <p className="text-base text-muted-foreground">
            Sin comprobantes autorizados en {MESES[mes - 1]} de {anio}.
          </p>
        </section>
      ) : (
        <div className="tarjeta overflow-hidden">
          {/* Sin ancho mínimo: debajo de 640 px se apila sola. */}
          <div>
            <table className="w-full text-left">
              <thead>
                <tr className="border-b text-sm uppercase tracking-[0.06em] text-muted-foreground">
                  <th scope="col" className="px-4 py-3 font-semibold">Fecha</th>
                  <th scope="col" className="px-3 py-3 font-semibold">Comprobante</th>
                  <th scope="col" className="px-3 py-3 font-semibold">Cliente</th>
                  <th scope="col" className="px-3 py-3 font-semibold">CUIT</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">Neto (sin IVA)</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">IVA 21%</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">IVA 10,5%</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">IVA 27%</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">Exento</th>
                  <th scope="col" className="px-3 py-3 text-right font-semibold">Percepciones</th>
                  <th scope="col" className="px-4 py-3 text-right font-semibold">Total</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {libro.filas.map((fila) => (
                  <tr key={fila.id} className="hover:bg-muted/50">
                    <td className="tabular whitespace-nowrap px-4 py-3 text-base text-muted-foreground">
                      {fechaCorta.format(fila.fechaEmision)}
                    </td>
                    <td className="whitespace-nowrap px-3 py-3">
                      {esContador ? (
                        <>
                          <span className="tabular block text-base">
                            {numeroFormateado(fila.puntoVenta, fila.numero)}
                          </span>
                          <span className="block text-sm text-muted-foreground">
                            {nombreComprobante(fila.tipo)}
                          </span>
                        </>
                      ) : (
                        <Link
                          href={`/admin/facturacion/${fila.id}`}
                          className="block hover:text-brand-orange"
                        >
                          <span className="tabular block text-base">
                            {numeroFormateado(fila.puntoVenta, fila.numero)}
                          </span>
                          <span className="block text-sm text-muted-foreground">
                            {nombreComprobante(fila.tipo)}
                          </span>
                        </Link>
                      )}
                    </td>
                    <td className="px-3 py-3 text-base">{fila.receptorNombre}</td>
                    <td className="tabular whitespace-nowrap px-3 py-3 text-base text-muted-foreground">
                      {formatearCuit(fila.receptorCuit)}
                    </td>
                    <Importe valor={fila.neto} />
                    <Importe valor={fila.iva21} />
                    <Importe valor={fila.iva105} />
                    <Importe valor={fila.iva27} />
                    <Importe valor={fila.exento} />
                    <Importe valor={fila.tributos} />
                    <td className="tabular whitespace-nowrap px-4 py-3 text-right text-base font-medium">
                      {moneda.format(fila.total)}
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t-2 bg-muted/40 font-semibold">
                  <td colSpan={4} className="px-4 py-3.5 text-base">
                    Totales del período
                  </td>
                  <Importe valor={libro.totales.neto} destacado />
                  <Importe valor={libro.totales.iva21} destacado />
                  <Importe valor={libro.totales.iva105} destacado />
                  <Importe valor={libro.totales.iva27} destacado />
                  <Importe valor={libro.totales.exento} destacado />
                  <Importe valor={libro.totales.tributos} destacado />
                  <td className="tabular whitespace-nowrap px-4 py-3.5 text-right text-base">
                    {moneda.format(libro.totales.total)}
                  </td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>
      )}

      <p className="text-base text-muted-foreground">
        El IVA a declarar del período es{" "}
        <span className="tabular font-medium text-foreground">
          {moneda.format(
            libro.totales.iva21 + libro.totales.iva105 + libro.totales.iva27,
          )}
        </span>
        .
      </p>
    </div>
  );
}

function Importe({
  valor,
  destacado = false,
}: {
  valor: number;
  destacado?: boolean;
}) {
  return (
    <td
      className={`tabular whitespace-nowrap px-3 py-3 text-right text-base ${
        destacado ? "" : valor < 0 ? "text-saldo-favor" : "text-muted-foreground"
      }`}
    >
      {valor === 0 ? "—" : moneda.format(valor)}
    </td>
  );
}
