import type { Metadata } from "next";
import Link from "next/link";
import { History } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import {
  etiquetaDeEntidad,
  rutaDeEntidad,
} from "@/lib/dal/admin/rutas-entidad";
import { ETIQUETA_ROL, etiquetaDeRol } from "@/lib/roles";
import { fechaHora, haceCuanto } from "@/lib/formato";
import { renglonesDelDetalle } from "@/lib/bitacora-detalle";
import {
  listarBitacora,
  opcionesDeBitacora,
  type AccionAuditoria,
} from "@/lib/dal/admin/auditoria";
import { Vacio } from "@/components/admin/vacio";
import { textoDelSitioLegible } from "@/lib/sitio/editables/en-la-bitacora";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Bitácora" };

const ACCIONES: Record<AccionAuditoria, string> = {
  crear: "Alta",
  editar: "Edición",
  eliminar: "Baja",
  cambiar_estado: "Cambio de estado",
  cobrar: "Cobro",
  anular: "Anulación",
  importar: "Importación",
  exportar: "Exportación",
};

/** Lo que mueve plata o borra datos se marca: es lo que se busca al auditar. */
const DELICADAS = new Set<string>(["eliminar", "anular", "cobrar", "importar"]);

/**
 * La plata de la descripción como en el resto del panel: los centavos solo
 * cuando los hay. Lo anotado antes de unificar el formato decía «$ 18.700,00»
 * al lado de «$ 50.000»; lo escrito no se toca, se muestra parejo.
 */
function sinCentavosCero(texto: string): string {
  return texto.replace(/(\$\s?\d{1,3}(?:\.\d{3})*),00(?!\d)/g, "$1");
}

const PERIODOS = [
  { dias: 1, etiqueta: "Hoy" },
  { dias: 7, etiqueta: "7 días" },
  { dias: 30, etiqueta: "30 días" },
  { dias: 0, etiqueta: "Todo" },
];

/**
 * La bitácora del panel.
 *
 * No la pide el contrato: la pide trabajar de a varios sobre los mismos datos.
 * "El precio del fenólico está mal y yo no lo toqué" es una conversación que en
 * el sistema anterior terminaba en la memoria de cada uno.
 *
 * Los filtros van por URL y no por estado de cliente para que una consulta se
 * pueda pasar por WhatsApp tal como está: "mirá esto" con el enlace puesto.
 */
export default async function BitacoraPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const texto = (clave: string) => {
    const v = params[clave];
    return Array.isArray(v) ? v[0] : v;
  };

  const dias = texto("dias") !== undefined ? Number(texto("dias")) : 7;
  const entidad = texto("entidad") || undefined;
  const accion = (texto("accion") as AccionAuditoria | undefined) || undefined;
  const usuarioId = texto("usuario") || undefined;
  const buscar = texto("q") || undefined;
  const pagina = Math.max(1, Number(texto("pagina") ?? 1) || 1);
  const porPagina = 60;

  const [{ filas, total }, opciones] = await Promise.all([
    listarBitacora({
      dias: Number.isFinite(dias) ? dias : 7,
      entidad,
      accion,
      usuarioId,
      buscar,
      limite: porPagina,
      desplazamiento: (pagina - 1) * porPagina,
    }),
    opcionesDeBitacora(),
  ]);

  const paginas = Math.max(1, Math.ceil(total / porPagina));

  /** Arma un enlace conservando el resto de los filtros. */
  const conFiltro = (cambios: Record<string, string | undefined>) => {
    const url = new URLSearchParams();
    const base: Record<string, string | undefined> = {
      dias: String(dias),
      entidad,
      accion,
      usuario: usuarioId,
      q: buscar,
      ...cambios,
    };
    for (const [k, v] of Object.entries(base)) {
      if (v !== undefined && v !== "") url.set(k, v);
    }
    const cadena = url.toString();
    return cadena ? `/admin/bitacora?${cadena}` : "/admin/bitacora";
  };

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Bitácora"
      />

      <form method="get" className="flex flex-wrap items-end gap-3">
        <input type="hidden" name="dias" value={dias} />

        <div className="min-w-[14rem] flex-1">
          <label htmlFor="q" className="block text-base font-medium">
            Buscar
          </label>
          <input
            id="q"
            name="q"
            type="search"
            defaultValue={buscar ?? ""}
            placeholder="Un nombre, un número de pedido…"
            className="mt-1 h-10 w-full rounded-lg border bg-background px-3 text-base"
          />
        </div>

        <Selector
          id="entidad"
          etiqueta="Sobre qué"
          nombre="entidad"
          valor={entidad}
          // Ordenadas por el nombre que se ve, no por el de la tabla: con las
          // etiquetas puestas, el orden viejo quedaba al azar.
          opciones={opciones.entidades
            .map((e) => ({ valor: e, texto: etiquetaDeEntidad(e) }))
            .sort((a, b) => a.texto.localeCompare(b.texto, "es"))}
        />

        <Selector
          id="accion"
          etiqueta="Acción"
          nombre="accion"
          valor={accion}
          opciones={Object.entries(ACCIONES).map(([valor, texto]) => ({
            valor,
            texto,
          }))}
        />

        <Selector
          id="usuario"
          etiqueta="Quién"
          nombre="usuario"
          valor={usuarioId}
          // Un puesto entero también (recorrido, M4-060): lo que hizo Ventas
          // en el día sin ir persona por persona.
          opciones={[
            ...(Object.entries(ETIQUETA_ROL) as [string, string][]).map(([rol, texto]) => ({
              valor: `rol:${rol}`,
              texto,
              grupo: "Puesto",
            })),
            ...opciones.personas.map((p) => ({
              valor: p.usuarioId!,
              texto: p.usuarioNombre,
              grupo: "Persona",
            })),
          ]}
        />

        <button
          type="submit"
          className="h-10 rounded-lg border px-4 text-base font-medium transition-colors hover:bg-muted"
        >
          Filtrar
        </button>
      </form>

      <div className="flex flex-wrap items-center gap-2">
        {PERIODOS.map((p) => (
          <Link
            key={p.dias}
            href={conFiltro({ dias: String(p.dias), pagina: undefined })}
            className={`inline-flex min-h-11 items-center rounded-lg px-3.5 text-base font-medium transition-colors ${
              dias === p.dias
                ? "bg-accion text-white"
                : "border hover:bg-muted"
            }`}
          >
            {p.etiqueta}
          </Link>
        ))}
        <span className="ml-auto text-base text-muted-foreground">
          {total === 0
            ? "Sin movimientos"
            : `${total.toLocaleString("es-AR")} ${total === 1 ? "movimiento" : "movimientos"}`}
        </span>
      </div>

      {filas.length === 0 ? (
        <Vacio
          icono={History}
          titulo="No hay movimientos con estos filtros"
          detalle="La bitácora guarda todo lo que se toca en el panel. Si no aparece nada, casi siempre es el filtro y no la falta de actividad."
          accion={{ texto: "Ver todo", href: "/admin/bitacora" }}
        />
      ) : (
        <ul className="divide-y rounded-lg border">
          {filas.map((fila) => (
            <li key={fila.id} className="flex flex-wrap items-start gap-x-4 gap-y-1 px-4 py-3">
              <div className="min-w-[16rem] flex-1">
                <p className="text-base">{sinCentavosCero(textoDelSitioLegible(fila.descripcion))}</p>
                <DetalleDeLaFila detalle={fila.detalle} entidad={fila.entidad} />
                <p className="mt-0.5 text-sm text-muted-foreground">
                  {fila.usuarioNombre}
                  {fila.usuarioRol ? ` · ${etiquetaDeRol(fila.usuarioRol)}` : ""} ·{" "}
                  <span className="tabular">
                    {fechaHora.format(new Date(fila.createdAt))}
                  </span>{" "}
                  ({haceCuanto(new Date(fila.createdAt))})
                </p>
              </div>

              <span
                className={`rounded-full px-2 py-0.5 text-sm font-medium ${
                  DELICADAS.has(fila.accion)
                    ? "bg-brand-orange/12 text-brand-orange-dark"
                    : "bg-muted text-muted-foreground"
                }`}
              >
                {ACCIONES[fila.accion as AccionAuditoria] ?? fila.accion}
              </span>
              {/* El chip lleva a la cosa auditada. Esta pantalla se abre
                  cuando algo no cuadra, o sea justo cuando uno quiere ir a
                  mirarla. */}
              {(() => {
                const ruta = rutaDeEntidad(fila.entidad, fila.entidadId);
                const clases =
                  "rounded-full bg-muted px-2 py-0.5 text-sm text-muted-foreground";
                return ruta ? (
                  <Link
                    href={ruta}
                    className={`${clases} transition-colors hover:bg-brand-orange/12 hover:text-brand-orange-dark`}
                  >
                    {etiquetaDeEntidad(fila.entidad)}
                  </Link>
                ) : (
                  <span className={clases}>
                    {etiquetaDeEntidad(fila.entidad)}
                  </span>
                );
              })()}
            </li>
          ))}
        </ul>
      )}

      {paginas > 1 && (
        <nav className="flex items-center justify-between text-base">
          {pagina > 1 ? (
            <Link
              href={conFiltro({ pagina: String(pagina - 1) })}
              className="rounded-lg border px-3 py-2 font-medium hover:bg-muted"
            >
              Anterior
            </Link>
          ) : (
            <span />
          )}
          <span className="text-muted-foreground">
            Página {pagina} de {paginas}
          </span>
          {pagina < paginas ? (
            <Link
              href={conFiltro({ pagina: String(pagina + 1) })}
              className="rounded-lg border px-3 py-2 font-medium hover:bg-muted"
            >
              Siguiente
            </Link>
          ) : (
            <span />
          )}
        </nav>
      )}

      {/* La bitácora no se edita ni se borra desde el panel, y guarda el nombre de quien actuó aunque después se dé de baja su usuario. */}
    </div>
  );
}

function Selector({
  id,
  etiqueta,
  nombre,
  valor,
  opciones,
}: {
  id: string;
  etiqueta: string;
  nombre: string;
  valor?: string;
  /** Con `grupo`, las opciones van en un `<optgroup>` por grupo. */
  opciones: { valor: string; texto: string; grupo?: string }[];
}) {
  if (opciones.length === 0) return null;
  const grupos = [...new Set(opciones.map((o) => o.grupo ?? ""))];
  const lista = (de: typeof opciones) =>
    de.map((o) => (
      <option key={o.valor} value={o.valor}>
        {o.texto}
      </option>
    ));

  return (
    <div>
      <label htmlFor={id} className="block text-base font-medium">
        {etiqueta}
      </label>
      <select
        id={id}
        name={nombre}
        defaultValue={valor ?? ""}
        className="mt-1 h-10 rounded-lg border bg-background px-3 text-base"
      >
        <option value="">Todo</option>
        {grupos.length > 1 || grupos[0]
          ? grupos.map((g) => (
              <optgroup key={g} label={g}>
                {lista(opciones.filter((o) => (o.grupo ?? "") === g))}
              </optgroup>
            ))
          : lista(opciones)}
      </select>
    </div>
  );
}

/**
 * El «antes → después» de la entrada (los precios de la lista del
 * proveedor, el texto de un aviso), plegado si son muchos.
 */
function DetalleDeLaFila({ detalle, entidad }: { detalle: string | null; entidad: string }) {
  const renglones = renglonesDelDetalle(detalle, entidad);
  if (renglones.length === 0) return null;
  const lista = (
    <ul className="tabular mt-1 space-y-0.5 text-sm text-muted-foreground">
      {renglones.map((r, i) => (
        <li key={i} className="break-words">{r}</li>
      ))}
    </ul>
  );
  if (renglones.length <= 3) return lista;
  return (
    <details className="mt-1">
      <summary className="cursor-pointer text-sm text-muted-foreground hover:text-foreground">
        {renglones.length} cambios
      </summary>
      {lista}
    </details>
  );
}
