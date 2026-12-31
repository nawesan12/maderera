import { cantidadConUnidad, enlaceDeWhatsapp, formatearCuit, telefonoLegible, telefonoParaMarcar, whatsappDestino } from "@/lib/formato";
import { diaCortoDeEntrega, estaAtrasado, mensajeDeDemora } from "@/lib/entregas/atraso";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { escalasDePago } from "@/lib/dal/descuentos-pago";
import { cuentasDelPedido, nombreDelDescuento } from "@/lib/cuenta/cuentas-del-pedido";
import { valorDeRegla } from "@/lib/reglas";
import { rotuloDelCircuito } from "@/lib/circuito";
import Link from "next/link";
import { UnirAFicha } from "@/components/admin/unir-a-ficha";
import { notFound } from "next/navigation";
import { esUuid } from "@/lib/uuid";
import { Lock, Mail, MapPin, Printer, MessageCircle, Phone, Scissors, Store, Truck, Undo2 } from "lucide-react";
import type { ReactNode } from "react";
import { EncabezadoFicha } from "@/components/admin/encabezado-ficha";
import { EtiquetaEstado, pastilla } from "@/components/admin/etiqueta-estado";
import {
  ETAPAS_PEDIDO,
  ETAPAS_RETIRO,
  Pasos,
} from "@/components/admin/pasos";
import { fechaHora, formatearMonto, formatearPorcentaje, moneda, plural } from "@/components/admin/formato";
import { datosDeDevolucion, obtenerPedido } from "@/lib/dal/admin/ventas";
import { AccionesPedido, CancelarPedido } from "../acciones";
import { DiaDeEntrega } from "./dia-de-entrega";
import { configuracionFiscalActual, devolucionDesdeElPedido, pedidoParaFacturar } from "@/lib/dal/admin/facturacion";
import { letraQueCorresponde, type CondicionIva } from "@/lib/fiscal/comprobantes";
import { BotonFacturar } from "./facturar";
import { api } from "@/lib/api/servidor";
import { CorregirPedido, DevolverPedido } from "./corregir-devolver";
import { FaltoAlgo } from "./falto-algo";
import { FaltaAlgo, TraerDeOtraSucursal } from "./falta-algo";
import { loQueSeLlevo, porPreparar, seLlevoAlgo } from "@/lib/pedidos/faltantes";
import { AnularVenta } from "./anular-venta";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { DevolverFacturado } from "./devolver-facturado";
import { CorregirFactura } from "./corregir-factura";
import { zonasParaPedido } from "../../presupuestos/zonas";
import { Entregas } from "./entregas";
import { saldoDeAcopio } from "@/lib/entregas";
import { seOfreceLaFirma } from "@/lib/entregas/firma";
import { otrosAcopios, remitosDelPedido } from "@/lib/dal/admin/entregas";
import { cortesDelPedido } from "@/lib/dal/admin/cortes";
import { cuandoSale, queTieneAdelante } from "@/lib/cortes/cola";
import { requireStaff } from "@/lib/dal/session";
import { SolicitudesDelCliente } from "./solicitudes";
import { cobroDelPedido } from "../cobro";
import { MANEJAN_PLATA, puedeEntrar } from "@/lib/roles";
import { AnularRecibo } from "@/components/cobros/anular-recibo";
import { RECIBOS_DEL_PEDIDO, seAnulanEnElPedido } from "@/lib/pedidos/recibos";
import { AvisarPorWhatsapp } from "@/components/admin/avisar-por-whatsapp";
import { avisoManual, avisosManuales } from "@/lib/whatsapp/aviso-manual-datos";
import type { EventoManual } from "@/lib/whatsapp/aviso-manual";
import type { Metadata } from "next";

import { boton } from "@/components/ui/boton";

/** La condición frente al IVA de la factura pedida, como la dice el equipo. */
const CONDICION_IVA: Record<string, string> = {
  responsable_inscripto: "Responsable inscripto",
  monotributista: "Monotributista",
  exento: "Exento",
  consumidor_final: "Consumidor final",
};
// El nombre de la pestaña del navegador (objeciones de la dueña, 21/12).
export const metadata: Metadata = { title: "Pedido" };

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

const MEDIOS: Record<string, string> = {
  mercado_pago: "Mercado Pago",
  transferencia: "Transferencia",
  efectivo: "Efectivo",
  debito: "Débito",
  credito: "Crédito",
  cuenta_corriente: "Cuenta corriente",
  cheque: "Cheque",
};

/** El teléfono como lo marca WhatsApp: solo dígitos, con el 54 adelante. */
export default async function FichaPedidoPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ remito?: string; falto?: string }>;
}) {
  const { id } = await params;
  // «Preparar remito» desde el tablero llega con el formulario abierto, y
  // «Le faltó algo» desde las ventas de hoy del mostrador (M3S3-021).
  const { remito: abrirRemito, falto } = await searchParams;
  if (!esUuid(id)) notFound();
  const [usuario, pedido] = await Promise.all([
    requireStaff(),
    obtenerPedido(id),
  ]);

  if (!pedido) notFound();

  /*
   * El margen es de administración, como los reportes: es el número que no se
   * muestra en el mostrador. La pantalla la ven también vendedores y depósito.
   * Lo calcula Go (internal/pedidos, MargenDelPedido) y solo se lo manda al
   * admin.
   */
  const esAdmin = usuario.staffRole === "admin";

  const margen = esAdmin ? pedido.margen : null;

  // Si el pedido ya se facturó, el botón se reemplaza por el enlace al
  // comprobante: dos facturas del mismo pedido obligan a anular una.
  // Facturar es del admin: a los demás el botón los mandaba a una pantalla
  // que los rebotaba al inicio.
  const factura = puedeEntrar("/admin/facturacion", usuario.staffRole);
  const datosFactura = factura ? await pedidoParaFacturar(id) : null;
  const facturado = datosFactura?.yaFacturado ?? null;
  // Lo que saldría, para confirmarlo antes de emitir: la letra (con la regla
  // del monotributista), a quién y cuánto.
  const porEmitir =
    datosFactura && !facturado
      ? await (async () => {
          const [emisor, ajustesFiscales, puntos] = await Promise.all([
            configuracionFiscalActual(),
            ajustesDelPanel(),
            (await api()).GET("/api/v1/admin/facturacion/puntos-de-venta").then((r) => r.data ?? []),
          ]);
          const p = datosFactura.pedido;
          return {
            letra: letraQueCorresponde(
              (emisor?.condicionIva ?? "responsable_inscripto") as CondicionIva,
              (p.clienteCondicionIva ?? "consumidor_final") as CondicionIva,
              valorDeRegla(ajustesFiscales, "factura_al_monotributista"),
            ),
            receptor: p.clienteRazonSocial || p.clienteNombre || p.contactoNombre,
            cuit: p.clienteCuit,
            condicion: p.clienteCondicionIva,
            total: Number(p.total),
            // Lo que falta para poder facturar, dicho antes de abrir el
            // diálogo: avisaba recién al tocar «Emitir» (manual, 28/11/2026).
            falta: !emisor?.cuit
              ? "Falta el CUIT de la empresa"
              : !puntos.some((x) => x.activo)
                ? "Falta el punto de venta"
                : null,
          };
        })()
      : null;
  const verCliente = puedeEntrar("/admin/clientes", usuario.staffRole);
  // Casos, 43: de un mes que el contador cerró no se anula, ni se cancela
  // ni se corrige; queda la devolución, que sale con nota de crédito de hoy.
  const mesCerrado = pedido.estado !== "cancelado" ? (pedido.mesCerrado ?? null) : null;
  const cancelable =
    !mesCerrado &&
    puedeEntrar("/admin/presupuestos", usuario.staffRole) &&
    pedido.origen !== "mostrador" &&
    !["cancelado", "entregado"].includes(pedido.estado);

  // El aviso que corresponde al estado: lo que el cliente tiene que saber ahora.
  // Solo para quien atiende el WhatsApp de la maderera (no depósito).
  // Un envío listo no se avisa: no se va a retirar, el aviso es el de «en
  // camino» (mes simulado 2: decía «listo para retirar»).
  // Una venta de mostrador que se llevó en el momento tampoco: el cliente
  // estuvo ahí, y la ficha decía «Avisarle: pedido entregado» o «no tiene
  // teléfono» a un consumidor final (objeciones de la dueña, 21/12).
  const seLoLlevoEnElMomento = pedido.origen === "mostrador" && pedido.estado === "entregado";
  const eventoAviso =
    puedeEntrar("/admin/whatsapp", usuario.staffRole) &&
    !(pedido.estado === "listo" && pedido.tipoEntrega === "envio") &&
    !seLoLlevoEnElMomento
      ? (EVENTO_DEL_ESTADO[pedido.estado] ?? null)
      : null;

  const cancelado = pedido.estado === "cancelado";
  const [pendientes, remitos, cortes, aviso, otros] = await Promise.all([
    saldoDeAcopio(id),
    remitosDelPedido(id),
    cortesDelPedido(id),
    eventoAviso ? avisoManual(eventoAviso, { tipo: "order", id }) : null,
    // La misma visita se lleva de los otros acopios del cliente.
    pedido.customerId && pedido.tipoEntrega === "retiro" && !cancelado && pedido.estado !== "entregado"
      ? otrosAcopios(id)
      : [],
  ]);
  const porEntregar = pendientes.filter((p) => p.pendiente > 0.01);
  // Un acopio en curso: ya salió algo y queda algo. Va arriba de todo, y el
  // botón principal es «Preparar remito» (mes simulado: era «Marcar
  // entregado», que se lleva todo lo que queda).
  const acopioEnCurso = pedido.acopio && porEntregar.length > 0;
  // Un retiro listo con mercadería: lo que sigue es el remito, que deja la
  // firma. Va arriba con «Preparar remito» como botón principal, y el
  // encabezado no repite otro (mes simulado 2: arriba estaba «Marcar
  // entregado» y había dos «Preparar remito» en la pantalla).
  const remitoArriba =
    acopioEnCurso || (pedido.tipoEntrega === "retiro" && pedido.estado === "listo" && porEntregar.length > 0);
  // Preparando con un remito parcial ya firmado: el remito va arriba, pero
  // «Marcar listo» no se pierde. Sin esto el pedido quedaba «Preparando» con
  // el corte terminado y ningún rol lo podía marcar listo (mes 23, PED-1153).
  const listoEnAcopio = acopioEnCurso && pedido.estado === "preparando";
  // El remito del camión sin firmar: en un envío en camino con algo por
  // llevar, firmarlo es lo que sigue (no «Marcar entregado»).
  // La zona «a cotizar» sin flete ni «Sin cargo» (lo mismo que el reparto).
  const fleteSinCotizar =
    pedido.tipoEntrega === "envio" &&
    Number(pedido.costoEnvio) === 0 &&
    !pedido.fleteSinCargo &&
    pedido.estado !== "cancelado" &&
    (await zonaACotizar(pedido.zonaEnvio));
  const remitoEnLaCalle = remitos.find((r) => r.tipo === "envio" && seOfreceLaFirma(r));
  const firmaEnLaCalle = remitoEnLaCalle
    ? `/firmar/${remitoEnLaCalle.firmaToken}?volver=${encodeURIComponent(`/admin/pedidos/${pedido.id}`)}`
    : null;
  const cortesSinTerminar = cortes.filter((c) => c.estado === "en-cola" || c.estado === "en-proceso").map((c) => c.numero);
  // Un retiro listo que no vinieron a buscar no está demorado por la
  // maderera: para eso está el aviso de «listo para retirar».
  const demora =
    pedido.entregarEl && estaAtrasado(pedido) && !(pedido.estado === "listo" && pedido.tipoEntrega === "retiro")
      ? {
          dia: pedido.entregarEl,
          whatsapp:
            pedido.telefono && puedeEntrar("/admin/whatsapp", usuario.staffRole)
              ? enlaceDeWhatsapp(pedido.telefono, mensajeDeDemora(pedido.cliente, pedido.numero, pedido.tipoEntrega === "retiro"))
              : null,
        }
      : null;
  const interno = pedido.comprobante === "interno" && !facturado;
  // El mismo nombre que eligió la dueña en /admin/reglas (decía «Interno»
  // con la regla en «B», mes simulado 2).
  const circuito = rotuloDelCircuito(valorDeRegla(await ajustesDelPanel(), "etiqueta_del_circuito"));
  // Devolver y corregir: de quien mueve plata, y sin factura (con factura,
  // por la factura y su nota). Corregir, además, sin nada cobrado y fuera
  // del mostrador (la venta del mostrador se anula desde ahí).
  const manejaPlata = Boolean(usuario.staffRole && MANEJAN_PLATA.includes(usuario.staffRole));
  // La factura que pidió en la tienda se corrige (o se pide) antes de
  // facturar; después, con nota de crédito.
  const corregirFactura =
    manejaPlata && !cancelado && !pedido.facturado && (Boolean(pedido.facturaPedida) || pedido.origen === "tienda");
  const anulaRecibos = seAnulanEnElPedido({ customerId: pedido.customerId, manejaPlata });
  const anulable =
    !mesCerrado && manejaPlata && !cancelado && pedido.origen === "mostrador" && puedeEntrar("/mostrador", usuario.staffRole);
  // Devuelto entero, no queda nada para devolver ni anular: seguía
  // ofreciendo las dos cosas con el pedido en $ 0 (mes 23).
  const quedaAlgo = pedido.items.some((i) => Number(i.cantidad) - (i.devuelto ?? 0) > 0.0001);
  const tocable = manejaPlata && !cancelado && !pedido.facturado && quedaAlgo;
  // Devolver es de lo que salió (o de lo cobrado, que vuelve): en un pedido
  // sin preparar ni cobrar aparecía al lado de «Corregir», que es lo que
  // corresponde (mes 23, PED-1123 y PED-1134).
  const salioAlgo =
    pedido.origen === "mostrador" ||
    ["en-camino", "entregado"].includes(pedido.estado) ||
    remitos.some((r) => r.estado !== "anulada");
  const devolvible = tocable && (salioAlgo || pedido.cobrado > 0.005);
  // Facturado: la devolución sale del pedido con su nota de crédito mientras
  // no saque plata (H279); lo cobrado vuelve desde la factura.
  const devolucionFacturada =
    manejaPlata && !cancelado && pedido.facturado ? await devolucionDesdeElPedido(pedido.id) : null;
  const paraDevolver = devolvible ? await datosDeDevolucion(pedido.id) : null;
  const devuelveDesdeElPedido =
    devolucionFacturada &&
    devolucionFacturada.tope + devolucionFacturada.caja + devolucionFacturada.afuera > 0.005 &&
    devolucionFacturada.renglones.some((r) => r.queda > 0);
  // Entregado no se corrige: lo que falta va en otro pedido y lo que vuelve,
  // con una devolución (mes simulado 2).
  const corregible = !mesCerrado && tocable && pedido.origen !== "mostrador" && pedido.cobrado < 0.005 && pedido.estado !== "entregado";
  const [zonasDelPedido, descuentoPorMedio] = corregible
    ? await Promise.all([zonasParaPedido(), descuentoDelMedio(pedido)])
    : [[], null];

  // Lo que el depósito anotó que falta preparando (backend/internal/faltantes):
  // el pedido espera mercadería. «Falta algo» va en cada renglón mientras se
  // prepara; «Le faltó algo» (arriba) es después de que salió.
  const faltantes = cancelado ? [] : (pedido.faltantes ?? []);
  const faltaDe = new Map<string, number>();
  for (const f of faltantes) if (f.orderItemId) faltaDe.set(f.orderItemId, (faltaDe.get(f.orderItemId) ?? 0) + f.cantidad);
  const anotaFaltantes =
    puedeEntrar("/admin/pedidos", usuario.staffRole) && ["pendiente", "preparando", "listo"].includes(pedido.estado);
  const saldoDe = new Map(pendientes.map((p) => [p.orderItemId, p]));
  const trasladaStock = puedeEntrar("/admin/stock", usuario.staffRole);
  // «Le faltó algo»: la reposición sin cargo es un ajuste del Stock, de quien
  // entra ahí (M3S3-021).
  // Y solo si algo ya se llevó: en un pedido sin preparar decía «se llevó 8»
  // y el depósito, buscando cómo anotar un faltante, lo reponía sin cargo
  // (la jornada del depósito, 27/12).
  // Un remito anulado no cuenta: la mercadería volvió al galpón (con el
  // único remito anulado aparecía «se llevó 8»).
  const algoSeLlevo = seLlevoAlgo(pedido.estado, remitos);
  const reponible = !cancelado && algoSeLlevo && puedeEntrar("/admin/stock", usuario.staffRole);
  const sucursalSlug = reponible
    ? ((await listarSucursalesPublicas()).find((s) => s.id === pedido.branchId)?.slug ?? null)
    : null;

  const renglones = pedido.items.map((i) => ({
    id: i.id,
    deCatalogo: i.variantId != null,
    descripcion: i.descripcion,
    unidad: i.unidad,
    cantidad: Number(i.cantidad),
    precioUnitario: Number(i.precioUnitario),
    subtotal: Number(i.subtotal),
  }));

  // El remito también se manda gratis, desde la app del teléfono.
  const avisosRemito = puedeEntrar("/admin/whatsapp", usuario.staffRole)
    ? await avisosManuales(
        "documento",
        "delivery",
        remitos.filter((r) => r.estado !== "anulada").map((r) => r.id),
      )
    : {};

  const etapas =
    pedido.tipoEntrega === "retiro" ? ETAPAS_RETIRO : ETAPAS_PEDIDO;

  const devueltoTotal = pedido.devoluciones.reduce((t, d) => t + d.importe, 0);
  const devueltoEnPlata = pedido.devoluciones.filter((d) => d.destino === "caja" || d.destino === "afuera").reduce((t, d) => t + d.importe, 0);
  // La cuenta como la dice Mi cuenta (cuentasDelPedido): con el descuento
  // por medio de pago ya en el precio de cada renglón —el mostrador y, desde
  // el 17/12/2026, la tienda—, «Sin descuento», el descuento con su nombre y
  // el total. La ficha mostraba los renglones con el precio pagado y solo el
  // Total, y el descuento no aparecía en ningún lado.
  const cuentas = cuentasDelPedido({
    sumaRenglones: pedido.items.reduce((t, i) => t + Number(i.subtotal), 0),
    descuento: Number(pedido.descuento),
    costoEnvio: Number(pedido.costoEnvio),
    total: Number(pedido.total),
  });

  const entregas = (
    <Entregas
      whatsapp={puedeEntrar("/admin/whatsapp", usuario.staffRole)}
      // Con el aviso de arriba, el del remito no se repite debajo.
      avisos={aviso ? {} : avisosRemito}
      orderId={pedido.id}
      tipoEntrega={pedido.tipoEntrega}
      estado={pedido.estado}
      pendientes={pendientes}
      remitos={remitos}
      otros={otros}
      // En un retiro, una persona y nunca la empresa (Go, receptorSugerido):
      // el DNI se le pide a alguien. En un envío recibe quien esté.
      receptor={pedido.tipoEntrega === "envio" ? pedido.cliente : pedido.receptorSugerido}
      abrir={abrirRemito === "1" && !cancelado}
      sinCobrar={pedido.sinCobrar ? { numero: pedido.numero, monto: pedido.sinCobrar } : null}
      cobro={manejaPlata ? cobroDelPedido(pedido) : null}
      faltan={Object.fromEntries(faltaDe)}
    />
  );

  // Un renglón que no cambió el estado (una anulación, una reposición sin
  // cargo) no lleva el chip: decía «Entregado» al lado de «Remito anulado»
  // (mes simulado). Su nota es el título.
  const cronologico = [...pedido.historial].sort((a, b) => a.createdAt.getTime() - b.createdAt.getTime());
  const sinCambio = new Set(
    cronologico.filter((h, i) => i > 0 && h.nota && h.estado === cronologico[i - 1].estado).map((h) => h.id),
  );
  const historial: { clave: string; cuando: Date; titulo: ReactNode; nota?: ReactNode; quien?: string | null }[] = [
    // Las devoluciones van con su nota de crédito, de la lista de abajo; el
    // renglón del historial que las anotaba no se repite.
    ...pedido.historial.filter((h) => !(h.nota?.startsWith("Devolución") && pedido.devoluciones.length > 0)).map((h) => ({
      clave: h.id,
      cuando: h.createdAt,
      titulo: sinCambio.has(h.id) ? (
        <p className="text-base font-medium">{h.nota}</p>
      ) : (
        <EtiquetaEstado estado={h.estado} contexto="pedido" retiro={pedido.tipoEntrega === "retiro"} />
      ),
      nota: sinCambio.has(h.id) ? null : h.nota,
      quien: h.quien,
    })),
    ...pedido.recibos.map((r) => ({
      clave: r.id,
      cuando: new Date(r.createdAt),
      titulo: (
        <p className="text-base font-medium">
          Cobro <span className="tabular">{formatearMonto(r.total)}</span>
          {r.estado === "anulado" && <span className="font-normal text-muted-foreground"> · anulado</span>}
        </p>
      ),
      nota: [r.numero, ...r.medios.split(",").filter(Boolean).map((m) => MEDIOS_DE_COBRO[m] ?? m)].join(" · "),
      quien: r.quien,
    })),
    ...pedido.devoluciones.map((d) => ({
      clave: d.id,
      cuando: new Date(d.createdAt),
      titulo: (
        <p className="text-base font-medium">
          Devolución <span className="tabular">{formatearMonto(d.importe)}</span>
        </p>
      ),
      nota: (
        <>
          {d.notaId && d.nota && (
            <>
              <a href={`/api/comprobantes/${d.notaId}/pdf`} target="_blank" rel="noreferrer" className="codigo max-w-full break-words hover:text-acento-texto">
                {d.nota}
              </a>{" "}
              ·{" "}
            </>
          )}
          {DESTINO_DEVOLUCION[d.destino]} · {d.motivo}
        </>
      ),
      quien: d.quien,
    })),
    ...remitos
      // El remito que completa el pedido ya está en el historial como
      // «Entregado»; los demás (los retiros de un acopio) faltaban.
      .filter((r) => !pedido.historial.some((h) => h.nota?.includes(r.numero)))
      .map((r) => ({
        clave: r.id,
        cuando: r.createdAt,
        titulo: <p className="text-base font-medium">{r.tipo === "envio" ? "Salió" : "Retiro"}</p>,
        nota: `${r.numero}${r.receptorNombre ? ` · ${r.receptorNombre}` : ""}${r.estado === "anulada" ? " · anulado" : ""}`,
        quien: r.quien ?? null,
      })),
  ].sort((a, b) => b.cuando.getTime() - a.cuando.getTime());

  return (
    <div className="space-y-6">
      <EncabezadoFicha
        volverA="/admin/pedidos"
        volverTexto="Volver a pedidos"
        titulo={pedido.cliente}
        estado={
          <>
            <EtiquetaEstado estado={pedido.estado} contexto="pedido" retiro={pedido.tipoEntrega === "retiro"} />
            {/* La misma regla que «Me deben» y que el encabezado de Pedidos:
                lo que va a cuenta corriente ya está en la cuenta y no se
                cobra en la puerta (mes simulado: el encabezado no lo sumaba
                y la ficha decía «Sin cobrar»). */}
            {!cancelado && <ChipDeCobro pedido={pedido} />}
            {/* Salió con el comprobante interno a propósito: no es una venta
                que se olvidó de facturar. */}
            {interno && (
              <span className={pastilla("cerrado")}>{circuito}</span>
            )}
            {/* Pidió factura a un CUIT en la tienda: se ve antes de facturar. */}
            {pedido.facturaPedida?.cuit && !facturado && (
              <a href="#factura-pedida" className={pastilla("info")}>
                Facturar {pedido.facturaPedida.letra}
              </a>
            )}
            {/* Lo pidió un revendedor con su lista mayorista (casos, 66). */}
            {pedido.mayorista && (
              <span className="rounded-full bg-naranja-claro px-2.5 py-1 text-sm font-semibold text-acento-sobre-claro">Mayorista</span>
            )}
          </>
        }
        detalle={
          <>
            <span className="tabular">{pedido.numero}</span>
            {/* La empresa, si no es ya el título: «Muebles Don Ernesto» iba dos veces. */}
            {pedido.empresa && pedido.empresa !== pedido.cliente && ` · ${pedido.empresa}`}
            {` · ${fechaHora.format(pedido.createdAt)}`}
            {/* Lo pidió desde el sitio alguien que el titular sumó a su cuenta
                (casos del portal y el reparto, 6). */}
            {pedido.hechoPor && ` · pedido por ${pedido.hechoPor}`}
            {pedido.quoteId && pedido.numeroPresupuesto && puedeEntrar("/admin/presupuestos", usuario.staffRole) && (
              <>
                {" · del presupuesto "}
                <Link href={`/admin/presupuestos/${pedido.quoteId}`} className="tabular whitespace-nowrap text-acento-texto hover:underline">
                  {pedido.numeroPresupuesto}
                </Link>
              </>
            )}
          </>
        }
        acciones={
          <>
            {cancelable && (
              <CancelarPedido
                id={pedido.id}
                numero={pedido.numero}
                cobrado={pedido.estadoPago === "pagado"}
                recibos={pedido.recibos.filter((r) => r.estado !== "anulado").map((r) => r.numero)}
                remitos={remitos.filter((r) => r.estado !== "anulada").map((r) => r.numero)}
                devolvible={devolvible}
                customerId={pedido.customerId}
                manejaPlata={manejaPlata}
                cortesEnCola={cortes.filter((c) => c.estado === "en-cola").map((c) => c.numero)}
                cobradoAparte={cortes
                  .filter((c) => c.cobraEn && c.estado !== "cancelado")
                  .map((c) => ({ numero: c.numero, cobraEn: c.cobraEn as string }))
                  .at(0)}
                corteAvanzado={
                  // El que más frena primero: retirado, en la máquina, terminado.
                  ["retirado", "en-proceso", "terminado"].map((e) => cortes.find((c) => c.estado === e)).find(Boolean)
                }
              />
            )}
            {/* La venta del mostrador se anula también desde acá, aunque su
                caja ya se haya cerrado (casos de la dueña, 13). */}
            {anulable && <AnularVenta id={pedido.id} numero={pedido.numero} />}
            {corregible && (
              <CorregirPedido
                id={pedido.id}
                numero={pedido.numero}
                renglones={renglones}
                costoEnvio={Number(pedido.costoEnvio)}
                conEnvio={pedido.tipoEntrega === "envio"}
                descuento={Number(pedido.descuento)}
                entrega={
                  remitos.some((r) => r.estado !== "anulada") || pedido.estado === "en-camino"
                    ? null
                    : {
                        tipo: pedido.tipoEntrega === "envio" ? "envio" : "retiro",
                        direccion: pedido.direccionEntrega ?? "",
                        zona: pedido.zonaEnvio ?? "",
                      }
                }
                zonas={zonasDelPedido}
                porMedio={descuentoPorMedio}
                branchId={pedido.branchId}
                customerId={pedido.customerId}
              />
            )}
            {devolvible && <DevolverPedido id={pedido.id} numero={pedido.numero} renglones={renglones} datos={paraDevolver} />}
            {reponible && sucursalSlug && (
              <FaltoAlgo
                numero={pedido.numero}
                sucursal={sucursalSlug}
                abiertoAlEntrar={falto === "1"}
                // Lo que se llevó: lo pedido menos lo que queda por entregar
                // y lo devuelto («se llevó 6» con 2 devueltos, mes 23; con un
                // remito de 3 sobre 8 ofrecía reponer 5 que no salieron).
                renglones={loQueSeLlevo(
                  pedido.items.map((i) => ({ ...i, cantidad: Number(i.cantidad) })),
                  pendientes,
                  seLoLlevoEnElMomento && !remitos.some((r) => r.estado !== "anulada"),
                )}
              />
            )}
            <a
              href={`/ticket/${pedido.id}`}
              target="_blank"
              rel="noreferrer"
              className={boton({ tono: "secundario" })}
            >
              <Printer className="h-5 w-5" aria-hidden="true" />
              Imprimir
            </a>
            {/* Un pedido cancelado no se factura; si tiene comprobante, el
                enlace sigue. */}
            {factura && (facturado || pedido.estado !== "cancelado") && (
              <BotonFacturar
                discreto={interno}
                orderId={pedido.id}
                porEmitir={porEmitir}
                comprobante={
                  facturado
                    ? {
                        id: facturado.id,
                        numero: facturado.numero,
                        tipo: facturado.tipo,
                      }
                    : null
                }
              />
            )}
            {/* La devolución de una venta ya entregada se hace sobre su
                factura, con o sin CAE (H332): desde el pedido no había por
                dónde. */}
            {devuelveDesdeElPedido && devolucionFacturada && (
              <DevolverFacturado
                id={pedido.id}
                numero={pedido.numero}
                factura={devolucionFacturada.factura}
                tope={devolucionFacturada.tope}
                caja={devolucionFacturada.caja}
                afuera={devolucionFacturada.afuera}
                cajaAbierta={devolucionFacturada.cajaAbierta}
                conCliente={devolucionFacturada.conCliente}
                renglones={devolucionFacturada.renglones}
              />
            )}
            {!devuelveDesdeElPedido && factura && facturado && facturado.tipo.startsWith("factura") && pedido.estado !== "cancelado" && (
              <Link
                href={`/admin/facturacion/${facturado.id}#devolucion`}
                className={boton({ tono: "secundario" })}
              >
                <Undo2 className="h-5 w-5" aria-hidden="true" />
                Devolución
              </Link>
            )}
            <AccionesPedido
              id={pedido.id}
              estado={pedido.estado}
              estadoPago={pedido.estadoPago}
              tipoEntrega={pedido.tipoEntrega}
              pedido={{ numero: pedido.numero, nombre: pedido.receptorSugerido }}
              cobro={manejaPlata ? cobroDelPedido(pedido) : null}
              sinCobrar={pedido.sinCobrar ? { numero: pedido.numero, monto: pedido.sinCobrar } : null}
              cortesSinTerminar={cortesSinTerminar}
              corteSinOrden={pedido.corteSinOrden}
              esperaMercaderia={faltantes.length > 0}
              acopio={acopioEnCurso}
              sinAvance={remitoArriba && !listoEnAcopio}
              secundario={listoEnAcopio}
              porLlevar={porEntregar.length > 0}
              firmar={firmaEnLaCalle}
              remitoAFirmar={remitoEnLaCalle?.numero ?? null}
              fleteSinCotizar={fleteSinCotizar}
              enLaFicha
            />
          </>
        }
      />

      {mesCerrado && (
        <p
          role="status"
          className="estado-espera flex items-start gap-2 rounded-lg bg-[var(--estado-fondo)] px-4 py-3 text-base font-medium text-[var(--estado-tinta)]"
        >
          <Lock className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
          {mesCerrado}
        </p>
      )}

      {/* Cancelado con la factura viva (recorrido de la compra web,
          31/12/2026): cancelar no la anula, y quedaba emitida sin que nada lo
          dijera. Se anula desde la factura, con su nota de crédito. */}
      {cancelado && facturado && facturado.tipo.startsWith("factura") && (
        <section className="tarjeta-atencion flex flex-wrap items-center justify-between gap-3 p-5" aria-labelledby="titulo-factura-viva">
          <h2 id="titulo-factura-viva" className="estado-problema text-lg font-bold text-[var(--estado-tinta)]">
            Cancelado, con la factura sin anular
          </h2>
          <Link href={`/admin/facturacion/${facturado.id}#anular`} className={boton({ tono: "peligro" })}>
            <Undo2 className="h-5 w-5" aria-hidden="true" />
            Anular la factura
          </Link>
        </section>
      )}

      {/* Recorrido */}
      <section className="tarjeta p-5">
        <Pasos
          etapas={etapas}
          actual={pedido.estado}
          cancelado={pedido.estado === "cancelado"}
        />
      </section>

      {/* Lo que el cliente pidió desde el seguimiento (casos, 30). */}
      <SolicitudesDelCliente
        pedidoId={pedido.id}
        cancelado={pedido.estado === "cancelado"}
        pagado={pedido.estadoPago === "pagado"}
      />

      {/* Atrasado: era para un día que ya pasó (la tarde de la dueña). Lo
          decía «Se entrega el · atrasado» al pie de la columna, y el aviso
          de arriba le ofrecía «pedido recibido». Arriba, qué lo frena y lo
          que se hace: avisarle la demora, llamarlo o cambiar el día. */}
      {demora && (
        <section className="tarjeta-atencion space-y-3 p-5" aria-labelledby="titulo-atraso">
          <h2 id="titulo-atraso" className="estado-problema text-xl font-bold text-[var(--estado-tinta)]">
            Atrasado: era para el {diaCortoDeEntrega(demora.dia)}
          </h2>
          <p className="flex flex-wrap items-center gap-2 text-base text-texto-2">
            Sigue
            <EtiquetaEstado estado={pedido.estado} contexto="pedido" retiro={pedido.tipoEntrega === "retiro"} />
            {cortesSinTerminar.length > 0 && <span>· espera el corte {cortesSinTerminar.join(", ")}</span>}
          </p>
          <div className="flex flex-wrap gap-2">
            {demora.whatsapp && (
              <a
                href={demora.whatsapp}
                target="_blank"
                rel="noopener noreferrer"
                className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-semibold"
              >
                <MessageCircle className="h-5 w-5" aria-hidden="true" />
                Avisarle la demora
              </a>
            )}
            {pedido.telefono && (
              <a
                href={`tel:${telefonoParaMarcar(pedido.telefono)}`}
                className={boton({ tono: "secundario", tamano: "grande" })}
              >
                <Phone className="h-5 w-5" aria-hidden="true" />
                Llamar
              </a>
            )}
            <a
              href="#entrega"
              className={boton({ tono: "secundario", tamano: "grande" })}
            >
              Cambiar el día
            </a>
          </div>
        </section>
      )}

      {/* Avisarle al cliente, gratis, desde WhatsApp Business. Lo que pide una
          decisión —listo o en camino y todavía sin avisar— va con borde de acento.
          Atrasado y sin preparar, lo que se le avisa es la demora (arriba): el
          «pedido recibido» al lado confundía. */}
      {aviso && !(demora && ["pendiente", "preparando"].includes(pedido.estado)) && (
        <section
          className={
            (pedido.estado === "listo" || pedido.estado === "en-camino") && !aviso.yaAvisado
              ? "tarjeta-atencion p-5"
              : "tarjeta p-5"
          }
        >
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
            Avisarle: {aviso.titulo.toLowerCase()}
          </h2>
          <AvisarPorWhatsapp aviso={aviso} atajo />
        </section>
      )}

      {/* Espera mercadería: lo que el depósito anotó que falta. Arriba, qué
          falta y lo que se hace: avisarle al cliente (nada sale solo),
          traerlo de otra sucursal, o cambiarlo o sacarlo. Cuando llega, la
          reserva vuelve sola al pedido más viejo. */}
      {faltantes.length > 0 && (
        <section className="tarjeta-atencion space-y-4 p-5" aria-labelledby="titulo-espera" data-espera-mercaderia>
          <h2 id="titulo-espera" className="estado-problema text-xl font-bold text-[var(--estado-tinta)]">
            Espera mercadería
          </h2>
          <ul className="space-y-3">
            {faltantes.map((f) => (
              <li key={f.id} className="space-y-2">
                <p className="text-lg font-semibold">
                  Falta <span className="tabular">{cantidadConUnidad(f.cantidad, f.unidad, f.descripcion)}</span> · {f.descripcion}
                </p>
                <p className="text-base text-texto-2">
                  {[f.motivoTexto, f.sucursal, f.quien ? `anotó ${f.quien}` : null, f.nota].filter(Boolean).join(" · ")}
                </p>
                {trasladaStock && f.enOtras.length > 0 && (
                  <div className="flex flex-wrap gap-2">
                    {f.enOtras.map((o) => (
                      <TraerDeOtraSucursal
                        key={o.branchId}
                        pedidoId={pedido.id}
                        numero={pedido.numero}
                        variantId={f.variantId}
                        destinoId={f.branchId}
                        origenId={o.branchId}
                        sucursal={o.sucursal}
                        cantidad={Math.min(f.cantidad, o.disponible)}
                        enStock={Math.min(Math.round(f.cantidad * f.stockPorUnidad * 1000) / 1000, o.enStock)}
                        unidad={f.unidad}
                        descripcion={f.descripcion}
                      />
                    ))}
                  </div>
                )}
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            {pedido.mensajeFaltante && pedido.telefono && puedeEntrar("/admin/whatsapp", usuario.staffRole) && (
              <a
                href={enlaceDeWhatsapp(pedido.telefono, pedido.mensajeFaltante)}
                target="_blank"
                rel="noopener noreferrer"
                className="boton-accion inline-flex h-11 items-center gap-2 rounded-lg px-4 text-base font-semibold"
              >
                <MessageCircle className="h-5 w-5" aria-hidden="true" />
                Avisarle al cliente
              </a>
            )}
            {pedido.telefono && manejaPlata && (
              <a
                href={`tel:${telefonoParaMarcar(pedido.telefono)}`}
                className={boton({ tono: "secundario", tamano: "grande" })}
              >
                <Phone className="h-5 w-5" aria-hidden="true" />
                Llamar
              </a>
            )}
            {/* Cambiarlo o sacarlo, por los caminos de siempre: sin cobrar,
                la corrección (con lo que falta ya restado); cobrado, la
                devolución de lo que falta, que devuelve la plata. */}
            {corregible ? (
              <CorregirPedido
                etiqueta="Cambiar o sacar"
                inicial={Object.fromEntries(
                  [...faltaDe].map(([item, falta]) => {
                    const r = renglones.find((x) => x.id === item);
                    return [item, Math.max(0, Math.round(((r?.cantidad ?? 0) - falta) * 1000) / 1000)];
                  }),
                )}
                id={pedido.id}
                numero={pedido.numero}
                renglones={renglones}
                costoEnvio={Number(pedido.costoEnvio)}
                conEnvio={pedido.tipoEntrega === "envio"}
                descuento={Number(pedido.descuento)}
                entrega={
                  remitos.some((r) => r.estado !== "anulada") || pedido.estado === "en-camino"
                    ? null
                    : {
                        tipo: pedido.tipoEntrega === "envio" ? "envio" : "retiro",
                        direccion: pedido.direccionEntrega ?? "",
                        zona: pedido.zonaEnvio ?? "",
                      }
                }
                zonas={zonasDelPedido}
                porMedio={descuentoPorMedio}
                branchId={pedido.branchId}
                customerId={pedido.customerId}
              />
            ) : devolvible ? (
              <DevolverPedido
                etiqueta="Sacar lo que falta"
                inicial={Object.fromEntries(faltaDe)}
                id={pedido.id}
                numero={pedido.numero}
                renglones={renglones}
                datos={paraDevolver}
              />
            ) : (
              // Facturado (y cobrado): la devolución sobre su factura, con
              // lo que falta ya cargado en el renglón de la factura que le
              // corresponde. Antes había que ir a «Devolución» arriba y
              // tipearlo.
              devuelveDesdeElPedido &&
              devolucionFacturada && (
                <DevolverFacturado
                  etiqueta="Sacar lo que falta"
                  inicial={Object.fromEntries(
                    devolucionFacturada.renglones.flatMap((r) => {
                      const falta = r.orderItemId ? (faltaDe.get(r.orderItemId) ?? 0) : 0;
                      return falta > 0 && r.queda > 0 ? [[r.itemId, Math.min(falta, r.queda)]] : [];
                    }),
                  )}
                  id={pedido.id}
                  numero={pedido.numero}
                  factura={devolucionFacturada.factura}
                  tope={devolucionFacturada.tope}
                  caja={devolucionFacturada.caja}
                  afuera={devolucionFacturada.afuera}
                  cajaAbierta={devolucionFacturada.cajaAbierta}
                  conCliente={devolucionFacturada.conCliente}
                  renglones={devolucionFacturada.renglones}
                />
              )
            )}
          </div>
        </section>
      )}

      {/* Dos columnas que corren solas: con la grilla de filas, «Qué lleva» y
          la columna de la derecha compartían la primera fila y entre «Qué
          lleva» y lo que seguía quedaban unos 400 px vacíos (mes simulado). */}
      <div className="grid items-start gap-4 lg:grid-cols-[1fr_320px]">
        <div className="min-w-0 space-y-4">
        {remitoArriba && entregas}

        <section className="tarjeta overflow-hidden">
          <h2 className="px-5 pt-4 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Qué lleva</h2>
          {/* Sin pie de tabla: apilada en el teléfono, cada celda toma el
              nombre de su columna, y «Envío» y «Total» salían rotulados
              «Subtotal». El unitario va siempre: apilado tiene su renglón. */}
          <table className="mt-3 w-full border-t">
            <thead>
              <tr className="border-b text-left">
                <th className="px-5 py-3 text-sm font-medium text-muted-foreground">Producto</th>
                <th className="px-4 py-3 text-right text-sm font-medium text-muted-foreground">Cantidad</th>
                {/* El depósito y el aserradero no manejan plata: para
                    preparar, el renglón es qué y cuánto. Con el unitario y
                    el subtotal, cada renglón eran tres líneas en el teléfono
                    (la jornada del depósito, 27/12). El total y el cobro
                    siguen: el chofer cobra contra entrega. */}
                {manejaPlata && (
                  <>
                    <th className="px-4 py-3 text-right text-sm font-medium text-muted-foreground">Unitario</th>
                    <th className="px-5 py-3 text-right text-sm font-medium text-muted-foreground">Subtotal</th>
                  </>
                )}
              </tr>
            </thead>
            <tbody>
              {pedido.items.map((item) => (
                <tr key={item.id} className="border-b last:border-0">
                  <td className="px-5 py-3.5 text-base">
                    {/* Un solo hijo: apilada en el teléfono, la celda es una
                        fila flexible y el botón se iba de costado. */}
                    <div className="min-w-0">
                      {item.descripcion}
                      {(faltaDe.get(item.id) ?? 0) > 0 && (
                        <span className="estado-problema mt-1 flex w-fit rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-semibold text-[var(--estado-tinta)]">
                          Falta {cantidadConUnidad(faltaDe.get(item.id) ?? 0, item.unidad, item.descripcion)}
                        </span>
                      )}
                      {anotaFaltantes && item.variantId && saldoDe.get(item.id) && (
                        <span className="mt-2 block">
                          <FaltaAlgo
                            pedidoId={pedido.id}
                            orderItemId={item.id}
                            descripcion={item.descripcion}
                            unidad={item.unidad}
                            pendiente={porPreparar(saldoDe.get(item.id)?.pendiente ?? 0, faltaDe.get(item.id) ?? 0)}
                            enElGalpon={saldoDe.get(item.id)?.enElGalpon ?? null}
                          />
                        </span>
                      )}
                    </div>
                  </td>
                  <td
                    className={`tabular px-4 py-3.5 text-right ${
                      manejaPlata ? "text-base text-muted-foreground" : "text-lg font-semibold"
                    }`}
                  >
                    {cantidadConUnidad(Number(item.cantidad), item.unidad, item.descripcion)}
                    {(item.devuelto ?? 0) > 0 && (
                      <span className="estado-espera block text-sm font-medium text-[var(--estado-tinta)]">
                        {(item.devuelto ?? 0) === 1 ? "Volvió" : "Volvieron"}{" "}
                        {cantidadConUnidad(item.devuelto ?? 0, item.unidad, item.descripcion)}
                      </span>
                    )}
                  </td>
                  {manejaPlata && (
                    <>
                      <td className="tabular px-4 py-3.5 text-right text-base text-muted-foreground">
                        {formatearMonto(Number(item.precioUnitario))}
                      </td>
                      <td className="tabular px-5 py-3.5 text-right text-base">{formatearMonto(Number(item.subtotal))}</td>
                    </>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
          <dl className="space-y-1 border-t bg-hundida/50 px-5 py-4 text-base">
            {(Number(pedido.costoEnvio) > 0 || cuentas.restaElAhorro) && (
              <div className="flex justify-between gap-3">
                <dt>{cuentas.enLosPrecios ? "Sin descuento" : "Subtotal"}</dt>
                <dd className="tabular">{formatearMonto(cuentas.subtotal)}</dd>
              </div>
            )}
            {/* El descuento por medio de pago, con su nombre: aparte (el
                pedido de antes, el presupuesto) o ya en los precios. */}
            {cuentas.restaElAhorro && (
              <div className="flex justify-between gap-3 text-saldo-favor">
                <dt>{nombreDelDescuento(pedido.descuentoMotivo)}</dt>
                <dd className="tabular">−{formatearMonto(cuentas.ahorro)}</dd>
              </div>
            )}
            {Number(pedido.costoEnvio) > 0 && (
              <div className="flex justify-between gap-3">
                <dt>Envío{pedido.zonaEnvio ? ` · ${pedido.zonaEnvio}` : ""}</dt>
                <dd className="tabular">{formatearMonto(Number(pedido.costoEnvio))}</dd>
              </div>
            )}
            <div className="flex items-baseline justify-between gap-3 pt-1">
              <dt className="font-medium">Total</dt>
              <dd className="tabular text-xl font-semibold">{formatearMonto(Number(pedido.total))}</dd>
            </div>
          </dl>

          {/*
            * El margen de esta venta.
            *
            * Solo para administración: es el número que no se muestra en el
            * mostrador. Y solo aparece si alguna línea tiene costo congelado;
            * las anteriores al módulo de compras no lo tienen y se cuentan
            * aparte en vez de promediarse como si hubieran costado cero.
            */}
          {/* Cancelado no hubo venta: sin margen (mes simulado 2). */}
          {esAdmin && margen && !cancelado && (
            <div className="border-t bg-muted/40 px-5 py-4">
              <div className="flex flex-wrap items-baseline justify-between gap-3">
                <div>
                  <p className="text-base font-medium">Margen de este pedido</p>
                  <p className="text-sm text-muted-foreground">
                    {moneda.format(margen.neto)} netos menos{" "}
                    {moneda.format(margen.costo)} de costo
                    {margen.sinCosto > 0 &&
                      ` · ${plural(margen.sinCosto, "renglón", "renglones")} sin costo, fuera de la cuenta`}
                  </p>
                </div>
                <p
                  className={`tabular text-xl font-semibold ${
                    margen.ganancia < 0 ? "text-saldo-debe" : "text-saldo-favor"
                  }`}
                >
                  {moneda.format(margen.ganancia)}
                  {margen.neto > 0 && (
                    <span className="ml-2 text-base text-muted-foreground">
                      {formatearPorcentaje((margen.ganancia / margen.neto) * 100)}
                    </span>
                  )}
                </p>
              </div>
            </div>
          )}
        </section>

        {!remitoArriba && entregas}

        {/* El corte, en la ficha del pedido: «el pedido está listo menos el
            corte». Un pedido cancelado o entregado no manda nada a cortar. */}
        {(cortes.length > 0 || !["cancelado", "entregado"].includes(pedido.estado)) && (
          <section className="tarjeta p-5">
            <div className="mb-3 flex flex-wrap items-baseline justify-between gap-3">
              <h2 className="text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Corte</h2>
              {!["cancelado", "entregado"].includes(pedido.estado) ? (
                <Link href={`/admin/cortes/nuevo?pedido=${pedido.id}`} className="inline-flex min-h-11 items-center text-base text-acento-texto hover:underline">
                  Mandar a cortar
                </Link>
              ) : (
                /* Entregado es cuando falta una pieza: la reposición sin
                   cargo sale de acá (mes simulado 2: había que escribir la
                   dirección a mano). */
                pedido.estado === "entregado" &&
                cortes.length > 0 &&
                puedeEntrar("/admin/cortes/nuevo", usuario.staffRole) && (
                  <Link href={`/admin/cortes/nuevo?pedido=${pedido.id}&reponer=1`} className="text-base text-acento-texto hover:underline">
                    Reponer una pieza
                  </Link>
                )
              )}
            </div>

            {cortes.length === 0 ? (
              pedido.corteSinOrden ? (
                // Cobra las pasadas y nadie lo mandó a cortar: no sale así.
                <p className="estado-problema rounded-lg bg-[var(--estado-fondo)] px-3 py-2.5 text-base font-medium text-[var(--estado-tinta)]">
                  Cobra el corte y no está en el taller.
                </p>
              ) : (
                <p className="text-base text-muted-foreground">Sin corte.</p>
              )
            ) : (
              <ul className="space-y-1.5">
                {cortes.map((c) => (
                  <li key={c.id}>
                    <Link
                      href={`/admin/cortes/${c.id}`}
                      className="flex items-center gap-3 rounded-lg px-3 py-2.5 transition-colors hover:bg-muted/50"
                    >
                      <Scissors className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className="min-w-0 flex-1">
                        <span className="tabular block text-base">{c.numero}</span>
                        <span className="block text-sm text-muted-foreground">{c.material}</span>
                        {/* Lo que se le contesta al cliente que llama (casos
                            de la dueña, 18). */}
                        {c.cola && (
                          <span className="mt-0.5 block text-base font-medium" data-cola-del-corte>
                            {[queTieneAdelante(c.estado, c.cola), cuandoSale(c.cola)].filter(Boolean).join(" · ")}
                          </span>
                        )}
                      </span>
                      <EtiquetaEstado estado={c.estado} />
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
        </div>

        <aside className="min-w-0 space-y-4">
          <section id="entrega" className="tarjeta scroll-mt-24 p-5">
            <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
              Entrega
            </h2>
            {pedido.tipoEntrega === "envio" ? (
              <>
                <p className="flex items-start gap-2 text-base">
                  <Truck className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
                  <span>{pedido.direccionEntrega}</span>
                </p>
                {pedido.zonaEnvio && (
                  <p className="mt-1.5 flex items-center gap-2 text-base text-muted-foreground">
                    <MapPin className="h-5 w-5 shrink-0" />
                    {pedido.zonaEnvio.replace(/\s*\([^)]*\)\s*$/, "")}
                  </p>
                )}
                {/* La zona «a cotizar» sin flete: salía y se entregaba sin
                    cotizarlo (mes simulado 2). */}
                {/* Con la zona de la lista también, como el reparto: la del
                    panel no lleva «(a cotizar)» en el nombre (M2S2-054). */}
                {/* «Sin cargo» elegido a propósito no se cotiza, y lo
                    entregado ya no se cotiza (mes 23, depósito). */}
                {/* Entregado sigue a la vista (M4-077): el chip se iba y el
                    flete no se había cobrado. */}
                {fleteSinCotizar && (
                  <span className={pastilla("problema", "mt-2 inline-block")}>
                    Flete sin cotizar
                  </span>
                )}
              </>
            ) : (
              <p className="flex items-center gap-2 text-base">
                <Store className="h-5 w-5 shrink-0 text-muted-foreground" />
                {pedido.sucursal ? `Retira en ${pedido.sucursal}` : "Retiro en sucursal"}
              </p>
            )}
            {!["entregado", "cancelado"].includes(pedido.estado) && (
              <DiaDeEntrega
                id={pedido.id}
                dia={pedido.entregarEl}
                retiro={pedido.tipoEntrega === "retiro"}
                editable={puedeEntrar("/admin/presupuestos", usuario.staffRole)}
              />
            )}
          </section>

          {/* La factura que pidió en la tienda (29/12/2026): al facturar el
              pedido sale con esto, no con la ficha. */}
          {(pedido.facturaPedida || corregirFactura) && (
            <section id="factura-pedida" className="tarjeta scroll-mt-24 p-5" data-factura-pedida>
              <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
                Factura pedida
              </h2>
              {pedido.facturaPedida?.cuit ? (
                <>
                  <p className="text-lg font-semibold">Factura {pedido.facturaPedida.letra}</p>
                  <p className="mt-0.5 break-words text-base font-medium">{pedido.facturaPedida.razonSocial}</p>
                  <p className="tabular mt-0.5 whitespace-nowrap text-base">CUIT {formatearCuit(pedido.facturaPedida.cuit)}</p>
                  <p className="mt-0.5 text-base text-muted-foreground">
                    {CONDICION_IVA[pedido.facturaPedida.condicionIva] ?? pedido.facturaPedida.condicionIva}
                  </p>
                  {pedido.facturaPedida.domicilio && (
                    <p className="mt-2 flex items-start gap-2 text-base">
                      <MapPin className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className="min-w-0 break-words">{pedido.facturaPedida.domicilio}</span>
                    </p>
                  )}
                  {pedido.facturaPedida.email && (
                    <p className="mt-1.5 flex items-start gap-2 text-base">
                      <Mail className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className="min-w-0 break-all">{pedido.facturaPedida.email}</span>
                    </p>
                  )}
                </>
              ) : pedido.facturaPedida ? (
                <p className="text-lg font-semibold">Factura {pedido.facturaPedida.letra} · Consumidor final</p>
              ) : null}
              {/* Un CUIT o una razón social mal escritos se corrigen antes de
                  facturar (recorrido de la compra web, 31/12/2026). */}
              {corregirFactura && <CorregirFactura id={pedido.id} inicial={pedido.facturaPedida ?? null} />}
            </section>
          )}

          <section className="tarjeta p-5">
            <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
              Cobro
            </h2>
            <dl className="space-y-2 text-base">
              <div className="flex justify-between gap-3">
                <dt className="text-muted-foreground">Forma de pago</dt>
                <dd>{pedido.medioPago ? MEDIOS[pedido.medioPago] : "—"}</dd>
              </div>
              {/* El pedido partido (H047): la parte que quedó en la cuenta. */}
              {pedido.aCuenta != null && (
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">A cuenta corriente</dt>
                  <dd className="tabular">{formatearMonto(pedido.aCuenta)}</dd>
                </div>
              )}
              {/* Un cobro parcial se ve: cuánto entró y cuánto falta (seguía
                  «Sin cobrar» por el total). */}
              {pedido.cobrado > 0.004 && (
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">Cobrado</dt>
                  <dd className="tabular">{formatearMonto(pedido.cobrado)}</dd>
                </div>
              )}
              {/* Cancelado no se cobra: ni «Falta cobrar» ni «Sin cobrar»
                  (mes simulado, H281). Lo cobrado, si hubo, sigue arriba. */}
              {cancelado ? null : pedido.sinCobrar != null ? (
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">Falta cobrar</dt>
                  <dd className="tabular estado-problema font-semibold">{formatearMonto(pedido.sinCobrar)}</dd>
                </div>
              ) : (
                <div className="flex items-center justify-between gap-3">
                  <dt className="text-muted-foreground">Estado</dt>
                  <dd>
                    {pedido.medioPago === "cuenta_corriente" && pedido.estadoPago !== "pagado" ? (
                      <span className={pastilla("info")}>A cuenta corriente</span>
                    ) : (
                      <EtiquetaEstado estado={pedido.estadoPago} contexto="pago" />
                    )}
                  </dd>
                </div>
              )}
              {/* Cada recibo con el medio por el que entró: la forma de pago
                  es la que se acordó, y decía «Transferencia» de un cobro en
                  efectivo (mes simulado 2). */}
              {pedido.recibos.length > 0 && (
                <div id={RECIBOS_DEL_PEDIDO} className="scroll-mt-24">
                  <dt className="sr-only">Recibos</dt>
                  <dd>
                <ul className="space-y-1 pt-1">
                  {pedido.recibos.map((r) => (
                    <li key={r.id} className="flex items-center justify-between gap-3">
                      <span className="min-w-0">
                        {/* 44 px de alto: con una seña y el resto son dos
                            recibos uno abajo del otro (casos del equipo, 26). */}
                        <a
                          href={`/api/recibos/${r.id}/pdf`}
                          target="_blank"
                          rel="noreferrer"
                          className="group inline-flex min-h-11 items-center"
                        >
                          {/* El alto de 44 px va en el enlace y el sello
                              adentro: `.codigo` es inline-block y le ganaba
                              al flex, y el número quedaba arriba de una caja
                              alta (recorrido del 29/12). */}
                          <span className={`codigo group-hover:text-acento-texto ${r.estado === "anulado" ? "line-through" : ""}`}>
                            {r.numero}
                          </span>
                        </a>{" "}
                        <span className="text-sm text-muted-foreground">
                          {r.medios.split(",").filter(Boolean).map((m) => MEDIOS_DE_COBRO[m] ?? m).join(" · ")}
                        </span>
                      </span>
                      <span className="flex shrink-0 items-center gap-2">
                        <span className={`tabular text-sm ${r.estado === "anulado" ? "text-muted-foreground line-through" : ""}`}>
                          {formatearMonto(r.total)}
                        </span>
                        {/* Sin cliente no hay ficha donde anularlo, y el
                            recibo vivo frena la cancelación: se anula acá,
                            como en la ficha del cliente (recorrido del
                            29/12). Con cliente, desde su ficha. */}
                        {anulaRecibos && r.estado !== "anulado" && (
                          <AnularRecibo id={r.id} numero={r.numero} importe={r.total} pedido={pedido.numero} />
                        )}
                      </span>
                    </li>
                  ))}
                </ul>
                  </dd>
                </div>
              )}
              {/* El pago en línea que no quedó acreditado, con su estado
                  real: el que llegó tarde a un pedido cancelado dice qué
                  hacer (casos, 37). */}
              {(pedido.cobrosEnLinea ?? []).map((c, i) => (
                // Un solo grupo dt/dd por cobro: dentro de un <dl> no puede ir
                // otro <div> en el medio (el lector perdía el par).
                <div key={i} className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 border-t pt-2">
                  <dt className="text-muted-foreground">
                    {c.proveedor === "transferencia" ? "Transferencia" : "Mercado Pago"}{" "}
                    <span className="tabular">{formatearMonto(Number(c.monto))}</span>
                  </dt>
                  <dd>
                    <EtiquetaEstado estado={c.estado} />
                  </dd>
                  {c.motivo && <dd className="basis-full text-base text-brand-orange-dark">{c.motivo}</dd>}
                  {c.estado === "en_revision" && puedeEntrar("/admin/pagos", usuario.staffRole) && (
                    <dd className="basis-full">
                      <Link href="/admin/pagos" className="inline-flex h-11 items-center text-base font-medium text-acento-texto hover:underline">
                        Ver en Cobranzas
                      </Link>
                    </dd>
                  )}
                </div>
              ))}
              {/* Lo que volvió por la caja o el banco, y lo neto (M2S1-082). */}
              {devueltoEnPlata > 0.004 && (
                <>
                  <div className="flex justify-between gap-3">
                    <dt className="text-muted-foreground">Devuelto</dt>
                    <dd className="tabular">−{formatearMonto(devueltoEnPlata)}</dd>
                  </div>
                  <div className="flex justify-between gap-3">
                    <dt className="text-muted-foreground">Neto</dt>
                    <dd className="tabular font-semibold">{formatearMonto(Number(pedido.total) - devueltoTotal)}</dd>
                  </div>
                </>
              )}
              {/* Las facturas y notas, para quien no entra a Facturación. */}
              {pedido.comprobantes.length > 0 && (
                <div className="border-t pt-2">
                  <dt className="sr-only">Comprobantes</dt>
                  <dd className="flex flex-wrap gap-1.5">
                  {pedido.comprobantes.map((c) => (
                    <a
                      key={c.id}
                      href={factura ? `/admin/facturacion/${c.id}` : `/api/comprobantes/${c.id}/pdf`}
                      target={factura ? undefined : "_blank"}
                      rel="noreferrer"
                      className="group inline-flex min-h-11 items-center"
                    >
                      <span className={`codigo group-hover:text-acento-texto ${c.estado === "anulada" ? "line-through" : ""}`}>
                        {c.etiqueta}
                      </span>
                    </a>
                  ))}
                  </dd>
                </div>
              )}
              {pedido.saldoCliente != null && verCliente && (
                <div className="flex justify-between gap-3 border-t pt-2">
                  <dt className="text-muted-foreground">Cuenta del cliente</dt>
                  <dd
                    // Las palabras en la letra del texto y el importe en la de las
                    // cifras, sin partir «A favor» de su monto.
                    className={`whitespace-nowrap font-medium ${
                      pedido.saldoCliente > 0.004 ? "text-saldo-debe" : pedido.saldoCliente < -0.004 ? "text-saldo-favor" : ""
                    }`}
                  >
                    {pedido.saldoCliente > 0.004 ? (
                      <>
                        Debe <span className="tabular">{formatearMonto(pedido.saldoCliente)}</span>
                      </>
                    ) : pedido.saldoCliente < -0.004 ? (
                      <>
                        A favor <span className="tabular">{formatearMonto(-pedido.saldoCliente)}</span>
                      </>
                    ) : (
                      "Al día"
                    )}
                  </dd>
                </div>
              )}
            </dl>
          </section>

          <section className="tarjeta p-5">
            <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">
              Contacto
            </h2>
            {pedido.customerId && verCliente ? (
              <Link
                href={`/admin/clientes/${pedido.customerId}`}
                className="inline-flex min-h-11 items-center text-base font-medium hover:text-acento-texto sm:min-h-8"
              >
                {pedido.cliente}
              </Link>
            ) : (
              <p className="text-base font-medium">{pedido.cliente}</p>
            )}
            {pedido.fichaPorCorreo && verCliente && (
              <UnirAFicha
                que="pedido"
                id={pedido.id}
                numero={pedido.numero}
                total={Number(pedido.total)}
                contacto={{ nombre: pedido.cliente, telefono: pedido.telefono }}
                ficha={pedido.fichaPorCorreo}
              />
            )}
            {pedido.telefono && (
              <div className="mt-2 flex flex-wrap items-center gap-2">
                <a
                  href={`tel:${pedido.telefono.replace(/[^\d+]/g, "")}`}
                  className="tabular inline-flex h-10 items-center gap-1.5 rounded-lg bg-hundida px-3 text-base hover:bg-muted"
                >
                  <Phone className="h-4 w-4" aria-hidden="true" />
                  {telefonoLegible(pedido.telefono)}
                </a>
                <a
                  href={`https://wa.me/${whatsappDestino(pedido.telefono)}`}
                  target="_blank"
                  rel="noreferrer"
                  aria-label="Escribirle por WhatsApp"
                  className="inline-flex h-10 w-10 items-center justify-center rounded-lg bg-hundida hover:bg-muted"
                >
                  <MessageCircle className="h-5 w-5" aria-hidden="true" />
                </a>
              </div>
            )}
            {pedido.email && (
              <p className="truncate text-base text-muted-foreground">
                {pedido.email}
              </p>
            )}
          </section>

          {/* El historial junta los cambios de estado, los cobros y los
              remitos: el cobro no quedaba en ningún lado, y una venta del
              mostrador o un acopio mostraban la tarjeta vacía. */}
          {historial.length > 0 && (
            <section className="tarjeta p-5">
              <h2 className="mb-3 text-sm font-semibold uppercase tracking-[0.08em] text-muted-foreground">Historial</h2>
              <ol className="space-y-3">
                {historial.map((h) => (
                  <li key={h.clave} className="flex gap-3">
                    <span className="mt-2 h-2 w-2 shrink-0 rounded-full bg-border" aria-hidden="true" />
                    <div className="min-w-0">
                      {h.titulo}
                      {h.nota && <p className="whitespace-pre-line mt-1 text-base text-muted-foreground">{h.nota}</p>}
                      <p className="text-sm text-muted-foreground">
                        {fechaHora.format(h.cuando)}
                        {h.quien && ` · ${h.quien}`}
                      </p>
                    </div>
                  </li>
                ))}
              </ol>
            </section>
          )}
        </aside>
      </div>
    </div>
  );
}

const DESTINO_DEVOLUCION: Record<string, string> = {
  caja: "Salió de la caja",
  afuera: "Volvió por el banco",
  cuenta: "A la cuenta corriente",
  deuda: "Bajó lo que debía",
};

const MEDIOS_DE_COBRO: Record<string, string> = {
  efectivo: "Efectivo",
  transferencia: "Transferencia",
  deposito: "Depósito",
  cheque: "Cheque",
  echeq: "e-Cheq",
  tarjeta_debito: "Débito",
  tarjeta_credito: "Crédito",
  mercado_pago: "Mercado Pago",
  retencion: "Retención",
};

/** Lo que falta cobrar del pedido, en una etiqueta. */
function ChipDeCobro({
  pedido,
}: {
  pedido: { sinCobrar: number | null; cobrado: number; medioPago: string | null; estadoPago: string };
}) {
  if (pedido.sinCobrar != null) {
    return (
      <span className={pastilla("espera")}>
        {pedido.cobrado > 0.004 ? "Cobrado en parte" : "Sin cobrar"}
      </span>
    );
  }
  if (pedido.medioPago === "cuenta_corriente" && pedido.estadoPago !== "pagado") {
    return (
      <span className={pastilla("info")}>A cuenta corriente</span>
    );
  }
  return null;
}

/** Qué aviso le corresponde al pedido según dónde está. */
const EVENTO_DEL_ESTADO: Partial<Record<string, EventoManual>> = {
  pendiente: "pedido_recibido",
  preparando: "preparando",
  listo: "listo",
  "en-camino": "en-camino",
  entregado: "entregado",
};

/**
 * El descuento por forma de pago del pedido, para que «Corregir» lo
 * recalcule como Go (pedidos.Corregir): solo si el que tiene salió de una
 * escala del medio (el motivo es su etiqueta). Uno a mano queda fijo.
 */
async function descuentoDelMedio(pedido: {
  medioPago: string | null;
  aCuenta?: number | null;
  descuento: string;
  descuentoMotivo: string | null;
}) {
  const medio = pedido.medioPago;
  if (!medio || pedido.aCuenta != null || !(Number(pedido.descuento) > 0)) return null;
  const escalas = (await escalasDePago()).filter((e) => e.medio === medio);
  if (!escalas.some((e) => e.etiqueta === pedido.descuentoMotivo)) return null;
  const alFlete = valorDeRegla(await ajustesDelPanel(), "descuento_al_flete") === "si";
  return { medio, escalas, alFlete };
}

/** La zona del envío es «a cotizar»: por el nombre (la tienda) o por la lista. */
async function zonaACotizar(zona: string | null): Promise<boolean> {
  if (!zona) return false;
  if (/a cotizar/i.test(zona)) return true;
  const nombre = zona.trim().toLowerCase();
  return (await zonasParaPedido()).some((z) => z.aCotizar && z.nombre.trim().toLowerCase() === nombre);
}
