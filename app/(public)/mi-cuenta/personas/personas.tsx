"use client";

import { useActionState, useState, useTransition } from "react";
import { AlertCircle, Check, Loader2, MessageCircle, UserPlus, Users, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { enlaceDeWhatsapp } from "@/lib/formato";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { PERSONAS_CUENTA } from "@/lib/sitio/editables/cuenta";
import type { PermisosDeLaCuenta, PersonaConAcceso } from "@/lib/dal/cuenta";
import { cambiarPermisos, invitarPersona, sacarAcceso, type EstadoInvitacion } from "../actions";

type Textos = TextosDe<typeof PERSONAS_CUENTA>;

const CLAVES = ["precios", "pedidos", "cuenta", "pagar"] as const;
type Clave = (typeof CLAVES)[number];

/** Pedir implica ver precios; pagar implica ver la cuenta (lo mismo exige Go). */
function conSentido(p: PermisosDeLaCuenta, cambiada: Clave, valor: boolean): PermisosDeLaCuenta {
  const n = { ...p, [cambiada]: valor };
  // Como auth.Permisos.Normalizar en Go: pedir y ver la cuenta traen ver
  // los precios; pagar trae ver la cuenta.
  if (cambiada === "pedidos" && valor) n.precios = true;
  if (cambiada === "pagar" && valor) n.cuenta = true;
  if (n.cuenta) n.precios = true;
  if (cambiada === "precios" && !valor) {
    n.pedidos = false;
    n.cuenta = false;
    n.pagar = false;
  }
  if (cambiada === "cuenta" && !valor) n.pagar = false;
  return n;
}

const POR_DEFECTO: PermisosDeLaCuenta = { precios: true, pedidos: true, cuenta: false, pagar: false };

/**
 * Las personas con acceso y la invitación.
 *
 * Los permisos son interruptores que guardan solos: es lo que se espera de
 * un interruptor, y un botón «Guardar» abajo de cuatro se olvida. Sacar el
 * acceso pide confirmar en el lugar, como borrar una dirección.
 */
export function Personas({ personas, cuenta, textos: t }: { personas: PersonaConAcceso[]; cuenta: string; textos: Textos }) {
  const [abierta, setAbierta] = useState(personas.length === 0);

  return (
    <div className="space-y-3">
      {personas.length === 0 && !abierta && <Vacio textos={t} />}

      {personas.map((p) => (
        <Tarjeta key={p.id} persona={p} textos={t} />
      ))}

      {abierta ? (
        <Invitar cuenta={cuenta} textos={t} onCerrar={() => setAbierta(false)} puedeCerrar={personas.length > 0} />
      ) : (
        <button
          type="button"
          onClick={() => setAbierta(true)}
          className="flex min-h-[52px] w-full items-center justify-center gap-2 rounded-xl bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
        >
          <UserPlus className="h-5 w-5" />
          {t.invitar}
        </button>
      )}
    </div>
  );
}

function Vacio({ textos: t }: { textos: Textos }) {
  return (
    <div className="rounded-xl superficie p-6 text-center">
      <Users className="mx-auto h-8 w-8 text-texto-3" />
      <p className="mt-3 text-lg font-semibold">{t.vacio}</p>
      <p className="mt-1 text-base text-texto-2">{t.vacioTexto}</p>
    </div>
  );
}

function Interruptores({
  permisos,
  onCambiar,
  textos: t,
  deshabilitado,
  nombres,
}: {
  permisos: PermisosDeLaCuenta;
  onCambiar: (p: PermisosDeLaCuenta) => void;
  textos: Textos;
  deshabilitado?: boolean;
  /** Con nombres, van como campos del formulario. */
  nombres?: boolean;
}) {
  return (
    <ul className="divide-y divide-linea rounded-xl border border-linea">
      {CLAVES.map((k) => (
        <li key={k}>
          <label className="flex min-h-[52px] cursor-pointer items-center justify-between gap-4 px-4 py-2 text-base">
            <span>{t[k]}</span>
            <Switch
              checked={permisos[k]}
              disabled={deshabilitado}
              onCheckedChange={(v) => onCambiar(conSentido(permisos, k, v === true))}
              aria-label={t[k]}
            />
            {nombres && permisos[k] && <input type="hidden" name={k} value="on" />}
          </label>
        </li>
      ))}
    </ul>
  );
}

function Tarjeta({ persona, textos: t }: { persona: PersonaConAcceso; textos: Textos }) {
  const [permisos, setPermisos] = useState(persona.permisos);
  const [error, setError] = useState<string | null>(null);
  const [guardando, guardar] = useTransition();
  const [confirmando, setConfirmando] = useState(false);
  const [sacando, sacar] = useTransition();

  const cambiar = (nuevos: PermisosDeLaCuenta) => {
    const antes = permisos;
    setPermisos(nuevos);
    setError(null);
    guardar(async () => {
      const r = await cambiarPermisos(persona.id, nuevos);
      if (r.error) {
        setPermisos(antes);
        setError(r.error);
      } else if (r.permisos) {
        setPermisos(r.permisos);
      }
    });
  };

  return (
    <article className="rounded-xl superficie p-4 sm:p-5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-lg font-semibold [overflow-wrap:anywhere]">{persona.nombre}</p>
          <p className="text-base text-texto-2 [overflow-wrap:anywhere]">{persona.correo}</p>
          {!persona.entroAt && (
            <span className="mt-1.5 inline-block rounded-full bg-naranja-claro px-2.5 py-0.5 text-sm font-semibold text-acento-sobre-claro">
              {t.pendiente}
            </span>
          )}
        </div>
        {guardando && <Loader2 className="mt-1 h-5 w-5 shrink-0 animate-spin text-texto-3" aria-label="Guardando" />}
      </div>

      <div className="mt-4">
        <Interruptores permisos={permisos} onCambiar={cambiar} textos={t} deshabilitado={sacando} />
      </div>
      {error && (
        <p className="mt-3 flex items-center gap-2 text-base text-destructive" role="alert">
          <AlertCircle className="h-4 w-4 shrink-0" />
          {error}
        </p>
      )}

      {confirmando ? (
        <div className="mt-4 flex flex-wrap items-center justify-end gap-2">
          <span className="mr-auto text-base font-medium">{t.confirmarSacar.replace("{nombre}", persona.nombre)}</span>
          <button
            type="button"
            onClick={() => setConfirmando(false)}
            className="inline-flex h-11 items-center rounded-lg px-4 text-base font-medium text-texto-2 transition-colors hover:bg-hundida"
          >
            No
          </button>
          <button
            type="button"
            disabled={sacando}
            onClick={() =>
              sacar(async () => {
                const r = await sacarAcceso(persona.id);
                if (r.error) {
                  setError(r.error);
                  setConfirmando(false);
                }
              })
            }
            className="inline-flex h-11 items-center gap-2 rounded-lg bg-destructive px-4 text-base font-semibold text-white transition-opacity disabled:opacity-60"
          >
            {sacando && <Loader2 className="h-4 w-4 animate-spin" />}
            {t.sacar}
          </button>
        </div>
      ) : (
        <div className="mt-4 flex justify-end">
          <button
            type="button"
            onClick={() => setConfirmando(true)}
            className="inline-flex h-11 items-center rounded-lg px-4 text-base font-medium text-destructive transition-colors hover:bg-destructive/10"
          >
            {t.sacar}
          </button>
        </div>
      )}
    </article>
  );
}

const inicial: EstadoInvitacion = {};

function Invitar({
  cuenta,
  textos: t,
  onCerrar,
  puedeCerrar,
}: {
  cuenta: string;
  textos: Textos;
  onCerrar: () => void;
  puedeCerrar: boolean;
}) {
  const [estado, accion, pendiente] = useActionState(invitarPersona, inicial);
  const [permisos, setPermisos] = useState(POR_DEFECTO);

  if (estado.ok && estado.invitada) {
    const { nombre, telefono, correo } = estado.invitada;
    const mensaje = t.avisoWhatsapp.replace("{nombre}", nombre).replace("{cuenta}", cuenta).replace("{correo}", correo);
    return (
      <div className="rounded-xl superficie p-5" role="status">
        <p className="flex items-start gap-2 text-base font-medium">
          <Check className="mt-0.5 h-5 w-5 shrink-0 text-saldo-favor" />
          {estado.ok}
        </p>
        <div className="mt-4 flex flex-col gap-2 sm:flex-row">
          {telefono && (
            <a
              href={enlaceDeWhatsapp(telefono, mensaje)}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex min-h-[52px] flex-1 items-center justify-center gap-2 rounded-xl border border-linea px-4 text-base font-semibold transition-colors hover:bg-hundida"
            >
              <MessageCircle className="h-5 w-5" />
              {t.avisar}
            </a>
          )}
          <button
            type="button"
            onClick={onCerrar}
            className="inline-flex min-h-[52px] flex-1 items-center justify-center rounded-xl bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover"
          >
            Listo
          </button>
        </div>
      </div>
    );
  }

  return (
    <form action={accion} className="space-y-4 rounded-xl superficie p-4 sm:p-5">
      <div className="flex items-center justify-between gap-3">
        <p className="text-lg font-semibold">{t.invitar}</p>
        {puedeCerrar && (
          <button
            type="button"
            onClick={onCerrar}
            aria-label="Cerrar"
            className="inline-flex h-11 w-11 items-center justify-center rounded-lg text-texto-2 transition-colors hover:bg-hundida"
          >
            <X className="h-5 w-5" />
          </button>
        )}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="persona-nombre" className="text-base">
          {t.nombre}
        </Label>
        <Input id="persona-nombre" name="nombre" defaultValue={estado.valores?.nombre} required minLength={2} maxLength={100} autoComplete="off" className="h-12 text-base" />
        {estado.errores?.nombre && <p className="text-sm text-destructive">{estado.errores.nombre}</p>}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="persona-correo" className="text-base">
          {t.correo}
        </Label>
        <Input
          id="persona-correo"
          name="correo"
          defaultValue={estado.valores?.correo}
          type="email"
          required
          inputMode="email"
          autoComplete="off"
          maxLength={200}
          className="h-12 text-base"
        />
        {estado.errores?.correo && <p className="text-sm text-destructive">{estado.errores.correo}</p>}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="persona-telefono" className="text-base">
          {t.telefono}
        </Label>
        <Input id="persona-telefono" name="telefono" defaultValue={estado.valores?.telefono} type="tel" inputMode="tel" autoComplete="off" maxLength={40} className="h-12 text-base" />
      </div>

      <Interruptores permisos={permisos} onCambiar={setPermisos} textos={t} nombres />

      {estado.error && !estado.errores && (
        <p className="flex items-center gap-2 text-base text-destructive" role="alert">
          <AlertCircle className="h-4 w-4 shrink-0" />
          {estado.error}
        </p>
      )}
      <button
        type="submit"
        disabled={pendiente}
        className="inline-flex min-h-[52px] w-full items-center justify-center gap-2 rounded-xl bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover disabled:opacity-60"
      >
        {pendiente && <Loader2 className="h-5 w-5 animate-spin" />}
        {t.mandar}
      </button>
    </form>
  );
}
