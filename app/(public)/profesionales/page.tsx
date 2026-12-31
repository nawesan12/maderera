import type { Metadata } from "next";
import { laLista } from "@/lib/precios/nombre-de-lista";
import { metadatosDePagina } from "@/lib/seo";
import { ajustesDelSitio, tienda } from "@/lib/dal/contenido";
import { preciosDelProfesional } from "@/lib/tienda";
import { valorDeRegla } from "@/lib/reglas";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import Link from "next/link";
import { EncabezadoPublico } from "@/components/encabezado-publico";
import {
  ArrowRight,
  CalendarDays,
  ChevronDown,
  Check,
  Clock,
  Download,
  Package,
  Percent,
  Scissors,
  ScrollText,
  Wallet,
} from "lucide-react";
import { getSession } from "@/lib/dal/session";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { saludoDelCliente } from "@/lib/cuenta/portal";
import {
  estadoProfesional,
  eventosProximos,
} from "@/lib/dal/profesionales";
import { fechaLarga, formatearMonto, telefonoParaMarcar } from "@/lib/formato";
import { FormularioProfesional } from "./formulario";
import { COOKIE_SOLICITUD } from "@/lib/profesionales/solicitud";
import { cookies } from "next/headers";
import { creditoDisponible } from "@/lib/dal/cuenta";
import { ZonaSinFlotante } from "@/components/whatsapp/zona-sin-flotante";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { beneficiosDeLaCuenta } from "@/lib/profesionales/beneficios";
import { textos, type Textos } from "@/lib/sitio/textos";
import { ConSaltos } from "@/components/sitio/con-saltos";

/*
 * Los textos de esta página se editan en el panel (Textos y fotos del sitio ›
 * Profesionales, lib/sitio/editables/paginas.ts). Las reglas de qué se
 * muestra según la tienda siguen acá y en lib/profesionales/beneficios.ts.
 */

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return metadatosDePagina({
    // Neutra a propósito: la metadata es una sola y la tienda se prende y se
    // apaga. Con la tienda apagada, «precios de gremio» en Google era una
    // promesa que la página no cumplía (hallazgo 28).
    titulo: tx.t("profesionales.metadata.titulo"),
    descripcion: tx.t("profesionales.metadata.descripcion.parrafo"),
    ruta: "/profesionales",
    foto: tx.t("profesionales.compartir.imagen"),
  });
}

// «La revisamos» va sin plazo, por la misma razón que el presupuesto en
// `beneficiosDelProfesional`: el plazo nadie lo confirmó.
function pasos(tx: Textos) {
  return [
    { titulo: tx.t("profesionales.como.paso1.titulo"), detalle: tx.t("profesionales.como.paso1.detalle") },
    { titulo: tx.t("profesionales.como.paso2.titulo"), detalle: tx.t("profesionales.como.paso2.detalle") },
    { titulo: tx.t("profesionales.como.paso3.titulo"), detalle: tx.t("profesionales.como.paso3.detalle") },
  ];
}

/** Las preguntas frecuentes que están prendidas en el panel. */
function preguntas(tx: Textos) {
  return [
    {
      mostrar: tx.muestra("profesionales.preguntas.p1.mostrar"),
      pregunta: tx.t("profesionales.preguntas.p1.pregunta"),
      respuesta: tx.t("profesionales.preguntas.p1.respuesta.parrafo"),
    },
    {
      mostrar: tx.muestra("profesionales.preguntas.p2.mostrar"),
      pregunta: tx.t("profesionales.preguntas.p2.pregunta"),
      respuesta: tx.t("profesionales.preguntas.p2.respuesta.parrafo"),
    },
    {
      mostrar: tx.muestra("profesionales.preguntas.p3.mostrar"),
      pregunta: tx.t("profesionales.preguntas.p3.pregunta"),
      respuesta: tx.t("profesionales.preguntas.p3.respuesta.parrafo"),
    },
    {
      mostrar: tx.muestra("profesionales.preguntas.p4.mostrar"),
      pregunta: tx.t("profesionales.preguntas.p4.pregunta"),
      respuesta: tx.t("profesionales.preguntas.p4.respuesta.parrafo"),
    },
  ].filter((p) => p.mostrar && p.pregunta.trim());
}

/** Lo que dice el formulario de la solicitud, resuelto para el cliente. */
function textosDelFormulario(tx: Textos) {
  return {
    pasos: [
      tx.t("profesionales.formulario.paso1"),
      tx.t("profesionales.formulario.paso2"),
      tx.t("profesionales.formulario.paso3"),
    ] as [string, string, string],
    nombre: tx.t("profesionales.formulario.nombre"),
    documento: tx.t("profesionales.formulario.documento"),
    documentoAyuda: tx.t("profesionales.formulario.documento-ayuda"),
    empresa: tx.t("profesionales.formulario.empresa"),
    rubro: tx.t("profesionales.formulario.rubro"),
    rubros: {
      arquitecto: tx.t("profesionales.formulario.rubro.arquitecto"),
      constructora: tx.t("profesionales.formulario.rubro.constructora"),
      carpintero: tx.t("profesionales.formulario.rubro.carpintero"),
      disenador: tx.t("profesionales.formulario.rubro.disenador"),
      woodframer: tx.t("profesionales.formulario.rubro.woodframer"),
      instalador: tx.t("profesionales.formulario.rubro.instalador"),
      otro: tx.t("profesionales.formulario.rubro.otro"),
    },
    red: tx.t("profesionales.formulario.red"),
    redEjemplo: tx.t("profesionales.formulario.red-ejemplo"),
    volumen: tx.t("profesionales.formulario.volumen"),
    volumenEjemplo: tx.t("profesionales.formulario.volumen-ejemplo"),
    email: tx.t("profesionales.formulario.email"),
    telefono: tx.t("profesionales.formulario.telefono"),
    mensaje: tx.t("profesionales.formulario.mensaje"),
    seguir: tx.t("profesionales.formulario.seguir"),
    enviar: tx.t("profesionales.formulario.enviar"),
    listo: tx.t("profesionales.formulario.listo"),
  };
}

/**
 * Portal de profesionales (cláusula 1.7).
 *
 * Era una maqueta entera del lado del cliente, con un formulario que no mandaba
 * nada y una lista de beneficios que no existían. Ahora es un Server Component
 * que muestra tres cosas distintas según quién esté mirando:
 *
 * - **Aprobado**: el panel con lo que ya tiene habilitado.
 * - **Con solicitud pendiente**: en qué está.
 * - **Todos los demás**: qué se gana y el formulario para pedirlo.
 *
 * La misma página para los tres casos, y no tres rutas, porque la pregunta que
 * trae a alguien acá es siempre la misma: "¿esto para mí qué es?".
 */
export default async function ProfesionalesPage() {
  const [whatsapp, tx] = await Promise.all([enlaceWhatsapp(), textos()]);
  /* El teléfono estaba escrito a mano —"(0223) 474-3328"— y no era el de
     ninguna de las dos sucursales. Sale de `branches` como el resto del sitio. */
  const [casaCentral] = await listarSucursalesPublicas();
  const [estado, sesion, cliente, eventos, laTienda, ajustes, galletas] =
    await Promise.all([
      estadoProfesional(),
      getSession(),
      clienteDeLaSesion(),
      eventosProximos(),
      tienda(),
      ajustesDelSitio(),
      cookies(),
    ]);
  // La solicitud que se mandó sin sesión desde este navegador (M2S3-102).
  const pedidaSinSesion = galletas.get(COOKIE_SOLICITUD)?.value;
  const fechaPedida = pedidaSinSesion && !Number.isNaN(Date.parse(pedidaSinSesion)) ? new Date(pedidaSinSesion) : null;
  // La cuenta corriente con lo que debe y lo que le queda, no el límite
  // (M3S2-059): es el número que mira todos los días.
  const credito = estado.aprobado ? await creditoDisponible(0) : null;

  return (
    <div className="min-h-screen">
      <EncabezadoPublico
        foto={tx.imagen("profesionales.encabezado.imagen")}
        ruta="/profesionales"
        titulo={tx.t("profesionales.encabezado.titulo")}
        bajada={
          estado.aprobado
            ? tx.con("profesionales.encabezado.saludo", {
                nombre: saludoDelCliente(cliente?.nombre ?? estado.nombre ?? "", cliente?.cuit),
              })
            : // La misma regla que `bajadaDelProfesional`, con los textos del panel.
              laTienda.activa
              ? tx.t("profesionales.encabezado.bajada-con-tienda")
              : tx.t("profesionales.encabezado.bajada-sin-tienda")
        }
      />

      <div className="contenedor py-12">
        {estado.aprobado ? (
          <PanelDelProfesional
            tx={tx}
            nombreLista={estado.nombreLista}
            limiteCredito={estado.limiteCredito}
            saldo={credito?.saldo ?? 0}
            disponible={credito?.disponible ?? 0}
            tiendaActiva={laTienda.activa}
            conPrecios={preciosDelProfesional(
              laTienda,
              valorDeRegla(ajustes, "precios_profesional_sin_tienda"),
              Boolean(estado.nombreLista),
            )}
          />
        ) : (
          <div className="grid items-start gap-12 lg:grid-cols-[1fr_27rem]">
            <div className="space-y-14">
              {/* Una lista con tildes y no cuatro tarjetas (la clienta,
                  28/11/2026): se lee de un vistazo qué se gana. */}
              <section>
                <h2 className="text-[28px] font-bold tracking-[-0.03em]">{tx.t("profesionales.beneficios.titulo")}</h2>
                <ul className="mt-6 grid gap-3 sm:grid-cols-2">
                  {beneficiosDeLaCuenta(
                    preciosDelProfesional(laTienda, valorDeRegla(ajustes, "precios_profesional_sin_tienda"), true),
                    {
                      precios: tx.t("profesionales.beneficios.precios"),
                      cuenta: tx.t("profesionales.beneficios.cuenta"),
                      eventos: tx.t("profesionales.beneficios.eventos"),
                    },
                  ).map((b) => (
                    <li key={b} className="flex items-center gap-3 rounded-2xl superficie p-5 text-lg font-semibold">
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-brand-green text-white">
                        <Check className="h-5 w-5" aria-hidden="true" />
                      </span>
                      {b}
                    </li>
                  ))}
                </ul>
              </section>

              <section>
                <h2 className="text-[28px] font-bold tracking-[-0.03em]">{tx.t("profesionales.como.titulo")}</h2>
                <ol className="mt-6 grid gap-6 sm:grid-cols-3">
                  {pasos(tx).map((p, i) => (
                    <li key={p.titulo}>
                      <span className="tabular flex h-10 w-10 items-center justify-center rounded-full bg-oscuro-marca text-base font-bold text-white">
                        {i + 1}
                      </span>
                      <h3 className="mt-3 text-lg font-bold">{p.titulo}</h3>
                      <p className="mt-0.5 text-base text-texto-2">{p.detalle}</p>
                    </li>
                  ))}
                </ol>
              </section>


              {/* Sin ninguna pregunta prendida, la sección no sale. */}
              {preguntas(tx).length > 0 && (
              <section>
                <h2 className="text-[28px] font-bold tracking-[-0.03em]">{tx.t("profesionales.preguntas.titulo")}</h2>
                <div className="mt-5 divide-y divide-linea rounded-2xl superficie">
                  {preguntas(tx).map((p) => (
                    <details key={p.pregunta} className="group px-5 py-4">
                      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-4 text-lg font-semibold">
                        {p.pregunta}
                        <ChevronDown className="h-5 w-5 shrink-0 text-texto-3 transition-transform group-open:rotate-180" aria-hidden="true" />
                      </summary>
                      <p className="mt-2 text-base text-texto-2">
                        <ConSaltos texto={p.respuesta} />
                      </p>
                    </details>
                  ))}
                </div>
              </section>
              )}
            </div>

            {/* En el teléfono el formulario va primero: quedaba al final, después
                de las preguntas frecuentes, y quien venía a pedir la cuenta no
                lo encontraba. */}
            {/* El WhatsApp flotante tapaba el campo «Empresa» en el teléfono
                (M2S1-107): se va mientras el formulario está a la vista. */}
            <ZonaSinFlotante soloEnCelular className="order-first lg:sticky lg:top-[96px] lg:order-none">
            <aside id="pedir">
              {estado.solicitud?.estado === "pendiente" ? (
                <EstadoDeSolicitud tx={tx} fecha={estado.solicitud.createdAt} tiendaActiva={laTienda.activa} />
              ) : !estado.solicitud && fechaPedida ? (
                <EstadoDeSolicitud tx={tx} fecha={fechaPedida} tiendaActiva={laTienda.activa} />
              ) : estado.solicitud?.estado === "rechazada" ? (
                <SolicitudRechazada tx={tx} motivo={estado.solicitud.motivoRechazo} />
              ) : (
                <div className="rounded-2xl superficie p-7 shadow-[0_18px_40px_-28px_rgb(60_50_40_/_0.45)]">
                  <h2 className="text-2xl font-bold tracking-[-0.025em]">{tx.t("profesionales.pedir.titulo")}</h2>
                  <div className="mt-5">
                    <FormularioProfesional
                      textos={textosDelFormulario(tx)}
                      emailSugerido={cliente?.email ?? sesion?.email}
                      nombreSugerido={cliente?.nombre ?? sesion?.name}
                      telefonoSugerido={cliente?.telefono}
                    />
                  </div>
                  {/* Quien ya es profesional y llega acá sin sesión no tenía
                      por dónde entrar: el formulario era lo único a la vista. */}
                  {!sesion && (
                    <p className="mt-5 flex flex-wrap items-center justify-center gap-x-2 border-t border-linea-tenue pt-4 text-base text-texto-2">
                      {tx.t("profesionales.pedir.ya-tengo")}
                      <Link
                        href="/ingresar?volver=/profesionales"
                        className="inline-flex min-h-11 items-center font-semibold text-acento-texto underline-offset-4 hover:underline"
                      >
                        {tx.t("profesionales.pedir.entrar")}
                      </Link>
                    </p>
                  )}
                </div>
              )}
            </aside>
            </ZonaSinFlotante>
          </div>
        )}

        {eventos.length > 0 && (
          <section className="mt-14">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="text-2xl font-bold tracking-tight">
                {tx.t("profesionales.capacitaciones.titulo")}
              </h2>
              <Link
                href="/eventos"
                className="inline-flex min-h-11 items-center gap-1.5 text-sm font-medium text-brand-orange-dark hover:underline"
              >
                {tx.t("profesionales.capacitaciones.todas")}
                <ArrowRight className="h-4 w-4" />
              </Link>
            </div>

            <div className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {eventos.slice(0, 3).map((evento) => {
                const lugares =
                  evento.cupo > 0 ? evento.cupo - evento.inscriptos : null;

                return (
                  <Link
                    key={evento.id}
                    href={`/eventos/${evento.slug}`}
                    className="rounded-xl border bg-card p-5 transition-shadow hover:shadow-md"
                  >
                    <p className="flex items-center gap-2 text-sm text-brand-orange-dark">
                      <CalendarDays className="h-4 w-4" />
                      {fechaLarga.format(evento.inicia)}
                    </p>
                    <h3 className="mt-2 font-semibold leading-snug">
                      {evento.titulo}
                    </h3>
                    {evento.resumen && (
                      <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">
                        {evento.resumen}
                      </p>
                    )}
                    <p className="mt-3 text-sm">
                      {evento.precio > 0
                        ? formatearMonto(evento.precio)
                        : tx.t("profesionales.capacitaciones.sin-cargo")}
                      {lugares !== null && (
                        <span className="text-muted-foreground">
                          {" · "}
                          {lugares > 0
                            ? `${lugares} lugar${lugares === 1 ? "" : "es"}`
                            : tx.t("profesionales.capacitaciones.sin-cupo")}
                        </span>
                      )}
                    </p>
                  </Link>
                );
              })}
            </div>
          </section>
        )}

        <section className="mt-14 rounded-xl border border-brand-orange/20 bg-brand-orange/5 p-8 text-center">
          <h2 className="text-2xl font-bold">{tx.t("profesionales.hablar.titulo")}</h2>
          <p className="mx-auto mt-2 max-w-xl text-muted-foreground">
            {tx.t("profesionales.hablar.texto")}
          </p>
          <div className="mt-5 flex flex-wrap justify-center gap-3">
            <BotonWhatsapp enlace={whatsapp}>{tx.t("profesionales.hablar.boton")}</BotonWhatsapp>
            {casaCentral?.telefono && (
              <a
                href={`tel:${telefonoParaMarcar(casaCentral.telefono)}`}
                className="inline-flex h-11 items-center rounded-[10px] border bg-card px-5 text-[15px] font-semibold transition-colors hover:bg-muted"
              >
                {casaCentral.telefono}
              </a>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}

function PanelDelProfesional({
  tx,
  nombreLista,
  limiteCredito,
  saldo,
  disponible,
  tiendaActiva,
  conPrecios,
}: {
  tx: Textos;
  nombreLista: string | null;
  limiteCredito: number;
  saldo: number;
  disponible: number;
  /** Apagada, el presupuesto espera. */
  tiendaActiva: boolean;
  /** Ve su lista en el catálogo y en PDF (`preciosDelProfesional`). */
  conPrecios: boolean;
}) {
  const todos = [
    {
      href: "/catalogo",
      icono: Percent,
      titulo: tx.t("profesionales.panel.catalogo.titulo"),
      detalle: nombreLista
        ? tx.con("profesionales.panel.catalogo.detalle-con-lista", {
            lista: `${laLista(nombreLista).antes}${laLista(nombreLista).nombre}`,
          })
        : tx.t("profesionales.panel.catalogo.detalle"),
    },
    {
      href: "/mi-cuenta/cuenta-corriente",
      icono: Wallet,
      titulo: tx.t("profesionales.panel.cuenta.titulo"),
      detalle:
        limiteCredito > 0
          ? `${saldo > 0 ? `Debés ${formatearMonto(saldo)}` : saldo < 0 ? `${formatearMonto(-saldo)} a favor` : "Al día"} · ${formatearMonto(disponible)} disponibles`
          : tx.t("profesionales.panel.cuenta.detalle"),
    },
    {
      href: "/carrito",
      icono: Clock,
      titulo: tx.t("profesionales.panel.presupuesto.titulo"),
      detalle: tx.t("profesionales.panel.presupuesto.detalle"),
    },
    {
      href: "/corte",
      icono: Scissors,
      titulo: tx.t("profesionales.panel.corte.titulo"),
      detalle: tx.con("profesionales.panel.corte.detalle", { donde: DONDE_SE_CORTA.frase }),
    },
    {
      href: "/mi-cuenta/pedidos",
      icono: Package,
      titulo: tx.t("profesionales.panel.pedidos.titulo"),
      detalle: tx.t("profesionales.panel.pedidos.detalle"),
    },
    {
      href: "/mi-cuenta/presupuestos",
      icono: ScrollText,
      titulo: tx.t("profesionales.panel.presupuestos.titulo"),
      detalle: tx.t("profesionales.panel.presupuestos.detalle"),
    },
    {
      href: "/eventos",
      icono: CalendarDays,
      titulo: tx.t("profesionales.panel.capacitaciones.titulo"),
      detalle: tx.t("profesionales.panel.capacitaciones.detalle"),
    },
    {
      // Sale del servidor con la lista de quien pide: nunca hay forma de
      // bajarse una lista que no es la propia.
      href: "/mi-lista-de-precios",
      icono: Download,
      titulo: tx.t("profesionales.panel.lista.titulo"),
      detalle: tx.t("profesionales.panel.lista.detalle"),
    },
  ];

  const accesos = todos.filter((a) =>
    a.href === "/carrito" ? tiendaActiva : a.href === "/catalogo" || a.href === "/mi-lista-de-precios" ? conPrecios : true,
  );

  return (
    // En el teléfono, filas compactas con el ícono a la izquierda: cada
    // tarjeta medía 340 px y entraban dos por pantalla (M2S2-126).
    <div className="grid gap-2.5 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3">
      {accesos.map((a) => (
        <Link
          key={a.href}
          href={a.href}
          className="group flex items-center gap-4 rounded-2xl superficie p-4 transition-[transform,box-shadow] hover:-translate-y-0.5 hover:shadow-md sm:flex-col sm:items-start sm:gap-0 sm:p-6"
        >
          <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-naranja-claro text-acento-texto sm:h-12 sm:w-12">
            <a.icono className="h-5 w-5 sm:h-6 sm:w-6" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-2 text-[17px] font-bold tracking-[-0.02em] sm:mt-4 sm:text-[20px]">
              {a.titulo}
              <ArrowRight className="hidden h-4 w-4 transition-transform group-hover:translate-x-1 sm:block" />
            </span>
            <span className="mt-0.5 block text-[15px] text-texto-2 sm:mt-1 sm:text-base">{a.detalle}</span>
          </span>
        </Link>
      ))}
    </div>
  );
}

function EstadoDeSolicitud({ tx, fecha, tiendaActiva }: { tx: Textos; fecha: Date; tiendaActiva: boolean }) {
  return (
    <div className="rounded-xl border bg-card p-6">
      <span className="flex h-11 w-11 items-center justify-center rounded-full bg-brand-orange/10">
        <Clock className="h-5 w-5 text-brand-orange" />
      </span>
      <h2 className="mt-4 text-xl font-semibold">{tx.t("profesionales.solicitud.revisando.titulo")}</h2>
      <p className="mt-1 text-muted-foreground">
        {/* Sin plazo: «24 horas hábiles» era una promesa a nombre de la clienta
            que nadie confirmó, la misma que salió de los beneficios. */}
        {tx.con("profesionales.solicitud.revisando.texto", { fecha: fechaLarga.format(fecha) })}
      </p>
      {/* «Mientras tanto podés comprar normalmente» salió: con la tienda
          apagada no se compra por la web (hallazgo 28). */}
      {tiendaActiva && (
        <p className="mt-4 flex items-start gap-2 text-sm text-muted-foreground">
          <Check className="mt-0.5 h-4 w-4 shrink-0 text-brand-green" />
          {tx.t("profesionales.solicitud.revisando.precios")}
        </p>
      )}
    </div>
  );
}

async function SolicitudRechazada({ tx, motivo }: { tx: Textos; motivo: string | null }) {
  const whatsapp = await enlaceWhatsapp();
  return (
    <div className="rounded-xl border bg-card p-6">
      <h2 className="text-xl font-semibold">{tx.t("profesionales.solicitud.rechazada.titulo")}</h2>
      <p className="mt-1 text-muted-foreground">
        {tx.t("profesionales.solicitud.rechazada.texto")}
        {motivo ? ` ${motivo}` : ""}
      </p>
      <p className="mt-3 text-sm text-muted-foreground">
        <ConSaltos texto={tx.t("profesionales.solicitud.rechazada.ayuda.parrafo")} />
      </p>
      <BotonWhatsapp enlace={whatsapp} className="mt-5">
        {tx.t("profesionales.solicitud.rechazada.boton")}
      </BotonWhatsapp>
    </div>
  );
}
