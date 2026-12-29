"use client";

import { useEffect, useState, useTransition } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { BellOff, Bot, BotOff, Loader2, MessageSquarePlus, Search } from "lucide-react";
import { toast } from "sonner";
import { cambiarBot } from "./configuracion/acciones";
import { haceCuanto, jidCorto, sinMarcasDeWhatsapp } from "./formato-wa";
import { Hilo } from "./hilo";
import { PanelCliente } from "./panel-cliente";
import { NuevaConversacion } from "./nueva-conversacion";
import type { ConversacionListada, DetalleConversacion, FiltroBandeja } from "@/lib/dal/admin/whatsapp";
import type { PlantillaDisponible } from "@/lib/dal/admin/whatsapp";
import { useEnVivo } from "@/lib/vivo/use-en-vivo";
import { dolares } from "@/lib/whatsapp/costos";
import { contestarHasta } from "@/lib/whatsapp/ventana";

export interface Persona {
  id: string;
  nombre: string;
}

type Contador = "sinLeer" | "mias" | "sinAsignar" | "paraContestar";

/*
 * «Para contestar» va segunda: son las que esperan a una persona, la que más
 * esperó primero. A la mañana, con lo que el bot pasó a la noche, es por
 * donde se empieza (casos de la bandeja, 1).
 */
const FILTROS: { valor: FiltroBandeja; texto: string; contador?: Contador }[] = [
  { valor: "todas", texto: "Abiertas" },
  { valor: "para-contestar", texto: "Para contestar", contador: "paraContestar" },
  { valor: "sin-leer", texto: "Sin leer", contador: "sinLeer" },
  { valor: "mias", texto: "Mías", contador: "mias" },
  { valor: "sin-asignar", texto: "Sin asignar", contador: "sinAsignar" },
  // «Derivadas» era la palabra del bot: son las que pidieron hablar con una
  // persona (la tarde de la dueña).
  { valor: "derivadas", texto: "Piden una persona" },
  { valor: "resueltas", texto: "Resueltas" },
];

/**
 * Bandeja de WhatsApp: lista, conversación y ficha del cliente.
 *
 * Tres columnas en escritorio porque las tres se miran a la vez mientras se
 * contesta: quién escribió, qué dijo, y qué le debe o qué pidió. En pantallas
 * chicas se muestra una sola —la lista, o la conversación si hay una
 * abierta—, que es como se usa desde el teléfono del mostrador.
 *
 * La conversación abierta va en la URL (`?chat=`): así el enlace a una charla
 * se puede pasar por interno, y el aviso del teléfono abre justo esa.
 */
export function Bandeja({
  conversaciones,
  detalle,
  filtro,
  buscado = "",
  contadores,
  plantillas,
  personal,
  usuarioId,
  modoDemo,
  pantallaCompleta = false,
  gasto = null,
  mensajes = null,
  botApagado = false,
  puedePrenderBot = false,
}: {
  conversaciones: ConversacionListada[];
  detalle: DetalleConversacion | null;
  filtro: FiltroBandeja;
  /** Lo que se buscó en el servidor (?q=): la lista son sus resultados, entre todas. */
  buscado?: string;
  contadores: Record<Contador, number>;
  plantillas: PlantillaDisponible[];
  personal: Persona[];
  usuarioId: string;
  modoDemo: boolean;
  pantallaCompleta?: boolean;
  /** Lo que va del mes en Meta contra el tope, para decirlo chico. */
  gasto?: { usd: number; tope: number; proporcion: number; alcanzado: boolean } | null;
  /** Los mensajes del mes contra el tope (el bot ahorra desde el 80 %). */
  mensajes?: { usados: number; tope: number; ahorro: boolean; alcanzado: boolean } | null;
  /** El bot está apagado en la configuración: nadie contesta solo. */
  botApagado?: boolean;
  /** Administración lo prende y lo apaga desde acá (casos de la dueña, 19). */
  puedePrenderBot?: boolean;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const parametros = useSearchParams();

  const [busqueda, setBusqueda] = useState(buscado);
  const [abriendoNueva, setAbriendoNueva] = useState(false);

  /*
   * Los mensajes nuevos y los estados llegan en vivo (ver `lib/vivo`): el
   * webhook escribe, Postgres avisa y esta pantalla se refresca al instante,
   * con el contador del menú incluido. Donde no hay tiempo real —en Vercel—
   * vuelve a consultar cada diez segundos.
   */
  const enVivo = useEnVivo(["whatsapp"], () => router.refresh());
  useEffect(() => {
    if (enVivo) return;
    const reloj = setInterval(() => router.refresh(), 10_000);
    return () => clearInterval(reloj);
  }, [router, enVivo]);

  /*
   * Lo escrito filtra al instante lo que ya está en pantalla y, un momento
   * después, se busca en el servidor entre todas, también las resueltas
   * (casos de la bandeja, 12): antes la búsqueda miraba solo las 150 de la
   * lista y el cliente de hace dos meses no aparecía. Cuando llega, la lista
   * ya son los resultados y no se vuelve a filtrar acá.
   */
  useEffect(() => {
    const limpio = busqueda.trim();
    if (limpio === buscado || (limpio.length < 2 && !buscado)) return;
    const reloj = setTimeout(() => {
      const nuevos = new URLSearchParams(parametros.toString());
      if (limpio.length >= 2) nuevos.set("q", limpio);
      else nuevos.delete("q");
      router.replace(`${pathname}?${nuevos.toString()}`, { scroll: false });
    }, 400);
    return () => clearTimeout(reloj);
  }, [busqueda, buscado, parametros, pathname, router]);

  const texto = busqueda.trim().toLowerCase();
  const visibles = texto && busqueda.trim() !== buscado
    ? conversaciones.filter(
        (c) =>
          c.nombre.toLowerCase().includes(texto) ||
          (texto.replace(/\D/g, "") !== "" && c.waJid.includes(texto.replace(/\D/g, ""))) ||
          (c.ultimoMensajePreview ?? "").toLowerCase().includes(texto),
      )
    : conversaciones;

  function enlaceFiltro(valor: string) {
    const nuevos = new URLSearchParams(parametros.toString());
    nuevos.set("filtro", valor);
    nuevos.delete("chat");
    nuevos.delete("q");
    return `${pathname}?${nuevos.toString()}`;
  }

  function enlaceChat(id: string) {
    const nuevos = new URLSearchParams(parametros.toString());
    nuevos.set("chat", id);
    return `${pathname}?${nuevos.toString()}`;
  }

  const alto = pantallaCompleta ? "min-h-0 flex-1" : "max-h-[calc(100vh-16rem)] min-h-[32rem]";
  /*
   * La tercera columna (el cliente) va solo con una conversación abierta y
   * cuando entra: en el panel, con el menú lateral, recién a 2xl; en el
   * puesto de atención, a xl. Por debajo se abre desde la cabecera de la
   * conversación (mes simulado: a 1280 el compositor quedaba cortado).
   */
  const clienteAlCostado = pantallaCompleta ? "xl" : "2xl";
  const columnas = detalle
    ? pantallaCompleta
      ? "lg:grid-cols-[21rem_1fr] xl:grid-cols-[21rem_1fr_20rem]"
      : "lg:grid-cols-[21rem_1fr] 2xl:grid-cols-[21rem_1fr_20rem]"
    : "lg:grid-cols-[21rem_1fr]";

  return (
    <div className={`grid gap-3 ${columnas} ${pantallaCompleta ? "min-h-0 flex-1" : "gap-4"}`}>
      {/* Lista */}
      <section className={`tarjeta flex flex-col overflow-hidden ${alto} ${detalle ? "hidden lg:flex" : "flex"}`}>
        <div className="space-y-2.5 border-b p-3">
          <div className="flex gap-2">
            <div className="relative flex-1">
              <Search className="absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
              <input
                value={busqueda}
                onChange={(e) => setBusqueda(e.target.value)}
                placeholder="Buscar por nombre o número"
                className="h-10 w-full rounded-lg border bg-background pl-8 pr-2.5 text-base"
                aria-label="Buscar conversaciones"
              />
            </div>
            <button
              type="button"
              onClick={() => setAbriendoNueva(true)}
              className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border transition-colors hover:bg-muted"
              aria-label="Escribirle a un número nuevo"
              title="Escribirle a un número nuevo"
            >
              <MessageSquarePlus className="h-5 w-5" />
            </button>
          </div>

          {/* Pastillas con fondo, no texto gris suelto: no se veía que se
              pudieran tocar, y la elegida en naranja claro no llegaba al
              contraste en oscuro. */}
          <nav className="flex flex-wrap gap-1.5" role="group" aria-label="Filtrar conversaciones">
            {FILTROS.map((f) => {
              const cantidad = f.contador ? contadores[f.contador] : 0;
              return (
                <Link
                  key={f.valor}
                  href={enlaceFiltro(f.valor)}
                  onClick={() => setBusqueda("")}
                  aria-current={filtro === f.valor && !buscado ? "page" : undefined}
                  className={`inline-flex min-h-10 items-center gap-1.5 rounded-full px-3.5 text-sm transition-colors ${
                    filtro === f.valor && !buscado
                      ? "bg-foreground font-semibold text-background"
                      : "bg-hundida font-medium text-foreground hover:bg-muted"
                  }`}
                >
                  {f.texto}
                  {cantidad > 0 && (
                    <span
                      className={`tabular font-semibold ${
                        f.contador === "paraContestar" && !(filtro === f.valor && !buscado)
                          ? "estado-problema rounded-full bg-[var(--estado-fondo)] px-1.5 text-[var(--estado-tinta)]"
                          : ""
                      }`}
                    >
                      {cantidad}
                    </span>
                  )}
                </Link>
              );
            })}
          </nav>

          {/* Chico, pero siempre a la vista: contestar por acá cuesta, desde
              el teléfono no. */}
          {gasto && (
            <p
              className={`text-sm ${gasto.alcanzado ? "estado-problema font-medium text-[var(--estado-tinta)]" : gasto.proporcion >= 0.8 ? "estado-espera font-medium text-[var(--estado-tinta)]" : "text-muted-foreground"}`}
              data-gasto-whatsapp
            >
              {/* «Meta este mes» se leía como un objetivo: es lo que cobra
                  Meta (la empresa de WhatsApp) por contestar desde acá. */}
              WhatsApp cobró este mes <span className="tabular">{dolares(gasto.usd)}</span> de{" "}
              <span className="tabular">{dolares(gasto.tope)}</span>
              {gasto.alcanzado ? " · tope alcanzado: contestá desde el teléfono" : " · desde el teléfono es gratis"}
            </p>
          )}
          {/* Fija, para que nadie espere una respuesta del bot (M2S1-101).
              Administración lo prende y lo apaga acá mismo: estaba solo en
              la configuración, y «apagá el bot, atiendo yo» no lo encontraba
              (casos de la dueña, 19). */}
          {puedePrenderBot ? (
            <InterruptorDelBot apagado={botApagado} />
          ) : (
            botApagado && (
              <p className="estado-espera inline-flex w-fit items-center gap-1.5 rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]" data-bot-apagado>
                <BotOff className="h-4 w-4" aria-hidden="true" />
                Bot apagado
              </p>
            )
          )}
          {mensajes && !botApagado && (
            <p
              className={`text-sm ${mensajes.alcanzado ? "estado-problema font-medium text-[var(--estado-tinta)]" : mensajes.ahorro ? "estado-espera font-medium text-[var(--estado-tinta)]" : "text-muted-foreground"}`}
              data-mensajes-whatsapp
            >
              Mensajes del mes: <span className="tabular">{mensajes.usados}</span> de{" "}
              <span className="tabular">{mensajes.tope}</span>
              {mensajes.alcanzado ? " · el bot no contesta" : mensajes.ahorro ? " · bot en ahorro" : ""}
            </p>
          )}
        </div>

        {abriendoNueva && <NuevaConversacion onCerrar={() => setAbriendoNueva(false)} />}

        <ul className="flex-1 divide-y overflow-y-auto">
          {visibles.length === 0 ? (
            <li className="px-4 py-10 text-center text-base text-muted-foreground">
              {busqueda
                ? "No hay conversaciones que coincidan."
                : filtro === "para-contestar"
                  ? "Nadie espera respuesta."
                  : filtro === "resueltas"
                  ? "No hay conversaciones resueltas."
                  : filtro === "mias"
                    ? "No tenés conversaciones asignadas."
                    : filtro === "sin-leer" || filtro === "sin-asignar" || filtro === "derivadas"
                      ? "Nada por acá: está todo atendido."
                      : "Todavía no entró ningún mensaje."}
            </li>
          ) : (
            visibles.map((c) => {
              const activa = detalle?.id === c.id;
              return (
                <li key={c.id}>
                  <Link
                    href={enlaceChat(c.id)}
                    className={`flex gap-3 px-3.5 py-3 transition-colors ${
                      activa ? "bg-brand-orange/[0.08]" : "hover:bg-muted/60"
                    }`}
                  >
                    <span
                      className={`mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-base font-semibold ${
                        c.customerId ? "bg-brand-green/15 text-verde-texto" : "bg-muted text-muted-foreground"
                      }`}
                      aria-hidden
                    >
                      {inicial(c.nombre)}
                    </span>

                    <span className="min-w-0 flex-1">
                      <span className="flex items-baseline justify-between gap-2">
                        <span className={`truncate text-base ${c.noLeidos > 0 ? "font-semibold" : "font-medium"}`}>
                          {c.nombre}
                        </span>
                        {/* El «hace cuánto» cambia entre el render del servidor y el del navegador. */}
                        <span className="shrink-0 text-sm text-muted-foreground" suppressHydrationWarning>
                          {haceCuanto(c.ultimoMensajeAt)}
                        </span>
                      </span>

                      <span className="mt-0.5 flex items-center justify-between gap-2">
                        <span className="truncate text-base text-muted-foreground">
                          {sinMarcasDeWhatsapp(c.ultimoMensajePreview ?? "") || jidCorto(c.waJid)}
                        </span>
                        {c.noLeidos > 0 && (
                          <span
                            className="tabular flex h-6 min-w-6 shrink-0 items-center justify-center rounded-full bg-verde-whatsapp px-1.5 text-sm font-semibold text-white"
                            aria-label={`${c.noLeidos} sin leer`}
                          >
                            {c.noLeidos}
                          </span>
                        )}
                      </span>

                      {/* Por qué la pasó el bot, sin abrirla: con quince a
                          la mañana se ve cuál apura (casos de la bandeja, 1). */}
                      {c.motivo && (
                        <span
                          className={`mt-0.5 line-clamp-2 text-sm ${
                            c.paraContestar ? "estado-problema font-medium text-[var(--estado-tinta)]" : "text-muted-foreground"
                          }`}
                          data-motivo
                        >
                          {c.motivo}
                        </span>
                      )}

                      <span className="mt-1 flex flex-wrap gap-1.5">
                        {/* El bot calla porque la atiende una persona: si no
                            se marca, el pedido queda sin respuesta (mes 23). */}
                        {c.paraContestar && <Pildora atencion>Para contestar</Pildora>}
                        {c.estado === "cerrada" && <Pildora>Resuelta</Pildora>}
                        {!c.customerId && <Pildora>Sin ficha</Pildora>}
                        {c.asignadoAUserId && (
                          <Pildora>{c.asignadoAUserId === usuarioId ? "La atendés vos" : c.asignadoNombre}</Pildora>
                        )}
                        {/* «Ventana abierta» era jerga de Meta: lo que importa
                            es hasta cuándo se le puede escribir un mensaje
                            común (la tarde de la dueña, tarea 10). */}
                        {c.ventanaAbierta && <HastaCuando ultimoEntranteAt={c.ultimoEntranteAt} />}
                        {c.baja && (
                          <Pildora>
                            <BellOff className="h-3.5 w-3.5" /> Sin avisos
                          </Pildora>
                        )}
                      </span>
                    </span>
                  </Link>
                </li>
              );
            })
          )}
        </ul>
      </section>

      {/* Conversación */}
      {detalle ? (
        <Hilo
          key={detalle.id}
          detalle={detalle}
          plantillas={plantillas}
          personal={personal}
          usuarioId={usuarioId}
          modoDemo={modoDemo}
          // En el teléfono, sin tope: el alto de la pantalla menos la barra de
          // arriba (al abrirla sube hasta ahí).
          alto={pantallaCompleta ? alto : `${alto} max-lg:h-[calc(100dvh-4.75rem)] max-lg:max-h-none max-lg:min-h-[28rem] scroll-mt-[4.25rem]`}
          alAbrirALaVista={!pantallaCompleta}
          clienteAlCostado={clienteAlCostado}
          botApagado={botApagado}
        />
      ) : (
        <section className={`tarjeta hidden items-center justify-center p-10 text-center lg:flex ${alto}`}>
          <p className="text-base text-muted-foreground">Elegí una conversación.</p>
        </section>
      )}

      {/* Ficha del cliente */}
      {detalle && (
        <div
          className={`hidden self-start ${clienteAlCostado === "xl" ? "xl:block" : "2xl:block"} ${
            pantallaCompleta ? "min-h-0 overflow-y-auto" : ""
          }`}
        >
          <PanelCliente detalle={detalle} />
        </div>
      )}
    </div>
  );
}

function Pildora({
  children,
  verde = false,
  atencion = false,
}: {
  children: React.ReactNode;
  verde?: boolean;
  atencion?: boolean;
}) {
  return (
    <span
      className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-sm ring-1 ring-inset ${
        atencion
          ? "estado-problema bg-[var(--estado-fondo)] font-semibold text-[var(--estado-tinta)] ring-transparent"
          : verde
            ? "text-saldo-favor ring-saldo-favor/30"
            : "text-muted-foreground ring-border"
      }`}
    >
      {children}
    </span>
  );
}

/** «Se le puede escribir hasta las 18:40»: la ventana de 24 h, dicha con la hora. */
function HastaCuando({ ultimoEntranteAt }: { ultimoEntranteAt: Date | null }) {
  const texto = contestarHasta(ultimoEntranteAt);
  if (!texto) return null;
  return (
    // El «hoy o mañana» se calcula con el reloj de cada lado.
    <span
      suppressHydrationWarning
      className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-sm text-saldo-favor ring-1 ring-inset ring-saldo-favor/30"
      data-se-puede-escribir
    >
      {texto}
    </span>
  );
}

function inicial(nombre: string): string {
  const limpio = nombre.trim();
  if (!limpio || limpio === "Sin identificar") return "?";
  return limpio[0].toUpperCase();
}

/**
 * El bot para todas las conversaciones, a la vista: dice si contesta solo y
 * lo prende o lo apaga con un toque. Mientras guarda muestra el estado nuevo.
 */
function InterruptorDelBot({ apagado }: { apagado: boolean }) {
  const router = useRouter();
  const [pendiente, empezar] = useTransition();
  const [optimista, setOptimista] = useState<boolean | null>(null);
  const estaApagado = optimista ?? apagado;
  return (
    <div
      className={`flex items-center gap-2 rounded-xl px-3 py-1.5 ${estaApagado ? "estado-espera bg-[var(--estado-fondo)]" : "bg-hundida"}`}
      data-bot-apagado={estaApagado ? "" : undefined}
    >
      {estaApagado ? (
        <BotOff className="h-5 w-5 shrink-0 text-[var(--estado-tinta)]" aria-hidden="true" />
      ) : (
        <Bot className="h-5 w-5 shrink-0" aria-hidden="true" />
      )}
      <span className={`min-w-0 flex-1 text-sm font-semibold ${estaApagado ? "text-[var(--estado-tinta)]" : ""}`}>
        {estaApagado ? "Bot apagado: contestan ustedes" : "El bot contesta solo"}
      </span>
      <button
        type="button"
        disabled={pendiente}
        onClick={() => {
          const encender = estaApagado;
          setOptimista(!encender);
          empezar(async () => {
            const r = await cambiarBot(encender);
            if (r.error) {
              setOptimista(null);
              toast.error(r.error);
              return;
            }
            toast.success(encender ? "El bot contesta los mensajes nuevos." : "Bot apagado: no contesta más hasta que lo prendas.");
            router.refresh();
            setOptimista(null);
          });
        }}
        className="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-lg border bg-card px-3.5 text-sm font-semibold transition-colors hover:bg-muted disabled:opacity-60 sm:min-h-10"
      >
        {pendiente && <Loader2 className="h-4 w-4 animate-spin" />}
        {estaApagado ? "Prender el bot" : "Apagar el bot"}
      </button>
    </div>
  );
}
