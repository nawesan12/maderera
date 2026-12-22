"use client";

import { formatearMonto, importeDelCampo, importeIlegible, importeParaElCampo } from "@/lib/formato";
import { mitadYMitad, revisarChequeDePago, type MedioDeMostrador } from "@/lib/mostrador/importes";
import {
  MEDIOS,
  type ParteDePago,
  type ChequeEnPantalla,
  CHEQUE_VACIO,
  aChequeDePago,
  CUOTAS,
} from "./medios";
import { CampoFecha } from "@/components/ui/campo-fecha";

/**
 * Los datos de un cheque en el mostrador: banco, número y fecha de pago.
 *
 * El número es lo que pidió la clienta —«para que la gente sepa cuál cheque es
 * en el banco»—, y la fecha es lo que ordena la cartera. Se dice qué falta
 * mientras se tipea: «Cobrar» queda apagado hasta que el cheque esté completo.
 */
export function CamposDeCheque({
  valor,
  onCambio,
}: {
  valor: ChequeEnPantalla;
  onCambio: (c: ChequeEnPantalla) => void;
}) {
  const cambiar = (campo: keyof ChequeEnPantalla, v: string) => onCambio({ ...valor, [campo]: v });
  const problema =
    valor.numero || valor.banco || valor.fechaPago
      ? revisarChequeDePago(aChequeDePago(valor))
      : null;

  return (
    <div className="mt-3 space-y-2 rounded-xl border border-linea p-3">
      <div className="flex rounded-lg border border-linea p-0.5 text-sm" role="group">
        {(
          [
            ["fisico", "Cheque en papel"],
            ["echeq", "e-Cheq"],
          ] as const
        ).map(([tipo, texto]) => (
          <button
            key={tipo}
            type="button"
            onClick={() => onCambio({ ...valor, tipo })}
            aria-pressed={valor.tipo === tipo}
            className={`h-9 flex-1 rounded-md font-medium transition-colors ${
              // El elegido, con el color de lo elegido en el resto del cobro:
              // un gris apenas más oscuro no se distinguía (manual, 28/11).
              valor.tipo === tipo ? "bg-accion text-white" : "text-muted-foreground hover:text-foreground"
            }`}
          >
            {texto}
          </button>
        ))}
      </div>
      {/* Banco y número arriba; la fecha con su ancho justo y el librador
          abajo. En tres columnas, a 1024 px se leía «N° de che» y «dd/mm/aaa».
          Con su rótulo chico arriba, como la tarjeta: una vez llenos no se
          sabía cuál era cuál (mes simulado, M3S3-052). */}
      <div className="grid grid-cols-2 gap-2">
        <CampoDeTarjeta rotulo="Banco">
          <input
            value={valor.banco}
            onChange={(e) => cambiar("banco", e.target.value)}
            data-foco="cheque-banco"
            className="h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
          />
        </CampoDeTarjeta>
        <CampoDeTarjeta rotulo="N°">
          <input
            value={valor.numero}
            onChange={(e) => cambiar("numero", e.target.value)}
            inputMode="numeric"
            data-foco="cheque-numero"
            className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
          />
        </CampoDeTarjeta>
      </div>
      <div className="grid grid-cols-[8.5rem_minmax(0,1fr)] gap-2">
        <CampoDeTarjeta rotulo="Pago">
          <CampoFecha
            value={valor.fechaPago}
            onChange={(e) => cambiar("fechaPago", e.target.value)}
            data-foco="cheque-fecha"
            className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
          />
        </CampoDeTarjeta>
        <CampoDeTarjeta rotulo="Librador">
          <input
            value={valor.librador}
            onChange={(e) => cambiar("librador", e.target.value)}
            placeholder="Si no es el cliente"
            className="h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
          />
        </CampoDeTarjeta>
      </div>
      {problema && <p role="status" className="estado-espera text-sm font-medium">{problema}</p>}
    </div>
  );
}

/**
 * La tarjeta de un pago de un solo medio: la marca, el lote, el cupón y, en
 * crédito, las cuotas. Con el pago partido van por renglón, en `PagoPartido`.
 */
export function DatosDeTarjeta({
  medio,
  tarjeta,
  onTarjeta,
  total,
  obligatorio = true,
}: {
  medio: MedioDeMostrador;
  /** Regla lote_y_cupon: sin obligación, vacíos no se marcan. */
  obligatorio?: boolean;
  tarjeta: { nroLote: string; nroCupon: string; marca: string; cuotas: number };
  onTarjeta: (v: {
    nroLote: string;
    nroCupon: string;
    marca: string;
    cuotas: number;
  }) => void;
  total: number;
}) {
  return (
    <>
      {/* El lote y el cupón de la terminal, cuando se paga con tarjeta y el
          pago no está partido (partido, van por renglón). Son el dato fiscal
          que después pide el contador. */}

      {/* Con rótulo y no solo placeholder: una vez llenos no se sabía cuál
          era cuál (mes simulado, H032). El lote y el cupón son los que
          concilian contra el posnet: se piden para cobrar si la regla
          lote_y_cupon lo dice (de arranque, sí). */}
      {(medio === "debito" || medio === "credito") && (
        <div className="mt-4 grid grid-cols-3 gap-2">
          <CampoDeTarjeta rotulo="Tarjeta">
            <input
              value={tarjeta.marca}
              onChange={(e) => onTarjeta({ ...tarjeta, marca: e.target.value })}
              data-foco="tarjeta"
              placeholder="Visa, Master…"
              className="h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
            />
          </CampoDeTarjeta>
          <CampoDeTarjeta rotulo="Lote">
            <input
              value={tarjeta.nroLote}
              onChange={(e) => onTarjeta({ ...tarjeta, nroLote: e.target.value })}
              inputMode="numeric"
              data-foco="lote"
              aria-invalid={(obligatorio && !tarjeta.nroLote.trim()) || undefined}
              className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
            />
          </CampoDeTarjeta>
          <CampoDeTarjeta rotulo="Cupón">
            <input
              value={tarjeta.nroCupon}
              onChange={(e) => onTarjeta({ ...tarjeta, nroCupon: e.target.value })}
              inputMode="numeric"
              data-foco="cupon"
              aria-invalid={(obligatorio && !tarjeta.nroCupon.trim()) || undefined}
              className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
            />
          </CampoDeTarjeta>
        </div>
      )}

      {/* Las cuotas, solo en crédito: en débito no existen.
          **No cambian lo que se cobra.** Las sin interés las financia el
          banco y la maderera cobra el total igual; esto se guarda para el
          comprobante y para conciliar después contra la liquidación de la
          terminal. Qué bancos tienen sin interés está en el panel de
          promociones, abajo. */}
      {medio === "credito" && (
        <label className="mt-2.5 flex items-center gap-2.5">
          <span className="text-base text-muted-foreground">En</span>
          <select
            value={tarjeta.cuotas}
            onChange={(e) =>
              onTarjeta({ ...tarjeta, cuotas: Number(e.target.value) })
            }
            className="h-11 rounded-lg border border-linea bg-background px-2.5 text-base"
          >
            {CUOTAS.map((n) => (
              <option key={n} value={n}>
                {n === 1 ? "1 pago" : `${n} cuotas`}
              </option>
            ))}
          </select>
          {tarjeta.cuotas > 1 && (
            <span className="text-base text-muted-foreground">
              de {formatearMonto(total / tarjeta.cuotas)} · el total no cambia
            </span>
          )}
        </label>
      )}
    </>
  );
}

/**
 * El pago partido: mitad efectivo, mitad débito es una venta de todos
 * los días. Cada renglón lleva su medio y su importe, y con tarjeta,
 * su lote y cupón. Ocupa el ancho entero del panel: es el momento de
 * cobrar y los renglones se tipean mirando la plata sobre el
 * mostrador.
 */
export function PagoPartido({
  partes,
  onPartes,
  restante,
  loteObligatorio = true,
}: {
  partes: ParteDePago[];
  /** Regla lote_y_cupon: sin obligación, vacíos no se marcan. */
  loteObligatorio?: boolean;
  onPartes: (v: ParteDePago[] | null) => void;
  /** Lo que falta repartir. Cero es "cierra". */
  restante: number;
}) {
  // El total de la venta: lo repartido más lo que falta.
  const total = Math.round((partes.reduce((s, p) => s + importeDelCampo(p.importe), 0) + restante) * 100) / 100;
  return (
    <div className="mt-4 space-y-2 rounded-xl border border-linea p-3">
      {/* El lote y el cupón se marcan en rojo cuando ese renglón ya tiene
          importe: recién partido, los dos campos vacíos aparecían en rojo
          antes de tipear nada y parecía un error. */}
      {partes.map((parte, i) => (
        <div key={i} className="space-y-1.5">
          <div className="flex gap-2">
            <select
              aria-label={`Medio ${i + 1}`}
              value={parte.medio}
              onChange={(e) =>
                onPartes(
                  partes.map((p, j) =>
                    j === i
                      ? { ...p, medio: e.target.value as MedioDeMostrador }
                      : p,
                  ),
                )
              }
              className="h-11 min-w-0 flex-1 rounded-lg border border-linea bg-background px-2 text-base"
            >
              {MEDIOS.map(({ valor, texto }) => (
                <option key={valor} value={valor}>
                  {texto}
                </option>
              ))}
            </select>
            <input
              type="text"
              inputMode="decimal"
              aria-label={`Importe del medio ${i + 1}`}
              value={parte.importe}
              aria-invalid={importeIlegible(parte.importe) || undefined}
              onChange={(e) =>
                onPartes(
                  partes.map((p, j) =>
                    j === i ? { ...p, importe: e.target.value } : p,
                  ),
                )
              }
              /*
               * Al entrar a un renglón vacío, con otro ya cargado, se trae lo
               * que falta: «$ 100.000 en efectivo y el resto con
               * transferencia» obligaba a hacer la resta de cabeza y tipearla.
               * Queda seleccionado, así que tipear encima lo reemplaza.
               */
              onFocus={(e) => {
                if (parte.importe.trim() !== "" || restante <= 0) return;
                if (!partes.some((p, j) => j !== i && importeDelCampo(p.importe) > 0)) return;
                const campo = e.currentTarget;
                onPartes(
                  partes.map((p, j) =>
                    j === i ? { ...p, importe: importeParaElCampo(restante) } : p,
                  ),
                );
                requestAnimationFrame(() => campo.select());
              }}
              /*
               * Enter pasa al importe del renglón siguiente, que se completa
               * solo con lo que falta (el onFocus de arriba). Se quedaba en
               * el mismo campo y había que ir con el mouse (objeciones del
               * sábado, S-03). En el último no hace nada: cobra Ctrl+Enter.
               */
              onKeyDown={(e) => {
                if (e.key !== "Enter" || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
                const otro = document.querySelector<HTMLInputElement>(
                  `input[aria-label="Importe del medio ${i + 2}"]`,
                );
                if (!otro) return;
                e.preventDefault();
                otro.focus();
              }}
              data-foco={i === 0 ? "parte" : undefined}
              placeholder="0"
              className="tabular h-11 w-28 rounded-lg border border-linea bg-background px-2.5 text-right text-base"
            />
            {partes.length > 2 && (
              <button
                type="button"
                onClick={() => onPartes(partes.filter((_, j) => j !== i))}
                className="h-11 shrink-0 rounded-lg border border-linea px-3 text-base font-medium text-muted-foreground hover:bg-hundida"
              >
                Sacar
              </button>
            )}
          </div>
          {(parte.medio === "debito" || parte.medio === "credito") && (
            <div className="grid grid-cols-4 gap-2">
              <CampoDeTarjeta rotulo="Tarjeta">
              <input
                value={parte.tarjeta}
                onChange={(e) =>
                  onPartes(
                    partes.map((p, j) =>
                      j === i ? { ...p, tarjeta: e.target.value } : p,
                    ),
                  )
                }
                placeholder="Visa, Master…"
                className="h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
              />
              </CampoDeTarjeta>
              <CampoDeTarjeta rotulo="Lote">
              <input
                value={parte.nroLote}
                onChange={(e) =>
                  onPartes(
                    partes.map((p, j) =>
                      j === i ? { ...p, nroLote: e.target.value } : p,
                    ),
                  )
                }
                inputMode="numeric"
                aria-invalid={(loteObligatorio && importeDelCampo(parte.importe) > 0 && !parte.nroLote.trim()) || undefined}
                className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
              />
              </CampoDeTarjeta>
              <CampoDeTarjeta rotulo="Cupón">
              <input
                value={parte.nroCupon}
                onChange={(e) =>
                  onPartes(
                    partes.map((p, j) =>
                      j === i ? { ...p, nroCupon: e.target.value } : p,
                    ),
                  )
                }
                inputMode="numeric"
                aria-invalid={(loteObligatorio && importeDelCampo(parte.importe) > 0 && !parte.nroCupon.trim()) || undefined}
                className="tabular h-11 w-full min-w-0 rounded-lg border border-linea bg-background px-2.5 text-base"
              />
              </CampoDeTarjeta>
              {/* Las cuotas de este renglón, solo si es crédito. */}
              {parte.medio === "credito" ? (
                <select
                  value={parte.cuotas}
                  onChange={(e) =>
                    onPartes(
                      partes.map((p, j) =>
                        j === i
                          ? { ...p, cuotas: Number(e.target.value) }
                          : p,
                      ),
                    )
                  }
                  className="h-11 rounded-lg border border-linea bg-background px-2.5 text-base"
                >
                  {CUOTAS.map((n) => (
                    <option key={n} value={n}>
                      {n === 1 ? "1 pago" : `${n} cuotas`}
                    </option>
                  ))}
                </select>
              ) : (
                <span />
              )}
            </div>
          )}
          {parte.medio === "cheque" && (
            <CamposDeCheque
              valor={parte.cheque ?? CHEQUE_VACIO}
              onCambio={(c) =>
                onPartes(partes.map((p, k) => (k === i ? { ...p, cheque: c } : p)))
              }
            />
          )}
        </div>
      ))}

      {/* Lo que falta repartir, debajo de los importes y adentro de la
          tarjeta: al lado de los botones se salía del borde (M2S2-128). */}
      <p
        // La palabra en la letra del texto y el importe en la de las cifras.
        className={`text-right text-sm font-semibold ${
          Math.abs(restante) > 0.01 ? "text-destructive" : "text-saldo-favor"
        }`}
      >
        {Math.abs(restante) > 0.01 ? (
          <>
            {restante > 0 ? "Faltan " : "Sobran "}
            <span className="tabular">{formatearMonto(Math.abs(restante))}</span>
          </>
        ) : (
          "Cierra justo"
        )}
      </p>
      <div className="flex flex-wrap items-center gap-2 pt-1">
        <div className="flex flex-wrap gap-2">
          {partes.length < 4 && (
            <button
              type="button"
              onClick={() =>
                onPartes([
                  ...partes,
                  {
                    medio: "efectivo",
                    importe: "",
                    nroLote: "",
                    nroCupon: "",
                    tarjeta: "",
                    cuotas: 1,
                  },
                ])
              }
              className="inline-flex h-11 items-center rounded-lg border border-linea px-3.5 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
            >
              + Otro pago
            </button>
          )}
          {/* «Mitad y mitad» es lo que dice el cliente: sin hacer la cuenta
              de cabeza con él delante (E-03). Solo con dos pagos. */}
          {partes.length === 2 && total > 0 && (
            <button
              type="button"
              onClick={() => {
                const [a, b] = mitadYMitad(total);
                onPartes(partes.map((p, j) => ({ ...p, importe: importeParaElCampo(j === 0 ? a : b) })));
              }}
              className="inline-flex h-11 items-center rounded-lg border border-linea px-3.5 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
            >
              Mitad y mitad
            </button>
          )}
          <button
            type="button"
            onClick={() => onPartes(null)}
            className="inline-flex h-11 items-center rounded-lg border border-linea px-3.5 text-base font-medium text-muted-foreground hover:bg-hundida hover:text-foreground"
          >
            Un solo medio
          </button>
        </div>
      </div>

    </div>
  );
}

/** Un campo de la tarjeta con su rótulo arriba, chico. */
function CampoDeTarjeta({ rotulo, children }: { rotulo: string; children: React.ReactNode }) {
  return (
    <label className="block min-w-0">
      <span className="block pb-0.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground">{rotulo}</span>
      {children}
    </label>
  );
}
