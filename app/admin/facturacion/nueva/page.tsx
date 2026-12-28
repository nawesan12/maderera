import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { configuracionFiscalActual } from "@/lib/dal/admin/facturacion";
import { sucursalesConCaja } from "@/lib/dal/admin/caja";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { valorDeRegla } from "@/lib/reglas";
import type { CondicionIva } from "@/lib/fiscal/comprobantes";
import { FormularioFacturaManual } from "./formulario";

import { boton } from "@/components/ui/boton";
/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Nueva factura" };

export default async function NuevaFacturaPage() {
  const [emisor, sucursales, ajustes] = await Promise.all([
    configuracionFiscalActual(),
    sucursalesConCaja(),
    ajustesDelPanel(),
  ]);
  // Las cajas abiertas: con más de una, el efectivo de contado no sabe a cuál
  // entrar y el formulario pide elegirla.
  const cajas = sucursales
    .filter((s) => s.turnoId)
    .map((s) => ({ valor: s.id, texto: s.nombre }));

  return (
    <div className="space-y-5">
      <Link
        href="/admin/facturacion"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a facturación
      </Link>

      <EncabezadoPanel
        titulo="Nueva factura"
      />

      {!emisor.cuit ? (
        <section className="tarjeta-atencion p-5">
          {/* Sin los datos fiscales de la empresa no se puede emitir ningún comprobante. */}
          <h2 className="text-base font-semibold">Falta cargar el CUIT</h2>
          <Link
            href="/admin/arca/configuracion"
            className={boton({}, "mt-3")}
          >
            Cargar datos fiscales
          </Link>
        </section>
      ) : (
        <FormularioFacturaManual
          condicionEmisor={emisor.condicionIva as CondicionIva}
          alMonotributista={valorDeRegla(ajustes, "factura_al_monotributista")}
          cajas={cajas}
        />
      )}
    </div>
  );
}
