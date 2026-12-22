"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { ArrowRight, Check, Clock, Copy, MessageCircle, Ticket, X } from "lucide-react";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import {
  CLAVE_DEL_VISITANTE,
  ESPERA_MINIMA_MS,
  VENTANA_DEL_TIRON_MS,
  abreAparte,
  enlaceDelCupon,
  enlaceValido,
  esTironHaciaArriba,
  leerMarca,
  rellenar,
  restante,
  rutaSinAviso,
  tiempoRestante,
  type CuponDeSalida,
} from "@/lib/cupon-de-salida";
import { ConSaltos } from "@/components/sitio/con-saltos";
import { deSiempre, type TextosResueltos } from "@/lib/sitio/editables/avisos";

/*
 * La marca del visitante, como almacén externo: `useSyncExternalStore` da
 * null en el servidor y en la hidratación (no hay píldora en el HTML, así que
 * no hay diferencia que reconciliar) y la marca de verdad apenas se monta.
 * Sin `localStorage` (navegación privada de algunos navegadores) queda en
 * memoria: el aviso sale una vez por pestaña en vez de una por día, que es lo
 * más parecido que se puede.
 */
const AVISO = "mjbj-cupon-salida";
let enMemoria: string | null = null;

function suscribir(avisar: () => void) {
  window.addEventListener("storage", avisar);
  window.addEventListener(AVISO, avisar);
  return () => {
    window.removeEventListener("storage", avisar);
    window.removeEventListener(AVISO, avisar);
  };
}

function marcaCruda(): string | null {
  try {
    return window.localStorage.getItem(CLAVE_DEL_VISITANTE) ?? enMemoria;
  } catch {
    return enMemoria;
  }
}

function marcar(desde: number) {
  enMemoria = JSON.stringify({ desde });
  try {
    window.localStorage.setItem(CLAVE_DEL_VISITANTE, enMemoria);
  } catch {
    // Queda en memoria.
  }
  window.dispatchEvent(new Event(AVISO));
}

/*
 * El reloj de la cuenta regresiva, de a medio minuto: «Vence en 23 h 41 min»
 * no necesita segundos, y un número que cambia cada segundo distrae de lo que
 * hay que leer. El valor está redondeado para que dos lecturas seguidas den
 * lo mismo, que es lo que pide `useSyncExternalStore`.
 */
const PASO_DEL_RELOJ = 30_000;
function suscribirReloj(avisar: () => void) {
  const t = window.setInterval(avisar, PASO_DEL_RELOJ / 2);
  return () => window.clearInterval(t);
}
const ahoraRedondeado = () => Math.floor(Date.now() / PASO_DEL_RELOJ) * PASO_DEL_RELOJ;
const ahoraEnElServidor = () => 0;
const nada = () => null;

/** ¿Hay otro diálogo abierto? El aviso de bienvenida, el menú, el asistente. */
function hayOtroDialogo() {
  return !!document.querySelector('[role="dialog"], [role="alertdialog"], [aria-modal="true"]');
}

/**
 * El aviso «No te vayas»: cuando la persona está por irse, un código de
 * descuento para usar por WhatsApp durante unas horas (pedido de la clienta,
 * 8/12/2026). Desde el 22/12 el botón también puede llevar a una página del
 * sitio. Se edita en Tienda y contenido; la lógica sin navegador está en
 * `lib/cupon-de-salida.ts`.
 *
 * **Cuándo salta.** En la computadora, cuando el puntero sale de la página
 * por arriba —hacia las pestañas o la barra de direcciones—, que es el gesto
 * de irse. En el teléfono no hay puntero: salta con un tirón hacia arriba
 * después de haber bajado bastante (`esTironHaciaArriba`), el gesto de volver
 * a la barra del navegador. Se descartó atrapar el botón «atrás» del
 * teléfono: hay que meter una entrada falsa en el historial, y entonces
 * «atrás» deja de llevar atrás, que es justo lo que no puede romper un aviso
 * que pide que no te vayas. En los dos casos, nunca antes de unos segundos en
 * el sitio, ni con otro diálogo abierto, ni en el carrito o al pagar.
 *
 * **Una vez por período.** Las horas del beneficio corren desde que la
 * persona lo ve por primera vez, y mientras corren el aviso no vuelve a
 * saltar aunque lo cierre: queda una píldora chica al lado del WhatsApp
 * flotante para verlo de nuevo. Vencido, la píldora se va, y el próximo gesto
 * de irse abre un período nuevo.
 */
export function CuponDeSalidaEnElSitio({
  cupon,
  whatsapp,
  textos,
}: {
  cupon: CuponDeSalida;
  whatsapp: string;
  /** Lo fijo del aviso («Beneficio activo», «Copiar»…), editable desde el panel. */
  textos?: TextosResueltos;
}) {
  const marca = leerMarca(useSyncExternalStore(suscribir, marcaCruda, nada));
  const ahora = useSyncExternalStore(suscribirReloj, ahoraRedondeado, ahoraEnElServidor);
  const [abierto, setAbierto] = useState(false);
  const queda = ahora ? restante(marca, cupon.horas, ahora) : 0;
  const vigente = queda > 0;

  useEffect(() => {
    if (!cupon.activo || vigente) return;

    function intentar() {
      if (performance.now() < ESPERA_MINIMA_MS) return;
      if (document.visibilityState !== "visible") return;
      if (rutaSinAviso(window.location.pathname) || hayOtroDialogo()) return;
      marcar(Date.now());
      setAbierto(true);
    }

    // La computadora: el puntero se va por el borde de arriba.
    function alSalir(e: MouseEvent) {
      if (!e.relatedTarget && e.clientY <= 0) intentar();
    }
    document.addEventListener("mouseout", alSalir);

    // El teléfono: lo más abajo que llegó y por dónde anduvo en el último
    // medio segundo. Solo con pantalla táctil: en la computadora la rueda
    // sube rápido sin que nadie se esté yendo.
    const tactil = window.matchMedia("(pointer: coarse)").matches;
    let bajo = 0;
    let recorrido: { t: number; y: number }[] = [];
    function alDesplazar() {
      const y = window.scrollY;
      const t = performance.now();
      bajo = Math.max(bajo, y);
      recorrido = recorrido.filter((p) => t - p.t <= VENTANA_DEL_TIRON_MS);
      recorrido.push({ t, y });
      const subio = Math.max(...recorrido.map((p) => p.y)) - y;
      if (esTironHaciaArriba(bajo, subio, window.innerHeight)) {
        recorrido = [];
        intentar();
      }
    }
    if (tactil) window.addEventListener("scroll", alDesplazar, { passive: true });

    return () => {
      document.removeEventListener("mouseout", alSalir);
      window.removeEventListener("scroll", alDesplazar);
    };
  }, [cupon.activo, vigente]);

  if (!cupon.activo) return null;
  const enlace = enlaceDelCupon(whatsapp, cupon);

  return (
    <>
      {vigente && !abierto && (
        <button
          type="button"
          onClick={() => setAbierto(true)}
          aria-haspopup="dialog"
          aria-label={`Ver tu código de ${cupon.porcentaje} % de descuento. Vence en ${tiempoRestante(queda)}.`}
          className="flotante-cupon fixed bottom-[5.375rem] right-4 z-50 flex h-8 animate-in items-center gap-1.5 rounded-full bg-oscuro-marca pl-2.5 pr-3 text-sm font-semibold text-white shadow-lg fade-in-0 slide-in-from-bottom-2 duration-300 hover:bg-[#35302a] motion-reduce:animate-none sm:bottom-[5.875rem] sm:right-6 sm:h-9 sm:text-[15px] lg:bottom-[6.125rem]"
        >
          <Ticket className="h-4 w-4 text-marca-naranja" aria-hidden />
          <span className="tabular-nums">{cupon.porcentaje}&#8239;% off</span>
          <span className="font-normal tabular-nums text-white/70" aria-hidden>
            · {tiempoRestante(queda).replace(/ min$/, " min")}
          </span>
        </button>
      )}

      <Dialog open={abierto} onOpenChange={setAbierto}>
        <DialogContent
          showCloseButton={false}
          className="gap-0 overflow-hidden border-0 p-0 sm:max-w-[25rem] motion-reduce:animate-none"
        >
          <PiezaDelCupon cupon={cupon} enlace={enlace} queda={queda} textos={textos} alUsar={() => setAbierto(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

/**
 * Lo de adentro del diálogo. Aparte para que la tarjeta del panel dibuje
 * esto mismo como vista previa, sin el diálogo alrededor (como
 * `PiezaDelAviso` en `components/aviso-modal.tsx`).
 *
 * El orden es el de la lectura en dos segundos: «No te vayas», el descuento
 * en grande, el código, cuánto le queda y el botón. `enlace` es el de
 * `enlaceDelCupon`: WhatsApp con el mensaje o la página que se eligió.
 */
export function PiezaDelCupon({
  cupon,
  enlace,
  queda,
  vistaPrevia = false,
  alUsar,
  textos,
}: {
  cupon: CuponDeSalida;
  enlace: string;
  /** Milisegundos que le quedan al beneficio. */
  queda: number;
  vistaPrevia?: boolean;
  alUsar?: () => void;
  /** Sin ellos (la vista previa del panel), los de siempre. */
  textos?: TextosResueltos;
}) {
  const t = (clave: string) => textos?.[clave] ?? deSiempre(clave);
  const Titulo = vistaPrevia ? "p" : DialogTitle;
  const Descripcion = vistaPrevia ? "p" : DialogDescription;
  const inerte = vistaPrevia ? -1 : undefined;
  const aPagina = cupon.destino === "pagina" && enlaceValido(cupon.enlace);
  const aparte = abreAparte(enlace);

  return (
    <div className="text-left" onKeyDown={vistaPrevia ? undefined : atraparTab}>
      {/* La franja oscura de la marca, igual en los dos temas, con el
          naranja de la «m» como luz en la esquina. */}
      <div className="relative overflow-hidden bg-oscuro-marca px-6 pb-6 pt-5 text-white">
        <div
          aria-hidden
          className="pointer-events-none absolute -right-16 -top-20 h-56 w-56 rounded-full bg-[radial-gradient(circle,rgb(236_125_56/0.38),transparent_65%)]"
        />
        <div className="relative flex items-center justify-between gap-3">
          <p className="flex items-center gap-2 text-[12px] font-bold uppercase tracking-[0.1em] text-white/75">
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full rounded-full bg-marca-naranja opacity-70 motion-safe:animate-ping" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-marca-naranja" />
            </span>
            {t("avisos.cupon.beneficio")}
          </p>
          {vistaPrevia ? (
            <span className="-mr-2 flex h-9 w-9 items-center justify-center text-white/70" aria-hidden>
              <X className="h-5 w-5" />
            </span>
          ) : (
            <DialogClose
              className="-mr-2 flex h-9 w-9 items-center justify-center rounded-full text-white/70 transition-colors hover:bg-white/10 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-marca-naranja"
              aria-label="Cerrar"
            >
              <X className="h-5 w-5" />
            </DialogClose>
          )}
        </div>

        <Titulo className="relative mt-3 font-heading text-[28px] font-semibold leading-[1.05] tracking-[-0.025em] text-white">
          {rellenar(cupon.titulo, cupon)}
        </Titulo>

        <div className="relative mt-4 flex items-end gap-3">
          <p className="font-heading text-[76px] font-bold leading-[0.78] tracking-[-0.05em] text-marca-naranja tabular-nums">
            {cupon.porcentaje}
            <span className="ml-0.5 align-top text-[44px] tracking-[-0.02em]">%</span>
          </p>
          <p className="pb-0.5 text-[13px] font-bold uppercase leading-tight tracking-[0.08em] text-white/80">
            <ConSaltos texto={t(aPagina ? "avisos.cupon.descuento.pagina" : "avisos.cupon.descuento.parrafo")} />
          </p>
        </div>
      </div>

      <div className="space-y-4 bg-popover px-6 pb-5 pt-5">
        <Descripcion className="text-base leading-snug text-texto-2">{rellenar(cupon.texto, cupon)}</Descripcion>

        <Codigo codigo={cupon.codigo} inerte={vistaPrevia} t={t} />

        <p className="flex items-center gap-2 text-[15px] text-texto-2">
          <Clock className="h-4 w-4 shrink-0 text-acento-texto" aria-hidden />
          <span>
            {t("avisos.cupon.vence")} <strong className="font-semibold text-foreground tabular-nums">{tiempoRestante(queda)}</strong>
          </span>
        </p>

        {/* Los dos botones se editan en la tarjeta del aviso (00973), no en
            Textos del sitio: el principal puede llevar a WhatsApp, con su
            verde y su ícono, o a una página, con el naranja de las acciones
            del sitio y la flecha de «seguir». */}
        <a
          href={vistaPrevia ? undefined : enlace}
          target={aparte ? "_blank" : undefined}
          rel={aparte ? "noopener noreferrer" : undefined}
          tabIndex={inerte}
          onClick={alUsar}
          {...(aPagina ? { "data-cupon-pagina": true } : { "data-cupon-whatsapp": true })}
          className={`flex min-h-12 w-full items-center justify-center gap-2 rounded-[10px] px-5 py-2.5 text-center text-base font-semibold leading-tight text-white ${
            aPagina ? "bg-accion hover:bg-accion-hover" : "bg-whatsapp-boton hover:bg-whatsapp-boton-hover"
          }`}
        >
          {!aPagina && <MessageCircle className="h-5 w-5 shrink-0" aria-hidden />}
          {cupon.boton}
          {aPagina && <ArrowRight className="h-5 w-5 shrink-0" aria-hidden />}
        </a>

        {vistaPrevia ? (
          <span className="block py-1 text-center text-[15px] text-texto-2">{cupon.cerrar}</span>
        ) : (
          <DialogClose className="mx-auto block rounded-md px-3 py-1 text-[15px] text-texto-2 underline-offset-4 hover:text-foreground hover:underline">
            {cupon.cerrar}
          </DialogClose>
        )}
      </div>
    </div>
  );
}

/**
 * Tab da la vuelta adentro del diálogo. El de base-ui lo promete con sus
 * guardas, pero del último botón el foco se iba a la barra del sitio (medido
 * con Playwright, y lo mismo pasa con el Confirmar del panel): detrás del
 * fondo oscuro, sin ver dónde está el foco.
 */
function atraparTab(e: React.KeyboardEvent<HTMLDivElement>) {
  if (e.key !== "Tab") return;
  const caja = e.currentTarget.closest<HTMLElement>('[role="dialog"]') ?? e.currentTarget;
  const enfocables = [...caja.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])')];
  if (!enfocables.length) return;
  const primero = enfocables[0];
  const ultimo = enfocables[enfocables.length - 1];
  if (e.shiftKey && document.activeElement === primero) {
    e.preventDefault();
    ultimo.focus();
  } else if (!e.shiftKey && document.activeElement === ultimo) {
    e.preventDefault();
    primero.focus();
  }
}

/**
 * El código, con su borde de cupón y «Copiar» al lado: toda la caja copia,
 * porque en el teléfono el botón solo es un blanco chico. Sin el portapapeles
 * (http, permisos) queda seleccionado para copiarlo a mano.
 */
function Codigo({ codigo, inerte, t }: { codigo: string; inerte: boolean; t: (clave: string) => string }) {
  const [copiado, setCopiado] = useState(false);
  const texto = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (!copiado) return;
    const t = window.setTimeout(() => setCopiado(false), 2200);
    return () => window.clearTimeout(t);
  }, [copiado]);

  async function copiar() {
    try {
      await navigator.clipboard.writeText(codigo);
      setCopiado(true);
    } catch {
      const n = texto.current;
      if (!n) return;
      const rango = document.createRange();
      rango.selectNodeContents(n);
      const sel = window.getSelection();
      sel?.removeAllRanges();
      sel?.addRange(rango);
    }
  }

  return (
    <div>
      <button
        type="button"
        onClick={inerte ? undefined : copiar}
        tabIndex={inerte ? -1 : undefined}
        aria-label={copiado ? `Código ${codigo} copiado` : `Copiar el código ${codigo}`}
        className="group flex w-full items-center justify-between gap-3 rounded-xl border-2 border-dashed border-accion/45 bg-naranja-tenue py-2.5 pl-4 pr-2.5 text-left transition-colors hover:border-accion/70 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accion"
      >
        <span className="min-w-0">
          <span className="block text-[11.5px] font-bold uppercase tracking-[0.08em] text-acento-sobre-claro">
            {t("avisos.cupon.tu-codigo")}
          </span>
          <span
            ref={texto}
            className="block select-all truncate font-mono text-[22px] font-bold leading-tight tracking-[0.06em] text-foreground"
          >
            {codigo}
          </span>
        </span>
        <span
          className={`inline-flex h-9 shrink-0 items-center gap-1.5 rounded-lg px-3 text-[15px] font-semibold transition-colors ${
            copiado
              ? "bg-saldo-favor/15 text-saldo-favor"
              : "bg-card text-foreground shadow-sm group-hover:bg-background"
          }`}
        >
          {copiado ? <Check className="h-4 w-4" aria-hidden /> : <Copy className="h-4 w-4" aria-hidden />}
          {copiado ? t("avisos.cupon.copiado") : t("avisos.cupon.copiar")}
        </span>
      </button>
      <span role="status" className="sr-only">
        {copiado ? "Código copiado" : ""}
      </span>
    </div>
  );
}
