"use client";

import { distintivoDeLista } from "@/lib/cuenta/portal";
import { useActionState, useEffect, useRef, useState, useTransition } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  AlertCircle,
  ArrowLeft,
  BellOff,
  Bot,
  Check,
  CheckCheck,
  CheckCircle2,
  Clock,
  FileText,
  FlaskConical,
  History,
  IdCard,
  Loader2,
  MapPin,
  MessageSquareText,
  Paperclip,
  Reply,
  RotateCw,
  Scissors,
  Send,
  Smartphone,
  SquarePen,
  Undo2,
  UserRound,
  X,
} from "lucide-react";
import {
  asignarConversacion,
  cambiarEstadoConversacion,
  enviarDocumento,
  reaccionar,
  reintentarDescarga,
  reintentarMensaje,
  responder,
  simularEntrante,
  type EstadoWhatsapp,
} from "./actions";
import { conEnlaces, etiquetaDia, horaMensaje, jidCorto, otraPersonaAtendiendo, primerNombre, tramosDeWhatsapp } from "./formato-wa";
import { atiendoYo, devolverAlBot } from "./configuracion/acciones";
import { CompositorPlantilla } from "./compositor-plantilla";
import { ElegirDocumento } from "./elegir-documento";
import type { Persona } from "./bandeja";
import type { DetalleConversacion, MensajeDeLaBandeja } from "@/lib/dal/admin/whatsapp";
import type { PlantillaDisponible } from "@/lib/dal/admin/whatsapp";
import { restanteLegible } from "@/lib/whatsapp/ventana";
import { fraseDeLaDerivacion } from "@/lib/whatsapp/derivaciones";
import { enlaceWaMe } from "@/lib/whatsapp/aviso-manual";
import { tomarBorrador } from "@/lib/whatsapp/borrador";
import { Confirmar } from "@/components/admin/confirmar";
import { ConfirmarTope } from "./confirmar-tope";
import { ComprobanteDelPedido } from "./comprobante-del-pedido";
import { PanelCliente } from "./panel-cliente";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { formatearMonto, formatearPeso } from "@/lib/formato";

import { boton } from "@/components/ui/boton";
const estadoInicial: EstadoWhatsapp = {};

/** Las reacciones que se usan de verdad para contestar sin escribir. */
const REACCIONES = ["👍", "✅", "🙏", "❤️"];

interface Citado {
  waMessageId: string;
  cuerpo: string;
}

export function Hilo({
  detalle,
  plantillas,
  personal,
  usuarioId,
  modoDemo,
  alto = "max-h-[calc(100vh-16rem)] min-h-[32rem]",
  clienteAlCostado = "2xl",
  botApagado = false,
  alAbrirALaVista = false,
}: {
  detalle: DetalleConversacion;
  plantillas: PlantillaDisponible[];
  personal: Persona[];
  usuarioId: string;
  modoDemo: boolean;
  /** Clases de alto: cambian entre el panel y el puesto de atención. */
  alto?: string;
  /**
   * Desde qué ancho el panel del cliente va en su columna. Por debajo se
   * abre con el botón de la cabecera (mes simulado: en el teléfono no había
   * cómo armar el presupuesto o el corte desde la conversación).
   */
  clienteAlCostado?: "xl" | "2xl";
  /** El bot está apagado para todas: no hay nada que tomar acá. */
  botApagado?: boolean;
  /** En el panel (no en el puesto de atención, que ya ocupa la pantalla): al abrirla, la página se mueve hasta mostrarla entera. */
  alAbrirALaVista?: boolean;
}) {
  const [verCliente, setVerCliente] = useState(false);
  const pathname = usePathname();
  const parametros = useSearchParams();

  /*
   * El texto va controlado: React vacía los formularios al terminar una
   * acción, aunque haya fallado, y lo escrito tiene que quedarse para
   * reintentar o para confirmar con el tope pasado. Se borra solo si salió.
   */
  const [texto, setTexto] = useState("");
  // Lo que otra pantalla dejó escrito para esta charla (Cobranzas, al
  // acreditar el comprobante que mandó por acá): se revisa y se manda. Va
  // por sessionStorage y se lee una vez (lib/whatsapp/borrador): por la
  // dirección (`?texto=`), cualquier enlace dejaba escrito un mensaje
  // (revisión de seguridad del 29/12).
  useEffect(() => {
    const borrador = tomarBorrador(detalle.id);
    if (!borrador) return;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- sessionStorage existe recién en el navegador
    setTexto(borrador);
    // Con el foco al final: se revisa y se manda con Enter, sin buscar el
    // campo (recorrido del 29/12: abría con el mensaje y el foco en nada).
    requestAnimationFrame(() => {
      const campo = campoRef.current;
      if (!campo) return;
      campo.focus();
      campo.setSelectionRange(campo.value.length, campo.value.length);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- solo al abrirla (la charla cambia con `key`)
  }, []);
  const [, iniciarRespuesta] = useTransition();
  const [estado, accionResponder, enviando] = useActionState(async (previo: EstadoWhatsapp, datos: FormData) => {
    const resultado = await responder(previo, datos);
    if (!resultado.error) setTexto("");
    return resultado;
  }, estadoInicial);
  /**
   * Qué compositor se muestra. «auto» deja que lo decida la ventana y el
   * último envío: fuera de las 24 h, o si Meta rechazó por eso, aparece el
   * selector de plantillas solo, en lugar de dejar a la persona con un error
   * y sin salida.
   */
  const [modo, setModo] = useState<"auto" | "texto" | "plantilla" | "documento">("auto");
  const [citado, setCitado] = useState<Citado | null>(null);

  /*
   * Contestar desde la app del teléfono (WhatsApp Business, Desktop o Web con
   * el número de la maderera): gratis, sin ventana de 24 h y sin plantilla.
   * Con la coexistencia lo que se manda desde ahí vuelve a esta bandeja como
   * «desde el teléfono»; sin ella, queda solo en el teléfono.
   */
  const waId = detalle.sinNumero ? null : detalle.waJid.split("@")[0];
  const gratis = waId ? enlaceWaMe(`+${waId}`) : null;
  /** Lo que se está escribiendo viaja al teléfono: se arma al tocar, no en cada tecla. */
  const conLoEscrito = () => (waId ? enlaceWaMe(`+${waId}`, texto.trim() || null) : null);
  const telefonoRef = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    function alApretar(e: KeyboardEvent) {
      if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.code !== "KeyW") return;
      if (document.querySelector('[role="dialog"][data-open], [role="alertdialog"][data-open]')) return;
      if (!telefonoRef.current) return;
      e.preventDefault();
      telefonoRef.current.click();
    }
    window.addEventListener("keydown", alApretar);
    return () => window.removeEventListener("keydown", alApretar);
  }, []);

  const ventanaAbierta = detalle.ventanaAbierta;
  const conPlantilla =
    modo === "plantilla" || (modo === "auto" && (!ventanaAbierta || Boolean(estado.requierePlantilla)));

  const finRef = useRef<HTMLDivElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const campoRef = useRef<HTMLTextAreaElement>(null);


  // Al abrir y al llegar un mensaje nuevo, al final: lo último dicho es lo
  // que se está por contestar.
  useEffect(() => {
    finRef.current?.scrollIntoView({ block: "end" });
  }, [detalle.mensajes.length]);

  // Al abrirla, entera a la vista. En el teléfono va sola en la pantalla y
  // queda arriba de todo, con el alto de la pantalla para los mensajes:
  // debajo del título, el cartel y la franja del bot quedaban dos renglones
  // de mensajes, y fuera de las 24 h el compositor tapaba el resto. En la
  // computadora, a 900 px de alto el campo para contestar quedaba debajo
  // del borde (y no se veía lo que llegaba escrito desde Cobranzas).
  const seccionRef = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!alAbrirALaVista) return;
    const telefono = window.matchMedia("(max-width: 1023.98px)").matches;
    seccionRef.current?.scrollIntoView({ block: telefono ? "start" : "nearest" });
  }, [alAbrirALaVista]);

  // Después de mandar, el campo queda vacío y con el foco: contestar tres
  // cosas seguidas es lo normal. Si falló, lo escrito se queda (lo borra la
  // acción, solo cuando salió: ver `setTexto` arriba).

  function volverALista() {
    const nuevos = new URLSearchParams(parametros.toString());
    nuevos.delete("chat");
    return `${pathname}?${nuevos.toString()}`;
  }

  function citar(m: MensajeDeLaBandeja) {
    if (!m.waMessageId) return;
    setCitado({ waMessageId: m.waMessageId, cuerpo: m.cuerpo || (m.mediaTipo === "image" ? "Foto" : m.mediaTipo ? "Archivo" : "Mensaje") });
    setModo("texto");
    campoRef.current?.focus();
  }

  const restante = restanteLegible(detalle.ultimoEntranteAt);
  const otraPersona = otraPersonaAtendiendo(detalle, personal, usuarioId);
  const distintivo = detalle.customerId ? distintivoDeLista(detalle.clienteTipo ?? undefined, detalle.clienteLista) : null;

  return (
    // Solo los mensajes se achican: la cabecera, las franjas y el compositor
    // quedan enteros (a 375 px, fuera de las 24 h, el campo del nombre y la
    // vista previa del mensaje preparado quedaban cortados).
    <section ref={seccionRef} className={`tarjeta flex flex-col overflow-hidden [&>*:not([role=log])]:shrink-0 ${alto}`}>
      {/* Cabecera */}
      {/* El nombre manda: va solo en su renglón con la flecha y el botón del
          cliente, y la asignación y «Resolver» bajan cuando no entran (mes
          simulado: a 375 px el selector se comía el nombre y el teléfono, y
          el chip «Profesional» lo tapaba). */}
      <header className="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-b px-3 py-2 sm:px-4 sm:py-2.5">
        <div className="flex min-w-0 flex-[1_1_14rem] items-center gap-2">
          <Link
            href={volverALista()}
            className="-ml-1 inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-lg transition-colors hover:bg-muted lg:hidden"
            aria-label="Volver a la lista"
          >
            <ArrowLeft className="h-5 w-5" />
          </Link>

          <div className="min-w-0 flex-1">
            {/* Entero, en dos renglones si hace falta: cortado
                («Constructora del Sur Atención …») no se sabía quién era. */}
            <h2 className="line-clamp-2 break-words text-base font-semibold leading-snug">{detalle.nombre}</h2>
            <p className="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
              <span className="tabular truncate">
                {detalle.sinNumero ? "WhatsApp no comparte su número" : jidCorto(detalle.waJid)}
              </span>
              {/* El de su lista («Constructora»), como el portal: no
                  «Profesional» a todos los que no son la general (mes
                  simulado). */}
              {distintivo && (
                <span className="shrink-0 rounded-full bg-naranja-claro px-2 py-0.5 text-xs font-semibold text-acento-sobre-claro">
                  {distintivo}
                </span>
              )}
              {!detalle.customerId && <span className="shrink-0">· sin ficha</span>}
            </p>
          </div>

          <button
            type="button"
            onClick={() => setVerCliente(true)}
            aria-label="Cliente: presupuesto, corte y cuenta"
            title="Cliente"
            className={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-hundida transition-colors hover:bg-muted ${
              clienteAlCostado === "xl" ? "xl:hidden" : "2xl:hidden"
            }`}
          >
            <IdCard className="h-5 w-5" />
          </button>
        </div>

        {/* El selector toma lo que deja «Resuelta» y nunca se le mete abajo
            (a 375 px lo pisaba 7 px y tapaba la flecha): min-w-0 en el
            formulario y el selector, y el botón sin encogerse. */}
        <div className="flex shrink-0 items-center gap-2 max-sm:w-full max-sm:[&>form:first-child]:min-w-0 max-sm:[&>form:first-child]:flex-1 max-sm:[&>form:last-child]:shrink-0 max-sm:[&_select]:w-0 max-sm:[&_select]:min-w-0 max-sm:[&_select]:max-w-none max-sm:[&_select]:flex-1">
          <Asignar
            conversacionId={detalle.id}
            asignado={detalle.asignadoAUserId}
            personal={personal}
            usuarioId={usuarioId}
          />
          <FormularioEstado conversacionId={detalle.id} estado={detalle.estado} />
        </div>
      </header>

      <Dialog open={verCliente} onOpenChange={setVerCliente}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="break-words pr-8">{detalle.clienteNombre ?? detalle.nombre}</DialogTitle>
          </DialogHeader>
          <PanelCliente detalle={detalle} enDialogo />
        </DialogContent>
      </Dialog>

      {/* Resuelta, la franja ya no pide nada (M2S3-072). */}
      {detalle.estado !== "cerrada" && !botApagado && (
        <BotDeLaConversacion
          conversacionId={detalle.id}
          derivada={detalle.botEstado === "derivada"}
          motivo={detalle.botMotivo}
          calla={detalle.botCalla}
          vuelve={detalle.botVuelveAt}
          asignadoA={personal.find((p) => p.id === detalle.asignadoAUserId)?.nombre ?? null}
        />
      )}

      {detalle.derivaciones.length > 0 && <HistorialDeDerivaciones derivaciones={detalle.derivaciones} />}

      {detalle.enRevision.length > 0 && (
        <PresupuestosEnRevision conversacionId={detalle.id} presupuestos={detalle.enRevision} gratis={gratis} />
      )}

      {/* El corte que armó el bot o que mandó del sitio: el enlace iba como
          texto en la burbuja (casos de la bandeja, 3). «Ver» abre el plano,
          donde se le pone precio o se pasa a corte. */}
      {detalle.cortesEnRevision.length > 0 && (
        <ul className="divide-y border-b bg-card" aria-label="Cortes para revisar">
          {detalle.cortesEnRevision.map((c) => (
            <li key={c.token} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2 sm:px-4" data-corte-en-revision>
              <Scissors className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
              <div className="min-w-0 flex-[1_1_12rem]">
                <p className="text-base font-medium">Corte para revisar</p>
                <p className="line-clamp-2 text-sm text-muted-foreground">
                  {c.piezas} {c.piezas === 1 ? "pieza" : "piezas"} en {c.material}
                </p>
              </div>
              <Link
                href={`/corte/c/${c.token}`}
                className="inline-flex min-h-11 shrink-0 items-center justify-center rounded-lg border bg-background px-3.5 text-base font-medium transition-colors hover:bg-muted max-sm:w-full sm:min-h-10"
              >
                Ver el plano
              </Link>
            </li>
          ))}
        </ul>
      )}

      {detalle.bajaAt && (
        <p className="flex items-center gap-2 border-b bg-muted/50 px-4 py-2 text-sm text-muted-foreground">
          <BellOff className="h-4 w-4 shrink-0" />
          {/* Las respuestas a lo que pregunte salen igual. */}
          Pidió no recibir avisos automáticos ({detalle.bajaDetalle ?? "sin detalle"}).
        </p>
      )}

      {/* Mensajes */}
      <div tabIndex={0} role="log" aria-label="Mensajes de la conversación" className="flex-1 space-y-1 overflow-y-auto bg-hundida px-3 py-3 sm:px-4 sm:py-4" aria-live="polite">
        {detalle.mensajes.length === 0 ? (
          <p className="py-3 text-center text-base text-muted-foreground">Todavía no hay mensajes en esta conversación.</p>
        ) : (
          detalle.mensajes.map((mensaje, i) => {
            const anterior = detalle.mensajes[i - 1];
            const cambiaDia =
              !anterior || new Date(anterior.ocurridoAt).toDateString() !== new Date(mensaje.ocurridoAt).toDateString();

            return (
              <div key={mensaje.id}>
                {cambiaDia && (
                  <p className="my-3 text-center">
                    <span className="rounded-full bg-background px-3 py-1 text-sm text-muted-foreground shadow-sm">
                      {etiquetaDia(mensaje.ocurridoAt)}
                    </span>
                  </p>
                )}
                <Burbuja
                  mensaje={mensaje}
                  ventanaAbierta={ventanaAbierta}
                  onCitar={() => citar(mensaje)}
                  comprobante={
                    <ComprobanteDelPedido
                      mensaje={mensaje}
                      pedidos={detalle.paraComprobante ?? []}
                      ventanaAbierta={ventanaAbierta}
                      gratis={gratis}
                      clienteId={detalle.customerId ?? null}
                    />
                  }
                />
              </div>
            );
          })
        )}
        <div ref={finRef} />
      </div>

      {/* Ventana de 24 h: se dice siempre, porque decide qué se puede mandar.
          Abierta, va en la barra del compositor (lo que queda y el botón del
          mensaje preparado): un renglón aparte era uno menos de mensajes a
          375 px y no entraba sin cortarse («Podés contestar li…»). Cerrada,
          tiene su renglón, porque cambia lo que se puede hacer. */}
      {!conPlantilla && modo !== "documento" && !ventanaAbierta && (
        <p
          className="estado-espera flex items-center gap-2 border-t bg-[var(--estado-fondo)] px-3 py-1.5 text-sm text-[var(--estado-tinta)] sm:px-4 sm:py-2"
        >
          <Clock className="h-4 w-4 shrink-0" />
          <span className="min-w-0 flex-1">
            {detalle.ultimoEntranteAt
              ? "Pasaron más de 24 horas: solo se puede mandar un mensaje preparado."
              : "Todavía no te escribió: el primer mensaje tiene que ser uno preparado."}
          </span>
          <button type="button" onClick={() => setModo("plantilla")} className="shrink-0 font-medium underline">
            Elegir uno
          </button>
        </p>
      )}

      {/* Compositor */}
      {modo === "documento" ? (
        <ElegirDocumento
          conversacionId={detalle.id}
          documentos={detalle.documentos}
          ventanaAbierta={ventanaAbierta}
          escribio={!!detalle.ultimoEntranteAt}
          onCerrar={() => setModo("auto")}
          gratis={gratis}
        />
      ) : conPlantilla ? (
        <CompositorPlantilla
          key={detalle.id}
          conversacionId={detalle.id}
          nombre={detalle.nombre}
          plantillas={plantillas}
          ventanaAbierta={ventanaAbierta}
          escribio={!!detalle.ultimoEntranteAt}
          conocidos={detalle.conocidos}
          documentos={detalle.documentos}
          onCerrar={ventanaAbierta ? () => setModo("texto") : null}
          waId={waId}
          amplio={detalle.mensajes.length === 0}
        />
      ) : (
        <form
          ref={formRef}
          onSubmit={(e) => {
            // Con `onSubmit` y no `action`: React vacía el formulario después
            // de una acción aunque haya fallado, y lo escrito tiene que
            // quedarse para reintentar o confirmar con el tope pasado. Se
            // borra recién cuando salió (`setTexto` en la acción).
            e.preventDefault();
            const datos = new FormData(e.currentTarget, (e.nativeEvent as SubmitEvent).submitter);
            // La cita ya viajó en el formulario: se saca de la vista al mandar.
            setCitado(null);
            iniciarRespuesta(() => accionResponder(datos));
          }}
          className="border-t p-2 sm:p-3"
        >
          <input type="hidden" name="conversacionId" value={detalle.id} />
          <input type="hidden" name="citado" value={citado?.waMessageId ?? ""} />

          {estado.error && (
            <p
              role="alert"
              className="estado-problema mb-2 flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base text-[var(--estado-tinta)]"
            >
              <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" />
              {estado.error}
            </p>
          )}
          {estado.requiereConfirmacionTope && <ConfirmarTope gratis={gratis} armar={conLoEscrito} />}

          {otraPersona && (
            <p className="estado-espera mb-2 flex items-center gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-1.5 text-sm font-medium" data-otra-persona suppressHydrationWarning>
              <UserRound className="h-4 w-4 shrink-0" aria-hidden="true" />
              {otraPersona}
            </p>
          )}

          {citado && (
            <div className="mb-2 flex items-start gap-2 rounded-lg border-l-4 border-brand-green bg-muted/60 px-3 py-2">
              <p className="min-w-0 flex-1 truncate text-sm">
                <span className="font-medium">Respondiendo a:</span> {citado.cuerpo}
              </p>
              <button
                type="button"
                onClick={() => setCitado(null)}
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted"
                aria-label="No citar"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          )}

          {/* El texto ocupa todo el ancho: en la columna del medio, con los
              botones al costado, quedaba de tres palabras por renglón. En el
              teléfono «Enviar» sube al lado del texto (un renglón menos de
              compositor es uno más de mensajes, H048): el `order` y el corte
              de renglón solo valen por debajo de `sm`. Los rótulos aparecen
              según el ancho de la columna, no de la pantalla. */}
          <div className="@container">
            <div className="flex flex-wrap items-center gap-1.5 sm:gap-2">
              {/* Un renglón en el teléfono, dos en la computadora. */}
              <textarea
                ref={campoRef}
                name="cuerpo"
                rows={1}
                required
                maxLength={4096}
                placeholder="Escribí tu respuesta…"
                aria-label="Respuesta"
                className="block min-h-[2.75rem] w-full resize-y rounded-lg border bg-background px-3 py-2.5 text-base max-sm:order-1 max-sm:w-auto max-sm:min-w-0 max-sm:flex-1 sm:min-h-[4.25rem]"
                value={texto}
                onChange={(e) => setTexto(e.target.value)}
                onKeyDown={(e) => {
                  // Enter manda, Shift+Enter hace salto de línea: es lo que la
                  // mano ya sabe hacer de usar WhatsApp todo el día.
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    e.currentTarget.form?.requestSubmit();
                  }
                }}
              />
              <span className="hidden basis-full max-sm:order-3 max-sm:block" aria-hidden="true" />
              <span className="contents max-sm:[&>*]:order-4">
                <AdjuntarArchivo conversacionId={detalle.id} citado={citado?.waMessageId ?? null} />
                <button
                  type="button"
                  onClick={() => setModo("documento")}
                  aria-label="Documento"
                  className={boton({ tono: "secundario", tamano: "grande" }, "min-w-11 px-3 sm:px-3")}
                  title="Mandar un presupuesto, una factura, un remito, un recibo o el resumen de cuenta"
                >
                  <FileText className="h-5 w-5" />
                  <span className="hidden @lg:inline">Documento</span>
                </button>
                <button
                  type="button"
                  onClick={() => setModo("plantilla")}
                  aria-label="Mensaje preparado"
                  title="Mensaje preparado"
                  className={boton({ tono: "secundario", tamano: "grande" }, "min-w-11 px-3 sm:px-3")}
                >
                  <MessageSquareText className="h-5 w-5" />
                  <span className="hidden @2xl:inline">Preparado</span>
                </button>
                {/* Lo que queda de las 24 h: corto, para que entre sin cortarse. */}
                {restante && (
                  <span
                    className="tabular inline-flex shrink-0 items-center gap-1 text-sm text-muted-foreground"
                    title={`Podés contestar libremente por ${restante} más`}
                  >
                    <Clock className="h-4 w-4" aria-hidden="true" />
                    <span className="sr-only">Podés contestar libremente por</span>
                    {restante}
                  </span>
                )}
                <span className="flex-1" />
                {gratis && (
                  <a
                    ref={telefonoRef}
                    href={gratis}
                    onClick={(e) => {
                      e.currentTarget.href = conLoEscrito() ?? gratis;
                    }}
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-keyshortcuts="Alt+W"
                    // Abre el chat en WhatsApp Business (teléfono, Desktop o Web) con lo que escribiste. No se cobra.
                    title="Alt + W"
                    className="inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg border border-brand-green/40 px-2.5 text-base font-medium text-verde-texto transition-colors hover:bg-brand-green/10 sm:px-3"
                  >
                    <Smartphone className="h-5 w-5" />
                    <span>Teléfono</span>
                    <span className="hidden text-sm font-normal @md:inline">gratis</span>
                  </a>
                )}
              </span>
              <button
                type="submit"
                disabled={enviando}
                // Sale por la Cloud API de Meta: desde el 1/10/2026 se cobra también dentro de las 24 h.
                className="inline-flex h-11 shrink-0 items-center gap-1.5 rounded-lg bg-brand-green px-3 text-base font-medium text-white transition-colors hover:bg-brand-green/90 disabled:opacity-50 max-sm:order-2 sm:gap-2 sm:px-4"
              >
                {enviando ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
                Enviar
                <span className="hidden text-sm font-normal text-white @md:inline">se cobra</span>
              </button>
            </div>
          </div>
        </form>
      )}

      {modoDemo && <SimuladorEntrante conversacionId={detalle.id} />}
    </section>
  );
}

/**
 * Una burbuja de mensaje.
 *
 * Lo que entra va a la izquierda en blanco; lo que sale, a la derecha en
 * verde, como en WhatsApp: quien atiende viene de usar la app todo el día y no
 * tiene que aprender otra convención para leer lo mismo.
 */
function Burbuja({
  mensaje,
  ventanaAbierta,
  onCitar,
  comprobante,
}: {
  mensaje: MensajeDeLaBandeja;
  ventanaAbierta: boolean;
  onCitar: () => void;
  /** «Es el comprobante del pedido…», debajo de la foto o el PDF del cliente. */
  comprobante?: React.ReactNode;
}) {
  const saliente = mensaje.direccion === "saliente";
  const ubicacion = (mensaje.datos?.ubicacion ?? null) as { mapa?: string | null; nombre?: string | null } | null;
  const [pendiente, iniciar] = useTransition();
  const [error, setError] = useState<string | null>(null);

  function reaccion(emoji: string) {
    iniciar(async () => {
      const r = await reaccionar(mensaje.id, emoji);
      setError(r.error ?? null);
    });
  }

  return (
    <div className={`group flex ${saliente ? "justify-end" : "justify-start"}`}>
      <div className="max-w-[85%] sm:max-w-[75%]">
        {/* La reacción va montada en el borde de su burbuja, como en
            WhatsApp: medida contra el bloque entero, con la fila de
            «Responder» abajo, flotaba sobre el mensaje siguiente (M3S2-048). */}
        <div className={`relative ${mensaje.reaccionCliente || mensaje.reaccionNuestra ? "mb-3" : ""}`}>
        <div
          className={`rounded-2xl px-3.5 py-2.5 shadow-sm ${
            mensaje.estado === "fallido"
              ? "rounded-br-sm bg-destructive/10 ring-1 ring-destructive/30"
              : saliente
                ? "rounded-br-sm bg-brand-green/15"
                : "rounded-bl-sm bg-card"
          }`}
        >
          <Procedencia mensaje={mensaje} />

          {mensaje.citado && (
            <p
              className={`mb-1.5 truncate rounded-md border-l-4 bg-black/[0.04] px-2 py-1 text-sm text-muted-foreground ${
                mensaje.citado.direccion === "saliente" ? "border-brand-green" : "border-brand-orange"
              }`}
            >
              {mensaje.citado.cuerpo}
            </p>
          )}

          <Adjunto mensaje={mensaje} />

          {mensaje.cuerpo &&
            (ubicacion?.mapa ? (
              <a
                href={ubicacion.mapa}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-start gap-1.5 text-base text-brand-orange-dark underline underline-offset-2"
              >
                <MapPin className="mt-0.5 h-5 w-5 shrink-0" />
                {mensaje.cuerpo}
              </a>
            ) : (
              <p className={`whitespace-pre-wrap break-words text-base ${mensaje.tipo === "unsupported" ? "italic text-muted-foreground" : ""}`}>
                {tramosDeWhatsapp(mensaje.cuerpo).map((t, i) => {
                  const partes = conEnlaces(t.texto).map((p, j) =>
                    p.url ? (
                      <a
                        key={j}
                        href={p.url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="break-all text-brand-orange-dark underline underline-offset-2"
                      >
                        {p.texto}
                      </a>
                    ) : (
                      p.texto
                    ),
                  );
                  return t.negrita ? (
                    <strong key={i} className="font-semibold">
                      {partes}
                    </strong>
                  ) : (
                    <span key={i}>{partes}</span>
                  );
                })}
              </p>
            ))}

          <p className="mt-1 flex items-center justify-end gap-1 text-sm text-muted-foreground">
            <span className="tabular">{horaMensaje(mensaje.ocurridoAt)}</span>
            {saliente && <EstadoEntrega estado={mensaje.estado} />}
          </p>

          {mensaje.estado === "fallido" && <FalloDeEnvio mensaje={mensaje} />}
        </div>

        {(mensaje.reaccionCliente || mensaje.reaccionNuestra) && (
          <span
            className={`absolute -bottom-3 ${saliente ? "right-2" : "left-2"} rounded-full bg-background px-1.5 text-base shadow-sm ring-1 ring-border`}
            aria-label="Reacciones"
          >
            {mensaje.reaccionCliente}
            {mensaje.reaccionNuestra}
          </span>
        )}
        </div>

        {/* Siempre a la vista, no al pasar el mouse: es lo que se vino a
            hacer cuando el bot la pasó por «puede ser el comprobante». */}
        {comprobante}

        {/* Acciones sobre lo que mandó el cliente: citarlo o reaccionar. Se
            ven al pasar el mouse, y siempre con el teclado (focus-within). */}
        {!saliente && ventanaAbierta && mensaje.waMessageId && (
          <div className="mt-1 flex flex-wrap items-center gap-1 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:focus-within:opacity-100">
            <button
              type="button"
              onClick={onCitar}
              className="inline-flex h-8 items-center gap-1 rounded-lg px-2 text-sm text-muted-foreground hover:bg-muted"
            >
              <Reply className="h-4 w-4" />
              Responder
            </button>
            {REACCIONES.map((emoji) => (
              <button
                key={emoji}
                type="button"
                disabled={pendiente}
                onClick={() => reaccion(emoji)}
                aria-pressed={mensaje.reaccionNuestra === emoji}
                aria-label={`Reaccionar con ${emoji}`}
                className={`inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-base hover:bg-muted disabled:opacity-50 max-sm:w-11 ${
                  mensaje.reaccionNuestra === emoji ? "bg-muted" : ""
                }`}
              >
                {emoji}
              </button>
            ))}
            {error && <span role="alert" className="text-sm text-saldo-debe">{error}</span>}
          </div>
        )}
      </div>
    </div>
  );
}

/** De dónde salió: un aviso automático, el teléfono, alguien del equipo. */
function Procedencia({ mensaje }: { mensaje: MensajeDeLaBandeja }) {
  if (mensaje.direccion === "entrante") {
    if (mensaje.datos?.reenviado) {
      return <p className="mb-1 text-sm italic text-muted-foreground">Reenviado</p>;
    }
    return null;
  }

  const partes: React.ReactNode[] = [];
  if (mensaje.origen === "aviso") partes.push("Aviso automático");
  else if (mensaje.origen === "telefono")
    partes.push(
      <span key="tel" className="inline-flex items-center gap-1">
        <Smartphone className="h-3.5 w-3.5" /> Desde el teléfono
      </span>,
    );
  else if (mensaje.origen === "sistema") partes.push("Respuesta automática");
  else if (mensaje.origen === "bot")
    partes.push(
      <span key="bot" className="inline-flex items-center gap-1">
        <Bot className="h-3.5 w-3.5" /> Bot
      </span>,
    );
  else if (mensaje.enviadoPor) partes.push(mensaje.enviadoPor);
  if (mensaje.plantilla) partes.push("mensaje preparado");
  // Lo del teléfono no se cobra; lo de la API sí: que se vea en la burbuja.
  if (mensaje.origen === "telefono") partes.push("gratis");
  if (mensaje.datos?.editado) partes.push("editado");
  if (mensaje.importado) partes.push("del historial");

  if (partes.length === 0) return null;
  return (
    <p className="mb-1 flex flex-wrap items-center gap-x-1.5 text-sm text-muted-foreground">
      {partes.map((p, i) => (
        <span key={i}>
          {i > 0 && "· "}
          {p}
        </span>
      ))}
    </p>
  );
}

function FalloDeEnvio({ mensaje }: { mensaje: MensajeDeLaBandeja }) {
  const [pendiente, iniciar] = useTransition();
  const [resultado, setResultado] = useState<EstadoWhatsapp>({});

  return (
    <div className="mt-2 border-t border-destructive/30 pt-2 text-sm text-saldo-debe">
      <p className="flex items-start gap-1.5">
        <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
        <span>
          {mensaje.errorDetalle ?? "No se envió."}
          {mensaje.errorCodigo ? <span className="tabular text-saldo-debe/80"> (código {mensaje.errorCodigo})</span> : null}
        </span>
      </p>
      <button
        type="button"
        disabled={pendiente}
        onClick={() => iniciar(async () => setResultado(await reintentarMensaje(mensaje.id, Boolean(resultado.requiereConfirmacionTope))))}
        className="mt-1.5 inline-flex h-9 items-center gap-1.5 rounded-lg border border-destructive/40 bg-card px-2.5 font-medium hover:bg-destructive/10 disabled:opacity-60"
      >
        {pendiente ? <Loader2 className="h-4 w-4 animate-spin" /> : <RotateCw className="h-4 w-4" />}
        {resultado.requiereConfirmacionTope ? "Reintentar igual (se cobra)" : "Reintentar"}
      </button>
      {resultado.error && <p role="alert" className="mt-1">{resultado.error}</p>}
    </div>
  );
}

function Adjunto({ mensaje }: { mensaje: MensajeDeLaBandeja }) {
  const [pendiente, iniciar] = useTransition();
  const [error, setError] = useState<string | null>(null);

  if (!mensaje.mediaTipo) return null;

  if (mensaje.mediaEstado === "pendiente" || mensaje.mediaEstado === "fallido") {
    const fallido = mensaje.mediaEstado === "fallido";
    // Falló una vez y la cola lo reintenta sola: se dice, y se puede apurar.
    const reintentando = !fallido && Boolean(mensaje.errorDetalle);
    return (
      <div className="mb-1.5 rounded-lg border border-dashed bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
        <p className="flex items-center gap-1.5">
          {fallido ? <AlertCircle className="h-4 w-4 text-saldo-debe" /> : <Loader2 className="h-4 w-4 animate-spin" />}
          {fallido
            ? "No se pudo bajar el archivo de WhatsApp."
            : reintentando
              ? "Todavía no se pudo bajar el archivo; se vuelve a intentar solo."
              : "Bajando el archivo…"}
        </p>
        {(fallido || reintentando) && (
          <button
            type="button"
            disabled={pendiente}
            onClick={() =>
              iniciar(async () => {
                const r = await reintentarDescarga(mensaje.id);
                setError(r.error ?? null);
              })
            }
            className={boton({ tono: "secundario", tamano: "chico" }, "mt-1.5")}
          >
            {pendiente ? <Loader2 className="h-4 w-4 animate-spin" /> : <RotateCw className="h-4 w-4" />}
            Volver a intentar
          </button>
        )}
        {error && <p role="alert" className="mt-1 text-saldo-debe">{error}</p>}
      </div>
    );
  }

  if (!mensaje.mediaUrl) return null;

  if (mensaje.mediaTipo === "image" || mensaje.mediaTipo === "sticker") {
    return (
      <a href={mensaje.mediaUrl} target="_blank" rel="noopener noreferrer">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={mensaje.mediaUrl}
          alt={mensaje.cuerpo || (mensaje.direccion === "entrante" ? "Imagen enviada por el cliente" : "Imagen enviada")}
          className={`mb-1.5 rounded-lg object-cover ${mensaje.mediaTipo === "sticker" ? "max-h-32" : "max-h-64"}`}
        />
      </a>
    );
  }

  if (mensaje.mediaTipo === "audio") {
    // La transcripción de whisper (backend/internal/whatsapp/audio.go): se lee
    // sin tener que escuchar.
    const transcripcion = typeof mensaje.datos?.transcripcion === "string" ? mensaje.datos.transcripcion : null;
    return (
      <>
        <audio controls src={mensaje.mediaUrl} className="mb-1.5 w-64 max-w-full" />
        {/* Es lo que entendió la máquina (y lo que leyó el bot): si suena
            raro, el audio está arriba para escucharlo (casos de la bandeja, 8). */}
        {transcripcion && (
          <p className="mb-1.5 max-w-64 text-sm leading-snug">
            <span className="block text-sm text-muted-foreground">Transcripción automática</span>
            <span className="italic">«{transcripcion}»</span>
          </p>
        )}
      </>
    );
  }

  if (mensaje.mediaTipo === "video") {
    return <video controls src={mensaje.mediaUrl} className="mb-1.5 max-h-64 rounded-lg" />;
  }

  return (
    <a
      href={mensaje.mediaUrl}
      target="_blank"
      rel="noopener noreferrer"
      className="mb-1.5 flex items-center gap-2 rounded-lg border bg-background px-3 py-2 text-base hover:bg-muted"
    >
      <FileText className="h-5 w-5 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate">{mensaje.mediaNombre ?? "Archivo"}</span>
      {mensaje.mediaBytes ? (
        <span className="tabular shrink-0 text-sm text-muted-foreground">{tamano(mensaje.mediaBytes)}</span>
      ) : null}
    </a>
  );
}

const tamano = formatearPeso;

/** Los tildes de WhatsApp: uno enviado, dos entregado, dos azules leído. */
function EstadoEntrega({ estado }: { estado: string }) {
  if (estado === "fallido") {
    return (
      <span className="flex items-center gap-1 font-medium text-saldo-debe">
        <AlertCircle className="h-4 w-4" />
        No se envió
      </span>
    );
  }
  if (estado === "pendiente") return <Clock className="h-4 w-4" aria-label="Enviando" />;
  if (estado === "enviado") return <Check className="h-4 w-4" aria-label="Enviado" />;

  return (
    <CheckCheck
      className={`h-4 w-4 ${estado === "leido" ? "estado-info text-[var(--estado-tinta)]" : ""}`}
      aria-label={estado === "leido" ? "Leído" : "Entregado"}
    />
  );
}

/** Mandar una foto o un archivo de la computadora. */
function AdjuntarArchivo({ conversacionId, citado }: { conversacionId: string; citado: string | null }) {
  const router = useRouter();
  const entrada = useRef<HTMLInputElement>(null);
  const [subiendo, setSubiendo] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [porConfirmar, setPorConfirmar] = useState<{ archivo: File; texto: string } | null>(null);

  async function mandar(archivo: File, confirmarTope = false) {
    setSubiendo(true);
    setError(null);
    try {
      const form = new FormData();
      form.set("conversacionId", conversacionId);
      form.set("archivo", archivo);
      if (citado) form.set("citado", citado);
      if (confirmarTope) form.set("confirmarTope", "si");
      const res = await fetch("/api/whatsapp/enviar-archivo", { method: "POST", body: form });
      const json = (await res.json().catch(() => ({}))) as { error?: string; requiereConfirmacionTope?: boolean };
      // Con el tope del mes pasado se pregunta antes de pagar.
      // Con el diálogo de todo el panel, no con el `confirm` del navegador.
      if (json.requiereConfirmacionTope && !confirmarTope) {
        setPorConfirmar({ archivo, texto: json.error ?? "" });
        return;
      }
      if (!res.ok) setError(json.error ?? "No se pudo mandar el archivo. Probá de nuevo en un momento.");
      router.refresh();
    } catch {
      setError("No se pudo mandar el archivo. Revisá la conexión.");
    } finally {
      setSubiendo(false);
      if (entrada.current) entrada.current.value = "";
    }
  }

  return (
    <div className="relative">
      <Confirmar
        abierto={porConfirmar !== null}
        alCerrar={() => {
          setError(porConfirmar?.texto || null);
          setPorConfirmar(null);
        }}
        titulo="¿Mandarlo igual?"
        detalle={`${porConfirmar?.texto ?? ""} Se paga aparte.`.trim()}
        confirmar="Mandar"
        alConfirmar={() => {
          const p = porConfirmar;
          setPorConfirmar(null);
          if (p) void mandar(p.archivo, true);
        }}
      />
      <input
        ref={entrada}
        type="file"
        className="sr-only"
        accept="image/jpeg,image/png,application/pdf,.doc,.docx,.xls,.xlsx,video/mp4,audio/*"
        aria-label="Elegir un archivo para mandar"
        onChange={(e) => {
          const archivo = e.target.files?.[0];
          if (archivo) void mandar(archivo);
        }}
      />
      <button
        type="button"
        disabled={subiendo}
        onClick={() => entrada.current?.click()}
        className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border transition-colors hover:bg-muted disabled:opacity-60"
        aria-label="Adjuntar una foto o un archivo"
        title="Adjuntar una foto o un archivo"
      >
        {subiendo ? <Loader2 className="h-5 w-5 animate-spin" /> : <Paperclip className="h-5 w-5" />}
      </button>
      {error && (
        <p role="alert" className="absolute bottom-full left-0 mb-2 w-72 rounded-lg estado-problema bg-[var(--estado-fondo)] px-3 py-2 text-sm shadow ring-1 ring-destructive/30">
          {error}
        </p>
      )}
    </div>
  );
}

function Asignar({
  conversacionId,
  asignado,
  personal,
  usuarioId,
}: {
  conversacionId: string;
  asignado: string | null;
  personal: Persona[];
  usuarioId: string;
}) {
  const [, accion, pendiente] = useActionState(asignarConversacion, estadoInicial);
  const formRef = useRef<HTMLFormElement>(null);

  return (
    <form ref={formRef} action={accion} className="flex items-center gap-1.5">
      <input type="hidden" name="conversacionId" value={conversacionId} />
      <label htmlFor={`asignar-${conversacionId}`} className="sr-only">
        Quién la atiende
      </label>
      {pendiente ? (
        <Loader2 className="h-5 w-5 shrink-0 animate-spin text-muted-foreground" />
      ) : (
        <UserRound className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
      )}
      <select
        id={`asignar-${conversacionId}`}
        name="usuarioId"
        defaultValue={asignado ?? ""}
        key={asignado ?? "nadie"}
        onChange={() => formRef.current?.requestSubmit()}
        className="h-11 max-w-[11rem] rounded-lg border bg-background px-2 text-base sm:h-10"
      >
        <option value="">Sin asignar</option>
        {personal.map((p) => (
          <option key={p.id} value={p.id}>
            {p.id === usuarioId ? `${p.nombre} (vos)` : p.nombre}
          </option>
        ))}
      </select>
    </form>
  );
}

function FormularioEstado({ conversacionId, estado }: { conversacionId: string; estado: "abierta" | "cerrada" }) {
  const [, accion, pendiente] = useActionState(cambiarEstadoConversacion, estadoInicial);
  const resuelta = estado === "cerrada";

  return (
    <form action={accion}>
      <input type="hidden" name="conversacionId" value={conversacionId} />
      <input type="hidden" name="estado" value={resuelta ? "abierta" : "cerrada"} />
      <button
        type="submit"
        disabled={pendiente}
        className={boton({ tono: "secundario", tamano: "grande" }, "sm:h-10")}
      >
        {pendiente ? (
          <Loader2 className="h-5 w-5 animate-spin" />
        ) : resuelta ? (
          <Undo2 className="h-5 w-5" />
        ) : (
          <CheckCircle2 className="h-5 w-5 text-saldo-favor" />
        )}
        {resuelta ? "Reabrir" : "Resuelta"}
      </button>
    </form>
  );
}

/**
 * Simulador de mensaje entrante. Solo en modo demostración.
 *
 * Inyecta el mensaje por la misma ingesta que usa el webhook (incluido el
 * «BAJA»), así lo que se ve es el comportamiento de verdad.
 */
function SimuladorEntrante({ conversacionId }: { conversacionId: string }) {
  const [estado, accion, pendiente] = useActionState(simularEntrante, estadoInicial);
  const formRef = useRef<HTMLFormElement>(null);

  useEffect(() => {
    if (!pendiente && !estado.error) formRef.current?.reset();
  }, [pendiente, estado.error]);

  return (
    <form ref={formRef} action={accion} className="flex items-center gap-2 border-t border-dashed bg-muted/40 px-3 py-1">
      <input type="hidden" name="conversacionId" value={conversacionId} />
      <FlaskConical className="h-4 w-4 shrink-0 text-muted-foreground" />
      <input
        name="cuerpo"
        required
        maxLength={500}
        placeholder="Mensaje del cliente"
        aria-label="Simular un mensaje del cliente"
        className="h-8 min-w-0 flex-1 rounded-lg border bg-background px-2.5 text-sm sm:h-9"
      />
      <button
        type="submit"
        disabled={pendiente}
        className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border bg-background px-2.5 text-sm font-medium transition-colors hover:bg-muted disabled:opacity-60 sm:h-9"
      >
        {pendiente ? <Loader2 className="h-4 w-4 animate-spin" /> : <SquarePen className="h-4 w-4" />}
        Simular
      </button>
    </form>
  );
}

/**
 * Las veces que el bot la pasó a una persona, en una línea chica: cuándo,
 * por qué y qué pasó después (la tarde de la dueña, tarea 10). La más nueva
 * a la vista; las anteriores, al abrir.
 */
function HistorialDeDerivaciones({ derivaciones }: { derivaciones: DetalleConversacion["derivaciones"] }) {
  const [ultima, ...antes] = derivaciones;
  return (
    <div className="border-b bg-card px-4 py-1.5 text-sm text-texto-2" data-derivaciones>
      <p className="flex items-start gap-2">
        <History className="mt-0.5 h-4 w-4 shrink-0 text-texto-3" aria-hidden="true" />
        <span className="min-w-0">{fraseDeLaDerivacion(ultima)}</span>
      </p>
      {antes.length > 0 && (
        <details className="group/der pl-6">
          <summary className="inline-flex min-h-9 cursor-pointer list-none items-center font-medium text-acento-texto [&::-webkit-details-marker]:hidden">
            <span className="group-open/der:hidden">{antes.length === 1 ? "Ver la vez anterior" : `Ver las ${antes.length} veces anteriores`}</span>
            <span className="hidden group-open/der:inline">Ocultar</span>
          </summary>
          <ul className="space-y-1 pb-1">
            {antes.map((d) => (
              <li key={`${d.at}-${d.razon}`}>{fraseDeLaDerivacion(d)}</li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

/**
 * El bot en esta conversación (casos de la dueña, 19): si contesta, «Atiendo
 * yo» lo calla acá; si la pasó a una persona (sola o con «Atiendo yo»),
 * «Devolver al bot» lo vuelve a prender. El porqué de la derivación iba solo
 * en el push (mes 23): queda acá.
 *
 * El bot también calla sin estar «derivada»: con alguien asignado, o hasta 12
 * horas después de que le escribieron desde acá o desde el teléfono. La
 * franja decía «Contesta el bot» y no había cómo devolvérsela (casos de la
 * bandeja, 4).
 */
function BotDeLaConversacion({
  conversacionId,
  derivada,
  motivo,
  calla = "",
  vuelve = null,
  asignadoA = null,
}: {
  conversacionId: string;
  derivada: boolean;
  motivo?: string | null;
  calla?: string;
  vuelve?: string | null;
  asignadoA?: string | null;
}) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const persona = derivada || calla === "asignada" || calla === "reciente";
  const porque = derivada
    ? motivo
    : calla === "asignada"
      ? asignadoA
        ? `la tiene ${primerNombre(asignadoA)}`
        : null
      : calla === "reciente" && vuelve
        ? `el bot vuelve solo a las ${horaMensaje(vuelve)}`
        : null;
  const cambiar = () =>
    empezar(async () => {
      const r = await (persona ? devolverAlBot(conversacionId) : atiendoYo(conversacionId));
      if (r.error) toast.error(r.error);
      else if (r.ok) toast.success(r.ok);
      router.refresh();
    });
  return (
    <p
      className={`flex flex-wrap items-center gap-x-3 gap-y-1 border-b px-4 py-1.5 text-sm font-medium ${
        persona ? "bg-naranja-claro/60 text-acento-sobre-claro" : "bg-hundida text-texto-2"
      }`}
      data-bot-conversacion={persona ? "persona" : "bot"}
    >
      {persona ? <UserRound className="h-4 w-4 shrink-0" /> : <Bot className="h-4 w-4 shrink-0" />}
      <span className="min-w-0">
        {persona ? (
          <>
            Contesta una persona
            {porque && <span className="font-normal">: {porque}</span>}
          </>
        ) : (
          "Contesta el bot"
        )}
      </span>
      <button
        type="button"
        disabled={pendiente}
        onClick={cambiar}
        className="ml-auto inline-flex min-h-11 items-center gap-1.5 rounded-full border bg-card px-3.5 text-sm font-semibold text-foreground transition-colors hover:bg-muted disabled:opacity-60 sm:min-h-9"
      >
        {pendiente ? <Loader2 className="h-4 w-4 animate-spin" /> : persona ? <Bot className="h-4 w-4" /> : <UserRound className="h-4 w-4" />}
        {persona ? "Devolver al bot" : "Atiendo yo"}
      </button>
    </p>
  );
}

/**
 * Los presupuestos que armó el bot y esperan a una persona (casos de la
 * bandeja, 2): lo que lleva, el total, «Ver» para revisarlo y «Mandar» para
 * que al cliente le llegue el PDF sin salir de la conversación. Mandado, queda
 * «enviado» y la franja se va.
 */
function PresupuestosEnRevision({
  conversacionId,
  presupuestos,
  gratis,
}: {
  conversacionId: string;
  presupuestos: DetalleConversacion["enRevision"];
  gratis: string | null;
}) {
  return (
    <ul className="divide-y border-b bg-card" aria-label="Presupuestos para revisar">
      {presupuestos.map((p) => (
        <PresupuestoEnRevision key={p.id} conversacionId={conversacionId} presupuesto={p} gratis={gratis} />
      ))}
    </ul>
  );
}

function PresupuestoEnRevision({
  conversacionId,
  presupuesto,
  gratis,
}: {
  conversacionId: string;
  presupuesto: DetalleConversacion["enRevision"][number];
  gratis: string | null;
}) {
  const [estado, accion, enviando] = useActionState(enviarDocumento, estadoInicial);
  return (
    <li className="px-3 py-2 sm:px-4" data-presupuesto-en-revision>
      <form action={accion} className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <input type="hidden" name="conversacionId" value={conversacionId} />
        <input type="hidden" name="tipo" value="presupuesto" />
        <input type="hidden" name="id" value={presupuesto.id} />
        <input type="hidden" name="epigrafe" value={`Te mandamos el presupuesto ${presupuesto.numero}.`} />
        <FileText className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <div className="min-w-0 flex-[1_1_12rem]">
          <p className="flex flex-wrap items-baseline gap-x-2 text-base font-medium">
            <span>Presupuesto para revisar</span>
            <span className="tabular">{formatearMonto(presupuesto.total)}</span>
          </p>
          {presupuesto.detalle && <p className="line-clamp-2 text-sm text-muted-foreground">{presupuesto.detalle}</p>}
        </div>
        <div className="flex shrink-0 items-center gap-2 max-sm:w-full">
          <Link
            href={`/admin/presupuestos/${presupuesto.id}`}
            className="inline-flex min-h-11 items-center justify-center rounded-lg border bg-background px-3.5 text-base font-medium transition-colors hover:bg-muted max-sm:flex-1 sm:min-h-10"
          >
            Ver
          </Link>
          <button
            type="submit"
            disabled={enviando}
            className="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-lg bg-brand-green px-3.5 text-base font-semibold text-white transition-colors hover:bg-brand-green/90 disabled:opacity-60 max-sm:flex-1 sm:min-h-10"
          >
            {enviando ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
            Mandar
          </button>
        </div>
        {estado.error && (
          <p role="alert" className="estado-problema flex w-full items-start gap-2 rounded-lg bg-[var(--estado-fondo)] px-3 py-2 text-base">
            <AlertCircle className="mt-0.5 h-5 w-5 shrink-0" />
            {estado.error}
          </p>
        )}
        {estado.requiereConfirmacionTope && (
          <div className="w-full">
            <ConfirmarTope gratis={gratis} />
          </div>
        )}
      </form>
    </li>
  );
}
