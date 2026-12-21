import type { Metadata } from "next";
import { Barcode, Search } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaff } from "@/lib/dal/session";
import { api, datos } from "@/lib/api/servidor";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { leerMedida, medidaDeRetazo } from "@/lib/retazos";
import { esUuid } from "@/lib/uuid";
import { GuardarRetazo, ListaDeRetazos } from "./lista";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Retazos" };

/**
 * Los retazos (casos del equipo, 25): el pedazo útil que sobra de un corte
 * y queda en la maderera. Se busca como se pide en el mostrador, «600 x 400
 * melamina», y salen los que sirven, el más chico primero. Se guardan desde
 * la ficha del corte o acá, a mano.
 */
export default async function RetazosPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string; sucursal?: string }>;
}) {
  await requireStaff();
  const { q = "", sucursal = "" } = await searchParams;
  const consulta = q.trim().slice(0, 200);
  const medida = leerMedida(consulta);
  const material = medida ? medida.resto : consulta;
  const [retazos, sucursales] = await Promise.all([
    (async () =>
      datos(
        await (await api()).GET("/api/v1/admin/retazos", {
          params: {
            query: {
              ...(medida ? { largo: medida.largo, ancho: medida.ancho } : {}),
              ...(material ? { material } : {}),
              ...(esUuid(sucursal) ? { sucursal } : {}),
            },
          },
        }),
      ))(),
    listarSucursalesPublicas(),
  ]);

  const titulo = medida
    ? `${retazos.length === 1 ? "Sirve 1" : `Sirven ${retazos.length}`} para ${medidaDeRetazo(medida.largo, medida.ancho)}`
    : consulta
      ? `${retazos.length} de «${consulta}»`
      : null;

  return (
    <div className="space-y-6">
      <EncabezadoPanel titulo="Retazos" resumen={consulta ? undefined : `${retazos.length} guardados`}>
        {retazos.length > 0 && (
          <a
            href={`/etiquetas-de-retazos?r=${retazos.map((r) => r.id).join(",")}`}
            target="_blank"
            className="inline-flex h-11 items-center gap-2 rounded-lg border px-3 text-base font-medium transition-colors hover:bg-muted"
          >
            <Barcode className="h-5 w-5" aria-hidden="true" />
            {retazos.length === 1 ? "Imprimir la etiqueta" : `Imprimir las ${retazos.length} etiquetas`}
          </a>
        )}
        <GuardarRetazo sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))} />
      </EncabezadoPanel>

      <form action="/admin/retazos" className="flex gap-2" role="search">
        <label className="relative min-w-0 flex-1">
          <span className="sr-only">Medida o material</span>
          <Search className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <input
            name="q"
            defaultValue={consulta}
            placeholder="600 x 400 melamina"
            autoComplete="off"
            className="h-14 w-full rounded-xl border border-linea bg-card pl-12 pr-3 text-lg"
          />
        </label>
        {esUuid(sucursal) && <input type="hidden" name="sucursal" value={sucursal} />}
        <button type="submit" className="boton-accion h-14 shrink-0 rounded-xl px-5 text-base font-semibold">
          Buscar
        </button>
      </form>

      {titulo && retazos.length > 0 && <h2 className="text-lg font-semibold">{titulo}</h2>}

      <ListaDeRetazos retazos={retazos} buscado={medida ? medidaDeRetazo(medida.largo, medida.ancho) : consulta || null} />
    </div>
  );
}
