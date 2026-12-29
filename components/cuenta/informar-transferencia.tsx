"use client";

import { useActionState, useState, useTransition, type FormEvent } from "react";
import { AlertCircle, Check, Loader2, Upload } from "lucide-react";
import { subirComprobante, type EstadoPago } from "@/app/(public)/pago-actions";
import type { DatosParaTransferir } from "@/lib/dal/pagos";
import { DatosBancarios } from "@/components/pagos/datos-bancarios";
import { CampoArchivo } from "@/components/campo-archivo";
import { sinRomper } from "@/lib/acciones/sin-romper";
import { BotonWhatsapp } from "@/components/whatsapp/boton";

import { boton } from "@/components/ui/boton";
import { Input } from "@/components/ui/input";
import { formatearPrecio, importeDelCampo, importeParaElCampo } from "@/lib/formato";
import { topeDeLoInformado } from "@/lib/pagos/tope";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import type { PAGO, TextosDe } from "@/lib/sitio/editables/compra";
const inicial: EstadoPago = {};
const subir = sinRomper(subirComprobante);

/**
 * «Informar el pago» de un pedido por transferencia, en Mi cuenta.
 *
 * El cliente sin cuenta corriente no tenía dónde subir el comprobante de su
 * pedido: la tarjeta decía «te pasamos los datos por WhatsApp» y nada más
 * (mes simulado, H387). Es el mismo camino que la página del pedido
 * (`subirComprobante`): la sesión del dueño autoriza, sin token.
 *
 * El formulario se manda con `onSubmit` y no con `action`: con `action`,
 * React lo vacía al volver, y un error se llevaba el archivo elegido (H076).
 */
export function InformarTransferencia({
  numero,
  banco,
  pedirDatos,
  falta,
  textos,
}: {
  numero: string;
  banco: DatosParaTransferir | null;
  /**
   * WhatsApp para pedir la cuenta cuando la casa no cargó los datos
   * bancarios: sin esto el cliente no tenía adónde transferir (mes simulado).
   */
  pedirDatos: string;
  /**
   * Lo que falta, para proponerlo en «¿Cuánto transferiste?». Sin el campo,
   * el comprobante iba siempre por lo que falta y lo de más no quedaba en
   * ningún lado (la página del pedido ya lo tenía). Null sin «ver precios»:
   * Go lo toma por lo que falta.
   */
  falta: number | null;
  textos: Pick<TextosDe<typeof PAGO>, "cuanto" | "cuantoAyuda" | "tope">;
}) {
  const [estado, accion] = useActionState(subir, inicial);
  const [enviando, empezar] = useTransition();
  const [fueraDelTope, setFueraDelTope] = useState<string | null>(null);

  function enviar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const datos = new FormData(e.currentTarget);
    // Más que el tope lo carga la casa (Go lo frena igual): se avisa antes
    // de subir el archivo.
    if (falta !== null && falta > 0) {
      const tope = topeDeLoInformado(falta);
      const fuera = importeDelCampo(String(datos.get("monto") ?? "")) > tope + 0.005;
      setFueraDelTope(fuera ? rellenar(textos.tope, { monto: formatearPrecio(tope) }) : null);
      if (fuera) return;
    }
    empezar(() => accion(datos));
  }
  const error = fueraDelTope ?? estado.error;

  if (estado.ok) {
    return (
      <p className="estado-ok mt-3 flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] p-3 text-sm">
        <Check className="mt-0.5 h-4 w-4 shrink-0" />
        {estado.ok}
      </p>
    );
  }

  return (
    <div className="mt-3 space-y-3">
      {!banco && (
        <BotonWhatsapp enlace={pedirDatos} variante="secundario" className="w-full">
          Pedir los datos de la cuenta
        </BotonWhatsapp>
      )}
      {banco && (
        <DatosBancarios banco={banco} />
      )}

      <form onSubmit={enviar} className="space-y-3">
        <input type="hidden" name="numero" value={numero} />
        {falta !== null && falta > 0 && (
          <div>
            <label className="block text-sm font-medium" htmlFor={`monto-${numero}`}>
              {textos.cuanto}
            </label>
            <Input
              id={`monto-${numero}`}
              name="monto"
              inputMode="decimal"
              autoComplete="off"
              defaultValue={importeParaElCampo(falta)}
              aria-describedby={`monto-ayuda-${numero}`}
              aria-invalid={fueraDelTope ? true : undefined}
              className="tabular mt-1.5 h-12 text-base"
            />
            <p id={`monto-ayuda-${numero}`} className="mt-1 text-sm text-muted-foreground">
              {textos.cuantoAyuda}
            </p>
          </div>
        )}
        <label
          className="block text-sm font-medium"
          htmlFor={`comprobante-${numero}`}
        >
          Comprobante
        </label>
        <CampoArchivo
          id={`comprobante-${numero}`}
          name="comprobante"
          accept="image/jpeg,image/png,image/webp,application/pdf"
          required
        />
        {error && (
          <p
            role="alert"
            className="estado-problema flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] p-3 text-sm"
          >
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            {error}
          </p>
        )}
        <button
          type="submit"
          disabled={enviando}
          className={boton({ tamano: "grande" }, "w-full")}
        >
          {enviando ? (
            <Loader2 className="h-4 w-4 animate-spin" />
          ) : (
            <Upload className="h-4 w-4" />
          )}
          Informar el pago
        </button>
      </form>
    </div>
  );
}
