import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, Download } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { libroIvaVentas } from "@/lib/dal/admin/facturacion";
import { fechaCorta, formatearCuit, plural } from "@/lib/formato";
import { leerPeriodoMensual, mesADeclarar } from "@/lib/periodos";
import { SelectorDeMes } from "@/components/admin/selector-de-mes";
import { nombreComprobante, numeroFormateado } from "@/lib/fiscal/comprobantes";
import { requireStaffRole } from "@/lib/dal/session";
import { Descarga } from "@/components/admin/descarga";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Libro IVA ventas" };

const MESES = [
  "enero", "febrero", "marzo", "abril", "mayo", "junio",
  "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
];

/**
 * Un libro IVA va con centavos: con la moneda del panel (sin decimales) la
 * pantalla decía $ 8.678 donde la planilla y ARCA dicen 8.677,69.
 */
const conCentavos = new Intl.NumberFormat("es-AR", { style: "currency", currency: "ARS" });

/** Las columnas de importes; las que no son «siempre» salen si el mes tiene algo. */
const COLUMNAS = [
  { clave: "neto", titulo: "Neto (sin IVA)", siempre: true },
  { clave: "iva21", titulo: "IVA 21%", siempre: true },
  { clave: "iva105", titulo: "IVA 10,5%", siempre: false },
  { clave: "iva27", titulo: "IVA 27%", siempre: false },
  { clave: "exento", titulo: "Exento", siempre: false },
  { clave: "tributos", titulo: "Percepciones", siempre: false },
] as const;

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
  // Sin mes elegido, el que se declara (el anterior), como ARCA.
  const { anio, mes } = leerPeriodoMensual(periodo ?? mesADeclarar(hoy), hoy);

  // El mes lo corta Go en hora argentina (una factura de las 22 del último
  // día es de ese mes, no del siguiente).
  const actual = `${anio}-${String(mes).padStart(2, "0")}`;
  // Lo que ARCA rechazaría (sin CAE, CUIT inválido, saltos de numeración)
  // lo dice Go con el libro (entrega B): con algo, el Libro IVA Digital no se
  // ofrece hasta corregirlo. Lo sin CAE antes era un enlace suelto (H421).
  const libro = await libroIvaVentas(actual);
  const listo = libro.controles.length === 0;
  const columnas = COLUMNAS.filter((c) => c.siempre || libro.filas.some((f) => f[c.clave] !== 0));

  return (
    <div className="space-y-5">
      <Link
        href={esContador ? `/admin/cierre?periodo=${actual}` : `/admin/arca?periodo=${actual}`}
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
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
        {/* «CSV» y «Excel», como el libro de compras (decía «Exportar»). */}
        <Descarga href={`/admin/arca/libro-iva/exportar?periodo=${actual}`} texto="CSV" clase="border border-linea hover:bg-muted" />
        {/* Los archivos de la RG 4597 (ventas y compras juntos) que el
            contador importa en el aplicativo de ARCA. */}
        {listo ? (
          <a
            href={`/admin/arca/libro-iva/digital?periodo=${actual}`}
            className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
          >
            <Download className="h-5 w-5" />
            {/* Sin ventas autorizadas, el archivo trae solo las compras
                (M2S4-045): el botón lo dice. */}
            {libro.filas.length === 0 ? "Libro IVA Digital · compras" : "Libro IVA Digital"}
          </a>
        ) : (
          <span
            aria-disabled="true"
            className="inline-flex h-10 cursor-not-allowed items-center gap-2 rounded-lg border px-3.5 text-base font-medium text-muted-foreground opacity-60"
            title="Corregí lo de abajo antes de bajarlo"
          >
            <Download className="h-5 w-5" />
            Libro IVA Digital
          </span>
        )}
      </EncabezadoPanel>

      {!listo && (
        <section className="tarjeta overflow-hidden" aria-labelledby="antes-de-bajar">
          <header className="estado-problema border-b border-linea bg-[var(--estado-fondo)] px-5 py-3.5">
            <h2 id="antes-de-bajar" className="text-base font-semibold text-[var(--estado-tinta)]">
              Antes de bajar el Libro IVA Digital
            </h2>
          </header>
          <ul className="divide-y divide-linea">
            {libro.controles.map((c) => (
              <li key={c.clave} className="px-5 py-3.5">
                <p className="text-base font-semibold">
                  {c.titulo} · {c.casos.length}
                </p>
                <ul className="mt-1.5 space-y-0.5">
                  {c.casos.slice(0, 6).map((caso, i) => (
                    <li key={i}>
                      {esContador ? (
                        <span className="text-base text-texto-2">{caso.texto}</span>
                      ) : (
                        <Link href={caso.donde} className="text-base text-acento-texto hover:underline">
                          {caso.texto}
                        </Link>
                      )}
                    </li>
                  ))}
                  {c.casos.length > 6 && (
                    <li className="text-sm text-muted-foreground">y {plural(c.casos.length - 6, "más", "más")}</li>
                  )}
                </ul>
              </li>
            ))}
          </ul>
        </section>
      )}

      {libro.filas.length === 0 ? (
        <section className="tarjeta px-6 py-14 text-center">
          <p className="text-base text-muted-foreground">
            Sin comprobantes autorizados en {MESES[mes - 1]} de {anio}.
          </p>
        </section>
      ) : (
        <>
          {/* En el teléfono, un renglón por comprobante, como el libro de
              compras: la tabla apilada medía once renglones por factura. */}
          <ul className="tarjeta divide-y divide-linea sm:hidden">
            {libro.filas.map((f) => {
              const iva = f.iva21 + f.iva105 + f.iva27;
              return (
                <li key={f.id} className="flex items-start justify-between gap-3 px-4 py-3">
                  <div className="min-w-0">
                    <p className="text-base">
                      <span className="tabular">{numeroFormateado(f.puntoVenta, f.numero)}</span>{" "}
                      <span className="whitespace-nowrap text-sm text-muted-foreground">{nombreComprobante(f.tipo)}</span>
                    </p>
                    <p className="break-words text-base">{f.receptorNombre}</p>
                    <p className="tabular text-sm text-muted-foreground">
                      {fechaCorta.format(f.fechaEmision)}
                      {f.receptorCuit && ` · ${formatearCuit(f.receptorCuit)}`}
                    </p>
                  </div>
                  <div className="shrink-0 text-right">
                    <p className="tabular text-base font-medium">{conCentavos.format(f.total)}</p>
                    <p className="tabular text-sm text-muted-foreground">neto {conCentavos.format(f.neto)}</p>
                    {iva !== 0 && <p className="tabular text-sm text-muted-foreground">IVA {conCentavos.format(iva)}</p>}
                  </div>
                </li>
              );
            })}
            <li className="flex items-start justify-between gap-3 bg-hundida px-4 py-3 font-semibold">
              <span className="text-base">Totales del período</span>
              <span className="tabular text-right text-base">{conCentavos.format(libro.totales.total)}</span>
            </li>
          </ul>
          <div className="tarjeta hidden overflow-hidden sm:block">
            {/* Solo las columnas que tienen algo en el mes (la planilla las trae
                todas): con las once, en la compu tampoco entraba y se apilaba
                (panel sin objeciones, 17/12/2026). El CUIT va bajo el cliente. */}
            <table className="w-full text-left">
              <thead>
                <tr className="border-b text-sm uppercase tracking-[0.06em] text-muted-foreground">
                  <th scope="col" className="px-4 py-3 font-semibold">Fecha</th>
                  <th scope="col" className="px-3 py-3 font-semibold">Comprobante</th>
                  <th scope="col" className="px-3 py-3 font-semibold">Cliente</th>
                  {columnas.map((c) => (
                    <th key={c.clave} scope="col" className="px-3 py-3 text-right font-semibold">
                      {c.titulo}
                    </th>
                  ))}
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
                          className="block hover:text-acento-texto"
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
                    <td className="px-3 py-3">
                      <span className="block text-base">{fila.receptorNombre}</span>
                      {fila.receptorCuit && (
                        <span className="tabular block text-sm text-muted-foreground">
                          {formatearCuit(fila.receptorCuit)}
                        </span>
                      )}
                    </td>
                    {columnas.map((c) => (
                      <Importe key={c.clave} valor={fila[c.clave]} />
                    ))}
                    <td className="tabular whitespace-nowrap px-4 py-3 text-right text-base font-medium">
                      {conCentavos.format(fila.total)}
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t-2 bg-muted/40 font-semibold">
                  <td colSpan={3} className="px-4 py-3.5 text-base">
                    Totales del período
                  </td>
                  {columnas.map((c) => (
                    <Importe key={c.clave} valor={libro.totales[c.clave]} destacado />
                  ))}
                  <td className="tabular whitespace-nowrap px-4 py-3.5 text-right text-base">
                    {conCentavos.format(libro.totales.total)}
                  </td>
                </tr>
              </tfoot>
            </table>
          </div>
        </>
      )}

      <p className="text-base text-muted-foreground">
        El IVA a declarar del período es{" "}
        <span className="tabular font-medium text-foreground">
          {conCentavos.format(libro.totales.iva21 + libro.totales.iva105 + libro.totales.iva27)}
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
        destacado ? "" : "text-muted-foreground"
      }`}
    >
      {valor === 0 ? "—" : conCentavos.format(valor)}
    </td>
  );
}
