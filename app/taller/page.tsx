import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { CircleHelp, LayoutDashboard, TriangleAlert, Wrench } from "lucide-react";
import { requireStaff } from "@/lib/dal/session";
import { listarCortes } from "@/lib/dal/admin/cortes";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { plural } from "@/components/admin/formato";
import { esUuid } from "@/lib/uuid";
import { DECIDEN_EN_LA_COLA, puedeEntrar } from "@/lib/roles";
import { api, datos } from "@/lib/api/servidor";
import { cuantoFalta } from "@/lib/mantenimiento";
import { BuscadorCortes } from "@/app/admin/cortes/buscador";
import { TableroDeCortes } from "@/app/admin/cortes/vista";
import { RefrescarEnVivo } from "@/components/vivo/refrescar-en-vivo";
import { Isotipo, Marca } from "@/components/marca";
import { AvisoSinAcceso } from "@/components/admin/aviso-sin-acceso";
import { PantallaPrendida } from "@/components/pantalla-prendida";
import { miTamanoDeLetra } from "@/lib/dal/admin/letra";

export const metadata: Metadata = {
  title: "Taller · Cola de corte",
  robots: { index: false, follow: false },
};

/**
 * Puesto del aserradero.
 *
 * Es la misma cola de `/admin/cortes` sola en la pantalla, para quien opera la
 * seccionadora y deja esta pestaña abierta todo el día: sin menú lateral, sin
 * buscador global y sin las diecisiete secciones que no son suyas.
 *
 * Vive fuera de `/admin` por lo mismo que `/atencion`: el layout del panel trae
 * el menú y la cabecera, y acá lo que se busca es que no estén. Esconderlos con
 * CSS es la clase de arreglo que después se rompe sin que nadie sepa por qué.
 *
 * El tablero es el mismo componente, no una copia: si mañana la tarjeta suma un
 * dato, aparece en las dos pantallas.
 *
 * El formato del archivo para la máquina salió del encabezado (mes simulado,
 * H231 y H120): era el botón más visible y abría una configuración que el
 * operario no tiene que tocar; el archivo de cada corte está en su tarjeta.
 */
export default async function TallerPage({
  searchParams,
}: {
  searchParams: Promise<{ buscar?: string; sucursal?: string }>;
}) {
  const usuario = await requireStaff();
  const params = await searchParams;
  const busqueda = params.buscar?.trim() ?? "";
  const sucursal = params.sucursal && esUuid(params.sucursal) ? params.sucursal : "";
  const [cortes, todos, sucursales, letra] = await Promise.all([
    listarCortes({ busqueda, sucursal }),
    // El número del encabezado es el trabajo del taller, se busque lo que se
    // busque (H119: con una búsqueda vacía desaparecía).
    busqueda ? listarCortes({ sucursal }) : Promise.resolve(null),
    listarSucursalesPublicas(),
    // La letra que eligió en Mi cuenta (casos, 70): el taller no tiene el
    // layout del panel y la ignoraba (E-10). Si falla, la de siempre.
    miTamanoDeLetra().catch(() => "normal" as const),
  ]);
  // Cambiar la sierra a tiempo (78): lo que está cerca del límite o pasado.
  const veMantenimiento = puedeEntrar("/admin/cortes/mantenimiento", usuario.staffRole);
  const avisos = veMantenimiento
    ? (await (await api()).GET("/api/v1/admin/cortes/mantenimiento").then(datos).catch(() => [])).filter((t) => t.estado !== "bien")
    : [];

  const pendientes = (todos ?? cortes).filter((c) =>
    ["en-cola", "en-proceso"].includes(c.estado),
  );

  // El aserradero es el único rol que no tiene el panel detrás, así que para
  // los demás dejamos la puerta de vuelta.
  const puedeVolverAlPanel = usuario.staffRole !== "aserradero";
  const soloMaquina = !usuario.staffRole || !DECIDEN_EN_LA_COLA.includes(usuario.staffRole);

  return (
    <div className="panel panel-fondo flex min-h-screen flex-col text-[17px] text-foreground" data-letra={letra} data-taller>
      {/* La tablet frente a la seccionadora no se apaga sola (E-09). */}
      <PantallaPrendida />
      <Suspense fallback={null}>
        <AvisoSinAcceso />
      </Suspense>
      {/* El mismo encabezado que el panel —claro, con textura—. En una línea a
          cualquier ancho: lo que no entra se va primero (el nombre) y los
          botones quedan como íconos hasta que hay lugar para su texto (H120).
          Los m² los dice cada columna: «11,81 m² por cortar» arriba, cola y
          máquina juntas, al lado de «En cola 9,77 m²» parecían dos cuentas
          (mes 23, también M2S3-066). */}
      {/* A 375 px el logotipo entero, la insignia y los dos botones no
          entraban y la página corría 60 px de costado: en el teléfono va la
          «m» sola con su rótulo, y el logotipo entero desde la tableta. */}
      <header className="textura flex h-[60px] min-w-0 shrink-0 items-center gap-2 border-b border-linea bg-background px-4 sm:gap-3 lg:px-7">
        <span className="flex shrink-0 items-center gap-2 sm:hidden">
          <Isotipo className="h-8 text-marca-naranja" />
          <span className="hidden text-[10.5px] font-semibold uppercase tracking-[0.28em] text-texto-3 min-[420px]:inline">Taller</span>
        </span>
        <span className="hidden sm:block">
          <Marca tamano="panel" etiqueta="Taller" />
        </span>

        {pendientes.length > 0 && (
          <span
            className="tabular flex h-7 shrink-0 items-center justify-center whitespace-nowrap rounded-full bg-accion px-3 text-sm font-semibold text-white"
          >
            {/* Con su palabra: el número solo no decía qué contaba (manual, 28/11). */}
            {plural(pendientes.length, "por hacer", "por hacer")}
          </span>
        )}

        <div className="ml-auto flex min-w-0 items-center gap-2 sm:gap-3">
          <span className="hidden min-w-0 max-w-48 truncate text-base text-texto-2 xl:block">{usuario.name}</span>

          {/* La guía, acá: el aserradero no tiene panel detrás, así que este
              encabezado es todo lo que tiene. */}
          <Link
            href="/admin/ayuda/pantalla-taller"
            aria-label="Cómo se usa"
            className="inline-flex h-11 min-w-11 shrink-0 items-center justify-center gap-2 rounded-[9px] border border-linea bg-card px-3 text-base font-medium transition-colors hover:bg-hundida"
          >
            <CircleHelp className="h-5 w-5" />
            <span className="hidden whitespace-nowrap xl:inline">Cómo se usa</span>
          </Link>

          {veMantenimiento && (
            <Link
              href="/admin/cortes/mantenimiento"
              aria-label="Mantenimiento"
              className="inline-flex h-11 min-w-11 shrink-0 items-center justify-center gap-2 rounded-[9px] border border-linea bg-card px-3 text-base font-medium transition-colors hover:bg-hundida"
            >
              <Wrench className="h-5 w-5" />
              <span className="hidden whitespace-nowrap xl:inline">Mantenimiento</span>
            </Link>
          )}

          {puedeVolverAlPanel && (
            <Link
              href="/admin/cortes"
              aria-label="Volver a Cortes"
              className="inline-flex h-11 min-w-11 shrink-0 items-center justify-center gap-2 rounded-[9px] border border-linea bg-card px-3 text-base font-medium transition-colors hover:bg-hundida"
            >
              <LayoutDashboard className="h-5 w-5" />
              <span className="hidden whitespace-nowrap xl:inline">Volver a Cortes</span>
            </Link>
          )}
        </div>
      </header>

      {/* El padding tiene que ser el que espera `Tablero`, que se estira con
          márgenes negativos para que las columnas lleguen al borde. Con otro
          valor sobresale y empuja el documento. */}
      <main className="flex-1 px-4 pb-8 pt-4 lg:px-7">
        <h1 className="sr-only">Cola de corte</h1>

        {avisos.map((t) => (
          <Link
            key={t.id}
            href="/admin/cortes/mantenimiento"
            className={`${t.estado === "vencido" ? "estado-problema" : "estado-espera"} mb-3 flex min-h-12 items-center gap-3 rounded-xl bg-[var(--estado-fondo)] px-4 py-2.5 text-lg font-semibold`}
          >
            <TriangleAlert className="h-6 w-6 shrink-0" aria-hidden />
            <span className="min-w-0 flex-1">
              {t.tarea} ({t.maquina}): {cuantoFalta(t)}
            </span>
            <span className="shrink-0 text-base underline underline-offset-2">Anotar</span>
          </Link>
        ))}

        {/* Cuántos hay lo dice la insignia del encabezado; el vacío, la
            columna de la cola (mes simulado, M2S4-040). */}
        <BuscadorCortes
          busquedaActual={busqueda}
          ruta="/taller"
          sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))}
          sucursalActual={sucursal}
        />
        {/* Un corte que se carga en el mostrador aparece acá al instante.
            Antes esta pantalla no se actualizaba nunca: quien cortaba tenía que
            recargarla para enterarse. */}
        <RefrescarEnVivo canales={["taller"]} sinConexionCadaMs={60_000} />
        <TableroDeCortes
          cortes={cortes}
          soloMaquina={soloMaquina}
          taller
          busqueda={busqueda}
          limpiar={sucursal ? `/taller?sucursal=${sucursal}` : "/taller"}
          verSucursal={!sucursal}
        />
      </main>
    </div>
  );
}
