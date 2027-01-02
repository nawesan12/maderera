import Link from "next/link";
import { Flame } from "lucide-react";
import { AccionesCorte } from "@/app/admin/cortes/acciones";
import { AccionesPedido } from "@/app/admin/pedidos/acciones";
import { Vacio } from "@/components/admin/vacio";
import { RefrescarSolo } from "@/components/admin/refrescar-solo";
import { listarCortes } from "@/lib/dal/admin/cortes";
import { listarPedidos } from "@/lib/dal/admin/ventas";
import { paraEntregar, paraPreparar } from "@/lib/inicio";
import { formatearDecimal } from "@/lib/unidades";
import { plural } from "@/lib/formato";

import { pastilla } from "@/components/admin/etiqueta-estado";
import { Skeleton } from "@/components/ui/skeleton";
/** Cuántos renglones muestra cada lista antes del «Ver los N». */
const TOPE = 5;

/*
 * Un renglón de lista: en el teléfono el nombre va arriba, entero, y el botón
 * abajo, a lo ancho (H107: con el botón al lado, «Sim Sergio Q…» no decía de
 * quién era el pedido). Desde `sm` vuelven a la misma línea.
 */
// Cada pedido es una tarjeta suelta y no un renglón de una hoja (30/11:
// «las tablas muy descriptivas no son»).
const RENGLON = "tarjeta flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:gap-4 sm:p-5";
const BOTON = "shrink-0 [&_button]:max-sm:w-full [&_a]:max-sm:w-full";

/*
 * El renglón que se toca entero (M2S4-047): el número del pedido estira su
 * enlace sobre la fila y el botón queda chico, a la derecha, encima del
 * enlace. Con un botón naranja a lo ancho en cada pedido, la lista eran
 * cuatro llamados iguales.
 */
// flex-wrap: a 375 px el botón baja abajo antes de dejarle al nombre una
// columna de una letra («E2E ventas 1794…» se partía letra por letra).
const FILA = "tarjeta relative flex flex-wrap items-center gap-3 p-4 transition-colors sm:p-5";
const BOTON_CHICO = "relative z-10 shrink-0";

/**
 * Lo que el depósito hace en la mañana, en la primera pantalla: lo que hay
 * que entregar o despachar, lo que hay que preparar y la cola de corte, con
 * el botón de la acción en el renglón.
 *
 * **Primero lo que sale** (mes simulado, H396): los retiros esperando, con el
 * remito al entregar, y los envíos con «Despachar». Arriba iba la cola del
 * taller y lo listo quedaba en un chip al fondo de «Pendientes». La cola
 * sigue, al final: el depósito también la ve, pero corta el aserradero.
 *
 * Con solo las cifras de «Para hoy» había que entrar a cada pantalla para
 * saber qué hacer; con renglones que llevan a la ficha, eran dos toques para
 * empezar un corte. Son las mismas llamadas de Cortes y Pedidos, que el
 * depósito ya tiene: no hay ruta nueva. **No lleva importes**: los renglones
 * se arman sin el total (`paraPreparar`, `paraEntregar`).
 *
 * **La cola tiene orden y la seccionadora es una sola.** Arriba va lo que
 * está en la máquina, con su «Marcar terminado»: sin eso, el corte empezado
 * desaparecía de la lista y para terminarlo había que ir a Cortes. «Empezar»
 * va solo en el primero y solo con la máquina libre; con un botón naranja en
 * cada renglón, la pantalla invitaba a empezar el tercero antes que el
 * primero. El urgente lleva la llama, como en la tarjeta del tablero.
 */
export async function InicioDelDeposito() {
  const [enLaMaquina, cola, terminados, pedidos] = await Promise.all([
    listarCortes({ estado: "en-proceso" }),
    listarCortes({ estado: "en-cola" }),
    listarCortes({ estado: "terminado" }),
    listarPedidos({ vista: "tablero" }),
  ]);
  const entregar = paraEntregar(pedidos, TOPE);
  // Los cortes que salieron de la máquina también esperan que los retiren:
  // «Nada para entregar» con tres terminados abajo, en Pendientes, mandaba
  // a buscarlos a otra pantalla (mes simulado, M2S4-047). El corte de un
  // pedido que ya está listo no va aparte: entregar el pedido lo da por
  // retirado, y se veía dos veces (PED-1181 y CRT-9 de Hernán Acosta, con
  // dos botones para la misma entrega; semana del 2/1).
  const listos = new Set(pedidos.filter((p) => p.estado === "listo").map((p) => p.id));
  const sueltos = terminados.filter((c) => !c.orderId || !listos.has(c.orderId));
  const cortesParaRetirar = sueltos.slice(0, Math.max(TOPE - entregar.renglones.length, 0));
  const totalEntregar = entregar.total + sueltos.length;
  const preparar = paraPreparar(pedidos, TOPE);
  const maquinaLibre = enLaMaquina.length === 0;

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <RefrescarSolo />
      <Lista
        titulo="Para entregar"
        total={totalEntregar}
        href={entregar.total >= sueltos.length ? "/admin/pedidos?estado=listo" : "/admin/cortes"}
        partes={
          entregar.total > 0 && sueltos.length > 0
            ? [
                { href: "/admin/pedidos?estado=listo", texto: plural(entregar.total, "pedido") },
                { href: "/admin/cortes", texto: plural(sueltos.length, "corte") },
              ]
            : undefined
        }
      >
        {totalEntregar === 0 && entregar.enAcopio === 0 ? (
          <div className="tarjeta"><Vacio titulo="Nada para entregar" /></div>
        ) : totalEntregar === 0 ? null : (
          <ul className="grid grid-cols-1 gap-3">
            {entregar.renglones.map((p) => (
              <li key={p.id} className={RENGLON}>
                <Pedido {...p} sinCobrar={(p.sinCobrar ?? 0) > 0.009} />
                <div className={BOTON}>
                  <AccionesPedido
                    id={p.id}
                    estado={p.estado}
                    estadoPago={p.estadoPago}
                    tipoEntrega={p.tipoEntrega}
                    pedido={{ numero: p.numero, nombre: p.cliente }}
                    sinCobrar={p.sinCobrar ? { numero: p.numero, monto: p.sinCobrar } : null}
                    acopio={p.acopio}
                  />
                </div>
              </li>
            ))}
            {cortesParaRetirar.map((c) => (
              <li key={c.id} className={RENGLON}>
                <div className="min-w-0 flex-1">
                  <p className="flex min-w-0 items-baseline gap-2">
                    <Link href={`/admin/cortes/${c.id}`} className="codigo shrink-0 whitespace-nowrap hover:underline">
                      {c.numero}
                    </Link>
                    <span className="min-w-0 break-words text-base font-semibold sm:truncate">{c.cliente}</span>
                  </p>
                  <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-texto-2">
                    <span>Corte terminado</span>
                    {!c.cobrado && !c.sinCargo && <ChipSinCobrar />}
                  </p>
                </div>
                <div className={BOTON}>
                  <AccionesCorte id={c.id} estado={c.estado} urgente={c.urgente} />
                </div>
              </li>
            ))}
          </ul>
        )}
        {/* El acopio con saldo, en gris al pie: está guardado, nadie lo
            pidió hoy. */}
        {entregar.enAcopio > 0 && (
          <Link
            href="/admin/pedidos#acopio"
            className="mt-2 flex h-11 items-center rounded-lg bg-hundida px-3 text-base text-muted-foreground hover:text-foreground"
          >
            {entregar.enAcopio === 1 ? "1 acopio con saldo" : `${entregar.enAcopio} acopios con saldo`}
          </Link>
        )}
      </Lista>

      <Lista titulo="Para preparar" total={preparar.total} href="/admin/pedidos?estado=por-preparar">
        {preparar.total === 0 ? (
          <div className="tarjeta"><Vacio titulo="Nada para preparar" /></div>
        ) : (
          <ul className="grid grid-cols-1 gap-3">
            {preparar.renglones.map((p) => (
              <li key={p.id} className={FILA}>
                {/* El que ya se está armando lo dice: «Marcar listo» al lado
                    de un pedido sin estado parecía saltear un paso (H107). */}
                <Pedido
                  {...p}
                  preparando={p.estado === "preparando"}
                  sinCobrar={(p.sinCobrar ?? 0) > 0.009}
                  filaEntera
                />
                <div className={BOTON_CHICO}>
                  <AccionesPedido
                    id={p.id}
                    estado={p.estado}
                    estadoPago={p.estadoPago}
                    tipoEntrega={p.tipoEntrega}
                    pedido={{ numero: p.numero, nombre: p.cliente }}
                    acopio={p.acopio}
                    secundario
                  />
                </div>
              </li>
            ))}
          </ul>
        )}
      </Lista>

      <Lista titulo="La cola" total={cola.length} href="/admin/cortes">
        {enLaMaquina.map((c) => (
          <div
            key={c.id}
            className={`${RENGLON} mb-3 ring-2 ring-[var(--accion)]`}
          >
            <div className="min-w-0 flex-1">
              <p className="text-sm font-semibold text-acento-texto">En la máquina</p>
              <Link
                href={`/admin/cortes/${c.id}`}
                className="block break-words text-base font-semibold hover:underline sm:truncate"
              >
                {c.cliente}
              </Link>
            </div>
            <div className={BOTON}>
              <AccionesCorte id={c.id} estado={c.estado} urgente={c.urgente} soloMaquina />
            </div>
          </div>
        ))}
        {cola.length === 0 ? (
          <div className="tarjeta"><Vacio titulo="Nada en la cola" /></div>
        ) : (
          <ul className="grid grid-cols-1 gap-3">
            {cola.slice(0, TOPE).map((c, i) => (
              <li key={c.id} className={RENGLON}>
                <div className="flex min-w-0 flex-1 items-center gap-3">
                  <span
                    className="tabular flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-hundida text-base font-semibold text-texto-2"
                    aria-label={`Puesto ${i + 1} en la cola`}
                  >
                    {i + 1}
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="flex min-w-0 items-center gap-1.5">
                      {c.urgente && (
                        <Flame
                          className="h-4 w-4 shrink-0 text-acento-texto"
                          aria-label="Urgente"
                        />
                      )}
                      <Link
                        href={`/admin/cortes/${c.id}`}
                        className="min-w-0 break-words text-base font-semibold hover:underline sm:truncate"
                      >
                        {c.cliente}
                      </Link>
                    </p>
                    <p className="truncate text-sm text-texto-2">
                      <span className="tabular whitespace-nowrap">
                        {c.placas} {c.placas === 1 ? "placa" : "placas"} ·{" "}
                        {formatearDecimal(c.metrosCuadrados)} m²
                      </span>{" "}
                      · {c.material}
                    </p>
                  </div>
                </div>
                {i === 0 && maquinaLibre && (
                  <div className={BOTON}>
                    <AccionesCorte id={c.id} estado={c.estado} urgente={c.urgente} soloMaquina />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </Lista>
    </div>
  );
}

/**
 * Número, cliente y cómo sale. El nombre no se corta en el teléfono. Lo que
 * se entrega sin cobrar lleva su chip, como en la tarjeta de Pedidos: el
 * depósito no ve importes, pero tiene que saber que no se lo lleva sin pasar
 * por el mostrador (M3S3-038).
 */
function Pedido({
  id,
  numero,
  cliente,
  tipoEntrega,
  zonaEnvio,
  preparando = false,
  sinCobrar = false,
  filaEntera = false,
}: {
  id: string;
  numero: string;
  cliente: string;
  tipoEntrega: string;
  zonaEnvio: string | null;
  preparando?: boolean;
  sinCobrar?: boolean;
  /** El enlace del número se estira sobre la fila (`FILA`). */
  filaEntera?: boolean;
}) {
  return (
    <div className="min-w-[11rem] flex-1">
      <p className="flex min-w-0 flex-wrap items-baseline gap-x-2 sm:flex-nowrap">
        <Link
          href={`/admin/pedidos/${id}`}
          className={`codigo shrink-0 whitespace-nowrap hover:underline ${
            filaEntera ? "after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring" : ""
          }`}
        >
          {numero}
        </Link>
        <span className="min-w-0 [overflow-wrap:anywhere] text-lg font-semibold sm:truncate">{cliente}</span>
      </p>
      <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-base text-texto-2">
        <span>
          {preparando && <span className="font-semibold text-acento-texto">Preparando · </span>}
          {tipoEntrega === "retiro" ? "Retira" : `Envío${zonaEnvio ? ` · ${zonaEnvio}` : ""}`}
        </span>
        {sinCobrar && <ChipSinCobrar />}
      </p>
    </div>
  );
}

function ChipSinCobrar() {
  return (
    <span className={pastilla("espera")}>
      Sin cobrar
    </span>
  );
}

function Lista({
  titulo,
  total,
  href,
  partes,
  children,
}: {
  titulo: string;
  total: number;
  href: string;
  /**
   * Cuando la cifra junta dos pantallas: «Ver los 183» llevaba a Pedidos,
   * que mostraba 34, y los otros 149 eran cortes (recorrido con volumen).
   */
  partes?: { href: string; texto: string }[];
  children: React.ReactNode;
}) {
  return (
    <section>
      <div className="mb-3.5 flex flex-wrap items-center justify-between gap-x-3">
        {/* La cifra va acá y no en «Para hoy»: la misma cuenta dos veces,
            una arriba de la otra, era medio scroll de más en el teléfono.
            El título es como los de las otras secciones del inicio («Para
            hoy», «Empezar algo»: Encabezado de app/admin/page.tsx), con su
            veta; eran dos estilos en la misma pantalla (comité final). */}
        <h2 className="flex items-center gap-2.5 titulo-seccion">
          <span className="wood-divider w-8 shrink-0" aria-hidden="true" />
          {/* El título y la cifra en un solo span: sueltos, el gap del h2 los
              separaba y el «·» quedaba lejos del título y pegado a la cifra. */}
          <span className="whitespace-nowrap">
            {titulo}
            {total > 0 && <span className="font-semibold tabular-nums text-texto-2"> · {total}</span>}
          </span>
        </h2>
        {/* Con más de cinco se dice cuántos son: si no, parece que hay cinco. */}
        {total > TOPE && (
          <span className="flex flex-wrap justify-end gap-x-4">
            {(partes ?? [{ href, texto: `Ver los ${total}` }]).map((p) => (
              <Link
                key={p.href}
                href={p.href}
                className="tabular inline-flex min-h-11 items-center text-base font-medium text-acento-texto hover:underline"
              >
                {p.texto}
              </Link>
            ))}
          </span>
        )}
      </div>
      <div>{children}</div>
    </section>
  );
}

/** El lugar de las listas mientras llegan. */
export function InicioDelDepositoCargando() {
  return (
    <div className="grid gap-6 lg:grid-cols-2" aria-busy="true" aria-live="polite">
      <span className="sr-only">Trayendo los pedidos y la cola…</span>
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className="h-[260px] rounded-xl" />
      ))}
    </div>
  );
}
