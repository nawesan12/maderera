"use client";

import { useActionState, useEffect, useId, useRef, useState, useTransition } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { CalendarClock, Check, Copy, History, KeyRound, Loader2, MessageCircle, MonitorSmartphone, MoreHorizontal, UserMinus, UserPlus, X } from "lucide-react";
import { CampoFecha } from "@/components/ui/campo-fecha";
import { aPantalla } from "@/lib/fecha-texto";
import { hoyEnArgentina } from "@/lib/formato";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { SesionesAbiertas } from "@/components/admin/sesiones-abiertas";
import {
  cerrarSesionDePersonal,
  cerrarSesionesDePersonal,
  sesionesDePersonal,
  type SesionAbierta,
} from "../sesiones-actions";
import { Confirmar } from "@/components/admin/confirmar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ETIQUETA_ROL, QUE_VE_EL_ROL, type RolStaff } from "@/lib/roles";
import {
  blanquearClave,
  borrarPin,
  cambiarPuesto,
  darDeAlta,
  darDeBaja,
  fijarHasta,
  reactivar,
  type EstadoPersonal,
} from "./actions";

const PUESTOS = Object.entries(ETIQUETA_ROL) as [RolStaff, string][];

const CAMPO = "mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base";

interface Persona {
  id: string;
  nombre: string;
  correo: string;
  rol: RolStaff;
  conClave: boolean;
  conPin: boolean;
  /** El último día de un empleado de temporada (aaaa-mm-dd). */
  hasta: string | null;
}

type Accion = "baja" | "clave" | "pin" | "sesiones" | "hasta" | null;

/**
 * Lo que hizo alguien, en la bitácora: los últimos 30 días de esa persona
 * (casos de la dueña, 15: «se fue un empleado, ¿qué hizo los últimos días?»).
 */
function enlaceALoQueHizo(id: string) {
  return `/admin/bitacora?usuario=${encodeURIComponent(id)}&dias=30`;
}

/** Una marca chica al lado del nombre: lo que falta para que pueda trabajar. */
function Marca({ familia, children }: { familia: "espera" | "cerrado"; children: React.ReactNode }) {
  return (
    <span
      className={`estado-${familia} inline-flex items-center rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]`}
    >
      {children}
    </span>
  );
}

/**
 * Un renglón: quién es, qué le falta y su puesto, que se cambia ahí mismo.
 * Lo demás —blanquearle la contraseña, borrarle el PIN, darle la baja— va en
 * «Más», porque se hace una vez cada tanto y pregunta antes.
 *
 * El renglón propio no se toca desde acá: un admin que se saca el puesto se
 * queda afuera de esta pantalla. Lo suyo (contraseña y PIN) está en el menú de
 * su nombre, y el renglón lo dice.
 */
export function FilaDePersona({ persona, esVos }: { persona: Persona; esVos: boolean }) {
  const [cambiando, empezar] = useTransition();
  const [accion, setAccion] = useState<Accion>(null);
  // Entrar o salir de Administración da o saca todo el panel: se confirma.
  // Antes se aplicaba al soltar el desplegable (mes simulado, M2S1-132).
  const [puestoAConfirmar, setPuestoAConfirmar] = useState<RolStaff | null>(null);
  const [link, setLink] = useState<{ url: string; nombre: string } | null>(null);
  const id = useId();
  const esAdmin = persona.rol === "admin";

  function hacer(fn: () => Promise<EstadoPersonal>) {
    empezar(async () => {
      const r = await fn();
      setAccion(null);
      setPuestoAConfirmar(null);
      if (r.error) toast.error(r.error);
      else {
        toast.success(r.ok ?? "Listo.");
        if (r.enlace) setLink({ url: r.enlace, nombre: r.nombre ?? persona.nombre });
      }
    });
  }

  return (
    <li className="px-4 py-4 sm:px-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-base font-semibold">
            {persona.nombre}
            {esVos && <span className="text-sm font-normal text-texto-2">(vos)</span>}
            {!persona.conClave && <Marca familia="espera">Falta que elija su contraseña</Marca>}
            {esAdmin && !persona.conPin && <Marca familia="cerrado">Sin PIN</Marca>}
            {persona.hasta && <Marca familia="espera">Hasta el {aPantalla(persona.hasta)}</Marca>}
          </p>
          <p className="break-all text-sm text-texto-2">{persona.correo}</p>
        </div>
        {esVos ? (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-base">
            <span className="font-medium text-texto-2">{ETIQUETA_ROL[persona.rol]}</span>
            <Link href="/admin/mi-contrasena" className="inline-flex min-h-11 items-center underline-offset-2 hover:underline">
              Mi cuenta
            </Link>
          </div>
        ) : (
          <div className="flex items-center gap-2">
            <label htmlFor={`${id}-rol`} className="sr-only">
              Puesto de {persona.nombre}
            </label>
            <select
              id={`${id}-rol`}
              value={persona.rol}
              disabled={cambiando}
              onChange={(e) => {
                const rol = e.target.value as RolStaff;
                if (rol === "admin" || persona.rol === "admin") setPuestoAConfirmar(rol);
                else hacer(() => cambiarPuesto(persona.id, rol));
              }}
              className="h-11 min-w-0 flex-1 rounded-lg border bg-background px-2.5 text-base sm:w-44 sm:flex-none"
            >
              {PUESTOS.map(([valor, texto]) => (
                <option key={valor} value={valor}>
                  {texto}
                </option>
              ))}
            </select>
            {cambiando && <Loader2 className="h-4 w-4 shrink-0 animate-spin text-muted-foreground" />}
            <DropdownMenu>
              <DropdownMenuTrigger
                aria-label={`Más acciones de ${persona.nombre}`}
                disabled={cambiando}
                className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border border-linea hover:bg-hundida disabled:opacity-60"
              >
                <MoreHorizontal className="h-5 w-5" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-60">
                <DropdownMenuItem className="h-11 gap-2 text-base" render={<Link href={enlaceALoQueHizo(persona.id)} />}>
                  <History className="h-4 w-4" />
                  Ver lo que hizo
                </DropdownMenuItem>
                <DropdownMenuItem className="h-11 gap-2 text-base" onClick={() => setAccion("hasta")}>
                  <CalendarClock className="h-4 w-4" />
                  {persona.hasta ? "Cambiar hasta cuándo entra" : "Hasta cuándo entra"}
                </DropdownMenuItem>
                <DropdownMenuItem className="h-11 gap-2 text-base" onClick={() => setAccion("sesiones")}>
                  <MonitorSmartphone className="h-4 w-4" />
                  Dónde está abierta
                </DropdownMenuItem>
                <DropdownMenuItem className="h-11 gap-2 text-base" onClick={() => setAccion("clave")}>
                  <KeyRound className="h-4 w-4" />
                  Blanquear contraseña
                </DropdownMenuItem>
                {esAdmin && persona.conPin && (
                  <DropdownMenuItem className="h-11 gap-2 text-base" onClick={() => setAccion("pin")}>
                    <X className="h-4 w-4" />
                    Borrar su PIN
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem variant="destructive" className="h-11 gap-2 text-base" onClick={() => setAccion("baja")}>
                  <UserMinus className="h-4 w-4" />
                  Dar de baja
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        )}
      </div>
      {link && (
        <div className="mt-3">
          <LinkDeClave url={link.url} nombre={link.nombre} alCerrar={() => setLink(null)} />
        </div>
      )}
      <Confirmar
        abierto={puestoAConfirmar !== null}
        alCerrar={() => setPuestoAConfirmar(null)}
        titulo={
          puestoAConfirmar === "admin"
            ? `¿Pasar a ${persona.nombre} a ${ETIQUETA_ROL.admin}?`
            : `¿Sacar a ${persona.nombre} de ${ETIQUETA_ROL.admin}?`
        }
        detalle={
          puestoAConfirmar === "admin"
            ? "Ve y cambia todo el panel, también precios, personal y reglas."
            : puestoAConfirmar
              ? `Pasa a ${ETIQUETA_ROL[puestoAConfirmar]}: ${QUE_VE_EL_ROL[puestoAConfirmar].toLowerCase()}`
              : ""
        }
        confirmar={puestoAConfirmar ? `Pasar a ${ETIQUETA_ROL[puestoAConfirmar]}` : "Cambiar"}
        pendiente={cambiando}
        alConfirmar={() => {
          const rol = puestoAConfirmar;
          if (rol) hacer(() => cambiarPuesto(persona.id, rol));
        }}
      />
      {accion === "hasta" && (
        <HastaCuando
          alCerrar={() => setAccion(null)}
          nombre={persona.nombre}
          hasta={persona.hasta}
          guardar={(h) => fijarHasta(persona.id, h)}
        />
      )}
      {accion === "sesiones" && (
        <SesionesDePersona alCerrar={() => setAccion(null)} id={persona.id} nombre={persona.nombre} />
      )}
      <Confirmar
        abierto={accion === "clave"}
        alCerrar={() => setAccion(null)}
        titulo={`¿Blanquear la contraseña de ${persona.nombre}?`}
        detalle="La que tiene deja de servir y se le cierra el panel. Elige una nueva con un link que le llega al correo y que también podés mandarle por WhatsApp."
        confirmar="Blanquear"
        pendiente={cambiando}
        alConfirmar={() => hacer(() => blanquearClave(persona.id))}
      />
      <Confirmar
        abierto={accion === "pin"}
        alCerrar={() => setAccion(null)}
        titulo={`¿Borrar el PIN de ${persona.nombre}?`}
        detalle="Deja de poder autorizar en el mostrador hasta que cargue uno nuevo desde su nombre, arriba a la derecha."
        confirmar="Borrar el PIN"
        pendiente={cambiando}
        alConfirmar={() => hacer(() => borrarPin(persona.id))}
      />
      <Confirmar
        abierto={accion === "baja"}
        alCerrar={() => setAccion(null)}
        titulo={`¿Dar de baja a ${persona.nombre}?`}
        detalle="Deja de entrar al panel y al mostrador ahora mismo, y su PIN deja de servir. Lo que cargó sigue a su nombre, y si vuelve, lo habilitás desde «Dados de baja»."
        confirmar="Dar de baja"
        peligro
        pendiente={cambiando}
        alConfirmar={() => hacer(() => darDeBaja(persona.id))}
      />
    </li>
  );
}

/**
 * El último día de un empleado de temporada (casos, 54): al día siguiente se
 * da de baja solo, y a la dueña le avisa unos días antes.
 */
function HastaCuando({
  alCerrar,
  nombre,
  hasta,
  guardar,
}: {
  alCerrar: () => void;
  nombre: string;
  hasta: string | null;
  guardar: (hasta: string) => Promise<EstadoPersonal>;
}) {
  const [fecha, setFecha] = useState(hasta ?? "");
  const [valida, setValida] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [guardando, empezar] = useTransition();
  const id = useId();

  function hacer(h: string) {
    empezar(async () => {
      const r = await guardar(h);
      if (r.error) setError(r.error);
      else {
        toast.success(r.ok ?? "Listo.");
        alCerrar();
      }
    });
  }

  return (
    <Dialog open onOpenChange={(a) => !a && alCerrar()}>
      <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Hasta cuándo entra {nombre}</DialogTitle>
        </DialogHeader>
        <div className="space-y-4">
          <div>
            <label htmlFor={`${id}-hasta`} className="block text-base font-medium">
              Último día
            </label>
            <CampoFecha
              id={`${id}-hasta`}
              value={fecha}
              min={hoyEnArgentina()}
              onChange={(e) => {
                setFecha(e.target.value);
                setError(null);
              }}
              onValidez={setValida}
              placeholder="dd/mm/aaaa"
              className={CAMPO}
            />
          </div>
          {error && (
            <p role="alert" className="estado-problema text-base font-medium">
              {error}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={guardando || !valida || !fecha}
              onClick={() => hacer(fecha)}
              className="boton-accion inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-lg px-5 text-base font-medium disabled:opacity-60"
            >
              {guardando && <Loader2 className="h-4 w-4 animate-spin" />}
              Guardar
            </button>
            {hasta && (
              <button
                type="button"
                disabled={guardando}
                onClick={() => hacer("")}
                className="inline-flex h-11 items-center rounded-lg border px-4 text-base font-medium hover:bg-muted disabled:opacity-60"
              >
                Sacar la fecha
              </button>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Dónde tiene el panel abierto alguien del personal (casos, 51): el teléfono
 * que perdió o que se llevó, y cerrarlo ya. Se pide al abrir.
 */
function SesionesDePersona({
  alCerrar,
  id,
  nombre,
}: {
  alCerrar: () => void;
  id: string;
  nombre: string;
}) {
  const [sesiones, setSesiones] = useState<SesionAbierta[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [, empezar] = useTransition();

  const cargar = () =>
    empezar(async () => {
      const r = await sesionesDePersonal(id);
      if (Array.isArray(r)) {
        setSesiones(r);
        setError(null);
      } else setError(r.error ?? "No se pudieron leer. Probá de nuevo en un momento.");
    });

  useEffect(() => {
    cargar();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <Dialog open onOpenChange={(a) => !a && alCerrar()}>
      <DialogContent className="sm:max-w-lg" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Dónde tiene abierto el panel {nombre}</DialogTitle>
        </DialogHeader>
        {error ? (
          <p role="alert" className="text-base text-saldo-debe">
            {error}
          </p>
        ) : sesiones === null ? (
          <p className="flex items-center gap-2 text-base text-texto-2">
            <Loader2 className="h-5 w-5 animate-spin" /> Buscando…
          </p>
        ) : (
          <SesionesAbiertas
            sesiones={sesiones}
            cerrar={(sesion) => cerrarSesionDePersonal(id, sesion)}
            cerrarTodas={() => cerrarSesionesDePersonal(id)}
            todas="Cerrar todas"
            alCambiar={cargar}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

interface ExPersona {
  id: string;
  nombre: string;
  correo: string;
  rolAnterior: RolStaff;
  baja: string;
}

/** Alguien dado de baja: vuelve con el puesto que tenía, con un toque. */
export function FilaDeBaja({ persona }: { persona: ExPersona }) {
  const [cambiando, empezar] = useTransition();
  const [link, setLink] = useState<{ url: string; nombre: string } | null>(null);
  const fecha = new Date(persona.baja).toLocaleDateString("es-AR", {
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "America/Argentina/Buenos_Aires",
  });
  return (
    <li className="px-4 py-4 sm:px-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div className="min-w-0 flex-1">
          <p className="text-base font-semibold">{persona.nombre}</p>
          {/* Solo el correo se corta donde sea: «baja» se partía en «ba ja». */}
          <p className="text-sm text-texto-2">
            <span className="break-all">{persona.correo}</span> · era {ETIQUETA_ROL[persona.rolAnterior]} · baja el {fecha}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
        <Link
          href={enlaceALoQueHizo(persona.id)}
          className="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-lg border px-4 text-base font-medium hover:bg-hundida"
        >
          <History className="h-4 w-4" />
          Ver lo que hizo
        </Link>
        <button
          type="button"
          disabled={cambiando || link !== null}
          onClick={() =>
            empezar(async () => {
              const r = await reactivar(persona.id);
              if (r.error) toast.error(r.error);
              else {
                toast.success(r.ok ?? "Listo.");
                if (r.enlace) setLink({ url: r.enlace, nombre: r.nombre ?? persona.nombre });
              }
            })
          }
          className="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-lg border px-4 text-base font-medium hover:bg-hundida disabled:opacity-60"
        >
          {cambiando ? <Loader2 className="h-4 w-4 animate-spin" /> : <UserPlus className="h-4 w-4" />}
          Volver a dar de alta
        </button>
        </div>
      </div>
      {link && (
        <div className="mt-3">
          <LinkDeClave url={link.url} nombre={link.nombre} />
        </div>
      )}
    </li>
  );
}

const inicial: EstadoPersonal = {};

/**
 * El alta: nombre, correo y puesto. La contraseña la elige la persona con un
 * link que le llega al correo y queda acá para mandarlo por WhatsApp: la
 * dueña no la inventa ni la conoce (recorrido, M4-006).
 */
export function FormularioDeAlta() {
  const [estado, enviar, enviando] = useActionState(darDeAlta, inicial);
  const [puesto, setPuesto] = useState<RolStaff>("vendedor");
  const formulario = useRef<HTMLFormElement>(null);
  const id = useId();

  useEffect(() => {
    if (estado.ok) {
      toast.success(estado.ok);
      formulario.current?.reset();
    }
  }, [estado]);

  return (
    <form
      ref={formulario}
      action={enviar}
      onReset={() => setPuesto("vendedor")}
      className="tarjeta grid gap-4 p-4 sm:grid-cols-3 sm:p-5">
      <div>
        <label htmlFor={`${id}-nombre`} className="block text-base font-medium">
          Nombre y apellido
        </label>
        <input id={`${id}-nombre`} name="nombre" required minLength={2} autoComplete="off" className={CAMPO} />
      </div>
      <div>
        <label htmlFor={`${id}-correo`} className="block text-base font-medium">
          Correo
        </label>
        <input
          id={`${id}-correo`}
          name="correo"
          type="email"
          required
          autoComplete="off"
          inputMode="email"
          className={CAMPO}
        />
      </div>
      <div>
        <label htmlFor={`${id}-rol`} className="block text-base font-medium">
          Puesto
        </label>
        <select
          id={`${id}-rol`}
          name="rol"
          value={puesto}
          onChange={(e) => setPuesto(e.target.value as RolStaff)}
          aria-describedby={`${id}-que-ve`}
          className={CAMPO}
        >
          {PUESTOS.map(([valor, texto]) => (
            <option key={valor} value={valor}>
              {texto}
            </option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor={`${id}-hasta`} className="block text-base font-medium">
          Hasta el <span className="font-normal text-texto-2">(si es de temporada)</span>
        </label>
        <CampoFecha id={`${id}-hasta`} name="hasta" min={hoyEnArgentina()} placeholder="dd/mm/aaaa" className={CAMPO} />
      </div>
      <p id={`${id}-que-ve`} className="text-base text-texto-2 sm:col-span-3">
        <span className="font-medium text-foreground">{ETIQUETA_ROL[puesto]}:</span> {QUE_VE_EL_ROL[puesto]}
      </p>
      {estado.error && (
        <p role="alert" className="estado-problema text-base font-medium sm:col-span-3">
          {estado.error}
        </p>
      )}
      {estado.enlace && (
        <div className="sm:col-span-3">
          <LinkDeClave key={estado.enlace} url={estado.enlace} nombre={estado.nombre ?? ""} />
        </div>
      )}
      <div className="sm:col-span-3">
        <button
          type="submit"
          disabled={enviando}
          className="boton-accion inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg px-5 text-base font-medium disabled:opacity-60 sm:w-auto"
        >
          {enviando && <Loader2 className="h-4 w-4 animate-spin" />}
          Dar de alta
        </button>
      </div>
    </form>
  );
}

/** El link para elegir la contraseña, para copiarlo o mandarlo por WhatsApp. */
function LinkDeClave({ url, nombre, alCerrar }: { url: string; nombre: string; alCerrar?: () => void }) {
  const [copiado, setCopiado] = useState(false);
  const mensaje = `Hola ${nombre.split(" ")[0]}! Ya tenés tu usuario en el panel de la maderera. Elegí tu contraseña con este link (sirve una vez y vence en 3 días): ${url}`;
  return (
    <div className="estado-info flex flex-wrap items-center gap-2 rounded-lg bg-[var(--estado-fondo)] p-3">
      {/* Para quién es: el formulario ya se vació y el aviso se va solo
          (manual, 28/11/2026). */}
      <p className="w-full text-base font-medium text-[var(--estado-tinta)]">
        El link para que {nombre} elija su contraseña también le va por correo. Si no le llega, mandáselo vos:
      </p>
      <button
        type="button"
        onClick={() => {
          void navigator.clipboard.writeText(url);
          setCopiado(true);
        }}
        className="inline-flex h-11 items-center gap-2 rounded-lg border bg-background px-3.5 text-base font-medium transition-colors hover:bg-muted"
      >
        {copiado ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
        {copiado ? "Copiado" : "Copiar link"}
      </button>
      <a
        href={`https://wa.me/?text=${encodeURIComponent(mensaje)}`}
        target="_blank"
        rel="noopener noreferrer"
        className="inline-flex h-11 items-center gap-2 rounded-lg bg-verde-whatsapp px-3.5 text-base font-medium text-white"
      >
        <MessageCircle className="h-4 w-4" />
        Mandar por WhatsApp
      </a>
      {alCerrar && (
        <button
          type="button"
          onClick={alCerrar}
          className="ml-auto inline-flex h-11 items-center px-2 text-base text-texto-2 underline-offset-2 hover:underline"
        >
          Listo
        </button>
      )}
    </div>
  );
}
