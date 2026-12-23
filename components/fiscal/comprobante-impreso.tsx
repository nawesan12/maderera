import { BotonImprimir } from "./boton-imprimir";
import QRCode from "qrcode";
import {
  discriminaIva,
  LEYENDA_MONOTRIBUTO,
  letraDe,
  nombreComprobante,
  numeroFormateado,
  type TipoComprobante,
} from "@/lib/fiscal/comprobantes";
import {
  cantidadConUnidad,
  fechaCorta,
  fechaSolaCorta,
  formatearCuit,
  formatearMontoContable,
  decimalesDeLaColumna,
  unitarioConDecimales,
} from "@/lib/formato";
import type { EmisorFiscal } from "@/lib/dal/admin/facturacion";
import { LogoEmisor } from "@/components/impresion/logo-emisor";

/**
 * La fecha del comprobante es el día en Argentina: la misma que se le informó
 * a ARCA. `fechaCorta` usa la zona del proceso, y Next corre en UTC: desde las
 * 21 la hoja decía mañana.
 */
const fechaArgentina = new Intl.DateTimeFormat("es-AR", {
  day: "2-digit",
  month: "2-digit",
  year: "2-digit",
  timeZone: "America/Argentina/Buenos_Aires",
});

/**
 * El medio en la condición de venta; la tarjeta de la caja con su marca y
 * sus cuotas, en el mismo renglón: «Tarjeta de crédito · Naranja · 6 cuotas»
 * (M4-020). Gemelo de facturacion.MedioConCuotas en Go.
 */
function medioImpreso(c: { medio: string; tarjeta?: string | null; cuotas?: number }): string | undefined {
  const nombre = MEDIOS[c.medio];
  if (!nombre || !nombre.startsWith("Tarjeta")) return nombre;
  return [nombre, c.tarjeta || null, (c.cuotas ?? 1) > 1 ? `${c.cuotas} cuotas` : null].filter(Boolean).join(" · ");
}

const MEDIOS: Record<string, string> = {
  efectivo: "Efectivo",
  transferencia: "Transferencia",
  // El depósito y el e-Cheq con su nombre, como el recibo (M3S2-039).
  deposito: "Depósito",
  mercado_pago: "Mercado Pago",
  tarjeta: "Tarjeta",
  debito: "Tarjeta de débito",
  credito: "Tarjeta de crédito",
  tarjeta_debito: "Tarjeta de débito",
  tarjeta_credito: "Tarjeta de crédito",
  cheque: "Cheque",
  echeq: "e-Cheq",
  retencion: "Retención",
};

const CONDICIONES: Record<string, string> = {
  responsable_inscripto: "Responsable inscripto",
  monotributista: "Responsable monotributo",
  exento: "IVA exento",
  consumidor_final: "Consumidor final",
  no_categorizado: "No categorizado",
};

interface ComprobanteImprimible {
  id: string;
  tipo: TipoComprobante;
  puntoVenta: number;
  numero: number;
  estado: string;
  receptorNombre: string;
  receptorCuit: string | null;
  receptorCondicionIva: string;
  receptorDomicilio: string | null;
  neto: string;
  iva21: string;
  iva105: string;
  exento: string;
  tributosTotal: string;
  total: string;
  cae: string | null;
  caeVencimiento: Date | null;
  fechaEmision: Date;
  fechaVencimiento: Date | null;
  observaciones: string | null;
  /** El enlace de verificación de ARCA, que arma Go (solo con CAE). */
  qrUrl: string | null;
  /** La deuda vive en la cuenta corriente: la condición de venta. */
  enCuenta?: boolean;
  /** El pedido que factura. */
  pedido?: string | null;
  /** En una nota, el comprobante que corrige, ya escrito (Go). */
  asociado?: string | null;
  /** Los cobros, para el medio de pago. */
  cobros?: { medio: string }[];
  cobrosDelPedido?: { medio: string; tarjeta?: string | null; cuotas?: number }[];
  items: {
    id: string;
    descripcion: string;
    unidad: string;
    cantidad: string;
    precioUnitario: string;
    alicuotaIva: string;
    neto: string;
    subtotal: string;
  }[];
  tributos: {
    id: string;
    descripcion: string;
    alicuota: string;
    importe: string;
  }[];
}

/**
 * El comprobante como se imprime.
 *
 * Sigue el formato que exige ARCA: la letra en un recuadro al centro, los datos
 * del emisor a la izquierda, el número y la fecha a la derecha, y abajo el CAE
 * con su vencimiento y el QR de verificación.
 *
 * Cuando no hay CAE se imprime una marca de agua diciéndolo. Un comprobante sin
 * autorizar que parece una factura es peor que no tener nada: alguien lo entrega
 * creyendo que está todo bien.
 */
export async function ComprobanteImpreso({
  comprobante,
  emisor,
}: {
  comprobante: ComprobanteImprimible;
  emisor: EmisorFiscal;
}) {
  const letra = letraDe(comprobante.tipo);
  const discrimina = discriminaIva(comprobante.tipo);
  const decimalesDelUnitario = decimalesDeLaColumna(
    comprobante.items.map((i) => ({ subtotal: Number(discrimina ? i.neto : i.subtotal), cantidad: Number(i.cantidad) })),
  );
  const anulada = comprobante.estado === "anulada";
  const esFactura = comprobante.tipo.startsWith("factura");
  // El IVA contenido de la B (Régimen de Transparencia Fiscal al
  // Consumidor, Ley 27.743): ARCA lo exige impreso desde 2025.
  const ivaContenido = Number(comprobante.iva21) + Number(comprobante.iva105);
  // Condición de venta y medio de pago: lo que se cobró en la caja, con un
  // recibo o desde Facturación; en cuenta corriente, eso.
  const medios = [
    ...new Set(
      [...(comprobante.cobros ?? []), ...(comprobante.cobrosDelPedido ?? [])]
        .map((c) => medioImpreso(c))
        .filter(Boolean),
    ),
  ];
  const condicionVenta = comprobante.enCuenta ? "Cuenta corriente" : medios.length > 0 ? "Contado" : null;

  // El QR va como SVG para no depender de una petición más al imprimir. La
  // dirección (con la fecha que se le informó a ARCA) la arma Go.
  const qr =
    comprobante.cae && comprobante.qrUrl
      ? await QRCode.toString(comprobante.qrUrl, { type: "svg", margin: 0, errorCorrectionLevel: "M" })
      : null;

  return (
    <div className="comprobante-hoja">
      <div className="no-imprimir barra">
        <BotonImprimir />
      </div>

      {(!comprobante.cae || anulada) && (
        <div className="marca-agua" aria-hidden>
          {anulada ? "Anulada" : "Sin valor fiscal"}
        </div>
      )}

      <div className="hoja">
        {/* Cabecera con la letra en el medio, como exige el formato */}
        <header className="cabecera">
          <div className="emisor">
            <LogoEmisor />
            <p className="razon">{emisor.razonSocial}</p>
            {emisor.nombreFantasia && (
              <p className="fantasia">{emisor.nombreFantasia}</p>
            )}
            <p className="datos">
              {emisor.domicilio && <>{emisor.domicilio}<br /></>}
              {emisor.localidad}
              {emisor.codigoPostal ? ` (${emisor.codigoPostal})` : ""}
              <br />
              CUIT: {formatearCuit(emisor.cuit)}
              <br />
              {CONDICIONES[emisor.condicionIva] ?? emisor.condicionIva}
              {emisor.ingresosBrutos && (
                <>
                  <br />
                  Ingresos Brutos: {emisor.ingresosBrutos}
                </>
              )}
              {emisor.inicioActividades && (
                <>
                  <br />
                  Inicio de actividades:{" "}
                  {fechaSolaCorta.format(emisor.inicioActividades)}
                </>
              )}
            </p>
          </div>

          <div className="letra-caja">
            <span className="letra">{letra}</span>
            <span className="codigo">COD. {codigoImpreso(comprobante.tipo)}</span>
          </div>

          <div className="comprobante-datos">
            <p className="titulo">{nombreComprobante(comprobante.tipo)}</p>
            <p className="numero">
              {numeroFormateado(comprobante.puntoVenta, comprobante.numero)}
            </p>
            <p className="datos">
              Fecha de emisión: {fechaArgentina.format(comprobante.fechaEmision)}
              {esFactura && condicionVenta && (
                <>
                  <br />
                  Condición de venta: {condicionVenta}
                  {!comprobante.enCuenta && medios.length > 0 && ` · ${medios.join(", ")}`}
                </>
              )}
              {/* En una nota, el comprobante que corrige en el lugar del
                  pedido: es lo que pide ARCA y lo que busca el contador
                  (M3S3-006). */}
              {comprobante.asociado ? (
                <>
                  <br />
                  <strong>{comprobante.asociado}</strong>
                </>
              ) : (
                comprobante.pedido && (
                  <>
                    <br />
                    Pedido: {comprobante.pedido}
                  </>
                )
              )}
              {comprobante.fechaVencimiento && (
                <>
                  <br />
                  Vencimiento del pago:{" "}
                  {fechaCorta.format(comprobante.fechaVencimiento)}
                </>
              )}
            </p>
          </div>
        </header>

        {/* Receptor */}
        <section className="receptor">
          <p className="etiqueta">Datos del cliente</p>
          <div className="receptor-grilla">
            <p>
              <span>Razón social</span>
              <strong>{comprobante.receptorNombre}</strong>
            </p>
            <p>
              <span>CUIT / DNI</span>
              <strong className="mono">
                {comprobante.receptorCuit
                  ? formatearCuit(comprobante.receptorCuit)
                  : "—"}
              </strong>
            </p>
            <p>
              <span>Condición frente al IVA</span>
              <strong>
                {CONDICIONES[comprobante.receptorCondicionIva] ??
                  comprobante.receptorCondicionIva}
              </strong>
            </p>
            <p>
              <span>Domicilio</span>
              <strong>{comprobante.receptorDomicilio ?? "—"}</strong>
            </p>
          </div>
        </section>

        {/* Detalle */}
        <table className="detalle">
          <thead>
            <tr>
              <th>Descripción</th>
              <th className="der">Cant.</th>
              <th className="der">P. unitario</th>
              {discrimina && <th className="der">IVA</th>}
              <th className="der">Subtotal</th>
            </tr>
          </thead>
          <tbody>
            {comprobante.items.map((item) => {
              const cantidad = Number(item.cantidad);
              return (
                <tr key={item.id}>
                  <td>{item.descripcion}</td>
                  {/* data-label: en el teléfono la tabla se apila (globals.css). La
                      unidad suelta no se escribe. */}
                  <td className="der mono sin-cortar" data-label="Cant.">
                    {/* Sin cortar: «18,5 m2» salía en dos renglones (revisión
                        de lo impreso, 23/12/2026). Por unidad dice «u.», como la laca o la bisagra: el
                        perfil salía «30» a secas (M4-019). */}
                    {cantidadConUnidad(cantidad, item.unidad || "unidad", item.descripcion)}
                  </td>
                  <td className="der mono" data-label="P. unitario">
                    {/* Con los decimales que hagan falta para que cantidad ×
                        unitario dé el subtotal (M3S2-063), los mismos en toda
                        la columna (M4-018, M4-031). */}
                    {unitarioConDecimales(Number(discrimina ? item.neto : item.subtotal), cantidad, decimalesDelUnitario)}
                  </td>
                  {discrimina && (
                    <td className="der mono" data-label="IVA">{Number(item.alicuotaIva)}%</td>
                  )}
                  {/* En la A, la fila neta: cantidad × unitario neto. */}
                  <td className="der mono" data-label="Subtotal">
                    {formatearMontoContable(discrimina ? item.neto : item.subtotal)}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>

        {/* Totales */}
        <section className="totales">
          <div className="totales-caja">
            {discrimina ? (
              <>
                <Linea etiqueta="Neto gravado" valor={comprobante.neto} />
                {Number(comprobante.iva21) > 0 && (
                  <Linea etiqueta="IVA 21%" valor={comprobante.iva21} />
                )}
                {Number(comprobante.iva105) > 0 && (
                  <Linea etiqueta="IVA 10,5%" valor={comprobante.iva105} />
                )}
                {Number(comprobante.exento) > 0 && (
                  <Linea etiqueta="Exento" valor={comprobante.exento} />
                )}
              </>
            ) : (
              <Linea
                etiqueta="Subtotal"
                valor={String(
                  Number(comprobante.total) - Number(comprobante.tributosTotal),
                )}
              />
            )}

            {comprobante.tributos.map((tributo) => (
              <Linea
                key={tributo.id}
                etiqueta={`${tributo.descripcion} ${Number(tributo.alicuota)}%`}
                valor={tributo.importe}
              />
            ))}

            <div className="total-final">
              <span>Total</span>
              <span className="mono">
                {formatearMontoContable(comprobante.total)}
              </span>
            </div>
            {letra === "B" && comprobante.receptorCondicionIva === "consumidor_final" && ivaContenido > 0 && (
              <Linea etiqueta="IVA contenido" valor={String(ivaContenido)} />
            )}
          </div>
        </section>

        {letra === "B" && comprobante.receptorCondicionIva === "consumidor_final" && ivaContenido > 0 && (
          <p className="leyenda">Régimen de Transparencia Fiscal al Consumidor (Ley 27.743)</p>
        )}
        {letra === "A" && comprobante.receptorCondicionIva === "monotributista" && (
          <p className="leyenda">{LEYENDA_MONOTRIBUTO}</p>
        )}

        {comprobante.observaciones && (
          <section className="observaciones">
            <p className="etiqueta">Observaciones</p>
            <p>{comprobante.observaciones}</p>
          </section>
        )}

        {/* Pie fiscal */}
        <footer className="pie">
          {qr ? (
            <>
              <div
                className="qr"
                // El QR viene de `qrcode` como SVG generado en el servidor a
                // partir de datos propios: no hay entrada de terceros.
                dangerouslySetInnerHTML={{ __html: qr }}
              />
              <div className="cae">
                {/* El comprobante lo lee el cliente, no el contador: la
                    sigla sola no le dice nada a quien la ve por primera vez. */}
                <p title="El número con el que ARCA autorizó esta factura">
                  <strong>CAE:</strong>{" "}
                  <span className="mono">{comprobante.cae}</span>
                </p>
                {comprobante.caeVencimiento && (
                  <p>
                    <strong>Vencimiento del CAE:</strong>{" "}
                    <span className="mono">
                      {fechaArgentina.format(comprobante.caeVencimiento)}
                    </span>
                  </p>
                )}
                <p className="chico">
                  Comprobante autorizado por ARCA. Verificable con el código QR.
                </p>
              </div>
            </>
          ) : (
            <p className="sin-cae">
              Comprobante sin autorización de ARCA: <strong>no tiene valor
              fiscal</strong>. Uso interno hasta que se lo autorice.
            </p>
          )}
        </footer>

        {emisor.leyenda && <p className="leyenda">{emisor.leyenda}</p>}
      </div>
    </div>
  );
}

function Linea({ etiqueta, valor }: { etiqueta: string; valor: string }) {
  return (
    <div className="linea">
      <span>{etiqueta}</span>
      <span className="mono">{formatearMontoContable(valor)}</span>
    </div>
  );
}

/** Código numérico del comprobante, que va debajo de la letra. */
function codigoImpreso(tipo: TipoComprobante): string {
  const codigos: Record<string, string> = {
    factura_a: "01",
    nota_debito_a: "02",
    nota_credito_a: "03",
    factura_b: "06",
    nota_debito_b: "07",
    nota_credito_b: "08",
    factura_c: "11",
    nota_debito_c: "12",
    nota_credito_c: "13",
  };
  return codigos[tipo] ?? "01";
}
