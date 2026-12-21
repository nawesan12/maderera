import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { plural } from "@/components/admin/formato";
import { requireStaffRole } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { GrupoParaReponer } from "./grupo";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Armar órdenes de compra" };

/**
 * La orden de compra que se arma sola (casos de la cuarta tanda, 79): lo que
 * está «Para reponer» agrupado por proveedor y sucursal, con la cantidad
 * propuesta (al doble del mínimo, menos lo que ya viene). Cada grupo abre la
 * orden nueva cargada, que se corrige y se guarda; desde su ficha se manda
 * por WhatsApp o por correo.
 */
export default async function ReponerPage() {
  await requireStaffRole("admin");
  const grupos = datos(await (await api()).GET("/api/v1/admin/compras/para-reponer"));
  const medidas = grupos.reduce((n, g) => n + g.renglones.length, 0);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/stock?estado=reponer"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a «Para reponer»
      </Link>

      <EncabezadoPanel
        titulo="Armar órdenes de compra"
        resumen={medidas > 0 ? `${plural(medidas, "medida")} · ${plural(grupos.length, "orden", "órdenes")}` : undefined}
      />

      {grupos.length === 0 ? (
        <p className="tarjeta-hundida rounded-xl px-5 py-6 text-base font-medium">No hay nada por debajo del mínimo.</p>
      ) : (
        <div className="grid gap-5 xl:grid-cols-2">
          {grupos.map((g) => (
            <GrupoParaReponer key={`${g.branchId}-${g.proveedorId ?? ""}`} grupo={g} />
          ))}
        </div>
      )}
    </div>
  );
}
