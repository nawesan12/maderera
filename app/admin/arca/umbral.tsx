"use client";

import { useState, useTransition } from "react";
import { Loader2 } from "lucide-react";
import { formatearMonto, importeDelCampo, importeIlegible, importeParaElCampo } from "@/lib/formato";
import { guardarUmbralConsumidorFinal } from "../facturacion/actions";

/**
 * Desde cuánto una factura B pide el DNI o CUIT del comprador (casos, 45).
 *
 * ARCA lo cambia por resolución y rechaza la B sin documento: el mostrador lo
 * pide antes de cobrar y Go frena la emisión con este mismo número. Cambia
 * sin programador; el de arranque es el de la RG 5700/2025, que confirma el
 * contador.
 */
export function UmbralConsumidorFinal({ monto, arranque }: { monto: number; arranque: number }) {
  const [texto, setTexto] = useState(importeParaElCampo(monto));
  const [guardado, setGuardado] = useState(monto);
  const [guardando, empezar] = useTransition();
  const [aviso, setAviso] = useState<{ ok?: string; error?: string }>({});

  const ilegible = importeIlegible(texto);
  const cambio = !ilegible && importeDelCampo(texto) !== guardado;

  return (
    <div className="tarjeta space-y-3 p-5">
      <label className="block">
        <span className="text-base font-medium">Pedir DNI o CUIT desde</span>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <input
            type="text"
            inputMode="decimal"
            value={texto}
            aria-invalid={ilegible || undefined}
            onChange={(e) => {
              setTexto(e.target.value);
              setAviso({});
            }}
            className="tabular h-12 w-48 rounded-lg border border-linea bg-background px-3 text-right text-lg"
          />
          <button
            type="button"
            disabled={!cambio || guardando}
            onClick={() =>
              empezar(async () => {
                const r = await guardarUmbralConsumidorFinal(texto);
                setAviso(r);
                if (r.ok) setGuardado(importeDelCampo(texto));
              })
            }
            className="inline-flex h-12 items-center gap-2 rounded-lg bg-accion px-5 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-50"
          >
            {guardando && <Loader2 className="h-5 w-5 animate-spin" />}
            Guardar el monto
          </button>
        </div>
      </label>
      {ilegible ? (
        <p role="alert" className="text-base text-saldo-debe">
          No se entiende el importe
        </p>
      ) : aviso.error ? (
        <p role="alert" className="text-base text-saldo-debe">
          {aviso.error}
        </p>
      ) : aviso.ok ? (
        <p className="text-base text-saldo-favor">{aviso.ok}</p>
      ) : (
        guardado !== arranque && (
          <p className="text-base text-muted-foreground">El de la RG 5700/2025 es {formatearMonto(arranque)}</p>
        )
      )}
    </div>
  );
}
