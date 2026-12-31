import type { Metadata } from "next";
import { Suspense } from "react";
import Link from "next/link";
import { redirect } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { datosParaFacturar, obtenerCarrito, retiroDelCarrito } from "@/lib/dal/carrito";
import { listarSucursalesPublicas, listarZonasDeEnvio } from "@/lib/dal/envios";
import { getSession } from "@/lib/dal/session";
import {
  clienteDeLaSesion,
  creditoDisponible,
  misDirecciones,
  permisosDe,
} from "@/lib/dal/cuenta";
import { Lock } from "lucide-react";
import { escalasDePago } from "@/lib/dal/descuentos-pago";
import { listaVigente } from "@/lib/dal/precios-sesion";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { ajustesDelSitio, tienda } from "@/lib/dal/contenido";
import { datosParaTransferir, pagoOnlineDisponible } from "@/lib/dal/pagos";
import { valorDeRegla } from "@/lib/reglas";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { RETIRO } from "@/lib/sitio/editables/compra";
import { COTIZAR, FORMULARIO_COMPRA } from "@/lib/sitio/editables/carrito";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import { descripcionConPresentacion } from "@/lib/ventas/forma-de-venta";
import { ANONIMO } from "@/lib/checkout/borrador";
import { FACTURA_VACIA, PROVINCIAS, cuitMientrasSeEscribe, type DatosDeFactura } from "@/lib/checkout/factura";
import { FormularioDeCompra } from "./formulario";
import { ACotizar } from "./a-cotizar";

export const metadata: Metadata = {
  title: "Finalizar compra",
  description: "Confirmá tu pedido en Maderera Juan B. Justo.",
  robots: { index: false, follow: false },
};

/**
 * Con Cache Components, lo que depende de quién compra —el carrito de su
 * cookie, su sesión, su crédito, sus direcciones— no entra en la parte que
 * se arma de antemano: va adentro de un `<Suspense>`, como manda la guía
 * (node_modules/next/dist/docs/01-app/01-getting-started/08-caching.md,
 * «Streaming uncached data»). El encabezado sale en el primer byte y el
 * formulario llega detrás. Sin el límite, Next avisaba en la consola que la
 * ruta se trababa entera esperando los datos.
 *
 * Si la tienda está apagada se vuelve al catálogo antes de dibujar nada: los
 * interruptores salen de la caché pública, no de quien pide.
 */
export default async function ConfirmarCompraPage() {
  const [laTienda, tx] = await Promise.all([tienda(), textos()]);
  if (!laTienda.activa) redirect("/catalogo");

  return (
    <div className="min-h-screen bg-sitio-alt">
      {/* Sin banda oscura, igual que el presupuesto: el carrito es una sola
          tarea y un encabezado grande le saca lugar al formulario. */}
      <div className="contenedor pt-10">
        <Link
          href="/carrito"
          className="inline-flex items-center gap-2 text-sm text-texto-2 transition-colors hover:text-acento-texto"
        >
          <ArrowLeft className="h-4 w-4" />
          {tx.t("compra.volver")}
        </Link>
        <h1 className="mt-3 text-[34px] font-bold tracking-[-0.03em]">
          {tx.t("compra.titulo")}
        </h1>
        <p className="mt-1.5 text-base text-texto-2">
          {tx.t("compra.bajada")}
        </p>
      </div>

      <Suspense fallback={<FormularioCargando />}>
        <Compra />
      </Suspense>
    </div>
  );
}

/** La silueta del formulario y del resumen mientras llegan los datos. */
function FormularioCargando() {
  return (
    <div className="contenedor pb-[70px] pt-6" aria-label="Cargando la compra" aria-busy="true">
      <div className="grid gap-5 lg:grid-cols-[minmax(0,560px)_1fr]">
        <div className="space-y-4">
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="h-44 animate-pulse rounded-[14px] bg-hundida" />
          ))}
        </div>
        <div className="h-72 animate-pulse rounded-[14px] bg-hundida" />
      </div>
    </div>
  );
}

async function Compra() {
  const carrito = await obtenerCarrito();

  // Sin nada en el presupuesto no hay nada que confirmar.
  // Un carrito con solo cortes no está vacío: alguien puede venir del
  // armador de cortes sin haber agregado ningún producto.
  if (carrito.items.length === 0 && carrito.cortes.length === 0) {
    redirect("/carrito");
  }

  // Los productos sin precio se separan **antes** de armar el formulario. La
  // acción que confirma el pedido los sigue rechazando —es la que decide, y no
  // puede confiar en que la pantalla haya filtrado—, pero nadie llega hasta ahí
  // para enterarse: si no hay nada con precio, esta página ni siquiera muestra
  // campos que completar.
  const aCotizar = carrito.items.filter(
    (i) => (i.precioActual ?? i.precioUnitario ?? 0) <= 0,
  );
  const conPrecio = carrito.items.filter(
    (i) => (i.precioActual ?? i.precioUnitario ?? 0) > 0,
  );

  const [zonas, sucursales, sesion, cliente, credito, direcciones, lista, pagoOnline, banco, ajustes, retiro, tx, paraFacturar] =
    await Promise.all([
      listarZonasDeEnvio(),
      listarSucursalesPublicas(),
      getSession(),
      clienteDeLaSesion(),
      // Se consulta con el subtotal: el envío todavía no se eligió, así que el
      // margen que se muestra es el de antes del flete. La acción vuelve a
      // verificar con el total final.
      creditoDisponible(carrito.subtotal),
      misDirecciones(),
      listaVigente(),
      pagoOnlineDisponible(),
      datosParaTransferir(),
      ajustesDelSitio(),
      retiroDelCarrito(),
      textos(),
      datosParaFacturar(),
    ]);

  // Una persona invitada sin permiso de pedir llegaba al final del formulario
  // para enterarse (la tienda encendida, 26/12/2026): se le dice antes.
  const persona = cliente !== null && cliente.titular === false;
  if (persona && !permisosDe(cliente).pedidos) {
    return (
      <div className="contenedor pb-[70px] pt-6">
        <div className="superficie mx-auto flex max-w-[560px] items-start gap-4 rounded-[16px] px-6 py-6 lg:mx-0">
          <span className="ficha-icono flex h-10 w-10 shrink-0 items-center justify-center rounded-[10px]">
            <Lock className="h-5 w-5" aria-hidden="true" />
          </span>
          <div>
            <h2 className="text-[19px] font-bold tracking-[-0.02em]">{tx.t("compra.sin-permiso.titulo")}</h2>
            <p className="mt-1.5 text-[15.5px] text-texto-2">
              {rellenar(tx.t("compra.sin-permiso.texto"), { cuenta: cliente.nombre })}
            </p>
            <Link
              href="/carrito"
              className="mt-4 inline-flex h-11 items-center rounded-[10px] px-1 text-[15px] font-semibold text-acento-texto hover:underline"
            >
              {tx.t("compra.volver")}
            </Link>
          </div>
        </div>
      </div>
    );
  }

  // Lo que ya se sabe para facturar: lo último que pidió esta cuenta o su
  // ficha (Go no se lo da a una persona invitada). Con un CUIT conocido la
  // compra arranca en «Factura A»; si no, en consumidor final, como siempre.
  const previa = paraFacturar.factura;
  const facturaInicial: DatosDeFactura = previa
    ? {
        tipo: "cuit",
        // Con los guiones, como cuando se escribe (Go guarda los dígitos).
        cuit: cuitMientrasSeEscribe(previa.cuit),
        razonSocial: previa.razonSocial,
        condicionIva:
          previa.condicionIva === "responsable_inscripto" || previa.condicionIva === "monotributista" || previa.condicionIva === "exento"
            ? previa.condicionIva
            : "responsable_inscripto",
        calle: previa.calle,
        localidad: previa.localidad,
        provincia: (PROVINCIAS as readonly string[]).includes(previa.provincia) ? previa.provincia : FACTURA_VACIA.provincia,
        codigoPostal: previa.codigoPostal,
        email: previa.email,
      }
    : FACTURA_VACIA;

  const enlaceCotizacion =
    aCotizar.length > 0
      ? await enlaceWhatsapp(
          rellenar(tx.t("compra.cotizar.mensaje.parrafo"), {
            detalle: aCotizar
              .map((i) => `• ${i.descripcion} — ${i.cantidad} ${i.unidad.replace("_", " ")}`)
              .join("\n"),
          }),
        )
      : "";

  return (
    <div className="contenedor space-y-5 pb-[70px] pt-6">
      {aCotizar.length > 0 && (
        <div className="mx-auto max-w-[560px] lg:mx-0 lg:max-w-[560px]">
          <ACotizar
            items={aCotizar.map((i) => ({
              id: i.id,
              // Con la fracción: «1× Melamina — 2,60 × 1,83 m» por $ 60.313
              // se leía como una placa entera a precio de media.
              descripcion: descripcionConPresentacion(i.descripcion, i.presentacion ?? null),
              unidad: i.unidad,
              cantidad: i.cantidad,
            }))}
            enlace={enlaceCotizacion}
            textos={resolver(tx.t, COTIZAR)}
            hayOtros={conPrecio.length > 0}
          />
        </div>
      )}

      {(conPrecio.length > 0 || carrito.cortes.length > 0) && (
      <FormularioDeCompra
        // Solo los que tienen precio: el resumen de la derecha es lo que se
        // va a cobrar, y listar ahí un producto sin importe deja un total que
        // no cierra con lo que se ve.
        //
        // Los cortes van como un renglón cada uno: son un trabajo, no un
        // producto con cantidad, y lo que hay que poder leer es de qué placa
        // salen y cuántas piezas tienen.
        items={[
          ...conPrecio.map((i) => ({
            id: i.id,
            descripcion: i.descripcion,
            unidad: i.unidad,
            cantidad: i.cantidad,
            subtotal: i.subtotal,
          })),
          ...carrito.cortes.map((c) => ({
            id: c.id,
            descripcion: `${rellenar(tx.t("carrito.corte"), { material: c.material })} (${c.piezas} ${
              c.piezas === 1 ? tx.t("carrito.pieza") : tx.t("carrito.piezas")
            })`,
            unidad: "trabajo",
            cantidad: 1,
            subtotal: c.total,
            esCorte: true,
          })),
        ]}
        subtotal={carrito.subtotal}
        ahorroPorVolumen={carrito.ahorroPorVolumen}
        hayCortes={carrito.cortes.length > 0}
        escalasDePago={await escalasDePago()}
        // El precio mayorista es de contado: con una lista diferenciada no se
        // ofrecen ni crédito ni Mercado Pago.
        precioMayorista={lista.esDiferenciada}
        pagoOnline={pagoOnline}
        hayDatosBancarios={banco !== null}
        reglas={{
          alFlete: valorDeRegla(ajustes, "descuento_al_flete") === "si",
          sinEscalaConLista: valorDeRegla(ajustes, "escala_con_lista") === "no",
        }}
        // El borrador del navegador es de quien lo escribió: en una compu
        // compartida, el siguiente no hereda los datos del anterior.
        duenio={sesion?.userId ?? ANONIMO}
        zonas={zonas}
        sucursales={sucursales}
        // Qué sucursal no tiene todo para retirar: el selector lo dice
        // antes de confirmar (coherencia del 17/12/2026).
        retiro={retiro}
        textosRetiro={resolver(tx.t, RETIRO)}
        textos={{ ...resolver(tx.t, FORMULARIO_COMPRA), subtotal: tx.t("compra.pedido.subtotal") }}
        // Quien compra para una cuenta ajena es él, no el titular: el
        // formulario le ponía el nombre del dueño de la cuenta.
        datosIniciales={
          persona
            ? { nombre: sesion?.name ?? "", email: sesion?.email ?? "", telefono: "" }
            : {
                nombre: cliente?.nombre ?? sesion?.name ?? "",
                email: cliente?.email ?? sesion?.email ?? "",
                telefono: cliente?.telefono ?? "",
              }
        }
        factura={{ inicial: facturaInicial, cuitDeLaFicha: paraFacturar.cuitDeLaFicha, letras: paraFacturar.letras }}
        cuentaCorriente={{
          habilitado: credito.habilitado,
          disponible: credito.disponible,
          motivo: credito.motivo,
          soloSaldoAFavor: credito.soloSaldoAFavor ?? false,
          limiteCredito: credito.limiteCredito,
        }}
        direcciones={direcciones.map((d) => ({
          id: d.id,
          etiqueta: d.etiqueta,
          calle: d.calle,
          localidad: d.localidad,
          notas: d.notas,
          predeterminada: d.predeterminada,
        }))}
      />
      )}
    </div>
  );
}
