import { formatearDecimal } from "@/lib/unidades";
import Link from "next/link";
import { DollarSign, Maximize2, Plus, Settings2 } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { plural } from "@/components/admin/formato";
import { listarCortes } from "@/lib/dal/admin/cortes";
import { BuscadorCortes } from "./buscador";
import { TableroDeCortes, terminadosQueSeVen } from "./vista";
import { avisosManuales } from "@/lib/whatsapp/aviso-manual-datos";
import { redirect } from "next/navigation";
import { requireStaff } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { RefrescarEnVivo } from "@/components/vivo/refrescar-en-vivo";
import type { Metadata } from "next";

// El nombre de la pestaña del navegador (objeciones de la dueña, 21/12).
export const metadata: Metadata = { title: "Cortes" };

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export default async function CortesPage({
  searchParams,
}: {
  searchParams: Promise<{ buscar?: string }>;
}) {
  const params = await searchParams;
  const usuario = await requireStaff();
  // El aserradero tiene su pantalla: acá le aparecían «Marcar retirado»,
  // «Nuevo corte» y «Tarifas», que no son suyos (mes simulado, H127 y H401).
  if (usuario.staffRole === "aserradero") {
    redirect(params.buscar ? `/taller?buscar=${encodeURIComponent(params.buscar)}` : "/taller");
  }
  const cortes = await listarCortes({ busqueda: params.buscar });
  // Los terminados esperan que el cliente venga a buscarlos: el aviso gratis
  // va en su tarjeta. En `/taller` no, que es la pantalla de la máquina.
  // Y solo para quien atiende el WhatsApp de la maderera.
  const atiende = puedeEntrar("/admin/whatsapp", usuario.staffRole);
  // La configuración de la máquina y los precios del corte son del admin:
  // «Tarifas» llevaba a una pantalla que rebotaba a los demás.
  const configura = puedeEntrar("/admin/cortes/tarifas", usuario.staffRole);
  const avisos = atiende
    ? await avisosManuales(
        "corte_listo",
        "cutting_order",
        // Los que se dibujan: armar el aviso de los 149 terminados para ver
        // 30 costaba 2 s (docs/recorrido-con-volumen.md).
        terminadosQueSeVen(cortes).map((c) => c.id),
      )
    : {};

  const pendientes = cortes.filter((c) =>
    ["en-cola", "en-proceso"].includes(c.estado),
  );
  const superficiePendiente = pendientes.reduce(
    (s, c) => s + c.metrosCuadrados,
    0,
  );

  return (
    <div>
      <EncabezadoPanel
        titulo="Cortes"
        resumen={
          pendientes.length > 0
            ? `${plural(pendientes.length, "trabajo")} por hacer · ${formatearDecimal(superficiePendiente)} m² de piezas`
            : `${plural(cortes.length, "trabajo")} en total`
        }
      >
        {/* Hasta acá el tablero sabía mover cortes pero no crearlos: los que
            había los había puesto el sembrado de prueba. */}
        <Link
          href="/admin/cortes/nuevo"
          className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-3.5 text-base font-medium text-primary-foreground transition-colors hover:bg-primary/90"
        >
          <Plus className="h-5 w-5" />
          Nuevo corte
        </Link>

        {configura && (
          <>
            <Link
              href="/admin/cortes/formato"
              className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
            >
              <Settings2 className="h-5 w-5" />
              Formato para la máquina
            </Link>

            <Link
              href="/admin/cortes/tarifas"
              className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
            >
              <DollarSign className="h-5 w-5" />
              Tarifas
            </Link>
          </>
        )}

        {/* La pantalla del aserradero no estaba enlazada desde ningún lado: el
            rol aserradero cae ahí al entrar, pero cualquier otro tenía que
            tipear la dirección. Es la puerta que `/admin/whatsapp` ya tenía
            hacia `/atencion`. */}
        <Link
          href="/taller"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Maximize2 className="h-5 w-5" />
          Abrir la pantalla del taller
        </Link>
      </EncabezadoPanel>

      <BuscadorCortes busquedaActual={params.buscar ?? ""} />

      {/* Un corte que se carga en el mostrador aparece acá al instante.
          Antes esta pantalla no se actualizaba nunca: quien cortaba tenía que
          recargarla para enterarse. */}
      <RefrescarEnVivo canales={["taller"]} sinConexionCadaMs={60_000} />
      <TableroDeCortes
        cortes={cortes}
        avisos={avisos}
        busqueda={params.buscar?.trim() ?? ""}
        limpiar="/admin/cortes"
      />
    </div>
  );
}
