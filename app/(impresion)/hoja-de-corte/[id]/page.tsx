import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Hoja, MUESTRA_DEL_BUILD } from "../../preparando";
import { requireStaff } from "@/lib/dal/session";
import { hojaDelCorte } from "@/lib/dal/admin/cortes";
import { nombreDeLaMitad } from "@/lib/cortes/placa";
import { HojaDeCorteImpresa } from "@/components/cortes/hoja-de-corte";
import { fraccionesDelPlano } from "@/lib/cortes/de-quien";
import { RefrescarEnVivo } from "@/components/vivo/refrescar-en-vivo";

export const metadata: Metadata = {
  title: "Hoja de corte",
  robots: { index: false, follow: false },
};

/**
 * La hoja de corte para la seccionadora: qué medida tipear, cuántas veces y
 * qué sale, placa por placa.
 *
 * Es lo que le daba Cutty al operario del semiautomático de WinCut, y Cutty no
 * anda. Sale del mismo plano que la ficha, el PDF y el plano del taller —con el
 * disco y el motor con que nació el trabajo—, así que lo que se corta es lo que
 * se cobró. Ver `backend/internal/cortes/secuencia.go`.
 *
 * La abre todo el personal, aserradero incluido: es su hoja de trabajo.
 */
export async function generateStaticParams() {
  return MUESTRA_DEL_BUILD;
}

export default function HojaDeCortePage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  return (
    <Hoja que="corte" params={params}>
      <Contenido params={params} />
    </Hoja>
  );
}

async function Contenido({ params }: { params: Promise<{ id: string }> }) {
  const usuario = await requireStaff();

  const { id } = await params;
  // La hoja la arma Go (backend/internal/cortes/secuencia.go) del plano del
  // trabajo, con su disco y su motor.
  const datos = await hojaDelCorte(id);
  if (!datos) notFound();
  const { corte, hoja } = datos;

  // El operario corta con esta hoja abierta. Si el mostrador anula el corte
  // mientras tanto (el cliente se arrepintió, se canceló el pedido), la hoja
  // lo tiene que decir enseguida y en grande: antes seguía igual, aun
  // recargándola, y la placa se cortaba igual (recorrido del 29/12).
  const anulado = corte.estado === "cancelado";

  return (
    <>
    <RefrescarEnVivo canales={["taller"]} sinConexionCadaMs={60_000} />
    {anulado && (
      <div role="alert" className="estado-problema m-4 sm:mx-auto max-w-[210mm] rounded-xl bg-[var(--estado-fondo)] px-5 py-4 text-[var(--estado-tinta)]">
        <p className="text-2xl font-bold">{corte.numero} está anulado: no lo cortes.</p>
        {corte.motivoAnulado && <p className="mt-1 text-lg">{corte.motivoAnulado}</p>}
      </div>
    )}
    <HojaDeCorteImpresa
      // El aserradero no tiene panel: vuelve a su taller.
      volver={usuario.staffRole === "aserradero" ? { href: "/taller", texto: "Volver al taller" } : null}
      hoja={hoja}
      corte={{
        id: corte.id,
        numero: corte.numero,
        cliente: corte.cliente,
        material: corte.material,
        createdAt: corte.createdAt,
        deQueSale: nombreDeLaMitad(corte.medida.mitad),
        notas: corte.notas,
        canto: corte.cantoDescripcion,
        // El canto de cada pieza, como en el plano y las etiquetas (H233).
        cantos: corte.piezas.map((p) => ({ largo: p.cantoLargo, ancho: p.cantoAncho })),
        // La media placa arranca partiendo la entera (H402).
        mitad: corte.medida.mitad
          ? {
              sentido: corte.medida.mitad,
              enteraLargo: corte.propiaLargoMm ?? corte.varianteLargoMm ?? 2750,
              enteraAncho: corte.propiaAnchoMm ?? corte.varianteAnchoMm ?? 1830,
            }
          : null,
        sinCargo: corte.sinCargo,
        placaDelCliente: corte.variantId == null,
        // Qué se vendió de cada placa (00600), si son las de la hoja.
        fracciones: fraccionesDelPlano(corte.fracciones, hoja.placas),
      }}
    />
    </>
  );
}
