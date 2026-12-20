import Link from "next/link";
import { ArrowLeft, Ruler } from "lucide-react";
import { Button } from "@/components/ui/button";
import { quitarLosQueSeCotizan } from "./actions";
import { BotonWhatsapp } from "@/components/whatsapp/boton";
import { medidasEnMetros } from "@/lib/formato";
import type { TextosDe } from "@/lib/sitio/editables/catalogo";
import type { COTIZAR } from "@/lib/sitio/editables/carrito";

export interface ItemACotizar {
  id: string;
  descripcion: string;
  unidad: string;
  cantidad: number;
}

/**
 * Los productos que no tienen precio cargado no son un error del visitante.
 *
 * Son las medidas que se cortan a pedido y lo que se trae por encargo: la
 * maderera los cotiza a mano, siempre. Hasta acá eso se descubría **después**
 * de completar nombre, teléfono, correo, entrega y medio de pago, porque la
 * comprobación vivía en la acción que confirma el pedido. Llenar cinco campos
 * para que la respuesta sea "esto no se puede pedir por acá" es el camino más
 * largo posible hacia un dato que se sabía desde el principio.
 *
 * Ahora se resuelve antes del formulario y con el camino servido: el mensaje de
 * WhatsApp sale armado con las medidas y las cantidades, así que del otro lado
 * llega un pedido de cotización completo y no un "hola, consulta".
 */
export function ACotizar({
  items,
  enlace,
  hayOtros,
  textos: tx,
}: {
  /** Textos y fotos del sitio › Compra y pedido › Productos que se cotizan. */
  textos: TextosDe<typeof COTIZAR>;
  items: ItemACotizar[];
  /** Enlace de WhatsApp ya armado con el detalle de estos productos. */
  enlace: string;
  /** Si además hay productos con precio, se puede seguir con esos. */
  hayOtros: boolean;
}) {
  return (
    <section className="rounded-2xl superficie p-6 shadow-sm">
      <h2 className="flex items-center gap-2 text-lg font-bold tracking-[-0.02em]">
        <Ruler className="h-5 w-5 text-acento-texto" />
        {items.length === 1 ? tx.uno : tx.varios}
      </h2>
      <p className="mt-1.5 text-[15px] text-texto-2">
        {tx.texto}
      </p>

      <ul className="mt-4 space-y-2">
        {items.map((item) => (
          <li
            key={item.id}
            className="flex items-baseline justify-between gap-3 rounded-xl border border-linea-tenue px-4 py-3 text-sm"
          >
            <span className="font-medium">{medidasEnMetros(item.descripcion)}</span>
            <span className="tabular shrink-0 text-texto-3">
              {item.cantidad} {item.unidad.replace("_", " ")}
            </span>
          </li>
        ))}
      </ul>

      <div className="mt-5 space-y-2.5">
        <BotonWhatsapp enlace={enlace} tamano="grande" className="w-full">
          {tx.whatsapp}
        </BotonWhatsapp>

        {/* Con productos con precio en el mismo presupuesto, el pedido no tiene
            por qué esperar a la cotización: se sacan estos y sigue. */}
        {hayOtros && (
          <form action={quitarLosQueSeCotizan}>
            <Button
              type="submit"
              variant="outline"
              className="h-[46px] w-full rounded-[10px] border-linea text-[15px] font-semibold"
            >
              {tx.quitar}
            </Button>
          </form>
        )}

        <Button
          render={<Link href="/carrito" />}
          variant="ghost"
          className="h-[46px] w-full rounded-[10px] text-[15px] font-medium text-texto-2"
        >
          <ArrowLeft className="h-4 w-4" />
          {tx.volver}
        </Button>
      </div>
    </section>
  );
}
