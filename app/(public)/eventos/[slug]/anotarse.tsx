"use client";

import { useActionState, useState, useTransition } from "react";
import Link from "next/link";
import { AlertCircle, Check, Loader2, Lock } from "lucide-react";
import { anotarse, noVoy, type EstadoInscripcion } from "../actions";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { enlaceDeConsulta } from "@/lib/catalogo/consulta";

const inicial: EstadoInscripcion = {};

/**
 * Lo que dice el recuadro: llega resuelto del servidor (con el precio ya
 * puesto) y se edita en el panel (Textos y fotos del sitio › Eventos).
 */
export interface TextosDeAnotarse {
  titulo: string;
  tituloPago: string;
  detalle: string;
  detallePago: string;
  nombre: string;
  email: string;
  telefono: string;
  boton: string;
  botonPago: string;
  enviando: string;
  enviandoPago: string;
  prueba: string;
  porWhatsapp: string;
  anotado: string;
  anotadoTexto: string;
  noVoy: string;
  noVoyConfirmar: string;
  reservado: string;
  reservadoTexto: string;
  profesionales: string;
  profesionalesTexto: string;
  profesionalesBoton: string;
  profesionalesEntrar: string;
  agotado: string;
  agotadoTexto: string;
  agotadoBoton: string;
  /** Con {evento}: quien atiende sabe de qué fecha le hablan. */
  agotadoMensaje: string;
  /** Con {evento}, como el de agotado. */
  pagoMensaje: string;
}

/**
 * Anotarse a un evento.
 *
 * Los cuatro casos que puede tener enfrente quien mira la ficha están
 * resueltos acá y no en la página, para que ninguno quede sin respuesta:
 * ya anotado, sin cupo, reservado para profesionales, o el formulario.
 */
export function Anotarse({
  textos: tx,
  titulo,
  whatsapp,
  eventId,
  slug,
  precio,
  agotado,
  soloProfesionales,
  esProfesional,
  conSesion = false,
  yaAnotado,
  estadoInscripcion,
  nombre,
  email,
  telefono,
  enVivo,
  pagoOnline = true,
}: {
  textos: TextosDeAnotarse;
  /** El nombre del evento, para el mensaje de WhatsApp. */
  titulo: string;
  /** Número del negocio, en dígitos: es editable desde el panel. */
  whatsapp: string;
  eventId: string;
  slug: string;
  precio: number;
  agotado: boolean;
  soloProfesionales: boolean;
  esProfesional: boolean;
  /** Hay alguien adentro: si no, el profesional puede ser uno que no entró. */
  conSesion?: boolean;
  yaAnotado: boolean;
  estadoInscripcion: string | null;
  nombre?: string | null;
  email?: string | null;
  telefono?: string | null;
  enVivo: boolean;
  /**
   * Hay con qué cobrar en línea. Sin eso un evento pago no se anota por acá:
   * reservaba el lugar y no había forma de pagarlo (M2S2-016).
   */
  pagoOnline?: boolean;
}) {
  const [estado, accion, enviando] = useActionState(anotarse, inicial);

  if (estado.ok) {
    return (
      <div className="rounded-xl border border-brand-green/30 bg-brand-green/5 p-5 text-center">
        <span className="mx-auto mb-2 flex h-10 w-10 items-center justify-center rounded-full bg-brand-green">
          <Check className="h-5 w-5 text-white" strokeWidth={3} />
        </span>
        <p className="font-medium">{estado.ok}</p>
      </div>
    );
  }

  if (yaAnotado) {
    return (
      <div className="rounded-xl border bg-card p-5">
        <p className="flex items-start gap-2 font-medium">
          <Check className="mt-0.5 h-5 w-5 shrink-0 text-brand-green" />
          {estadoInscripcion === "reservada" ? tx.reservado : tx.anotado}
        </p>
        <p className="mt-1 text-sm text-muted-foreground">
          {estadoInscripcion === "reservada" ? tx.reservadoTexto : tx.anotadoTexto}
        </p>
        {/* Con su cuenta, libera el lugar él mismo (casos del portal y el
            reparto, 8): el correo decía «avisanos» y no había dónde. */}
        {conSesion && <NoVoy eventId={eventId} slug={slug} textos={tx} />}
      </div>
    );
  }

  if (soloProfesionales && !esProfesional) {
    return (
      <div className="rounded-xl border bg-card p-5">
        <p className="flex items-start gap-2 font-medium">
          <Lock className="mt-0.5 h-5 w-5 shrink-0 text-brand-orange" />
          {tx.profesionales}
        </p>
        <p className="mt-1 text-sm text-muted-foreground">
          {tx.profesionalesTexto}
        </p>
        <div className="mt-4 flex flex-wrap gap-2.5">
          <Link
            href="/profesionales"
            className="inline-flex h-11 items-center rounded-lg bg-accion px-5 font-medium text-white transition-colors hover:bg-brand-orange-dark"
          >
            {tx.profesionalesBoton}
          </Link>
          {/* El profesional que no entró veía solo «Pedir acceso» (casos del
              cliente web, 23): entra y vuelve a esta ficha. */}
          {!conSesion && (
            <Link
              href={`/ingresar?volver=${encodeURIComponent(`/eventos/${slug}`)}`}
              className="inline-flex h-11 items-center rounded-lg border border-linea px-5 font-medium transition-colors hover:bg-sitio-alt"
            >
              {tx.profesionalesEntrar}
            </Link>
          )}
        </div>
      </div>
    );
  }

  if (agotado) {
    return (
      <div className="rounded-xl border bg-card p-5">
        <p className="font-medium">{tx.agotado}</p>
        <p className="mt-1 text-sm text-muted-foreground">
          {tx.agotadoTexto}
        </p>
        {/* Con el mensaje armado: un «hola» suelto no decía de qué fecha. */}
        <BotonWhatsapp
          enlace={enlaceDeConsulta(whatsapp, tx.agotadoMensaje.replace("{evento}", titulo))}
          variante="secundario"
          className="mt-4"
        >
          {tx.agotadoBoton}
        </BotonWhatsapp>
      </div>
    );
  }

  if (precio > 0 && !pagoOnline && !yaAnotado) {
    return (
      <div className="rounded-xl border bg-card p-5">
        <p className="font-medium">{tx.tituloPago}</p>
        <BotonWhatsapp
          enlace={enlaceDeConsulta(whatsapp, tx.pagoMensaje.replace("{evento}", titulo))}
          tamano="grande"
          className="mt-4 w-full"
        >
          {tx.porWhatsapp}
        </BotonWhatsapp>
      </div>
    );
  }

  return (
    <form action={accion} className="space-y-3 rounded-xl border bg-card p-5">
      <input type="hidden" name="eventId" value={eventId} />
      <input type="hidden" name="slug" value={slug} />

      <div>
        <p className="font-medium">
          {precio > 0 ? tx.tituloPago : tx.titulo}
        </p>
        <p className="text-sm text-muted-foreground">
          {precio > 0 ? tx.detallePago : tx.detalle}
        </p>
      </div>

      <Campo
        nombre="nombre"
        etiqueta={tx.nombre}
        defecto={nombre}
        autoComplete="name"
        requerido
      />
      <Campo
        nombre="email"
        etiqueta={tx.email}
        tipo="email"
        defecto={email}
        autoComplete="email"
        requerido
      />
      <Campo
        nombre="telefono"
        etiqueta={tx.telefono}
        defecto={telefono}
        autoComplete="tel"
      />

      {estado.error && (
        <p className="flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          {estado.error}
        </p>
      )}

      <button
        type="submit"
        disabled={enviando}
        className="inline-flex h-12 w-full items-center justify-center gap-2 rounded-lg bg-accion text-base font-medium text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
      >
        {enviando ? (
          <>
            <Loader2 className="h-4 w-4 animate-spin" />
            {precio > 0 ? tx.enviandoPago : tx.enviando}
          </>
        ) : precio > 0 ? (
          tx.botonPago
        ) : (
          tx.boton
        )}
      </button>

      {precio > 0 && !enVivo && (
        <p className="text-sm text-muted-foreground">
          {tx.prueba}
        </p>
      )}
    </form>
  );
}

function Campo({
  nombre,
  etiqueta,
  tipo = "text",
  defecto,
  autoComplete,
  requerido = false,
}: {
  nombre: string;
  etiqueta: string;
  tipo?: string;
  defecto?: string | null;
  autoComplete?: string;
  requerido?: boolean;
}) {
  return (
    <div>
      <label htmlFor={nombre} className="block text-sm font-medium">
        {etiqueta}
        {requerido && <span className="text-acento-texto" aria-hidden="true">
            {" *"}
          </span>}
      </label>
      <input
        id={nombre}
        name={nombre}
        type={tipo}
        required={requerido}
        defaultValue={defecto ?? undefined}
        autoComplete={autoComplete}
        className="mt-1 h-11 w-full rounded-lg border bg-background px-3 text-base"
      />
    </div>
  );
}

/** «No voy a poder ir»: dos toques, para no soltar el lugar sin querer. */
function NoVoy({ eventId, slug, textos: tx }: { eventId: string; slug: string; textos: TextosDeAnotarse }) {
  const [confirmando, setConfirmando] = useState(false);
  const [resultado, setResultado] = useState<EstadoInscripcion>({});
  const [pendiente, startTransition] = useTransition();
  if (resultado.ok) {
    return <p className="mt-4 text-base font-medium" role="status">{resultado.ok}</p>;
  }
  return (
    <div className="mt-4">
      <button
        type="button"
        disabled={pendiente}
        onClick={() => {
          if (!confirmando) {
            setConfirmando(true);
            return;
          }
          startTransition(async () => setResultado(await noVoy(eventId, slug)));
        }}
        className={`inline-flex h-11 items-center gap-2 rounded-lg border px-4 font-medium transition-colors disabled:opacity-60 ${
          confirmando ? "border-brand-red text-brand-red hover:bg-brand-red/5" : "border-linea hover:bg-sitio-alt"
        }`}
      >
        {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
        {confirmando ? tx.noVoyConfirmar : tx.noVoy}
      </button>
      {resultado.error && (
        <p role="alert" className="mt-2 flex items-center gap-2 text-sm text-brand-red">
          <AlertCircle className="h-4 w-4 shrink-0" />
          {resultado.error}
        </p>
      )}
    </div>
  );
}
