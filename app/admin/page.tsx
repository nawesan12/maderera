import { Suspense } from "react";
import Link from "next/link";
import { degradar } from "@/lib/degradar";
import { ocultasPorAjustes } from "@/components/admin/secciones";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { AvisosDeConexion } from "@/components/admin/aviso-de-conexion";
import { AvisoDelSistema } from "@/components/admin/servicios-del-sistema";
import { avisosDeConexion, serviciosDelSistema } from "@/lib/dal/admin/conexiones";
import {
  ChevronRight,
  ArrowLeftRight,
  Banknote,
  BellRing,
  CalendarCheck,
  Clock,
  CreditCard,
  Truck,
  Boxes,
  ClipboardList,
  FileText,
  HandCoins,
  IdCard,
  Image as ImageIcon,
  MessageCircle,
  PackageCheck,
  ReceiptText,
  Scissors,
  Store,
  Tags,
  Users,
  Wallet,
  Warehouse,
  type LucideIcon,
} from "lucide-react";
import { BuscadorGlobal } from "@/components/admin/buscador-global";
import { NumerosDelNegocio } from "@/components/admin/numeros-del-negocio";
import { VentasDelDia, VentasDelDiaCargando } from "@/components/admin/ventas-del-dia";
import { CeldaPin } from "@/components/admin/aviso-sin-pin";
import { ResumenDelBotDelInicio } from "@/components/admin/resumen-del-bot";
import { AvisosPush } from "@/components/admin/avisos-push";
import { AutorizacionesPedidas } from "@/components/admin/autorizaciones-pedidas";
import { trabajoPendiente } from "@/lib/dal/admin/pendientes";
import { requireStaff } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { puedeEntrar } from "@/lib/roles";
import { CLAVES_EN_LAS_LISTAS_DEL_DEPOSITO, partirPendientes } from "@/lib/inicio";
import {
  InicioDelDeposito,
  InicioDelDepositoCargando,
} from "@/components/admin/inicio-deposito";
import type { Metadata } from "next";

import { Skeleton } from "@/components/ui/skeleton";
// El nombre de la pestaña del navegador (objeciones de la dueña, 21/12).
export const metadata: Metadata = { title: "Inicio" };

/**
 * La primera pantalla del panel.
 *
 * **Antes era un tablero y ahora es un lugar desde donde se trabaja.**
 * Contestaba «cómo viene el negocio» —ventas, gráficos, listados— y costaba
 * veinte consultas a la base que además frenaban el dibujo: no aparecía nada
 * hasta que la última terminaba. Para hacer cualquier cosa había que ir igual
 * al menú lateral a buscarla, que es lo que un resumen existe para evitar.
 *
 * Son las franjas y los números: lo urgente («Para hoy»), lo que se puede
 * empezar y lo que espera sin apuro («Pendientes», más quieto: cinco medidas
 * sin foto no pesan lo mismo que un cheque que vence mañana). El panel entero en botones («Ir a») se sacó el 10/11: repetía el
 * menú lateral y el buscador, y eran treinta cajas sueltas. **Los botones no
 * consultan nada**: lo único que pregunta a la base es el trabajo pendiente,
 * y los números llegan después, adentro de un `<Suspense>`.
 *
 * **El orden depende de quién abre** (mes simulado, H298): la dueña abre el
 * panel para saber qué atender y cómo está la plata: primero las ventas, después
 * lo que necesita su decisión (las seis primeras), sus botones y los números
 * (la tarde de la dueña, 27/12/2026: con un año de datos, las ventas
 * arrancaban a 2.300 px en el teléfono). Quien vende o prepara viene a empezar algo:
 * para ellos los botones siguen arriba de lo que espera sin apuro.
 *
 * **Todo se acota por rol**, con la misma lista que usan el menú y las páginas.
 * Un botón que ofrece algo que después rebota es peor que no tenerlo.
 */

/**
 * Lo que se arranca desde cero, y que hoy no está en ningún lado.
 *
 * Son las que más se buscaban en el menú lateral: el que abre el panel a la
 * mañana viene a empezar algo, no a mirar un gráfico. Las de compras se
 * sumaron con el mes simulado (H067): la dueña compra, y de compras solo
 * estaba la factura.
 *
 * No hace falta declararles permiso aparte: `puedeEntrar` resuelve por prefijo,
 * así que `/admin/cortes/nuevo` pregunta por la regla de `/admin/cortes`, que
 * es la misma que después deja entrar o rebota.
 *
 * `soloPantallaGrande`: el mostrador no se usa en el teléfono (es una decisión
 * tomada; la pantalla lo dice y vuelve al panel), y era el botón más grande
 * del inicio a 375 px (H369). Debajo de `md` no se ofrece, y la acción
 * principal pasa a ser la siguiente.
 */
const ACCIONES = [
  { href: "/mostrador", icon: Store, label: "Vender en el mostrador", soloPantallaGrande: true },
  {
    href: "/admin/presupuestos/nuevo",
    icon: FileText,
    label: "Armar un presupuesto",
  },
  { href: "/admin/cortes/nuevo", icon: Scissors, label: "Tomar un corte" },
  { href: "/admin/clientes?nuevo=1", icon: Users, label: "Nuevo cliente" },
  { href: "/admin/stock", icon: Warehouse, label: "Ajustar stock" },
  // El traslado estaba adentro de Stock, en un botón del encabezado: el
  // depósito lo hace todas las semanas (la jornada del depósito, 27/12).
  { href: "/admin/stock?trasladar=1", icon: ArrowLeftRight, label: "Pasar a la otra sucursal" },
  { href: "/admin/caja", icon: Banknote, label: "Abrir la caja" },
  { href: "/admin/compras/ordenes/nueva", icon: ClipboardList, label: "Nueva orden de compra" },
  { href: "/admin/recepciones/nueva", icon: PackageCheck, label: "Recibir mercadería" },
  {
    href: "/admin/compras/facturas",
    icon: ReceiptText,
    label: "Cargar factura de compra",
  },
  { href: "/admin/compras/pagos", icon: HandCoins, label: "Pagar a un proveedor" },
  { href: "/admin/compras/gastos", icon: Wallet, label: "Anotar un gasto" },
  { href: "/admin/productos/nuevo", icon: Boxes, label: "Nuevo producto" },
  // Lo que la dueña toca de vez en cuando y estaba solo adentro de
  // Configuración (la tarde de la dueña).
  { href: "/admin/personal", icon: IdCard, label: "Alta o baja de un empleado" },
  { href: "/admin/contenido/contacto", icon: Clock, label: "Horarios y teléfonos" },
  { href: "/admin/contenido/textos", icon: ImageIcon, label: "Fotos y textos del sitio" },
] as const;

/**
 * Los cuatro botones grandes de «¿Qué querés hacer?», por rol (menú corto,
 * 30/11/2026). Nahuel: «es gente grande la que trabaja ahí». Son las cuatro
 * cosas que cada puesto empieza todos los días; el resto de `ACCIONES` sigue
 * abajo, en pastillas, para no perderlo.
 *
 * El primero es el naranja. El mostrador no va en el teléfono (ver
 * `soloPantallaGrande`): ahí el naranja pasa al siguiente.
 */
const PRINCIPALES: Partial<Record<string, { href: string; icon: LucideIcon; label: string; texto: string; soloPantallaGrande?: boolean }[]>> = {
  /*
   * La dueña (la tarde de la dueña, 27/12/2026): con un año de datos, lo que
   * viene a hacer —ver quién le debe, depositar un cheque, mirar la caja,
   * subir precios, contestar el WhatsApp, cerrar el mes— no estaba en ningún
   * botón del inicio, y cada cosa eran dos o tres toques de menú y
   * pestañas. «Ver cómo va el mes» se fue: las ventas ya están arriba, y
   * «Cargar una compra» pasó a las pastillas de abajo.
   */
  admin: [
    { href: "/mostrador", icon: Store, label: "Nueva venta", texto: "Abre el mostrador", soloPantallaGrande: true },
    { href: "/admin/presupuestos/nuevo", icon: FileText, label: "Nuevo presupuesto", texto: "Para mandar por WhatsApp" },
    { href: "/admin/clientes", icon: HandCoins, label: "Quién me debe", texto: "Llamar y cobrar" },
    { href: "/admin/cheques", icon: CreditCard, label: "Cheques", texto: "Los que vencen y depositar" },
    { href: "/admin/caja", icon: Banknote, label: "La caja", texto: "Cuánta plata hay" },
    { href: "/admin/whatsapp", icon: MessageCircle, label: "WhatsApp", texto: "Contestar a los clientes" },
    { href: "/admin/precios", icon: Tags, label: "Precios", texto: "Subir una marca o un rubro" },
    { href: "/admin/cierre", icon: CalendarCheck, label: "Cerrar el mes", texto: "Para el contador" },
  ],
  vendedor: [
    { href: "/mostrador", icon: Store, label: "Nueva venta", texto: "Abre el mostrador", soloPantallaGrande: true },
    { href: "/admin/presupuestos/nuevo", icon: FileText, label: "Nuevo presupuesto", texto: "Para mandar por WhatsApp" },
    { href: "/admin/cortes/nuevo", icon: Scissors, label: "Tomar un corte", texto: "Placas a medida" },
    { href: "/admin/stock", icon: Warehouse, label: "¿Hay stock?", texto: "Buscar un producto" },
  ],
  deposito: [
    { href: "/admin/pedidos?estado=por-preparar", icon: PackageCheck, label: "Preparar pedidos", texto: "El más viejo primero" },
    { href: "/admin/recepciones", icon: ClipboardList, label: "Recibir mercadería", texto: "Llegó un camión" },
    { href: "/admin/reparto", icon: Truck, label: "Salir a repartir", texto: "La hoja del recorrido" },
    { href: "/admin/stock", icon: Warehouse, label: "Corregir el stock", texto: "Se rompió o sobró algo" },
  ],
};

/*
 * Una tarjeta de «Lo que te espera hoy»: el número grande, qué es y por qué
 * importa. Tarjetas sueltas y no una hoja con columnas (30/11: «las tablas
 * muy descriptivas no son»); se toca la tarjeta entera.
 */
const TARJETA_HOY =
  "tarjeta group flex min-h-[104px] min-w-0 items-center gap-5 p-5 transition-colors hover:bg-hundida/60";

export default async function ResumenPage() {
  const [{ staffRole, name }, pendientes] = await Promise.all([
    requireStaff(),
    trabajoPendiente(),
  ]);
  // Lo que se cortó o vence (casos de la cuarta tanda, 73 y 74): solo el
  // admin, que es quien vuelve a conectar. Si no se puede leer, no se avisa.
  const [conexiones, servicios] =
    staffRole === "admin"
      ? await Promise.all([
          degradar("los avisos de conexión", avisosDeConexion, []),
          // Lo que no anda según la vigía del worker (el disco, los
          // respaldos, la cola…): casos de operación y fallas.
          degradar("el estado del sistema", serviciosDelSistema, []),
        ])
      : [[], []];

  // La bandeja fuera del menú (número en la app) tampoco va en los botones.
  const ocultas = ocultasPorAjustes(await degradar("los ajustes del menú", ajustesDelPanel, {} as Record<string, string>));
  const principales = (PRINCIPALES[staffRole ?? ""] ?? []).filter(
    (a) => puedeEntrar(a.href.split("?")[0], staffRole) && !ocultas.includes(a.href.split("?")[0]!),
  );
  const yaArriba = new Set(principales.map((a) => a.href));
  const acciones = ACCIONES.filter(
    (a) => !yaArriba.has(a.href) && puedeEntrar(a.href.split("?")[0], staffRole),
  );

  /*
   * Los números son de administración y no de todo el personal: son la
   * facturación, lo que falta cobrar y el ticket promedio. Hasta ahora el
   * vendedor y el depósito los veían al abrir el panel.
   */
  const veLosNumeros = staffRole === "admin";
  const { paraHoy, pendientes: sinApuro } = partirPendientes(
    pendientes,
    staffRole === "deposito" ? CLAVES_EN_LAS_LISTAS_DEL_DEPOSITO : [],
  );
  // Solo si hay que cargar el PIN: la cuenta que entra con link no tiene
  // clave, y el diálogo la manda a ponérsela en vez de pedirla (H001).
  const tieneClave = paraHoy.some((p) => p.clave === "pin")
    ? (await (await api()).GET("/api/v1/sesion/clave").then(datos)).tieneClave
    : true;

  const saludo = (
    <header className="flex flex-col gap-1">
      <span className="text-base text-texto-2 first-letter:uppercase">{fechaDeHoy()}</span>
      <h1 className="text-[30px] font-bold leading-tight tracking-tight sm:text-[36px]">
        {saludoDeLaHora()}, <span className="inline-block first-letter:uppercase">{name.split(" ")[0]}</span>
      </h1>
    </header>
  );

  /*
   * La acción principal es la primera que se puede usar en ese ancho: con el
   * mostrador primero, en el teléfono pasa a la segunda.
   */
  const conMostrador = principales[0]?.soloPantallaGrande === true;
  // En el teléfono el mostrador no está: con tres botones, el último quedaba
  // solo en su renglón con un hueco al lado («¿falta algo?», objeciones de
  // la dueña, 21/12). Si quedan impares, el último ocupa el renglón entero.
  const enElTelefono = principales.filter((a) => !a.soloPantallaGrande).length;
  const ultimoAncho = enElTelefono % 2 === 1;
  const seccionHacer = principales.length > 0 && (
    <section>
      <Encabezado titulo="¿Qué querés hacer?" />
      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
        {principales.map((a, n) => {
          const naranja = n === 0;
          const naranjaEnElTelefono = conMostrador && n === 1;
          return (
            <Link
              key={a.href}
              href={a.href}
              className={`flex min-h-[124px] flex-col justify-between gap-4 rounded-2xl p-4 sm:min-h-[148px] sm:p-6 ${
                a.soloPantallaGrande ? "hidden md:flex" : ""
              } ${ultimoAncho && n === principales.length - 1 ? "max-md:col-span-2 max-md:min-h-[104px]" : ""} ${
                naranja
                  ? "bg-accion text-white hover:bg-[var(--accion-hover)]"
                  : naranjaEnElTelefono
                    ? "bg-card shadow-[var(--sombra-hoja)] max-md:bg-accion max-md:text-white md:hover:bg-hundida/60"
                    : "bg-card shadow-[var(--sombra-hoja)] hover:bg-hundida/60"
              }`}
            >
              <a.icon
                className={`h-9 w-9 sm:h-10 sm:w-10 ${
                  naranja ? "" : naranjaEnElTelefono ? "md:text-acento-texto" : "text-acento-texto"
                }`}
                aria-hidden="true"
              />
              <span className="flex flex-col gap-1">
                <span className="text-[19px] font-bold leading-tight sm:text-2xl">{a.label}</span>
                <span
                  // Blanco entero sobre el naranja: al 85 % daba 3,7:1, y el
                  // botón de acción está calculado para 4,6:1 con blanco pleno.
                  className={`text-base leading-snug ${
                    naranja ? "text-white" : naranjaEnElTelefono ? "max-md:text-white md:text-texto-2" : "text-texto-2"
                  }`}
                >
                  {a.texto}
                </span>
              </span>
            </Link>
          );
        })}
      </div>
    </section>
  );

  /*
   * Con un año de datos la dueña tenía dieciséis tarjetas rojas antes de ver
   * cuánto había vendido (la tarde de la dueña): 2.300 px en el teléfono.
   * Van las primeras seis —Go ya pone lo vencido y lo grande primero— y el
   * resto se abre en el lugar. El número dice cuántas quedan: no se esconde
   * la magnitud, se ordena.
   */
  const VISIBLES_PARA_HOY = 6;
  const tarjetaParaHoy = (p: (typeof paraHoy)[number]) =>
          p.clave === "pin" ? (
            <CeldaPin key={p.clave} texto={p.texto} tieneClave={tieneClave} className={TARJETA_HOY} />
          ) : (
            <Link
              key={p.clave}
              href={p.href}
              className={`${TARJETA_HOY} ${p.vencido ? "estado-problema" : ""}`}
            >
              <span
                // shrink-0: con tres cifras («437 cheques pasados de fecha»)
                // el texto le ganaba el lugar y se le montaba encima.
                className={`tabular min-w-[2ch] shrink-0 text-[44px] font-extrabold leading-none tracking-[-0.04em] ${
                  p.vencido ? "text-[var(--estado-tinta)]" : "text-acento-texto"
                }`}
              >
                {p.clave === "avisos" ? (
                  <BellRing className="h-11 w-11" aria-hidden="true" />
                ) : (
                  p.cantidad
                )}
              </span>
              <span className="flex min-w-0 flex-col gap-1">
                <span className="text-lg font-semibold leading-tight group-hover:underline">{p.texto}</span>
                {p.detalle && <span className="text-sm leading-snug text-texto-2">{p.detalle}</span>}
              </span>
              <ChevronRight
                className="ml-auto h-6 w-6 shrink-0 text-texto-3 transition-transform group-hover:translate-x-0.5 group-hover:text-acento-texto"
                aria-hidden="true"
              />
            </Link>
          );
  const GRILLA_PARA_HOY = "grid gap-3 sm:grid-cols-2 sm:gap-4 xl:grid-cols-3";
  // Esconder una sola no ahorra nada: el botón ocupa lo mismo que la tarjeta.
  const recortarParaHoy = paraHoy.length > VISIBLES_PARA_HOY + 1;
  const paraHoyVisibles = recortarParaHoy ? paraHoy.slice(0, VISIBLES_PARA_HOY) : paraHoy;
  const paraHoyResto = recortarParaHoy ? paraHoy.slice(VISIBLES_PARA_HOY) : [];

  const seccionParaHoy = paraHoy.length > 0 && (
    <section>
      <Encabezado titulo={staffRole === "admin" ? "Necesita tu decisión" : "Lo que te espera hoy"} />
      {/* El rojo queda para lo vencido (Go lo marca), así sigue diciendo
          algo: con «3 pedidos por preparar» también en rojo, el inicio era
          una alarma todas las mañanas. */}
      <div className={GRILLA_PARA_HOY}>{paraHoyVisibles.map(tarjetaParaHoy)}</div>
      {paraHoyResto.length > 0 && (
        <details className="group/resto mt-3 sm:mt-4">
          <summary className="inline-flex min-h-12 cursor-pointer list-none items-center gap-2 rounded-full border border-linea bg-card px-5 text-base font-semibold transition-colors hover:bg-hundida/60 [&::-webkit-details-marker]:hidden">
            <ChevronRight className="h-5 w-5 text-acento-texto transition-transform group-open/resto:rotate-90" aria-hidden="true" />
            <span className="group-open/resto:hidden">Ver {paraHoyResto.length} más</span>
            <span className="hidden group-open/resto:inline">Ver menos</span>
          </summary>
          <div className={`${GRILLA_PARA_HOY} mt-3 sm:mt-4`}>{paraHoyResto.map(tarjetaParaHoy)}</div>
        </details>
      )}
    </section>
  );

  const seccionPendientes = sinApuro.length > 0 && (
    <section>
      <Encabezado titulo="Sin apuro" />
      {/* Pastillas quietas: se toca cada una con el dedo. El orden lo da Go:
          lo vencido y lo grande primero, la carga del catálogo al final. */}
      <ul className="flex flex-wrap gap-2.5">
        {sinApuro.map((p) => (
          <li key={p.clave}>
            <Link
              href={p.href}
              className="inline-flex min-h-12 items-center gap-2 rounded-full border border-linea-suave px-4 text-base text-texto-2 transition-colors hover:bg-hundida/60 hover:text-foreground"
            >
              <span className="tabular font-bold text-foreground">{p.cantidad}</span>
              {p.texto}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );

  const seccionOtras = acciones.length > 0 && (
    <section>
      <Encabezado titulo="Otras cosas para empezar" />
      <div className="flex flex-wrap gap-2.5">
        {acciones.map((a) => (
          <Link
            key={a.href}
            href={a.href}
            className={`items-center gap-2 rounded-full border bg-card px-4 text-base font-semibold h-12 ${
              "soloPantallaGrande" in a && a.soloPantallaGrande ? "hidden md:inline-flex" : "inline-flex"
            }`}
          >
            <a.icon className="h-5 w-5 text-acento-texto" aria-hidden="true" />
            {a.label}
          </Link>
        ))}
      </div>
    </section>
  );

  return (
    <div className="space-y-9">
      {saludo}

      <AvisosDeConexion avisos={conexiones} />
      <AvisoDelSistema servicios={servicios} yaAvisados={conexiones.map((c) => c.clave)} />

      {/* Lo que el mostrador pide autorizar a distancia: hay un cliente
          esperando enfrente, va antes que todo (casos del mostrador, 9 y 10). */}
      {staffRole === "admin" && <AutorizacionesPedidas />}

      {/* La búsqueda, a la vista y grande: la del encabezado pasaba como un
          campo más y nadie la usaba (Nahuel, 20/12/2026). El contador no la
          tiene: recorre los dos circuitos. */}
      {staffRole !== "contador" && (
        <div className="relative z-20 -mt-3">
          <BuscadorGlobal
            grande
            queBusca={
              staffRole === "aserradero"
                ? "Buscá un corte o pedido"
                : "¿Qué buscás?"
            }
          />
        </div>
      )}

      {staffRole === "admin" && <AvisosPush soloSiFaltan />}

      {veLosNumeros ? (
        /*
         * La dueña abre el panel para saber qué atender y cómo está la plata:
         * primero lo que necesita su decisión, después los botones y los
         * números (mes simulado, H298).
         */
        <>
          {/* Lo que vendió hoy, en la semana y en el mes, contra lo mismo de
              antes (casos de la dueña, 8). Primero: «¿cuánto vendimos hoy?»
              es la pregunta con la que abre el panel, y con un año de datos
              quedaba debajo de dieciséis tarjetas (la tarde de la dueña). */}
          <section>
            <Encabezado titulo="Ventas" />
            <Suspense fallback={<VentasDelDiaCargando />}>
              <VentasDelDia />
            </Suspense>
          </section>
          {/* «¿Qué hizo el bot hoy?» (la tarde de la dueña, tarea 10): solo
              con el bot prendido; llega después, como las ventas, y si no
              hay nada que contar no deja un hueco. */}
          <Suspense fallback={null}>
            <SeccionDelBot />
          </Suspense>
          {seccionParaHoy}
          {seccionHacer}
          <section>
            <Encabezado titulo="Los números" />
            {/* Llegan después de que la pantalla ya se pintó: son catorce de las
                veinte consultas que antes frenaban todo. */}
            <Suspense fallback={<NumerosCargando />}>
              <NumerosDelNegocio />
            </Suspense>
          </section>
          {seccionPendientes}
          {seccionOtras}
        </>
      ) : (
        /* Quien vende o prepara viene a empezar algo: los botones primero. */
        <>
          {seccionHacer}
          {seccionParaHoy}
          {staffRole === "deposito" && (
            <Suspense fallback={<InicioDelDepositoCargando />}>
              <InicioDelDeposito />
            </Suspense>
          )}
          {seccionPendientes}
          {seccionOtras}
        </>
      )}
    </div>
  );
}

/** «Lunes 30 de noviembre», en hora argentina (Next corre en UTC). */
function fechaDeHoy() {
  return new Intl.DateTimeFormat("es-AR", {
    timeZone: "America/Argentina/Buenos_Aires",
    weekday: "long",
    day: "numeric",
    month: "long",
  })
    .format(new Date())
    .replace(",", "");
}

/** Buen día hasta las 13, buenas tardes hasta las 20, buenas noches después. */
function saludoDeLaHora() {
  const hora = Number(
    new Intl.DateTimeFormat("es-AR", {
      timeZone: "America/Argentina/Buenos_Aires",
      hour: "numeric",
      hourCycle: "h23",
    }).format(new Date()),
  );
  return hora < 13 ? "Buen día" : hora < 20 ? "Buenas tardes" : "Buenas noches";
}

function Encabezado({
  titulo,
  sinMargen = false,
}: {
  titulo: string;
  sinMargen?: boolean;
}) {
  return (
    <div className={sinMargen ? "" : "mb-3.5"}>
      <h2 className="flex items-center gap-2.5 titulo-seccion">
        {/* La veta, el mismo separador que el sitio público, pero corta: cuatro
            franjas naranjas de lado a lado tapaban la pantalla en vez de
            ordenarla. */}
        <span className="wood-divider w-8 shrink-0" aria-hidden="true" />
        {titulo}
      </h2>
    </div>
  );
}

/** La tarjeta del bot con su título; nada si el bot está apagado. */
async function SeccionDelBot() {
  const tarjeta = await ResumenDelBotDelInicio();
  if (!tarjeta) return null;
  return (
    <section>
      <Encabezado titulo="WhatsApp" />
      {tarjeta}
    </section>
  );
}

function NumerosCargando() {
  return (
    <div
      className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3"
      aria-busy="true"
      aria-live="polite"
    >
      <span className="sr-only">Trayendo los números…</span>
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <Skeleton key={i} className="h-[180px] rounded-xl" />
      ))}
    </div>
  );
}
