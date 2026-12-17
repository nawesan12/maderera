"use client";

import { useActionState, useRef, useState } from "react";
import { AlertCircle, ArrowLeft, ArrowRight, Check, Loader2 } from "lucide-react";
import { motivoDocumentoInvalido } from "@/lib/cuit";
import { solicitarAcceso, type EstadoSolicitud } from "./actions";

const inicial: EstadoSolicitud = {};

/** Los rubros que acepta Go, en el orden en que se muestran. */
const RUBROS = ["arquitecto", "constructora", "carpintero", "disenador", "woodframer", "instalador", "otro"] as const;

/**
 * Lo que dice el formulario: llega resuelto del servidor y se edita en el
 * panel (Textos y fotos del sitio › Profesionales).
 */
export interface TextosDelFormularioProfesional {
  pasos: [string, string, string];
  nombre: string;
  documento: string;
  documentoAyuda: string;
  empresa: string;
  rubro: string;
  rubros: Record<(typeof RUBROS)[number], string>;
  red: string;
  redEjemplo: string;
  volumen: string;
  volumenEjemplo: string;
  email: string;
  telefono: string;
  mensaje: string;
  seguir: string;
  enviar: string;
  listo: string;
}

/**
 * La solicitud de acceso profesional, en tres pasos (notas del 9/11/2026:
 * «el registro es super poco intuitivo, plano»).
 *
 * Es un solo formulario: los tres pasos están siempre en el DOM y se muestra
 * uno, así la acción recibe todo junto y React no tiene que guardar nada
 * aparte. Cada paso valida lo suyo con la validación del navegador antes de
 * dejar avanzar.
 *
 * Si la acción rechaza, el servidor devuelve lo tipeado y el formulario se
 * rearma con eso (la `key` es el número de intento); vuelve al primer paso,
 * que es donde están los datos que se validan.
 */
export function FormularioProfesional({
  textos,
  emailSugerido,
  nombreSugerido,
  telefonoSugerido,
}: {
  textos: TextosDelFormularioProfesional;
  emailSugerido?: string | null;
  nombreSugerido?: string | null;
  /** El de la cuenta (lo dejó al registrarse): no se pide de nuevo (mes 23). */
  telefonoSugerido?: string | null;
}) {
  const [estado, accion, enviando] = useActionState(solicitarAcceso, inicial);
  const previo = estado.valores;
  // El documento se mira al «Seguir» del primer paso, con el mismo motivo que
  // daría el servidor, debajo del campo (recorrido, M4-072).
  const [errorDocumento, setErrorDocumento] = useState<string | null>(null);
  function documentoOk(form: HTMLFormElement): boolean {
    const tipo = (form.elements.namedItem("documentoTipo") as HTMLSelectElement | null)?.value ?? "cuit";
    const campo = form.elements.namedItem("documentoNumero") as HTMLInputElement | null;
    const motivo = motivoDocumentoInvalido(tipo, campo?.value ?? "");
    setErrorDocumento(motivo);
    if (motivo) campo?.focus();
    return !motivo;
  }

  if (estado.ok) {
    return (
      <div className="py-6 text-center">
        <span className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-brand-green">
          <Check className="h-7 w-7 text-white" strokeWidth={3} />
        </span>
        <p className="text-xl font-bold">{textos.listo}</p>
        <p className="mt-1.5 text-texto-2">{estado.ok}</p>
      </div>
    );
  }

  return (
    <Pasos
      key={estado.intento ?? 0}
      nombres={textos.pasos}
      seguir={textos.seguir}
      enviar={textos.enviar}
      accion={accion}
      enviando={enviando}
      error={estado.error}
      validarPaso={(paso, form) => paso !== 0 || documentoOk(form)}
    >
      {(paso) => (
        <>
          <fieldset hidden={paso !== 0} className="space-y-4">
            <Campo nombre="nombre" etiqueta={textos.nombre} requerido defecto={previo?.nombre || nombreSugerido} autoComplete="name" />
            <div>
              <label htmlFor="documentoNumero" className="block text-sm font-medium">
                {textos.documento}
              </label>
              <div className="mt-1 flex gap-2">
                <select
                  id="documentoTipo"
                  name="documentoTipo"
                  defaultValue={previo?.documentoTipo || "cuit"}
                  aria-label="Tipo de documento"
                  className="h-12 rounded-[10px] border border-linea bg-background px-3 text-base"
                >
                  <option value="cuit">CUIT</option>
                  <option value="dni">DNI</option>
                </select>
                <input
                  id="documentoNumero"
                  name="documentoNumero"
                  required
                  defaultValue={previo?.documentoNumero}
                  inputMode="numeric"
                  aria-invalid={errorDocumento ? true : undefined}
                  aria-describedby={errorDocumento ? "documentoError" : undefined}
                  onInput={() => errorDocumento && setErrorDocumento(null)}
                  className="h-12 w-full rounded-[10px] border border-linea bg-background px-3 text-base aria-[invalid=true]:border-destructive"
                />
              </div>
              {errorDocumento ? (
                <p id="documentoError" role="alert" className="mt-1 text-sm font-medium text-destructive">
                  {errorDocumento}
                </p>
              ) : (
                <p className="mt-1 text-sm text-texto-3">{textos.documentoAyuda}</p>
              )}
            </div>
            <Campo nombre="razonSocial" etiqueta={textos.empresa} defecto={previo?.razonSocial} autoComplete="organization" />
          </fieldset>

          <fieldset hidden={paso !== 1} className="space-y-4">
            <legend className="mb-2 block text-sm font-medium">{textos.rubro}</legend>
            <div className="grid grid-cols-2 gap-2">
              {RUBROS.map((r) => (
                <label
                  key={r}
                  className="flex h-12 cursor-pointer items-center rounded-[10px] border border-linea px-3.5 text-[15px] transition-colors hover:bg-sitio-alt has-[:checked]:border-accion has-[:checked]:bg-naranja-claro has-[:checked]:font-semibold has-[:checked]:text-acento-sobre-claro"
                >
                  <input
                    type="radio"
                    name="rubro"
                    value={r}
                    required
                    defaultChecked={previo?.rubro === r}
                    className="sr-only"
                  />
                  {textos.rubros[r]}
                </label>
              ))}
            </div>
            <Campo nombre="redSocial" etiqueta={textos.red} defecto={previo?.redSocial} placeholder={textos.redEjemplo} />
            <Campo
              nombre="volumenEstimado"
              etiqueta={textos.volumen}
              defecto={previo?.volumenEstimado}
              placeholder={textos.volumenEjemplo}
            />
          </fieldset>

          <fieldset hidden={paso !== 2} className="space-y-4">
            <Campo nombre="email" etiqueta={textos.email} tipo="email" requerido defecto={previo?.email || emailSugerido} autoComplete="email" />
            <Campo nombre="telefono" etiqueta={textos.telefono} requerido defecto={previo?.telefono || telefonoSugerido} autoComplete="tel" inputMode="tel" />
            <div>
              <label htmlFor="mensaje" className="block text-sm font-medium">
                {textos.mensaje}
              </label>
              <textarea
                id="mensaje"
                name="mensaje"
                defaultValue={previo?.mensaje}
                rows={3}
                className="mt-1 w-full rounded-[10px] border border-linea bg-background px-3 py-2 text-base"
              />
            </div>
          </fieldset>
        </>
      )}
    </Pasos>
  );
}

function Pasos({
  nombres,
  seguir,
  enviar,
  accion,
  enviando,
  error,
  validarPaso,
  children,
}: {
  nombres: readonly string[];
  seguir: string;
  enviar: string;
  accion: (datos: FormData) => void;
  enviando: boolean;
  error?: string;
  /** Lo que el navegador no sabe mirar (el dígito del CUIT). */
  validarPaso?: (paso: number, form: HTMLFormElement) => boolean;
  children: (paso: number) => React.ReactNode;
}) {
  const [paso, setPaso] = useState(0);
  const formulario = useRef<HTMLFormElement>(null);
  const ultimo = paso === nombres.length - 1;

  // Valida solo lo que se ve: los campos de los otros pasos están ocultos y
  // el navegador no los puede señalar.
  function pasoValido() {
    const visible = formulario.current?.querySelectorAll("fieldset")[paso];
    const campos = visible ? Array.from(visible.querySelectorAll<HTMLInputElement>("input, select, textarea")) : [];
    for (const c of campos) {
      if (!c.checkValidity()) {
        c.reportValidity();
        return false;
      }
    }
    return !formulario.current || !validarPaso || validarPaso(paso, formulario.current);
  }

  return (
    <form
      ref={formulario}
      action={accion}
      onSubmit={(e) => {
        if (!pasoValido()) {
          e.preventDefault();
        } else if (!ultimo) {
          e.preventDefault();
          setPaso(paso + 1);
        }
      }}
      noValidate
      className="space-y-6"
    >
      <ol className="grid grid-cols-3 gap-2" aria-label="Pasos">
        {nombres.map((nombre, i) => (
          <li key={i} aria-current={i === paso ? "step" : undefined}>
            <span className={`block h-1.5 rounded-full ${i <= paso ? "bg-accion" : "bg-linea"}`} />
            <span className={`mt-1.5 block text-[13px] ${i === paso ? "font-semibold text-foreground" : "text-texto-3"}`}>
              {nombre}
            </span>
          </li>
        ))}
      </ol>

      {children(paso)}

      {error && (
        <p className="flex items-start gap-2 rounded-[10px] bg-destructive/10 p-3 text-sm text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          {error}
        </p>
      )}

      <div className="flex gap-2">
        {paso > 0 && (
          <button
            type="button"
            onClick={() => setPaso(paso - 1)}
            aria-label="Paso anterior"
            className="flex h-12 w-12 items-center justify-center rounded-[10px] border border-linea transition-colors hover:bg-sitio-alt"
          >
            <ArrowLeft className="h-4 w-4" />
          </button>
        )}
        <button
          type="submit"
          disabled={enviando}
          className="inline-flex h-12 flex-1 items-center justify-center gap-2 rounded-[10px] bg-accion text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
        >
          {enviando ? <Loader2 className="h-4 w-4 animate-spin" /> : null}
          {ultimo ? enviar : seguir}
          {!ultimo && <ArrowRight className="h-4 w-4" />}
        </button>
      </div>
    </form>
  );
}

function Campo({
  nombre,
  etiqueta,
  tipo = "text",
  requerido = false,
  placeholder,
  defecto,
  autoComplete,
  inputMode,
}: {
  nombre: string;
  etiqueta: string;
  tipo?: string;
  requerido?: boolean;
  placeholder?: string;
  defecto?: string | null;
  autoComplete?: string;
  inputMode?: "numeric" | "tel" | "text";
}) {
  return (
    <div>
      <label htmlFor={nombre} className="block text-sm font-medium">
        {etiqueta}
      </label>
      <input
        id={nombre}
        name={nombre}
        type={tipo}
        required={requerido}
        placeholder={placeholder}
        defaultValue={defecto ?? undefined}
        autoComplete={autoComplete}
        inputMode={inputMode}
        className="mt-1 h-12 w-full rounded-[10px] border border-linea bg-background px-3 text-base"
      />
    </div>
  );
}
