import Link from "next/link";
import { Banknote, CalendarDays, Check, Landmark, MapPin, Truck } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { EtiquetaEstado } from "@/components/admin/etiqueta-estado";
import { moneda, plural } from "@/components/admin/formato";
import { cantidadConUnidad, diaConSemana } from "@/lib/formato";
import { listarPedidos, type PedidoListado } from "@/lib/dal/admin/ventas";
import { listarSucursalesPublicas, listarZonasDeEnvio } from "@/lib/dal/envios";
import { requireStaff } from "@/lib/dal/session";
import { AccionesPedido } from "../pedidos/acciones";
import { cobroDelPedido } from "../pedidos/cobro";
import { MANEJAN_PLATA, puedeEntrar } from "@/lib/roles";
import { api, datos } from "@/lib/api/servidor";
import { hoyEnArgentina } from "@/lib/formato";
import { Viajes } from "./viajes";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Reparto" };

const SIN_ZONA = "Sin zona";

const MEDIO: Record<string, string> = {
  efectivo: "Efectivo",
  transferencia: "Transferencia",
  debito: "Débito",
  credito: "Crédito",
  mercado_pago: "Mercado Pago",
  cheque: "Cheque",
};


/**
 * El reparto: lo que hay que llevar, por zona y por día.
 *
 * Los envíos estaban mezclados en el tablero de pedidos con lo que se retira,
 * y para armar el viaje del camión había que leer cada tarjeta. Acá van solos,
 * agrupados por zona de reparto y, dentro de cada una, del día comprometido
 * más cercano al más lejano (mes simulado: el envío del 28/11 aparecía último
 * y ninguna tarjeta decía la fecha). Cada tarjeta dice de qué sucursal sale,
 * qué falta llevar si ya salió una parte, y cuánto cobrar y en qué medio: el
 * chofer tiene que saber si vuelve con plata.
 */
export default async function RepartoPage() {
  const { staffRole } = await requireStaff();
  // El depósito reparte pero no cobra (MANEJAN_PLATA).
  const cobra = staffRole != null && MANEJAN_PLATA.includes(staffRole);
  const [todos, zonasDeEnvio, viajes, sucursales] = await Promise.all([
    listarPedidos({ vista: "tablero" }),
    listarZonasDeEnvio(),
    (await api()).GET("/api/v1/admin/reparto/viajes").then(datos),
    listarSucursalesPublicas(),
  ]);
  const pedidos = todos.filter((p) => p.tipoEntrega === "envio" && !["entregado", "cancelado"].includes(p.estado));

  // Solo las zonas de reparto configuradas agrupan: un texto suelto («Mar del
  // Plata», la ciudad) no le sirve al chofer para armar el recorrido.
  // «Mar del Plata (flete a cotizar)» es la zona Mar del Plata: el
  // paréntesis lo suma la tienda (mes simulado 2: caía en «Sin zona»).
  const deReparto = new Map(zonasDeEnvio.map((z) => [z.nombre.trim().toLowerCase(), z.nombre]));
  const zonaDe = (p: PedidoListado) =>
    deReparto.get(
      (p.zonaEnvio ?? "")
        .replace(/\s*\([^)]*\)\s*$/, "")
        .trim()
        .toLowerCase(),
    ) ?? SIN_ZONA;

  const porZona = new Map<string, PedidoListado[]>();
  for (const p of pedidos) {
    const zona = zonaDe(p);
    porZona.set(zona, [...(porZona.get(zona) ?? []), p]);
  }
  const ORDEN: Record<string, number> = { listo: 0, preparando: 1, pendiente: 2, "en-camino": 3 };
  // Primero el día (sin día, al final); a igual día, lo listo para cargar.
  const enOrden = (a: PedidoListado, b: PedidoListado) =>
    (a.entregarEl ?? "9999").localeCompare(b.entregarEl ?? "9999") || (ORDEN[a.estado] ?? 9) - (ORDEN[b.estado] ?? 9);
  const zonas = [...porZona.entries()]
    .map(([zona, ps]) => ({ zona, pedidos: ps.sort(enOrden) }))
    .sort((a, b) =>
      a.zona === SIN_ZONA ? 1 : b.zona === SIN_ZONA ? -1 : enOrden(a.pedidos[0], b.pedidos[0]),
    );

  const listos = pedidos.filter((p) => p.estado === "listo").length;

  // En qué viaje y en qué parada va cada pedido.
  const enViaje = new Map<string, string>();
  for (const v of viajes) {
    v.pedidos.forEach((id, i) => {
      enViaje.set(id, `${diaConSemana.format(new Date(`${v.fecha}T00:00:00Z`))} · parada ${i + 1}${v.chofer ? ` · ${v.chofer}` : ""}`);
    });
  }

  return (
    <div>
      <EncabezadoPanel
        titulo="Reparto"
        resumen={
          pedidos.length === 0
            ? "Nada para llevar"
            : `${plural(listos, "pedido")} listo${listos === 1 ? "" : "s"} para cargar · ${plural(pedidos.length, "envío")} en total`
        }
      />

      <Viajes
        hoy={hoyEnArgentina()}
        viajes={viajes.map((v) => ({
          id: v.id,
          fecha: v.fecha,
          chofer: v.chofer,
          vehiculo: v.vehiculo,
          pedidos: v.pedidos,
          flete: v.flete,
          fletero: v.fletero,
          costoFlete: v.costoFlete,
          gastoId: v.gastoId,
        }))}
        // El flete de afuera va a Gastos: lo anota quien entra ahí (80).
        anotaGastos={puedeEntrar("/admin/compras/gastos", staffRole)}
        sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))}
        // También lo entregado en la semana: la parada se ve tildada en su
        // viaje en vez de desaparecer (casos del equipo, 27).
        pedidos={todos
          .filter((p) => p.tipoEntrega === "envio" && p.estado !== "cancelado")
          .map((p) => ({
          id: p.id,
          numero: p.numero,
          cliente: p.cliente,
          direccion: p.direccionEntrega ?? null,
          zona: zonaDe(p),
          entregarEl: p.entregarEl ?? null,
          estado: p.estado,
        }))}
      />

      {zonas.length === 0 ? (
        <div className="tarjeta-hundida rounded-xl py-16 text-center">
          <Truck className="mx-auto mb-3 h-8 w-8 text-muted-foreground" />
          <p className="text-base text-muted-foreground">No hay envíos pendientes.</p>
        </div>
      ) : (
        <div className="space-y-6">
          {zonas.map(({ zona, pedidos: ps }) => (
            <section key={zona}>
              <h2 className="mb-2.5 flex flex-wrap items-baseline gap-x-2 text-lg font-semibold">
                <MapPin
                  className={`h-5 w-5 self-center ${zona === SIN_ZONA ? "text-muted-foreground" : "text-brand-orange"}`}
                  aria-hidden="true"
                />
                {zona}
                {/* El día comprometido más cercano de la zona, para armar el
                    viaje por zona y día. */}
                {ps[0]?.entregarEl && (
                  <span className="inline-flex items-center gap-1 text-base font-semibold">
                    · {diaConSemana.format(new Date(`${ps[0].entregarEl}T00:00:00Z`))}
                  </span>
                )}
                <span className="text-base font-normal text-muted-foreground">
                  {plural(ps.length, "pedido")} · {moneda.format(ps.reduce((s, p) => s + p.total, 0))}
                </span>
              </h2>
              <ul className="tarjeta overflow-hidden">
                {ps.map((p) => (
                  <FilaDeReparto key={p.id} pedido={p} cobra={cobra} viaje={enViaje.get(p.id)} />
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

function FilaDeReparto({ pedido: p, cobra, viaje }: { pedido: PedidoListado; cobra: boolean; viaje?: string }) {
  const efectivo = p.medioPago === "efectivo";
  const enElCamion = p.enElCamion ?? [];
  const aLlevar = p.aLlevar ?? [];
  const aCuenta = p.medioPago === "cuenta_corriente" && p.estadoPago !== "pagado";
  return (
    <li className={`space-y-2 border-b px-5 py-4 last:border-0 ${p.estado === "listo" || p.estado === "en-camino" ? "" : "opacity-80"}`}>
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1">
        <div className="min-w-0 flex-1 basis-56">
          <Link href={`/admin/pedidos/${p.id}`} className="-my-2.5 inline-flex min-h-11 items-center text-base font-medium hover:text-brand-orange">
            {p.cliente}
          </Link>
          <p className="text-base text-muted-foreground">{p.direccionEntrega ?? "Sin dirección"}</p>
        </div>
        {/* El día comprometido manda: el estado es el mismo en casi todas.
            El chip va siempre en la línea del número: arriba a la derecha
            solo el día, para que todas las tarjetas se lean igual. */}
        {p.entregarEl && (
          <span className="inline-flex items-center gap-1.5 text-base font-semibold">
            <CalendarDays className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
            {diaConSemana.format(new Date(`${p.entregarEl}T00:00:00Z`))}
          </span>
        )}
      </div>

      <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
        <span className="codigo">{p.numero}</span>
        {p.sucursal && <span>Sale de {p.sucursal}</span>}
        {viaje ? (
          <span className="inline-flex items-center gap-1 font-medium text-foreground">
            <Truck className="h-4 w-4" aria-hidden="true" />
            {viaje}
          </span>
        ) : (
          <span>Sin viaje</span>
        )}
        <EtiquetaEstado estado={p.estado} contexto="pedido" />
        {/* Sin día comprometido: el depósito no puede ponérselo y no se
            distinguía de uno con día (M4-080). */}
        {/* En un viaje ya tiene día, el del viaje: «Sin día» al lado de
            «jue 17/12 · parada 1» se contradecía. */}
        {!p.entregarEl && !viaje && (
          <span className="estado-espera rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]">
            Sin día
          </span>
        )}
        {/* La zona «a cotizar» sin flete: se despachaba sin cotizarlo. */}
        {p.fleteACotizar && (
          <span className="estado-problema rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-medium text-[var(--estado-tinta)]">
            Flete sin cotizar
          </span>
        )}
      </p>

      {/* Lo que va en el camión, remito por remito (en camino decía lo que
          quedó en el galpón), y si no salió, lo que hay que cargar: para
          saberlo había que entrar al pedido (mes simulado 2). */}
      {enElCamion.map((r) => (
        <div key={r.numero} className="rounded-md bg-hundida px-3 py-2">
          <p className="mb-0.5 text-sm text-muted-foreground">
            <span className="codigo">{r.numero}</span>
          </p>
          <Renglones renglones={r.lineas.map((l) => ({ ...l }))} />
        </div>
      ))}
      {aLlevar.length > 0 && (
        <div className={enElCamion.length > 0 ? "px-3 text-muted-foreground" : "rounded-md bg-hundida px-3 py-2"}>
          {enElCamion.length > 0 && <p className="text-sm">Falta llevar</p>}
          <Renglones renglones={aLlevar} apagado={enElCamion.length > 0} />
        </div>
      )}

      {/* Apilado en el teléfono y en un renglón desde sm, en todas las
          tarjetas: con flex-wrap, unas se partían y otras no según el ancho
          de los botones. */}
      <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
        {/* Un solo importe, marcado: lo que hay que traer de vuelta si falta
            cobrar (en rojo, con el medio), pagado, o a la cuenta. Antes se
            leía igual un pedido pago que uno impago. */}
        {p.pagoEnRevision ? (
          <EtiquetaEstado estado="en_revision" contexto="pago" />
        ) : p.sinCobrar != null ? (
          <span className="estado-problema inline-flex items-center gap-1.5 text-base font-semibold text-[var(--estado-tinta)]">
            {efectivo ? <Banknote className="h-5 w-5" aria-hidden="true" /> : <Landmark className="h-5 w-5" aria-hidden="true" />}
            A cobrar <span className="tabular">{moneda.format(p.sinCobrar)}</span>
            {p.medioPago && <span className="font-normal">· {MEDIO[p.medioPago] ?? p.medioPago}</span>}
          </span>
        ) : (
          <span className="inline-flex items-center gap-1.5 text-base font-medium text-muted-foreground">
            <span className="tabular">{moneda.format(p.total)}</span>
            {p.estadoPago === "pagado" ? (
              <span className="estado-ok inline-flex items-center gap-1 font-semibold text-[var(--estado-tinta)]">
                <Check className="h-4 w-4" aria-hidden="true" />
                Pagado
              </span>
            ) : aCuenta ? (
              <span>· Cuenta corriente</span>
            ) : null}
          </span>
        )}
        {/* Con `cobro`, el botón «Cobrar» de verdad y el diálogo de la
            entrega con «Cobrar y entregar»: el chofer vuelve con la plata y
            se anota acá. Sin eso «Me deben» crecía solo. */}
        <AccionesPedido
          id={p.id}
          estado={p.estado}
          estadoPago={p.estadoPago}
          tipoEntrega={p.tipoEntrega}
          pedido={{ numero: p.numero, nombre: p.cliente }}
          cobro={cobra && p.sinCobrar != null ? cobroDelPedido(p) : null}
          sinCobrar={p.sinCobrar != null ? { numero: p.numero, monto: p.sinCobrar } : null}
          cortesSinTerminar={p.cortesSinTerminar}
          porLlevar={p.porEntregar.length > 0}
          fleteSinCotizar={p.fleteACotizar}
          firmar={
            enElCamion[0]?.firmaToken
              ? `/firmar/${enElCamion[0].firmaToken}?volver=${encodeURIComponent("/admin/reparto")}`
              : null
          }
        />
      </div>
    </li>
  );
}

function Renglones({
  renglones,
  apagado = false,
}: {
  renglones: { descripcion: string; unidad: string; pendiente: number }[];
  apagado?: boolean;
}) {
  return (
    <ul className="space-y-0.5 text-base">
      {renglones.map((r, i) => (
        // Sin «…»: el espesor va al final y es lo que distingue una placa
        // de otra (a 375 px «MDF — 1830 x 2600mm…» perdía el «18mm»).
        <li key={i} className="flex items-baseline justify-between gap-3">
          <span className="min-w-0 break-words leading-snug">{r.descripcion}</span>
          <span className={`tabular shrink-0 ${apagado ? "" : "font-semibold"}`}>{cantidadConUnidad(r.pendiente, r.unidad, r.descripcion)}</span>
        </li>
      ))}
    </ul>
  );
}
