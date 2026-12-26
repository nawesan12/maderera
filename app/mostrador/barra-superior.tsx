"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, ArrowRight, Banknote, Loader2, UserRoundCog, WifiOff } from "lucide-react";
import { cerrarSesion } from "@/lib/api/salir";
import { olvidarBorrador } from "@/lib/checkout/borrador";
import { diaCorto, formatearMonto, hoyEnArgentina } from "@/lib/formato";
import type { EstadoCola } from "@/lib/mostrador/offline/use-cola";
import type { EstadoConexion } from "@/lib/mostrador/offline/use-conexion";
import type { Sucursal, Turno } from "./tipos";

export function BarraSuperior({
  conexion,
  cola,
  usuario,
  sucursales,
  sucursal,
  turno,
  cajaAbierta,
  onCaja,
  terminal,
  deOtros = null,
}: {
  /**
   * Lo que cobró otra persona y entró a este cajón (un recibo desde el
   * panel): «Debería haber» subía en silencio y el arqueo daba un faltante
   * que no era (mes simulado, M2S2-063).
   */
  deOtros?: { monto: number; quien: string } | null;
  conexion: EstadoConexion;
  cola: EstadoCola;
  usuario: { nombre: string };
  sucursales: Sucursal[];
  sucursal: Sucursal;
  turno: Turno | null;
  /**
   * Si la caja está abierta, aunque el turno todavía no haya llegado del
   * servidor: recién abierta desde el cobro, el botón ya decía «Cobrar» y
   * esto seguía en «Abrir caja» hasta el refresh (comité de T4).
   */
  cajaAbierta: boolean;
  onCaja: () => void;
  /** La terminal de esta máquina: el código, o el selector para vincularla. */
  terminal?: ReactNode;
}) {
  /*
   * La caja que quedó abierta de otro día: el turno de ayer (o de hace tres
   * semanas) seguía sumando ventas como si fuera el de hoy, y el botón verde
   * no decía nada. Se marca en ámbar con el día, para que se cierre y se cuente.
   */
  const deOtroDia =
    turno != null && hoyEnArgentina(new Date(turno.abiertaAt)) !== hoyEnArgentina()
      ? diaCorto.format(new Date(turno.abiertaAt))
      : null;

  return (
    // En la tablet vertical no entra todo en una fila: se parte en dos.
    <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-4 gap-y-2 border-b border-linea px-4 py-2 lg:flex-nowrap lg:py-0">
      {/* «Mostrador» era un enlace que llevaba al inicio del panel: el
          nombre no decía a dónde iba. Ahora la salida dice «Panel», con su
          flecha, y el nombre de la pantalla queda como título. */}
      <Link
        href="/admin"
        className="-ml-2 inline-flex h-11 items-center gap-1.5 rounded-lg px-2 text-base font-medium text-texto-2 transition-colors hover:bg-hundida hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" aria-hidden="true" />
        Panel
      </Link>
      <h1 className="text-base font-bold tracking-tight">Mostrador</h1>

      <div className="flex items-center gap-1.5">
        {sucursales.map((s) => (
          <Link
            key={s.id}
            href={`/mostrador?sucursal=${s.slug}`}
            aria-current={s.id === sucursal.id ? "page" : undefined}
            className={`inline-flex h-11 items-center rounded-lg px-3.5 text-[15px] font-medium transition-colors ${
              s.id === sucursal.id
                ? "bg-accion text-white"
                : "bg-hundida text-foreground hover:bg-muted"
            }`}
          >
            {s.nombre}
          </Link>
        ))}
      </div>

      {/* El estado de conexión, medido con el latido y no con
          `navigator.onLine`, que en un wifi sin salida a internet dice que sí.
          Va acá arriba porque cambia lo que se puede hacer: sin servidor no se
          abre ni se cierra caja, y el comprobante fiscal queda deshabilitado. */}
      {!conexion.enLinea && (
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-semibold estado-espera">
          <WifiOff className="h-3.5 w-3.5" />
          Sin conexión
        </span>
      )}

      {cola.sinSubir > 0 && (
        // Se suben solas cuando vuelve la conexión.
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-semibold estado-espera">
          {cola.sinSubir === 1 ? "1 venta sin enviar" : `${cola.sinSubir} ventas sin enviar`}
        </span>
      )}

      {cola.atascadas > 0 && (
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-semibold estado-problema">
          {cola.atascadas} venta{cola.atascadas > 1 ? "s" : ""} trabada
          {cola.atascadas > 1 ? "s" : ""}
        </span>
      )}

      {conexion.desfasajeMin !== null && (
        // La hora de esta máquina se usa para las ventas hechas sin conexión.
        <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-semibold estado-problema">
          Reloj corrido {conexion.desfasajeMin} min
        </span>
      )}

      <span className="ml-auto" />
      {terminal}

      {/* Abierta, dice cuánto hay; cerrada, dice lo que hay que hacer y se ve
          como botón —borde y flecha—: «Caja cerrada» se leía como un estado y
          nadie la tocaba (T4, hallazgo 19). Sin el rojo de los problemas:
          abrir la caja es el primer paso del día, no un error, y el rojo
          queda para lo que salió mal (comité de T4). */}
      <button
        onClick={onCaja}
        // En una línea: con «Caja $ 15.299.520» y lo cobrado por otros, a 1280
        // el botón se partía en dos renglones y aplastaba al vendedor
        // (recorrido con volumen).
        className={`inline-flex min-h-11 shrink-0 items-center gap-2 whitespace-nowrap rounded-lg px-3.5 py-1 text-sm font-semibold transition-colors ${
          cajaAbierta
            ? `${deOtroDia ? "estado-espera" : "estado-ok"} bg-[var(--estado-fondo)] text-[var(--estado-tinta)]`
            : "border border-linea bg-card text-foreground hover:bg-hundida"
        }`}
      >
        <Banknote className="h-4 w-4" />
        {cajaAbierta ? (
          <>
            {turno ? `Caja ${formatearMonto(turno.esperado)}` : "Caja abierta"}
            {deOtroDia && (
              <span className="text-xs font-semibold" title="La caja no se cerró ese día: contá la plata y cerrala">
                desde el {deOtroDia}
              </span>
            )}
            {deOtros && (
              <span
                className="rounded-md bg-background/60 px-1.5 py-0.5 text-xs font-semibold"
                title={`${formatearMonto(deOtros.monto)} que cobró ${deOtros.quien || "otra persona"} y entraron a esta caja`}
              >
                {/* La cifra en la letra de los números; el nombre, en la del texto. */}
                <span className="tabular">+{formatearMonto(deOtros.monto)}</span>
                {deOtros.quien && ` de ${quienesCortos(deOtros.quien)}`}
              </span>
            )}
          </>
        ) : (

          <>
            Abrir caja
            <ArrowRight className="h-4 w-4" />
          </>
        )}
      </button>

      <CambiarDeVendedor nombre={usuario.nombre} sucursal={sucursal.slug} />
    </header>
  );
}

/**
 * Quién vende, y cómo dejarle el lugar a otro (casos del mostrador, 16).
 *
 * La sesión dura 30 días (E-06): el que se iba a almorzar dejaba la suya
 * abierta y el de la tarde vendía, anulaba y cobraba a nombre del de la
 * mañana. El nombre era un texto gris que nadie miraba. Ahora es un botón:
 * cierra la sesión y vuelve al ingreso, con el mostrador como destino. La
 * venta a medio cargar y las que están en espera no se pierden: son de esta
 * caja, no de la persona.
 */
/**
 * Quiénes cobraron en esta caja, cortito para la barra: con dos o más, «2
 * personas» (los nombres enteros van en el título). «Volumen vendedor2,
 * Volumen vendedor3» partía el botón de la caja en dos renglones.
 */
export function quienesCortos(quien: string): string {
  const nombres = quien.split(",").map((n) => n.trim()).filter(Boolean);
  return nombres.length > 1 ? `${nombres.length} personas` : (nombres[0] ?? quien);
}

function CambiarDeVendedor({ nombre, sucursal }: { nombre: string; sucursal: string }) {
  const router = useRouter();
  const [saliendo, setSaliendo] = useState(false);
  return (
    <button
      type="button"
      disabled={saliendo}
      onClick={async () => {
        setSaliendo(true);
        try {
          await cerrarSesion();
        } finally {
          // Lo que la persona anterior tipeó en la tienda no pasa a la siguiente.
          olvidarBorrador();
          router.push(`/ingresar?cambio=1&volver=${encodeURIComponent(`/mostrador?sucursal=${sucursal}`)}`);
          router.refresh();
        }
      }}
      title="Cerrar tu sesión para que venda otra persona"
      className="inline-flex min-h-11 min-w-0 items-center gap-2 rounded-lg border border-linea px-3 text-sm font-medium transition-colors hover:bg-hundida disabled:opacity-60"
    >
      {saliendo ? <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" /> : <UserRoundCog className="h-4 w-4" aria-hidden="true" />}
      <span className="max-w-[10rem] truncate">{nombre}</span>
      <span className="shrink-0 whitespace-nowrap text-muted-foreground">· Cambiar</span>
    </button>
  );
}
