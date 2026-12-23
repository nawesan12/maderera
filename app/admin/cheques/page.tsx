import type { Metadata } from "next";
import { AvisarPorWhatsapp } from "@/components/admin/avisar-por-whatsapp";
import {
  avisosManuales,
  type AvisoManualListo,
} from "@/lib/whatsapp/aviso-manual-datos";
import Link from "next/link";
import { Banknote, ChevronDown, SearchX } from "lucide-react";
import { RotuloDelCircuito } from "@/components/admin/circuito";
import { CifraGrande } from "@/components/admin/cifra-grande";
import { diasHasta, formatearMonto } from "@/lib/formato";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Descarga } from "@/components/admin/descarga";
import { GrupoListado } from "@/components/admin/grupo";
import { recortar, VerTodo } from "@/components/admin/ver-mas";
import {
  leerPagina,
  Paginador,
  POR_PAGINA,
} from "@/components/admin/paginador";
import { fechaCorta, plural } from "@/components/admin/formato";
import {
  buscarCheques,
  listarCheques,
  type ChequeListado,
} from "@/lib/dal/admin/cheques";
import { nombreDelMes } from "@/lib/mes";
import { AccionesDeCheque, AccionesDeReclamo, AltaDeCheque } from "./vista";
import { BuscadorCheques } from "./buscador";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar, puedeModificar } from "@/lib/roles";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Cheques" };

/**
 * Los tramos de vencimiento: «30/60/90 días», como pidió la clienta, con lo
 * vencido y la semana adelante porque son lo que se mueve el lunes. Un tramo
 * sin cheques no se muestra.
 */
const TRAMOS: { titulo: string; hasta: number }[] = [
  // «Vencidos» asustaba: son los que ya llegaron a su fecha de pago y se
  // pueden depositar (manual, 28/11/2026).
  { titulo: "Ya se pueden cobrar", hasta: -1 },
  { titulo: "Esta semana", hasta: 7 },
  { titulo: "Hasta 30 días", hasta: 30 },
  { titulo: "Hasta 60 días", hasta: 60 },
  { titulo: "Hasta 90 días", hasta: 90 },
  { titulo: "Más de 90 días", hasta: Number.POSITIVE_INFINITY },
];

/**
 * La cartera de cheques, separada por lo que hay que hacer con cada uno.
 *
 * La pregunta del lunes son dos: qué hay que **depositar** (los de terceros
 * en la cartera o ya depositados esperando acreditarse) y qué hay que
 * **cubrir** (los propios entregados, que debitan de la cuenta). Antes iban
 * mezclados en «En juego» y para saber cuánta plata tenía que haber en el
 * banco había que sumar a mano los que decían «Entregado». Cada lado va por
 * tramo de vencimiento, con su total.
 *
 * Los de terceros ya endosados a un proveedor no son de ninguno de los dos
 * lados: no se depositan ni se cubren, pero pueden rebotar. Van aparte.
 *
 * Los terminados se piden de a páginas: el backend los traía todos, y con los
 * años eran miles debajo de la cartera. Lo mismo los quietos: depositados o
 * endosados con la fecha de pago de hace más de 90 días que nadie marcó
 * (con un año de datos, la mitad de la cartera viva). La pantalla abre con
 * el resto, que es lo del lunes: 366 KB pasaron a 190.
 *
 * Con una búsqueda o un mes de pago, la pantalla es otra: la lista de lo que
 * coincide en toda la cartera, viva o terminada, de a páginas y con su suma.
 * Es como la mira el contador: los cheques de noviembre.
 */
export default async function ChequesPage({
  searchParams,
}: {
  searchParams: Promise<{ pagina?: string; quietos?: string; buscar?: string; mes?: string; ver?: string }>;
}) {
  const params = await searchParams;
  const pagina = leerPagina(params.pagina);
  const paginaQuietos = leerPagina(params.quietos);
  const busqueda = params.buscar?.trim().slice(0, 200) ?? "";
  const mes = params.mes && /^\d{4}-\d{2}$/.test(params.mes) ? params.mes : "";
  const filtrando = busqueda !== "" || mes !== "";
  /*
   * El contador mira la cartera del circuito blanco (Go la filtra) y no
   * mueve nada: sin cargar, depositar, rechazar ni reclamar, y sin enlaces a
   * fichas de clientes o proveedores, que no abre (17/12/2026).
   */
  const rol = (await requireStaff()).staffRole;
  const vista: Vista = {
    editable: puedeModificar("/admin/cheques", rol),
    clientes: puedeEntrar("/admin/clientes", rol),
    proveedores: puedeEntrar("/admin/proveedores", rol),
  };
  const sinFilas = { total: 0, suma: 0, filas: [] as ChequeListado[] };
  const [vivos, quietos, terminados, encontrados] = await Promise.all([
    filtrando ? Promise.resolve([] as ChequeListado[]) : listarCheques({ estado: "al-dia" }),
    filtrando ? Promise.resolve(sinFilas) : buscarCheques({ grupo: "quietos" }, paginaQuietos, POR_PAGINA),
    filtrando ? Promise.resolve(sinFilas) : buscarCheques({ grupo: "terminados" }, pagina, POR_PAGINA),
    filtrando ? buscarCheques({ grupo: "todos", busqueda, mes }, pagina, POR_PAGINA) : Promise.resolve(sinFilas),
  ]);

  // Por día argentino, como la fecha que se muestra (diasHasta).
  const ahora = new Date();
  const enDias = (fecha: Date) => diasHasta(fecha, ahora) ?? 0;
  // Cada grupo de a TOPE_CHEQUES, con «Ver N más» (?ver=<grupo>).
  const pedido: Pedido = {
    ver: params.ver ?? "",
    params: { pagina: params.pagina, quietos: params.quietos },
  };

  /*
   * Lo que informaron los clientes desde Mi cuenta y todavía no se tiene en
   * mano. Va primero y aparte: hasta que alguien lo acepta, el cliente ve su
   * pago «en revisión» y la deuda no le baja.
   */
  const porRecibir = vivos.filter((c) => c.estado === "informado");
  /*
   * Los recibidos sin cliente que rebotaron (17/12/2026): no hay cuenta a la
   * que devolverles la deuda, así que pasaban a Terminados y la plata se
   * perdía sin que nadie lo viera. Van primero, hasta que alguien diga si se
   * cobraron por otra vía o se perdieron.
   */
  const paraReclamar = vivos.filter((c) => c.reclamo === "pendiente");
  // Lo depositado ya no está «para depositar»: va aparte, en el banco,
  // esperando que se acredite (M2S2-097, M3S2-041).
  const paraDepositar = vivos.filter(
    (c) => c.sentido === "recibido" && c.estado === "cartera",
  );
  const enElBanco = vivos.filter(
    (c) => c.sentido === "recibido" && c.estado === "depositado",
  );
  const paraCubrir = vivos.filter(
    (c) => c.sentido === "entregado" && c.estado === "entregado",
  );
  const endosados = vivos.filter(
    (c) => c.sentido === "recibido" && c.estado === "entregado",
  );

  // Un cheque del cliente que rebotó: hay que avisarle, y desde el teléfono es
  // gratis. Solo los recibidos de un cliente cargado de esta página.
  const avisos = !vista.editable ? {} : await avisosManuales(
    "cheque_rechazado",
    "cheque",
    [...terminados.filas, ...encontrados.filas]
      .filter(
        (c) =>
          c.estado === "rechazado" && c.sentido === "recibido" && c.customerId,
      )
      .map((c) => c.id),
  );

  const total = (lista: ChequeListado[]) =>
    lista.reduce((s, c) => s + c.importe, 0);
  const vacio = !filtrando && vivos.length === 0 && quietos.total === 0 && terminados.total === 0;
  const urlCsv = mes ? `/admin/cheques/exportar?mes=${mes}` : "/admin/cheques/exportar";

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Cheques">
        {/* La cartera en la planilla del contador (E-21): era la única
            pantalla suya sin descarga. Al lado del alta, para el admin. */}
        <div className="flex flex-wrap items-center gap-2">
          {!vacio && <Descarga href={urlCsv} texto={mes ? `CSV de ${nombreDelMes(mes).split(" ")[0]}` : "CSV"} clase="border border-linea hover:bg-muted" />}
          {vista.editable && <AltaDeCheque />}
        </div>
      </EncabezadoPanel>

      {!vacio && <BuscadorCheques busquedaActual={busqueda} mesActual={mes} />}

      {filtrando ? (
        encontrados.total === 0 ? (
          <div className="tarjeta-hundida rounded-xl px-5 py-12 text-center">
            <SearchX className="mx-auto mb-3 h-8 w-8 text-muted-foreground" aria-hidden />
            <p className="text-base font-medium">
              {busqueda ? `Ningún cheque coincide con «${busqueda}»` : "Ningún cheque"}
              {mes && ` que se pague en ${nombreDelMes(mes)}`}
            </p>
            <Link
              href="/admin/cheques"
              className="mt-4 inline-flex h-12 items-center rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
            >
              Volver a la cartera
            </Link>
          </div>
        ) : (
          <GrupoListado
            titulo={`${mes ? `Se pagan en ${nombreDelMes(mes)}` : "Encontrados"} · ${formatearMonto(encontrados.suma)}`}
            cantidad={encontrados.total}
          >
            <Grilla>
              {encontrados.filas.map((c) => {
                const vivo = ["informado", "cartera", "depositado", "entregado"].includes(c.estado) || c.reclamo === "pendiente";
                return (
                  <Tarjeta
                    key={c.id}
                    vista={vista}
                    cheque={c}
                    dias={vivo && c.reclamo !== "pendiente" ? enDias(c.fechaPago) : null}
                    apagado={!vivo && !avisos[c.id]}
                    aviso={avisos[c.id] ?? null}
                  />
                );
              })}
            </Grilla>
            <Paginador pagina={pagina} total={encontrados.total} params={{ buscar: busqueda, mes }} />
          </GrupoListado>
        )
      ) : vacio ? (
        <div className="tarjeta-hundida py-16 text-center">
          <Banknote className="mx-auto mb-3 h-8 w-8 text-muted-foreground" />
          <p className="text-base font-medium">La cartera está vacía</p>
        </div>
      ) : (
        <>
          {paraReclamar.length > 0 && (
            <div id="para-reclamar" className="scroll-mt-24">
              <GrupoListado
                titulo={`Para reclamar · ${formatearMonto(total(paraReclamar))}`}
                cantidad={paraReclamar.length}
                destacado
              >
                <TarjetasDelGrupo clave="reclamar" pedido={pedido} vista={vista} cheques={paraReclamar} dias={() => null} />
              </GrupoListado>
            </div>
          )}

          {porRecibir.length > 0 && (
            <GrupoListado
              titulo="Por recibir"
              cantidad={porRecibir.length}
              destacado
            >
              <TarjetasDelGrupo clave="por-recibir" pedido={pedido} vista={vista} cheques={porRecibir} dias={(c) => enDias(c.fechaPago)} />
            </GrupoListado>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <Total
              titulo="Para depositar"
              cheques={paraDepositar}
              total={total(paraDepositar)}
            />
            <Total
              titulo="Para cubrir"
              cheques={paraCubrir}
              total={total(paraCubrir)}
            />
          </div>

          <Lado
            vista={vista}
            titulo="Para depositar"
            cheques={paraDepositar}
            enDias={enDias}
            pedido={pedido}
          />
          {enElBanco.length > 0 && (
            <GrupoListado
              titulo={`En el banco · ${formatearMonto(total(enElBanco))}`}
              cantidad={enElBanco.length}
            >
              <TarjetasDelGrupo clave="banco" pedido={pedido} vista={vista} cheques={enElBanco} dias={(c) => enDias(c.fechaPago)} />
            </GrupoListado>
          )}
          <Lado vista={vista} titulo="Para cubrir" cheques={paraCubrir} enDias={enDias} pedido={pedido} />

          {endosados.length > 0 && (
            <GrupoListado
              titulo="Endosados a proveedores"
              cantidad={endosados.length}
            >
              <TarjetasDelGrupo clave="endosados" pedido={pedido} vista={vista} cheques={endosados} dias={(c) => enDias(c.fechaPago)} />
            </GrupoListado>
          )}

          {/* Los quietos, plegados y de a páginas: siguen vivos (hay que
              marcar que se acreditaron, que el proveedor los cobró o que
              rebotaron), pero no son lo del lunes. */}
          {quietos.total > 0 && (
            <details id="quietos" className="group mt-[22px] scroll-mt-24" open={paginaQuietos > 1 || undefined}>
              <summary className="flex min-h-11 cursor-pointer list-none flex-wrap items-center gap-x-2.5 gap-y-1">
                <h2 className="text-[17px] font-semibold tracking-[-0.015em] text-texto-2">
                  Sin novedad hace más de 90 días · {formatearMonto(quietos.suma)}
                </h2>
                <span className="tabular rounded-full bg-chip px-2.5 py-0.5 text-sm font-semibold text-texto-2">
                  {quietos.total}
                </span>
                <ChevronDown className="h-5 w-5 text-texto-2 transition-transform group-open:rotate-180" aria-hidden="true" />
              </summary>
              <div className="mt-[11px] space-y-3">
                <Grilla>
                  {quietos.filas.map((c) => (
                    <Tarjeta key={c.id} vista={vista} cheque={c} dias={enDias(c.fechaPago)} />
                  ))}
                </Grilla>
                <Paginador
                  pagina={paginaQuietos}
                  total={quietos.total}
                  params={{ pagina: pagina > 1 ? String(pagina) : undefined }}
                  nombre="quietos"
                  etiqueta="Páginas de los quietos"
                />
              </div>
            </details>
          )}

          {/* Los terminados, plegados: abiertos, la página llegaba a 9.000
              px en el teléfono y 14.000 en la computadora (M2S4-037,
              M3S4-019). Se abren solos al cambiar de página. */}
          {terminados.total > 0 && (
            <details className="group mt-[22px]" open={pagina > 1 || undefined}>
              <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2.5">
                <h2 className="text-[17px] font-semibold tracking-[-0.015em] text-texto-2">Terminados</h2>
                <span className="tabular rounded-full bg-chip px-2.5 py-0.5 text-sm font-semibold text-texto-2">
                  {terminados.total}
                </span>
                <ChevronDown className="h-5 w-5 text-texto-2 transition-transform group-open:rotate-180" aria-hidden="true" />
              </summary>
              <div className="mt-[11px] space-y-3">
                <Grilla>
                  {terminados.filas.map((c) => (
                    <Tarjeta
                      key={c.id}
                      vista={vista}
                      cheque={c}
                      dias={null}
                      apagado={!avisos[c.id]}
                      aviso={avisos[c.id] ?? null}
                    />
                  ))}
                </Grilla>
                <Paginador
                  pagina={pagina}
                  total={terminados.total}
                  params={{ quietos: paginaQuietos > 1 ? String(paginaQuietos) : undefined }}
                  etiqueta="Páginas de los terminados"
                />
              </div>
            </details>
          )}
        </>
      )}
    </div>
  );
}

/**
 * Las tarjetas en columnas donde entran: a 1280, una por renglón dejaba la
 * mitad de la pantalla vacía (M3S4-019).
 */
function Grilla({ children }: { children: React.ReactNode }) {
  return <div className="grid gap-3 lg:grid-cols-2 2xl:grid-cols-3">{children}</div>;
}

/**
 * Cuántas tarjetas de un grupo se dibujan antes del «Ver N más». Con un año
 * de datos la cartera eran 300 tarjetas vivas en seis grupos: 2 MB de página
 * y 88.000 px de alto en el teléfono (docs/recorrido-con-volumen.md). El
 * encabezado del grupo sigue diciendo cuántos son y cuánto suman.
 */
const TOPE_CHEQUES = 12;

interface Pedido {
  /** El grupo abierto entero (`?ver=<clave>`), o «todo». */
  ver: string;
  params: Record<string, string | undefined>;
}

function TarjetasDelGrupo({
  clave,
  pedido,
  vista,
  cheques,
  dias,
}: {
  clave: string;
  pedido: Pedido;
  vista: Vista;
  cheques: ChequeListado[];
  dias: (c: ChequeListado) => number | null;
}) {
  const { visibles, ocultas } = recortar(cheques, pedido.ver === "todo" || pedido.ver === clave, TOPE_CHEQUES);
  return (
    <>
      <Grilla>
        {visibles.map((c) => (
          <Tarjeta key={c.id} vista={vista} cheque={c} dias={dias(c)} />
        ))}
      </Grilla>
      <VerTodo ocultas={ocultas} params={pedido.params} clave={clave} />
    </>
  );
}

/** El total de un lado, grande: es el número que se busca al abrir. */
function Total({
  titulo,
  cheques,
  total,
}: {
  titulo: string;
  cheques: ChequeListado[];
  total: number;
}) {
  return (
    <div className="tarjeta p-5">
      <p className="text-base font-semibold text-texto-2">{titulo}</p>
      <p className="mt-1">
        <CifraGrande className="font-bold tracking-[-0.03em]">{formatearMonto(total)}</CifraGrande>
      </p>
      <p className="mt-2 text-base text-texto-2">
        {plural(cheques.length, "cheque")}
      </p>
    </div>
  );
}

/** Un lado de la cartera, por tramo de vencimiento. */
function Lado({
  vista,
  titulo,
  cheques,
  enDias,
  pedido,
}: {
  vista: Vista;
  titulo: string;
  cheques: ChequeListado[];
  enDias: (fecha: Date) => number;
  pedido: Pedido;
}) {
  if (cheques.length === 0) return null;
  const tramos = TRAMOS.map((t, i) => {
    const desde = i === 0 ? Number.NEGATIVE_INFINITY : TRAMOS[i - 1].hasta;
    const lista = cheques.filter((c) => {
      const d = enDias(c.fechaPago);
      return d > desde && d <= t.hasta;
    });
    return { ...t, lista };
  }).filter((t) => t.lista.length > 0);

  return (
    <section className="space-y-2">
      <h2 className="text-xl font-bold tracking-tight">{titulo}</h2>
      {tramos.map((t) => (
        <GrupoListado
          key={t.titulo}
          titulo={`${t.titulo} · ${formatearMonto(t.lista.reduce((s, c) => s + c.importe, 0))}`}
          cantidad={t.lista.length}
          destacado={t.hasta <= 7}
        >
          <TarjetasDelGrupo
            clave={`${titulo}-${t.hasta}`}
            pedido={pedido}
            vista={vista}
            cheques={t.lista}
            dias={(c) => enDias(c.fechaPago)}
          />
        </GrupoListado>
      ))}
    </section>
  );
}

const ESTADOS: Record<string, string> = {
  informado: "Por recibir",
  cartera: "En cartera",
  depositado: "Depositado",
  entregado: "Entregado",
  acreditado: "Acreditado",
  rechazado: "Rechazado",
  anulado: "Anulado",
};

/**
 * Qué dice la fecha de un cheque vencido. Antes era siempre «ya se puede
 * cobrar», también en un cheque propio, donde lo que pasa es lo contrario:
 * puede debitar en cualquier momento y tiene que estar la plata.
 */
function yaVencido(c: ChequeListado): string {
  if (c.sentido === "entregado") return "puede debitar ya";
  if (c.estado === "depositado") return "esperando acreditación";
  if (c.estado === "entregado") return "en manos del proveedor";
  return "ya se puede depositar";
}


/**
 * El chip de origen. Un cheque que el cliente libró y entregó él mismo es
 * «Del cliente»: «De tercero» es el que firmó otro (mes simulado: los del
 * cobro, sin librador, salían como de tercero).
 */
function deQuien(c: { sentido: string; librador: string | null; cliente: string | null; clienteRazonSocial?: string | null }) {
  if (c.sentido !== "recibido") return "Propio";
  // Contra el nombre de la ficha y contra la razón social: «RF Construcciones
  // SRL» del cliente Roberto Fernández (RF Construcciones) salía de tercero.
  const delCliente = (l: string) =>
    (c.cliente !== null && mismoNombre(l, c.cliente)) || (c.clienteRazonSocial != null && mismoNombre(l, c.clienteRazonSocial));
  if (c.cliente && (!c.librador || delCliente(c.librador))) return "Del cliente";
  return c.librador ? "De tercero" : "Recibido";
}

/**
 * Si dos nombres son la misma persona o empresa: sin tildes, mayúsculas,
 * puntuación ni la forma societaria. «Sim Wood Frame Mar SRL» librado por
 * el cliente «Sim Wood Frame Mar» salía «De tercero» (M3S3-043).
 */
function mismoNombre(a: string, b: string): boolean {
  const limpio = (t: string) =>
    t
      .normalize("NFD")
      .replace(/[̀-ͯ]/g, "")
      .toLocaleLowerCase("es-AR")
      .replace(/[.,]/g, " ")
      .replace(/\b(s\s*r\s*l|s\s*a\s*s|s\s*a|s\s*a\s*u|s\s*h|s\s*c\s*a)\b/g, " ")
      .replace(/\s+/g, " ")
      .trim();
  const x = limpio(a);
  const y = limpio(b);
  return x !== "" && (x === y || x.startsWith(`${y} `) || y.startsWith(`${x} `));
}

/** Cómo terminó un rechazado: no se aceptó, se devolvió o lo rechazó el banco. */
function estadoDelCheque(c: ChequeListado): string {
  if (c.estado === "rechazado" && c.noAceptado) return "No aceptado";
  if (c.estado === "rechazado" && c.devuelto) return "Devuelto";
  return ESTADOS[c.estado] ?? c.estado;
}

/** Qué puede hacer y abrir quien mira (el contador, solo mirar). */
interface Vista {
  editable: boolean;
  clientes: boolean;
  proveedores: boolean;
}

function Tarjeta({
  vista,
  cheque: c,
  dias,
  apagado = false,
  aviso = null,
}: {
  vista: Vista;
  cheque: ChequeListado;
  dias: number | null;
  apagado?: boolean;
  aviso?: AvisoManualListo | null;
}) {
  const vencido = dias !== null && dias < 0;
  const libradorAparte = c.librador !== null && !(c.cliente && deQuien(c) === "Del cliente");

  /*
   * En el teléfono la tarjeta usaba media columna para el banco y el número
   * en tres renglones, con el importe flotando a la derecha (mes simulado,
   * H339). Ahora: el importe y la fecha de pago arriba, a todo el ancho; el
   * banco y el número en una línea; los chips en una fila; y la acción
   * principal a mano.
   */
  return (
    <article className={`tarjeta space-y-2 px-4 py-3.5 sm:px-5 ${apagado ? "opacity-75" : ""}`}>
      {/* Si el importe con centavos y «en 13 días» no entran juntos, la fecha
          baja entera a su renglón: se salía de la tarjeta a 375 px (mes 23). */}
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <p className="tabular text-xl font-semibold">{formatearMonto(c.importe)}</p>
        <p
          className={`tabular ml-auto text-right text-base ${
            vencido
              ? "font-semibold text-brand-orange-dark"
              : dias !== null && dias <= 7
                ? "font-medium text-brand-orange-dark"
                : "text-muted-foreground"
          }`}
        >
          {fechaCorta.format(c.fechaPago)}
          {/* «en 23 días» entero: se partía en dos renglones (M2S4-037). */}
          {dias !== null && (
            <span className="whitespace-nowrap font-sans tracking-normal">
              {vencido ? ` · ${yaVencido(c)}` : dias === 0 ? " · hoy" : ` · en ${plural(dias, "día")}`}
            </span>
          )}
        </p>
      </div>
      {/* El banco y el número juntos: es como se lo encuentra en el banco.
          Si no entran, se corta el banco: el número no se pierde. */}
      <h3 className="flex min-w-0 items-baseline gap-2 text-base font-medium">
        <span className="min-w-0 truncate">{c.banco ?? "Sin banco"}</span>
        <span className="codigo shrink-0 whitespace-nowrap">N° {c.numero}</span>
      </h3>
      <div className="flex flex-wrap items-center gap-1.5">
        <span
          className={`whitespace-nowrap rounded-full px-2.5 py-0.5 text-sm font-medium ${
            c.sentido === "recibido" ? "bg-naranja-claro text-acento-sobre-claro" : "bg-muted text-muted-foreground"
          }`}
        >
          {deQuien(c)}
        </span>
        <span className="whitespace-nowrap rounded-full bg-muted px-2.5 py-0.5 text-sm font-medium text-muted-foreground">
          {estadoDelCheque(c)}
          {c.tipo === "echeq" && " · e-Cheq"}
        </span>
        {/* Solo el circuito B se marca, y como «Circuito B»: una «B» suelta
            se leía como Factura B (mes simulado, H167/H262). El de una venta
            con su factura esperando el CAE no es del B: dice eso (M2S1-061,
            M2S3-035). Con las dos opciones de «asiento_sin_cae» su cobro ya
            está en el archivo del estudio (Anticipos o la transitoria) y el
            cheque es blanco: la chapa sale igual, porque la factura sigue sin
            CAE (mes 23, M2S2-040). */}
        {c.esperaCae && (
          <span className="whitespace-nowrap rounded-full bg-chip px-2.5 py-0.5 text-sm font-medium text-texto-2">
            Espera CAE
          </span>
        )}
        {c.circuito === "negro" && !c.esperaCae && (
          <span className="whitespace-nowrap rounded-full bg-chip px-2.5 py-0.5 text-sm font-medium text-texto-2">
            <RotuloDelCircuito />
          </span>
        )}
        {c.estado === "informado" && c.saldoCliente !== null && (
          <span
            className={`tabular whitespace-nowrap rounded-full px-2.5 py-0.5 text-sm font-medium ${
              c.saldoCliente <= 0.005 ? "estado-problema bg-[var(--estado-fondo)]" : "bg-muted text-muted-foreground"
            }`}
          >
            {c.saldoCliente <= 0.005 ? "Sin deuda" : `Debe ${formatearMonto(c.saldoCliente)}`}
          </span>
        )}
      </div>
      <div className="min-w-0">
        {/*
          De quién vino y a quién fue, enlazados: el cliente con su ficha, el
          proveedor con la suya y el cheque con el recibo con que entró. El
          momento en que hace falta es el peor posible: un cheque rebotado y
          alguien preguntando de quién era.
        */}
        <p className="mt-1 text-base text-muted-foreground">
          {/* El propio lo libra la maderera: «Sin librador» no tenía sentido
              ahí, y la nota «Pago a X» repetía al proveedor que ya dice
              «entregado a» (mes simulado, tercera prueba). */}
          {/* Librado por el mismo cliente, el chip ya dice «Del cliente»:
              «Librado por Ana González · de Ana González» repetía el nombre
              en cada tarjeta (recorrido con volumen). */}
          {libradorAparte
            ? `Librado por ${c.librador}`
            : c.cliente || c.sentido !== "recibido" || c.librador
              ? ""
              : "Sin librador"}
          {c.cliente && (
            <>
              {libradorAparte ? " · de " : "De "}
              {c.customerId && vista.clientes ? (
                <Link
                  href={`/admin/clientes/${c.customerId}`}
                  className="inline-flex min-h-11 items-center hover:text-acento-texto hover:underline sm:min-h-0"
                >
                  {c.cliente}
                </Link>
              ) : (
                c.cliente
              )}
            </>
          )}
          {c.proveedor && (
            <>
              {c.librador || c.cliente || c.sentido === "recibido" ? " · entregado a " : "Entregado a "}
              {c.proveedorId && vista.proveedores ? (
                <Link
                  href={`/admin/proveedores/${c.proveedorId}`}
                  className="inline-flex min-h-11 items-center hover:text-acento-texto hover:underline sm:min-h-0"
                >
                  {c.proveedor}
                </Link>
              ) : (
                c.proveedor
              )}
            </>
          )}
          {c.notas && c.notas !== `Pago a ${c.proveedor}` && ` · ${c.notas}`}
          {vista.editable && c.receiptId && c.recibo && (
            <>
              {" · "}
              <a
                href={`/api/recibos/${c.receiptId}/pdf`}
                target="_blank"
                rel="noopener"
                className="whitespace-nowrap hover:text-acento-texto hover:underline"
              >
                recibo <span className="tabular">{c.recibo}</span>
              </a>
            </>
          )}
        </p>
        {c.estado === "rechazado" && c.motivoRechazo && (
          <p className="estado-problema mt-1 text-sm font-medium">
            {estadoDelCheque(c)}: {c.motivoRechazo}
          </p>
        )}
        {c.reclamo === "pendiente" && (
          <p className="mt-1 text-sm text-texto-2">Sin cliente: nadie lo debe en una cuenta. Hay que reclamarlo.</p>
        )}
        {(c.reclamo === "cobrado" || c.reclamo === "perdido") && (
          <p className="mt-1 text-sm text-texto-2">
            {c.reclamo === "cobrado" ? "Se cobró por otra vía" : "Se dio por perdido"}
            {c.reclamoMotivo && `: ${c.reclamoMotivo}`}
          </p>
        )}
        {aviso && (
          <div role="status" className="mt-2.5">
            <AvisarPorWhatsapp aviso={aviso} compacto />
          </div>
        )}
      </div>

      {vista.editable && !apagado && c.reclamo === "pendiente" && (
        <AccionesDeReclamo id={c.id} numero={c.numero} importe={c.importe} />
      )}
      {vista.editable && !apagado && c.reclamo !== "pendiente" && (
        <AccionesDeCheque
          id={c.id}
          estado={c.estado}
          sentido={c.sentido}
          numero={c.numero}
          banco={c.banco}
          fechaPago={c.fechaPago}
          importe={c.importe}
          diasParaCobrar={diasHasta(c.fechaPago) ?? 0}
          cliente={c.cliente}
          saldoCliente={c.saldoCliente}
          proveedor={c.proveedor}
        />
      )}
    </article>
  );
}
