"use client";

import { useId, useState, useEffect } from "react";
import { Plus, Trash2 } from "lucide-react";
import { formatearMonto, importeParaElCampo, parsearImporte } from "@/lib/formato";
import { NOMBRE_DEL_MEDIO, esCheque, type MedioDeCobro } from "@/lib/cobros/partes";
import { CampoFecha } from "@/components/ui/campo-fecha";
import { revisarNumeroDeCheque, tieneLetras as conLetras } from "@/lib/cheques/numero";

import { boton } from "@/components/ui/boton";
/**
 * Con qué paga el cliente, renglón por renglón.
 *
 * Es el mismo componente en la ficha del cliente, en el cobro de una factura y
 * en el mostrador. Antes cada pantalla tenía su versión —la factura con un
 * solo medio y un texto libre de «referencia», la ficha con un importe y
 * nada más— y un cliente que pagaba con dos cheques y efectivo no se podía
 * cargar en ningún lado tal como pagó.
 *
 * Cada cheque pide banco, número y fecha de pago: es como se lo encuentra en
 * el banco (nota de la clienta del 30/9/2026) y lo que sale impreso en el
 * recibo. Las partes viajan como JSON en un campo oculto, `nombre`; el
 * servidor las lee con `leerPartes`.
 *
 * Se recorre entero con Enter, por `EnterAvanza` del panel: cada renglón nuevo
 * arranca con lo que falta, que es casi siempre lo que se va a cobrar.
 */

type Renglon = {
  clave: number;
  medio: MedioDeCobro;
  importe: string;
  referencia: string;
  banco: string;
  numero: string;
  fechaPago: string;
  librador: string;
  /** El impuesto de una retención sufrida; el certificado va en la referencia. */
  impuesto: string;
};

/** Los impuestos de una retención sufrida, como se escriben (M2S3-061). */
const IMPUESTOS = [
  { valor: "ganancias", texto: "Ganancias" },
  { valor: "iva", texto: "IVA" },
  { valor: "iibb", texto: "IIBB" },
  { valor: "suss", texto: "SUSS" },
];

const MEDIOS_POR_OMISION: MedioDeCobro[] = [
  "efectivo",
  "transferencia",
  "deposito",
  "cheque",
  "echeq",
  "tarjeta_debito",
  "tarjeta_credito",
];

/** Qué pide cada medio además del importe. */
function pideReferencia(medio: MedioDeCobro): string | null {
  if (medio === "transferencia" || medio === "deposito") return "N° de operación";
  if (medio === "tarjeta_debito" || medio === "tarjeta_credito") return "Lote y cupón";
  if (medio === "mercado_pago") return "N° de operación";
  if (medio === "retencion") return "N° de certificado";
  return null;
}

let siguienteClave = 1;

function renglonNuevo(medio: MedioDeCobro, importe: number): Renglon {
  return {
    clave: siguienteClave++,
    medio,
    importe: importe > 0 ? importeParaElCampo(importe) : "",
    referencia: "",
    banco: "",
    numero: "",
    fechaPago: "",
    librador: "",
    impuesto: "iibb",
  };
}

/**
 * Los medios que se cobran por el importe justo: el efectivo da vuelto y la
 * tarjeta se pasa por lo que falta. Un cheque, una transferencia o un
 * depósito ya vienen hechos por su importe.
 */
export const MEDIOS_PARTIBLES: MedioDeCobro[] = ["efectivo", "tarjeta_debito", "tarjeta_credito", "mercado_pago"];

export function CobroMultimedio({
  aCobrar,
  nombre = "partes",
  medios = MEDIOS_POR_OMISION,
  medioInicial = "efectivo",
  circuito = "blanco",
  onTotal,
  onEfectivo,
  onPartibles,
  deMasAFavor = false,
  delCliente = false,
}: {
  /** Lo que se espera cobrar. Es lo que se propone en el primer renglón. */
  aCobrar: number;
  nombre?: string;
  medios?: MedioDeCobro[];
  medioInicial?: MedioDeCobro;
  /** En el circuito B no se ofrece el e-Cheq: queda a nombre de la empresa. */
  circuito?: "blanco" | "negro";
  /** Lo que suman los renglones, cada vez que cambia. */
  onTotal?: (total: number) => void;
  /** Si algún renglón es efectivo, cada vez que cambia: el efectivo pide caja. */
  onEfectivo?: (hay: boolean) => void;
  /**
   * Si algún renglón se puede cobrar justo (efectivo, débito, crédito):
   * lo de más de esos es vuelto, no queda a favor (Go, topeDelCobro).
   */
  onPartibles?: (hay: boolean) => void;
  /**
   * Lo de más queda a favor (el cobro desde la ficha, el pedido con cliente
   * pagado con un cheque): se dice así y en amarillo, no en rojo como un
   * error al lado del botón «Dejar $ X a favor».
   */
  deMasAFavor?: boolean;
  /** Lo llena el cliente en Mi cuenta: las etiquetas le hablan a él (H217). */
  delCliente?: boolean;
}) {
  const id = useId();
  const [renglones, setRenglones] = useState<Renglon[]>(() => [
    renglonNuevo(medioInicial, aCobrar),
  ]);
  /** El renglón recién agregado recibe el foco: «Otro medio» y se sigue tipeando. */
  const [recienAgregado, setRecienAgregado] = useState<number | null>(null);
  /** Los renglones de cheque que se quisieron registrar sin fecha. */
  const [sinFecha, setSinFecha] = useState<number[]>([]);

  const disponibles = medios.filter((m) => !(m === "echeq" && circuito === "negro"));
  const total = renglones.reduce((s, r) => s + (parsearImporte(r.importe) || 0), 0);
  const diferencia = Math.round((aCobrar - total) * 100) / 100;
  useEffect(() => {
    onTotal?.(total);
  }, [total, onTotal]);
  const hayEfectivo = renglones.some((r) => r.medio === "efectivo");
  useEffect(() => {
    onEfectivo?.(hayEfectivo);
  }, [hayEfectivo, onEfectivo]);
  const hayPartibles = renglones.some((r) => MEDIOS_PARTIBLES.includes(r.medio));
  useEffect(() => {
    onPartibles?.(hayPartibles);
  }, [hayPartibles, onPartibles]);

  function cambiar(clave: number, campo: keyof Renglon, valor: string) {
    setRenglones((prev) => prev.map((r) => (r.clave === clave ? { ...r, [campo]: valor } : r)));
  }

  function agregar() {
    // El renglón nuevo propone lo que falta y un cheque, que es lo más común
    // cuando se parte un pago.
    const nuevo = renglonNuevo(
      disponibles.includes("cheque") ? "cheque" : disponibles[0]!,
      Math.max(diferencia, 0),
    );
    setRenglones((prev) => [...prev, nuevo]);
    setRecienAgregado(nuevo.clave);
  }

  function quitar(clave: number) {
    setRenglones((prev) => (prev.length > 1 ? prev.filter((r) => r.clave !== clave) : prev));
  }

  // Lo que viaja al servidor: el mismo formato que lee `leerPartes`.
  const serializado = JSON.stringify(
    renglones.map((r) => ({
      medio: r.medio,
      importe: r.importe,
      referencia: r.referencia || null,
      ...(r.medio === "retencion" ? { impuesto: r.impuesto } : {}),
      cheque: esCheque(r.medio)
        ? { numero: r.numero, banco: r.banco, librador: r.librador || null, fechaPago: r.fechaPago }
        : null,
    })),
  );

  return (
    <div className="space-y-3">
      <input type="hidden" name={nombre} value={serializado} />

      <ul className="space-y-2.5">
        {renglones.map((r, i) => {
          const referencia = pideReferencia(r.medio);
          return (
            <li key={r.clave} className="tarjeta-hundida space-y-2.5 rounded-xl p-3">
              <div className="flex flex-wrap items-end gap-2.5">
                <label className="min-w-40 flex-1 text-sm text-muted-foreground">
                  {renglones.length > 1 ? `Medio ${i + 1}` : delCliente ? "¿Con qué pagás?" : "Con qué paga"}
                  <select
                    autoFocus={r.clave === recienAgregado}
                    value={r.medio}
                    onChange={(e) => cambiar(r.clave, "medio", e.target.value)}
                    className="mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base text-foreground"
                  >
                    {disponibles.map((m) => (
                      <option key={m} value={m}>
                        {NOMBRE_DEL_MEDIO[m]}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="w-40 text-sm text-muted-foreground">
                  Importe
                  <input
                    value={r.importe}
                    onChange={(e) => cambiar(r.clave, "importe", e.target.value)}
                    // Al salir, con los miles como la suma de abajo: «500000»
                    // quedaba al lado de «Suma $ 800.000» (M3S1-044).
                    onBlur={(e) => {
                      const n = parsearImporte(e.target.value);
                      if (n && n > 0) {
                        const prolijo = importeParaElCampo(n);
                        if (prolijo !== e.target.value) cambiar(r.clave, "importe", prolijo);
                      }
                    }}
                    inputMode="decimal"
                    required
                    aria-label={`Importe del medio ${i + 1}`}
                    className="tabular mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-right text-base text-foreground"
                  />
                </label>
                {renglones.length > 1 && (
                  <button
                    type="button"
                    onClick={() => quitar(r.clave)}
                    aria-label={`Quitar el medio ${i + 1}`}
                    className="flex h-11 w-11 items-center justify-center rounded-lg border border-linea text-muted-foreground transition-colors hover:text-destructive"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                )}
              </div>

              {esCheque(r.medio) && (
                <div className="grid gap-2.5 sm:grid-cols-[1.3fr_1fr_0.9fr]">
                  <label className="text-sm text-muted-foreground">
                    Banco
                    <input
                      value={r.banco}
                      onChange={(e) => cambiar(r.clave, "banco", e.target.value)}
                      required
                      list={`${id}-bancos`}
                      className="mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground"
                    />
                  </label>
                  {/* Con una letra («E0055502») se marca en el campo: el cobro
                      no se registraba y el aviso quedaba lejos, abajo (mes 23). */}
                  <label className={`text-sm ${conLetras(r.numero) ? "font-semibold text-saldo-debe" : "text-muted-foreground"}`}>
                    N° de cheque
                    <input
                      value={r.numero}
                      onChange={(e) => cambiar(r.clave, "numero", e.target.value)}
                      required
                      inputMode="numeric"
                      aria-invalid={conLetras(r.numero) || undefined}
                      title={conLetras(r.numero) ? (revisarNumeroDeCheque(r.numero) ?? undefined) : undefined}
                      className={`tabular mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground ${
                        conLetras(r.numero) ? "ring-2 ring-saldo-debe" : ""
                      }`}
                    />
                  </label>
                  {/* Vacía al registrar, se marca: «Registrar» no hacía nada y no
                      decía qué faltaba (M2S1-057). */}
                  <label className={`text-sm ${sinFecha.includes(r.clave) && !r.fechaPago ? "font-semibold text-saldo-debe" : "text-muted-foreground"}`}>
                    Fecha de pago
                    <CampoFecha
                      value={r.fechaPago}
                      onChange={(e) => cambiar(r.clave, "fechaPago", e.target.value)}
                      onInvalid={() => setSinFecha((p) => (p.includes(r.clave) ? p : [...p, r.clave]))}
                      required
                      aria-invalid={(sinFecha.includes(r.clave) && !r.fechaPago) || undefined}
                      className={`tabular mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground ${
                        sinFecha.includes(r.clave) && !r.fechaPago ? "ring-2 ring-saldo-debe" : ""
                      }`}
                    />
                  </label>
                  <label className="text-sm text-muted-foreground sm:col-span-3">
                    Librador <span className="font-normal">{delCliente ? "(si no sos vos)" : "(si no es el cliente)"}</span>
                    <input
                      value={r.librador}
                      onChange={(e) => cambiar(r.clave, "librador", e.target.value)}
                      className="mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground"
                    />
                  </label>
                </div>
              )}

              {/* La retención sufrida: el impuesto y el certificado, como el
                  papel que entrega el cliente (M2S1-093). */}
              {r.medio === "retencion" && (
                <div className="grid grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] gap-2.5">
                  <label className="text-sm text-muted-foreground">
                    Impuesto
                    <select
                      value={r.impuesto}
                      onChange={(e) => cambiar(r.clave, "impuesto", e.target.value)}
                      className="mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-2.5 text-base text-foreground"
                    >
                      {IMPUESTOS.map((x) => (
                        <option key={x.valor} value={x.valor}>
                          {x.texto}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="text-sm text-muted-foreground">
                    N° de certificado
                    <input
                      value={r.referencia}
                      onChange={(e) => cambiar(r.clave, "referencia", e.target.value)}
                      required
                      maxLength={40}
                      className="tabular mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground"
                    />
                  </label>
                </div>
              )}

              {referencia && r.medio !== "retencion" && (
                <label className="block text-sm text-muted-foreground">
                  {referencia} <span className="font-normal">(opcional)</span>
                  <input
                    value={r.referencia}
                    onChange={(e) => cambiar(r.clave, "referencia", e.target.value)}
                    className="tabular mt-1 block h-11 w-full rounded-lg border border-linea bg-background px-3 text-base text-foreground"
                  />
                </label>
              )}
            </li>
          );
        })}
      </ul>

      <datalist id={`${id}-bancos`}>
        {BANCOS_FRECUENTES.map((b) => (
          <option key={b} value={b} />
        ))}
      </datalist>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          onClick={agregar}
          className={boton({ tono: "secundario" })}
        >
          <Plus className="h-4 w-4" />
          {disponibles.every(esCheque) ? "Otro cheque" : "Otro medio"}
        </button>
        <p className="tabular text-base" aria-live="polite">
          Suma <strong>{formatearMonto(total)}</strong>
          {aCobrar > 0 && Math.abs(diferencia) >= 0.01 && (
            <span
              className={
                diferencia > 0
                  ? "text-muted-foreground"
                  : deMasAFavor
                    ? "estado-espera font-semibold"
                    : "estado-problema font-semibold"
              }
            >
              {" · "}
              {diferencia > 0
                ? // Un pago a cuenta es válido: lo que no se cobra queda debiendo, no «falta».
                  `quedan ${formatearMonto(diferencia)} por cobrar`
                : deMasAFavor
                  ? `le quedan ${formatearMonto(-diferencia)} a favor`
                  : `${formatearMonto(-diferencia)} más de lo que debe`}
            </span>
          )}
        </p>
      </div>
    </div>
  );
}

/**
 * Los bancos que más aparecen en Mar del Plata, como sugerencia.
 *
 * Es una lista para escribir menos, no un catálogo cerrado: el campo acepta
 * cualquier banco. Escribirlos siempre igual es lo que hace que el control de
 * cheques repetidos los reconozca.
 */
const BANCOS_FRECUENTES = [
  "Banco Nación",
  "Banco Provincia",
  "Banco Galicia",
  "Banco Santander",
  "BBVA",
  "Banco Macro",
  "Banco Credicoop",
  "Banco Hipotecario",
  "Banco Patagonia",
  "Banco Supervielle",
  "Banco Ciudad",
  "ICBC",
  "HSBC",
  "Brubank",
];
