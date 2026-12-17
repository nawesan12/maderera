import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { descuentosDePago } from "@/lib/dal/admin/precios";
import { requireStaffRole } from "@/lib/dal/session";
import { EditorDeDescuento } from "./editor";
import { MEDIOS } from "./medios";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Descuentos por forma de pago" };

/**
 * El descuento por pagar de contado.
 *
 * Existía en la cabeza del mostrador y se tipeaba a mano en cada venta, así
 * que dos vendedores podían dar dos números distintos por la misma compra y no
 * quedaba registrado como regla de nadie.
 */
export default async function FormasDePagoPage() {
  await requireStaffRole("admin");

  const escalones = await descuentosDePago();

  const nombreDeMedio = (valor: string) =>
    MEDIOS.find((m) => m.valor === valor)?.etiqueta ?? valor;

  return (
    <div className="space-y-6">
      <Link
        href="/admin/precios"
        className="inline-flex items-center gap-2 text-base text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a precios
      </Link>

      <EncabezadoPanel
        titulo="Descuentos por forma de pago"
      />

      {/* Es una escala: con uno desde cero al 10 % y otro desde $500.000 al 15 %,
          una compra de $600.000 lleva el 15 %. No va sobre el flete: descontarle
          al envío sería regalar plata que se le paga a un tercero. En el
          mostrador, si el vendedor escribe un descuento a mano, ese gana; nunca
          se suman los dos. */}
      <p className="text-base text-muted-foreground">
        Gana el escalón más alto que alcanza la compra. No descuenta el flete.
      </p>

      <div className="space-y-4">
        {escalones.map((escalon) => (
          <div key={escalon.id} className="space-y-2">
            <p className="text-base font-semibold">
              {nombreDeMedio(escalon.medio)}
              <span className="ml-2 font-normal text-muted-foreground">
                {Number(escalon.porcentaje)}% desde $
                {Number(escalon.desdeMonto).toLocaleString("es-AR")}
                {!escalon.activo && " · no se aplica"}
              </span>
            </p>
            <EditorDeDescuento
              descuento={{
                id: escalon.id,
                medio: escalon.medio,
                desdeMonto: escalon.desdeMonto,
                porcentaje: escalon.porcentaje,
                etiqueta: escalon.etiqueta,
                activo: escalon.activo,
              }}
            />
          </div>
        ))}
      </div>

      <div className="space-y-2">
        <h2 className="text-base font-semibold">Agregar un escalón</h2>
        <EditorDeDescuento descuento={null} />
      </div>
    </div>
  );
}
