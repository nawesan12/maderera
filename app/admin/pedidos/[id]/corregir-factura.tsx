"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Building2, Loader2, Pencil, User } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { boton } from "@/components/ui/boton";
import {
  CONDICIONES_CON_CUIT,
  FACTURA_VACIA,
  PROVINCIAS,
  cuitMientrasSeEscribe,
  validarFactura,
  type CampoDeFactura,
  type CondicionConCuit,
  type DatosDeFactura,
} from "@/lib/checkout/factura";
import { formatearCuit } from "@/lib/formato";
import { corregirFacturaPedida } from "./factura-pedida-actions";

const CONDICION: Record<CondicionConCuit, string> = {
  responsable_inscripto: "Responsable inscripto",
  monotributista: "Monotributista",
  exento: "Exento",
};

const CAMPO = "mt-1 h-11 w-full rounded-lg border border-linea bg-card px-3 text-base";

export interface FacturaPedidaInicial {
  cuit: string;
  condicionIva: string;
  razonSocial: string;
  calle: string;
  localidad: string;
  provincia: string;
  codigoPostal: string;
  email: string;
}

/**
 * Corregir la factura que pidió el pedido antes de facturarlo, o pedirla
 * después de comprar (recorrido de la compra web, 31/12/2026). Los mismos
 * campos y reglas que la compra; Go vuelve a validar.
 */
export function CorregirFactura({ id, inicial }: { id: string; inicial: FacturaPedidaInicial | null }) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [pendiente, empezar] = useTransition();
  const desde = (): DatosDeFactura =>
    inicial?.cuit
      ? {
          tipo: "cuit",
          cuit: formatearCuit(inicial.cuit),
          razonSocial: inicial.razonSocial,
          condicionIva: (CONDICIONES_CON_CUIT as readonly string[]).includes(inicial.condicionIva)
            ? (inicial.condicionIva as CondicionConCuit)
            : "responsable_inscripto",
          calle: inicial.calle,
          localidad: inicial.localidad,
          provincia: inicial.provincia || FACTURA_VACIA.provincia,
          codigoPostal: inicial.codigoPostal,
          email: inicial.email,
        }
      : { ...FACTURA_VACIA, tipo: inicial ? "consumidor_final" : "cuit" };
  const [f, setF] = useState<DatosDeFactura>(desde);
  const [errores, setErrores] = useState<Partial<Record<CampoDeFactura, string>>>({});
  const [error, setError] = useState<string | null>(null);
  const poner = <K extends keyof DatosDeFactura>(k: K, v: DatosDeFactura[K], campo?: CampoDeFactura) => {
    setF((x) => ({ ...x, [k]: v }));
    if (campo) setErrores((e) => ({ ...e, [campo]: undefined }));
  };
  const conCuit = f.tipo === "cuit";

  function guardar() {
    const e = validarFactura(f);
    setErrores(e);
    setError(null);
    const primero = (Object.keys(e) as CampoDeFactura[])[0];
    if (primero) {
      document.getElementById(`corregir-${primero}`)?.focus();
      return;
    }
    empezar(async () => {
      const r = await corregirFacturaPedida(id, f);
      if (r.error) {
        if (r.campo) {
          setErrores({ [r.campo]: r.error });
          document.getElementById(`corregir-${r.campo}`)?.focus();
        } else setError(r.error);
        return;
      }
      toast.success(r.ok ?? "Listo.");
      setAbierto(false);
      router.refresh();
    });
  }

  const campo = (
    nombre: CampoDeFactura,
    etiqueta: string,
    control: React.ReactNode,
    ancho = false,
  ) => (
    <div className={ancho ? "sm:col-span-2" : undefined}>
      <label htmlFor={`corregir-${nombre}`} className="text-sm font-medium">
        {etiqueta}
      </label>
      {control}
      {errores[nombre] && (
        <p id={`corregir-${nombre}-error`} className="mt-1 text-sm font-medium text-saldo-debe">
          {errores[nombre]}
        </p>
      )}
    </div>
  );
  const accesible = (nombre: CampoDeFactura) => ({
    id: `corregir-${nombre}`,
    "aria-invalid": errores[nombre] ? true : undefined,
    "aria-describedby": errores[nombre] ? `corregir-${nombre}-error` : undefined,
  });

  return (
    <>
      <button
        type="button"
        onClick={() => {
          setF(desde());
          setErrores({});
          setError(null);
          setAbierto(true);
        }}
        className={boton({ tono: "secundario" }, "mt-4 w-full sm:w-auto")}
      >
        <Pencil className="h-5 w-5" aria-hidden="true" />
        {inicial?.cuit ? "Corregir los datos" : "Pedir factura a un CUIT"}
      </button>

      <Dialog open={abierto} onOpenChange={(v) => !pendiente && setAbierto(v)}>
        <DialogContent className="max-h-[92dvh] overflow-y-auto sm:max-w-xl" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>Factura del pedido</DialogTitle>
          </DialogHeader>
          <div role="radiogroup" aria-label="Tipo de factura" className="grid grid-cols-2 gap-2.5">
            {(
              [
                { valor: "consumidor_final", texto: "Consumidor final", Icono: User },
                { valor: "cuit", texto: "A un CUIT", Icono: Building2 },
              ] as const
            ).map((o) => (
              <label key={o.valor} className="ficha-opcion flex cursor-pointer items-center gap-2.5 rounded-xl p-3.5 text-base font-semibold">
                <input
                  type="radio"
                  name="corregir-tipo"
                  value={o.valor}
                  checked={f.tipo === o.valor}
                  onChange={() => poner("tipo", o.valor)}
                  className="sr-only"
                />
                <o.Icono className="h-5 w-5 shrink-0 opacity-80" aria-hidden="true" />
                {o.texto}
              </label>
            ))}
          </div>

          {conCuit && (
            <div className="grid gap-4 sm:grid-cols-2">
              {campo(
                "facturaCuit",
                "CUIT",
                <input
                  {...accesible("facturaCuit")}
                  inputMode="numeric"
                  autoComplete="off"
                  value={f.cuit}
                  maxLength={20}
                  onChange={(e) => poner("cuit", cuitMientrasSeEscribe(e.target.value), "facturaCuit")}
                  className={`tabular ${CAMPO}`}
                />,
              )}
              {campo(
                "facturaCondicionIva",
                "Condición frente al IVA",
                <select
                  {...accesible("facturaCondicionIva")}
                  value={f.condicionIva}
                  onChange={(e) => poner("condicionIva", e.target.value as CondicionConCuit, "facturaCondicionIva")}
                  className={CAMPO}
                >
                  {CONDICIONES_CON_CUIT.map((c) => (
                    <option key={c} value={c}>
                      {CONDICION[c]}
                    </option>
                  ))}
                </select>,
              )}
              {campo(
                "facturaRazonSocial",
                "Razón social",
                <input
                  {...accesible("facturaRazonSocial")}
                  value={f.razonSocial}
                  maxLength={160}
                  onChange={(e) => poner("razonSocial", e.target.value, "facturaRazonSocial")}
                  className={CAMPO}
                />,
                true,
              )}
              {campo(
                "facturaCalle",
                "Domicilio fiscal",
                <input
                  {...accesible("facturaCalle")}
                  value={f.calle}
                  maxLength={160}
                  onChange={(e) => poner("calle", e.target.value, "facturaCalle")}
                  className={CAMPO}
                />,
                true,
              )}
              {campo(
                "facturaLocalidad",
                "Localidad",
                <input
                  {...accesible("facturaLocalidad")}
                  value={f.localidad}
                  maxLength={80}
                  onChange={(e) => poner("localidad", e.target.value, "facturaLocalidad")}
                  className={CAMPO}
                />,
              )}
              {campo(
                "facturaProvincia",
                "Provincia",
                <select
                  {...accesible("facturaProvincia")}
                  value={f.provincia}
                  onChange={(e) => poner("provincia", e.target.value, "facturaProvincia")}
                  className={CAMPO}
                >
                  {PROVINCIAS.map((p) => (
                    <option key={p} value={p}>
                      {p}
                    </option>
                  ))}
                </select>,
              )}
              {campo(
                "facturaCodigoPostal",
                "Código postal",
                <input
                  {...accesible("facturaCodigoPostal")}
                  value={f.codigoPostal}
                  maxLength={10}
                  onChange={(e) => poner("codigoPostal", e.target.value.toUpperCase(), "facturaCodigoPostal")}
                  className={`tabular ${CAMPO}`}
                />,
              )}
              {campo(
                "facturaEmail",
                "Correo para la factura",
                <input
                  {...accesible("facturaEmail")}
                  type="email"
                  inputMode="email"
                  value={f.email}
                  maxLength={160}
                  onChange={(e) => poner("email", e.target.value, "facturaEmail")}
                  className={CAMPO}
                />,
              )}
            </div>
          )}

          {error && (
            <p role="alert" className="text-base font-medium text-saldo-debe">
              {error}
            </p>
          )}
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <button
              type="button"
              disabled={pendiente}
              onClick={() => setAbierto(false)}
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              Volver
            </button>
            <button type="button" disabled={pendiente} onClick={guardar} className={boton({ tamano: "grande" })}>
              {pendiente && <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />}
              Guardar
            </button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
