"use client";

import { useActionState, useState, useTransition } from "react";
import { Confirmar } from "@/components/admin/confirmar";
import {
  ArrowRightLeft,
  Banknote,
  Ellipsis,
  FileDigit,
  FileText,
  HandCoins,
  Handshake,
  Loader2,
  Plus,
  Trash2,
} from "lucide-react";
import { Hoja, Opciones, Seccion } from "@/components/admin/formulario";
import {
  borrarCondicion,
  guardarCondicion,
  guardarConvenios,
  type EstadoCondicion,
} from "./condiciones-actions";

const inicial: EstadoCondicion = {};

const MODALIDADES: Record<string, string> = {
  transferencia: "Transferencia",
  cheque: "Cheque",
  echeq: "e-Cheq",
  efectivo: "Efectivo",
  otro: "Otra",
};

const OPCIONES_MODALIDAD = [
  {
    valor: "transferencia",
    texto: MODALIDADES.transferencia,
    icono: ArrowRightLeft,
  },
  { valor: "cheque", texto: MODALIDADES.cheque, icono: FileText },
  { valor: "echeq", texto: MODALIDADES.echeq, icono: FileDigit },
  { valor: "efectivo", texto: MODALIDADES.efectivo, icono: Banknote },
  { valor: "otro", texto: MODALIDADES.otro, icono: Ellipsis },
];

export interface CondicionUI {
  id: string;
  modalidad: string;
  plazoDias: number;
  bonificacionPct: string;
  detalle: string | null;
}

/**
 * Las condiciones comerciales del proveedor, por escrito.
 *
 * Cada renglón es una forma de pagarle y qué da a cambio: "transferencia a
 * 30 días, 5 % de bonificación". El texto de convenios queda para lo pactado
 * que no entra en una fila.
 */
export function CondicionesDelProveedor({
  supplierId,
  condiciones,
  convenios,
  diasPago,
}: {
  supplierId: string;
  condiciones: CondicionUI[];
  convenios: string | null;
  /** El plazo de la ficha: una condición nueva arranca en él. */
  diasPago: number;
}) {
  const [borrando, empezarBorrado] = useTransition();
  // El tacho pide confirmar: pegado a la condición, en el teléfono se tocaba
  // sin querer y la condición pactada desaparecía (M2S2-082, M3S4-022).
  const [aBorrar, setABorrar] = useState<CondicionUI | null>(null);
  const describir = (c: CondicionUI) =>
    `${MODALIDADES[c.modalidad] ?? c.modalidad} ${c.plazoDias === 0 ? "contado" : `a ${c.plazoDias} días`}`;

  return (
    <Hoja>
      <Seccion titulo="Condiciones comerciales" icono={HandCoins} columnas={1}>
        {condiciones.length > 0 && (
          <ul className="divide-y divide-linea-tenue">
            {condiciones.map((c) => (
              <li
                key={c.id}
                className="flex flex-wrap items-center gap-3 py-2.5"
              >
                <span className="min-w-0 flex-1 text-base">
                  <strong>{MODALIDADES[c.modalidad] ?? c.modalidad}</strong>
                  {" · "}
                  {c.plazoDias === 0 ? "contado" : `a ${c.plazoDias} días`}
                  {Number(c.bonificacionPct) > 0 && (
                    <span className="font-medium text-saldo-favor">
                      {" "}
                      · {Number(c.bonificacionPct)}% de bonificación
                    </span>
                  )}
                  {c.detalle && (
                    <span className="block text-sm text-muted-foreground">
                      {c.detalle}
                    </span>
                  )}
                </span>
                <button
                  type="button"
                  disabled={borrando}
                  onClick={() => setABorrar(c)}
                  aria-label={`Borrar la condición ${describir(c)}`}
                  className="h-11 w-11 rounded-lg text-muted-foreground transition-colors hover:bg-hundida hover:text-saldo-debe disabled:opacity-50"
                >
                  <Trash2 className="mx-auto h-4 w-4" />
                </button>
              </li>
            ))}
          </ul>
        )}
        <Confirmar
          abierto={aBorrar !== null}
          alCerrar={() => setABorrar(null)}
          titulo={aBorrar ? `Borrar «${describir(aBorrar)}»` : ""}
          detalle="La condición deja de figurar en la ficha."
          confirmar="Borrar"
          cancelar="Volver"
          peligro
          pendiente={borrando}
          alConfirmar={() =>
            empezarBorrado(async () => {
              if (aBorrar) await borrarCondicion(aBorrar.id, supplierId);
              setABorrar(null);
            })
          }
        />

        <AltaDeCondicion supplierId={supplierId} diasPago={diasPago} />
      </Seccion>

      <Seccion titulo="Convenios" icono={Handshake} columnas={1}>
        <EditorDeConvenios supplierId={supplierId} inicial={convenios ?? ""} />
      </Seccion>
    </Hoja>
  );
}

/*
 * La alta, plegada detrás de un botón (mes simulado, H008): abierta, su
 * «Plazo (días)» en 0 se leía como un segundo plazo que contradecía el de la
 * ficha. Arranca en el plazo de la ficha.
 */
function AltaDeCondicion({ supplierId, diasPago }: { supplierId: string; diasPago: number }) {
  const [abierta, setAbierta] = useState(false);
  // Agregada, el formulario se cierra y vuelve «Sumar una condición»
  // (M2S2-082): quedaba abierto y el botón desaparecía.
  const [estado, guardar, guardando] = useActionState(async (previo: EstadoCondicion, datos: FormData) => {
    const r = await guardarCondicion(previo, datos);
    if (r.ok) setAbierta(false);
    return r;
  }, inicial);

  if (!abierta) {
    return (
      <button
        type="button"
        onClick={() => setAbierta(true)}
        className="tarjeta-hundida inline-flex h-11 w-fit items-center gap-1.5 rounded-xl px-4 text-base font-medium"
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Sumar una condición
      </button>
    );
  }

  return (
    <form
      action={guardar}
      className="grid gap-x-5 gap-y-5 border-t border-linea-tenue pt-5 first:border-t-0 first:pt-0 md:grid-cols-2"
    >
      <input type="hidden" name="supplierId" value={supplierId} />

      <div className="space-y-1 md:col-span-2">
        <span className="text-sm font-medium">Modalidad</span>
        <Opciones
          nombre="modalidad"
          opciones={OPCIONES_MODALIDAD}
          defecto="transferencia"
          columnas={3}
        />
      </div>

      <label className="block">
        <span className="text-sm font-medium">Plazo (días)</span>
        <input
          name="plazoDias"
          type="number"
          min="0"
          max="365"
          defaultValue={String(diasPago)}
          className="tabular mt-1 h-11 w-full rounded-lg border bg-background px-3 text-right text-base"
        />
      </label>

      <label className="block">
        <span className="text-sm font-medium">Bonifica %</span>
        <input
          name="bonificacionPct"
          inputMode="decimal"
          placeholder="0"
          className="tabular mt-1 h-11 w-full rounded-lg border bg-background px-3 text-right text-base"
        />
      </label>

      <label className="block md:col-span-2">
        <span className="text-sm font-medium">Detalle</span>
        <input
          name="detalle"
          placeholder="Topes, desde qué monto, qué banco"
          className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
        />
      </label>

      <div className="flex flex-wrap items-center gap-3 md:col-span-2">
        <button
          type="submit"
          disabled={guardando}
          className="inline-flex h-11 items-center gap-2 rounded-lg bg-accion px-4 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          Agregar
        </button>
        <button
          type="button"
          onClick={() => setAbierta(false)}
          className="tarjeta-hundida inline-flex h-11 items-center rounded-lg px-4 text-base font-medium"
        >
          Volver
        </button>

        {estado.error && (
          <p role="alert" className="text-base text-destructive">{estado.error}</p>
        )}
      </div>
    </form>
  );
}

function EditorDeConvenios({
  supplierId,
  inicial: valorInicial,
}: {
  supplierId: string;
  inicial: string;
}) {
  const [texto, setTexto] = useState(valorInicial);
  const [aviso, setAviso] = useState<string | null>(null);
  const [guardando, empezar] = useTransition();

  return (
    <div>
      <label className="block">
        <span className="sr-only">Convenios</span>
        <textarea
          value={texto}
          onChange={(e) => setTexto(e.target.value)}
          rows={3}
          placeholder="Lo pactado que no entra en una fila: precios sostenidos, flete, exclusividades."
          className="w-full rounded-lg border bg-background px-3 py-2 text-base"
        />
      </label>
      <div className="mt-2 flex items-center gap-3">
        <button
          type="button"
          disabled={guardando || texto === valorInicial}
          onClick={() =>
            empezar(async () => {
              const r = await guardarConvenios(supplierId, texto);
              setAviso(r.error ?? r.ok ?? null);
            })
          }
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted disabled:opacity-50"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          Guardar
        </button>
        {aviso && <p role="status" className="text-sm text-muted-foreground">{aviso}</p>}
      </div>
    </div>
  );
}
