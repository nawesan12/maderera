"use client";

import { useActionState, useId, useState, useTransition } from "react";
import {
  BadgePercent,
  CalendarDays,
  ImageIcon,
  ImageOff,
  Landmark,
  Loader2,
  Power,
  Store,
  Trash2,
} from "lucide-react";
import { borrarPromo, guardarPromo, type EstadoPromo } from "./actions";
import { Confirmar } from "@/components/admin/confirmar";
import { ElegirImagen } from "@/components/admin/elegir-imagen";
import {
  Hoja,
  Interruptor,
  Opciones,
  Seccion,
  sinReiniciar,
} from "@/components/admin/formulario";

const inicial: EstadoPromo = {};

export interface PromoEditable {
  id: string;
  medio: string;
  titulo: string;
  detalle: string;
  dias: string;
  quienPaga: "banco" | "nosotros";
  /** "2026-10-22", como lo espera el input de fecha. Vacía es sin vencimiento. */
  vigenciaHasta: string;
  /** Desde cuándo sale. Vacía es desde ya. */
  vigenciaDesde: string;
  /** El descuento de la que pone la maderera, «20». */
  porcentaje: string;
  orden: number;
  activo: boolean;
  /** El logo del banco o de la billetera, si tiene. */
  imagenUrl: string | null;
}

export function EditorDePromo({ promo }: { promo: PromoEditable | null }) {
  const [estado, guardar, guardando] = useActionState(guardarPromo, inicial);
  const [borrando, empezarBorrado] = useTransition();
  const [avisoBorrado, setAvisoBorrado] = useState<string | null>(null);
  const [confirmarBorrado, setConfirmarBorrado] = useState(false);
  const id = useId();
  const [quienPaga, setQuienPaga] = useState<PromoEditable["quienPaga"]>(
    promo?.quienPaga ?? "banco",
  );

  return (
    <form {...sinReiniciar(guardar)} className="space-y-4">
      {promo && <input type="hidden" name="id" value={promo.id} />}

      <Hoja plana>
        <Seccion titulo="La promoción" icono={BadgePercent}>
          <Campo
            nombre="medio"
            etiqueta="Con qué se paga"
            valorInicial={promo?.medio ?? ""}
            requerido
          />
          <Campo
            nombre="titulo"
            etiqueta="El beneficio, en una línea"
            valorInicial={promo?.titulo ?? ""}
            placeholder="12 cuotas sin interés"
            requerido
          />
          <div className="md:col-span-2">
            <label
              htmlFor={`${id}-detalle`}
              className="block text-base font-medium"
            >
              La letra chica
            </label>
            <textarea
              id={`${id}-detalle`}
              name="detalle"
              rows={2}
              defaultValue={promo?.detalle ?? ""}
              placeholder="Sólo pagando con MODO BNA. Tope de reintegro $15.000."
              className="mt-1 field-sizing-content min-h-[4.5rem] w-full rounded-lg border bg-background px-3 py-2 text-base"
            />
          </div>
        </Seccion>

        {/* El logo del banco. Es lo que hace que la grilla de la portada se lea
            de un vistazo: el cliente reconoce a su banco por la marca antes que
            por el nombre escrito. */}
        <Seccion titulo="Logo" icono={ImageIcon} columnas={1}>
          <ElegirImagen
            nombre="imagen"
            etiqueta="Logo del banco o la billetera"
            actual={promo?.imagenUrl ?? null}
            forma="logo"
          />
          {promo?.imagenUrl && (
            <Interruptor
              nombre="quitarImagen"
              etiqueta="Sacar el logo al guardar"
              icono={ImageOff}
            />
          )}
        </Seccion>

        {/* Quién pone la plata.
            Es el campo que evita que alguien descuente en el mostrador un
            reintegro que iba a pagar el banco. El aviso de abajo se queda por
            eso: es lo que distingue un reintegro de un descuento en caja. */}
        <Seccion
          titulo="¿Quién pone el descuento?"
          icono={Landmark}
          columnas={1}
        >
          <Opciones
            nombre="quienPaga"
            columnas={2}
            valor={quienPaga}
            alCambiar={(v) => setQuienPaga(v as PromoEditable["quienPaga"])}
            opciones={[
              {
                valor: "banco",
                texto: "El banco o la tarjeta",
                icono: Landmark,
              },
              { valor: "nosotros", texto: "La maderera", icono: Store },
            ]}
          />
          {quienPaga === "banco" ? (
            <p className="text-base text-muted-foreground">
              <strong>En el mostrador no se descuenta:</strong> lo devuelve el
              banco.
            </p>
          ) : (
            /* La que pone la maderera: el mostrador la ofrece con su
               porcentaje y se aplica de un toque al cobrar. */
            <div className="max-w-56">
              <label htmlFor={`${id}-porcentaje`} className="block text-base font-medium">
                Cuánto descuenta
              </label>
              <div className="relative mt-1">
                <input
                  id={`${id}-porcentaje`}
                  name="porcentaje"
                  inputMode="decimal"
                  defaultValue={promo?.porcentaje ?? ""}
                  placeholder="20"
                  className="h-11 w-full rounded-lg border bg-background pl-3 pr-9 text-base"
                />
                <span className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground">%</span>
              </div>
            </div>
          )}
        </Seccion>

        <Seccion titulo="Cuándo" icono={CalendarDays} columnas={1}>
          <Vigencia desdeInicial={promo?.vigenciaDesde ?? ""} hastaInicial={promo?.vigenciaHasta ?? ""} />
          <div className="grid gap-4 sm:grid-cols-2">
            <Campo
              nombre="dias"
              etiqueta="Qué días corre"
              valorInicial={promo?.dias ?? ""}
              placeholder="Todos los días"
            />
            <Campo
              nombre="orden"
              etiqueta="Orden"
              valorInicial={String(promo?.orden ?? 0)}
            />
          </div>
          <div>
            <Interruptor
              nombre="activo"
              etiqueta="Encendida"
              icono={Power}
              defecto={promo?.activo ?? true}
            />
          </div>
        </Seccion>
      </Hoja>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={guardando}
          className="inline-flex h-11 items-center gap-2 rounded-lg bg-accion px-4 text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
        >
          {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
          {promo ? "Guardar" : "Crear promoción"}
        </button>

        {promo && (
          <button
            type="button"
            disabled={borrando}
            onClick={() => setConfirmarBorrado(true)}
            className="inline-flex h-11 items-center gap-2 rounded-lg border px-3.5 text-base font-medium text-destructive transition-colors hover:bg-muted disabled:opacity-60"
          >
            {borrando ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Trash2 className="h-4 w-4" />
            )}
            Borrar
          </button>
        )}
        {promo && confirmarBorrado && (
          <Confirmar
            abierto
            alCerrar={() => setConfirmarBorrado(false)}
            titulo="Borrar esta promoción"
            detalle="Deja de aplicarse en el mostrador y sale del sitio. No se puede recuperar."
            confirmar="Borrar la promoción"
            peligro
            alConfirmar={() => {
              setConfirmarBorrado(false);
              empezarBorrado(async () => {
                const r = await borrarPromo(promo.id);
                setAvisoBorrado(r.error ?? r.ok ?? null);
              });
            }}
          />
        )}

        {estado.error && (
          <p role="alert" className="text-base text-destructive">{estado.error}</p>
        )}
        {estado.ok && (
          <p className="text-base text-muted-foreground">{estado.ok}</p>
        )}
        {avisoBorrado && (
          <p className="text-base text-muted-foreground">{avisoBorrado}</p>
        )}
      </div>
    </form>
  );
}

/** «2026-12-19» de una fecha, en el día de acá. */
function aInput(d: Date): string {
  return d.toLocaleDateString("en-CA", { timeZone: "America/Argentina/Buenos_Aires" });
}

function masDias(d: Date, n: number): Date {
  const x = new Date(d);
  x.setDate(x.getDate() + n);
  return x;
}

/**
 * Desde y hasta, con los atajos que se piden en voz alta: «este fin de
 * semana», «esta semana», «hasta fin de mes». Fuera de esas fechas la promo
 * no sale en el sitio ni en el mostrador, y vuelve sola.
 */
function Vigencia({ desdeInicial, hastaInicial }: { desdeInicial: string; hastaInicial: string }) {
  const id = useId();
  const [desde, setDesde] = useState(desdeInicial);
  const [hasta, setHasta] = useState(hastaInicial);
  const hoy = new Date();
  // El sábado que viene (hoy, si es sábado; el de esta semana, si es domingo).
  const dia = hoy.getDay();
  const sabado = dia === 0 ? masDias(hoy, -1) : masDias(hoy, 6 - dia);
  const finDeMes = new Date(hoy.getFullYear(), hoy.getMonth() + 1, 0);
  const atajos = [
    { texto: "Este fin de semana", desde: aInput(sabado), hasta: aInput(masDias(sabado, 1)) },
    { texto: "7 días", desde: aInput(hoy), hasta: aInput(masDias(hoy, 6)) },
    { texto: "Hasta fin de mes", desde: aInput(hoy), hasta: aInput(finDeMes) },
    { texto: "Sin fecha", desde: "", hasta: "" },
  ];
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2" role="group" aria-label="Atajos de fechas">
        {atajos.map((a) => {
          const elegido = a.desde === desde && a.hasta === hasta;
          return (
            <button
              key={a.texto}
              type="button"
              aria-pressed={elegido}
              onClick={() => {
                setDesde(a.desde);
                setHasta(a.hasta);
              }}
              className={`inline-flex min-h-11 items-center rounded-full border px-4 text-base font-medium transition-colors ${
                elegido ? "border-transparent bg-foreground text-background" : "border-linea hover:bg-muted"
              }`}
            >
              {a.texto}
            </button>
          );
        })}
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label htmlFor={`${id}-desde`} className="block text-base font-medium">
            Empieza
          </label>
          <input
            id={`${id}-desde`}
            name="vigenciaDesde"
            type="date"
            value={desde}
            onChange={(e) => setDesde(e.target.value)}
            className="mt-1 h-11 w-full min-w-0 rounded-lg border bg-background px-3 text-base"
          />
        </div>
        <div>
          <label htmlFor={`${id}-hasta`} className="block text-base font-medium">
            Termina
          </label>
          <input
            id={`${id}-hasta`}
            name="vigenciaHasta"
            type="date"
            value={hasta}
            min={desde || undefined}
            onChange={(e) => setHasta(e.target.value)}
            className="mt-1 h-11 w-full min-w-0 rounded-lg border bg-background px-3 text-base"
          />
        </div>
      </div>
    </div>
  );
}

function Campo({
  nombre,
  etiqueta,
  valorInicial,
  placeholder,
  tipo = "text",
  requerido = false,
}: {
  nombre: string;
  etiqueta: string;
  valorInicial: string;
  placeholder?: string;
  tipo?: string;
  requerido?: boolean;
}) {
  const id = useId();

  return (
    <div>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <input
        id={id}
        name={nombre}
        type={tipo}
        required={requerido}
        defaultValue={valorInicial}
        placeholder={placeholder}
        className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
      />
    </div>
  );
}
