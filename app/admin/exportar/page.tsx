import type { Metadata } from "next";
import { Archive, Download } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { requireStaffRole } from "@/lib/dal/session";
import { exportaciones, type Exportacion } from "@/lib/dal/admin/conexiones";
import { fechaHora } from "@/lib/formato";
import { PedirExportacion } from "./pedir";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Llevarse los datos" };

const ESTADO: Record<Exportacion["estado"], { texto: string; clase: string }> = {
  pendiente: { texto: "Armándose", clase: "estado-espera" },
  lista: { texto: "Lista para bajar", clase: "estado-ok" },
  fallida: { texto: "No se pudo armar", clase: "estado-problema" },
  vencida: { texto: "Ya se borró", clase: "estado-cerrado" },
};

function peso(bytes: number | null | undefined): string {
  if (!bytes) return "";
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / 1024 / 1024).toLocaleString("es-AR", { maximumFractionDigits: 1 })} MB`;
}

/**
 * Llevarse todos los datos (casos de la cuarta tanda, 75): clientes,
 * productos y precios, ventas, facturas, compras y caja, en Excel o en CSV,
 * una carpeta por tema. La arma el sistema en un par de minutos y queda 7
 * días para bajar. Solo el admin; pedirla y bajarla quedan en la bitácora.
 */
export default async function ExportarPage() {
  await requireStaffRole("admin");
  const lista = await exportaciones();
  const armando = lista.some((e) => e.estado === "pendiente");

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Llevarse los datos" resumen="Clientes, productos, ventas, facturas, compras y caja" />
      <PedirExportacion armando={armando} />

      <section aria-labelledby="pedidas">
        <h2 id="pedidas" className="mb-3 text-lg font-bold">
          Las últimas
        </h2>
        {lista.length === 0 ? (
          <section className="tarjeta">
            <Vacio icono={Archive} titulo="Todavía no se pidió ninguna" />
          </section>
        ) : (
          <ul className="space-y-3">
            {lista.map((e) => {
              const est = ESTADO[e.estado];
              return (
                <li key={e.id} className="tarjeta flex flex-wrap items-center gap-x-5 gap-y-3 p-4">
                  <div className="min-w-0 flex-1 basis-56">
                    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                      <span className={`${est.clase} rounded-full bg-[var(--estado-fondo)] px-2.5 py-0.5 text-sm font-semibold`}>
                        {est.texto}
                      </span>
                      <span className="text-base font-semibold">{e.formato === "csv" ? "CSV" : "Excel"}</span>
                      {e.estado === "lista" && <span className="text-base text-muted-foreground">{peso(e.tamano)}</span>}
                    </div>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {fechaHora.format(new Date(e.createdAt))}
                      {e.pedidaPor && ` · ${e.pedidaPor}`}
                      {e.estado === "lista" && e.venceAt && ` · se borra el ${fechaHora.format(new Date(e.venceAt)).split(",")[0]}`}
                    </p>
                    {e.estado === "fallida" && e.error && <p className="mt-1 text-sm text-muted-foreground">{e.error}</p>}
                  </div>
                  {e.estado === "lista" && (
                    <a
                      href={`/admin/exportar/${e.id}`}
                      className="boton-accion inline-flex h-11 items-center gap-2 rounded-[10px] px-5 text-base font-semibold"
                    >
                      <Download className="h-5 w-5" aria-hidden="true" />
                      Bajar el .zip
                    </a>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
