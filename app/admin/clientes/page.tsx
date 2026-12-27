import Link from "next/link";
import { Vacio } from "@/components/admin/vacio";
import { puedeEntrar } from "@/lib/roles";
import { requireStaff } from "@/lib/dal/session";
import { formatearImporte, formatearMonto, hayFiltro } from "@/lib/formato";
import { redirect } from "next/navigation";
import {
  Building2,
  ClipboardList,
  Download,
  Eye,
  MessageCircle,
  MessageSquareText,
  Phone,
  Printer,
  Users,
} from "lucide-react";
import { AccionesRapidas } from "@/components/admin/acciones-rapidas";
import { enlaceDeWhatsapp, telefonoLegible, telefonoParaMarcar } from "@/lib/formato";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { EtiquetaEstado } from "@/components/admin/etiqueta-estado";
import { GrupoListado } from "@/components/admin/grupo";
import { leerPagina, Paginador } from "@/components/admin/paginador";
import {
  formatearCuit,
  haceCuanto,
  plural,
} from "@/components/admin/formato";
import {
  listarClientes,
  listarListasParaClientes,
  type ClienteListado,
} from "@/lib/dal/admin/clientes";
import { vendedoresActivos } from "@/lib/dal/admin/vendedores";
import { etiquetaDeRubro } from "@/lib/rubros-cliente";
import {
  ETIQUETA_URGENCIA,
  type Prioridad,
} from "@/lib/cuenta-corriente/prioridad";
import { BuscadorClientes } from "./buscador";
import { DialogoCliente } from "./dialogo-cliente";
import { nombreDeSaludo } from "@/lib/whatsapp/saludo";
import type { Metadata } from "next";

// El nombre de la pestaña del navegador (objeciones de la dueña, 21/12).
export const metadata: Metadata = { title: "Clientes" };

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

/** Cuántos trae cada página de cada grupo (los de Go: DeudoresPorPagina y AlDiaPorPagina). */
const POR_PAGINA = 30;

export default async function ClientesPage({
  searchParams,
}: {
  searchParams: Promise<{
    buscar?: string;
    rubro?: string;
    vendedor?: string;
    nuevo?: string;
    pagina?: string;
    cobrar?: string;
  }>;
}) {
  const [params, usuario] = await Promise.all([searchParams, requireStaff()]);
  const pagina = leerPagina(params.pagina);
  const paginaDeudores = leerPagina(params.cobrar);
  const filtros = {
    buscar: params.buscar,
    rubro: params.rubro,
    vendedor: params.vendedor,
  };

  /*
   * Quien debe plata va primero, **y entre ellos manda el atraso**: lo ordena
   * Go (backend/internal/clientes/lecturas.go). Antes esta lista salía por
   * nombre: arriba quedaba el que más compra —que suele ser el que mejor
   * paga— y la deuda chica de hace cuatro meses quedaba enterrada. La clienta
   * lo pidió así: «que el sistema indique a quién darle prioridad».
   *
   * Con el padrón de ISIS son miles: los dos grupos van de a páginas, cada
   * uno con su parámetro, así pasar de página en uno no mueve el otro. Los
   * números del encabezado son siempre de todos.
   */
  const [cartera, listas, vendedores] = await Promise.all([
    listarClientes({
      busqueda: params.buscar,
      rubro: params.rubro,
      vendedor: params.vendedor,
      pagina,
      paginaDeudores,
    }),
    listarListasParaClientes(),
    vendedoresActivos(),
  ]);

  // Una página que se pasó del final (un enlace viejo, un filtro que achicó
  // la lista) lleva a la última que existe, en cada grupo.
  const paginas = Math.ceil(cartera.totalAlDia / POR_PAGINA);
  const paginasDeudores = Math.ceil(cartera.cantidadDeudores / POR_PAGINA);
  const alDiaDeMas = cartera.alDia.length === 0 && pagina > 1 && paginas > 0;
  const deudoresDeMas =
    cartera.porCobrar.length === 0 && paginaDeudores > 1 && paginasDeudores > 0;
  if (alDiaDeMas || deudoresDeMas) {
    const q = new URLSearchParams(
      Object.entries(filtros).filter((e): e is [string, string] => Boolean(e[1])),
    );
    const p = alDiaDeMas ? paginas : pagina;
    const c = deudoresDeMas ? paginasDeudores : paginaDeudores;
    if (c > 1) q.set("cobrar", String(c));
    if (p > 1) q.set("pagina", String(p));
    redirect(`/admin/clientes${q.size > 0 ? `?${q}` : ""}`);
  }

  const total = cartera.cantidadDeudores + cartera.totalAlDia;
  const enlaceDePaginas = {
    ...filtros,
    pagina: pagina > 1 ? String(pagina) : undefined,
    cobrar: paginaDeudores > 1 ? String(paginaDeudores) : undefined,
  };

  return (
    <div>
      <EncabezadoPanel
        titulo="Clientes"
        resumen={
          cartera.cantidadDeudores > 0
            // «En cuenta corriente» y no «por cobrar»: «Me deben» del Resumen
            // suma además los pedidos entregados sin cobrar, y con el mismo
            // nombre las dos cifras parecían no cerrar.
            ? `${plural(total, "cliente")} · ${formatearImporte(cartera.deudaTotal)} en cuenta corriente`
            : plural(total, "cliente")
        }
      >
        {/* Seguimiento y Vendedores ya son pestañas de arriba: repetidos como
            botones al lado de «Nuevo cliente» eran dos caminos al mismo lugar. */}
        <DialogoCliente
          listas={listas}
          vendedores={vendedores}
          abrirDeEntrada={params.nuevo === "1"}
          daCredito={usuario.staffRole === "admin"}
        />
      </EncabezadoPanel>

      <BuscadorClientes
        busquedaActual={params.buscar ?? ""}
        rubroActual={params.rubro ?? "todos"}
      />

      {/* Sin filtro y en cero no es «ningún cliente coincide»: es la cartera
          vacía, y dice cómo empezar (comité del 25/11). */}
      {total === 0 && hayFiltro(filtros) ? (
        <div className="mt-6">
          <Vacio
            icono={Users}
            titulo="Ningún cliente coincide"
            accion={{ texto: "Limpiar filtros", href: "/admin/clientes" }}
          />
        </div>
      ) : total === 0 ? (
        <div className="mt-6">
          <Vacio
            icono={Users}
            titulo="Todavía no hay clientes"
            detalle="Cargá el primero con «Nuevo cliente» o traé la cartera del sistema viejo."
            accion={
              puedeEntrar("/admin/migracion", usuario.staffRole)
                ? { texto: "Traer del sistema viejo", href: "/admin/migracion?que=clientes" }
                : undefined
            }
          />
        </div>
      ) : (
        <>
          {/* Sin nadie que deba, el grupo no va: un «0» naranja con «Nada por
              acá» arriba de la cartera parecía un aviso. */}
          {cartera.cantidadDeudores > 0 && (
          <GrupoListado
            titulo="Por cobrar, del más atrasado al menos"
            cantidad={cartera.cantidadDeudores}
            detalle={
              cartera.cantidadDeudores > 0
                ? cartera.vencidoTotal > 0
                  ? `${formatearImporte(cartera.deudaTotal)} · ${formatearImporte(cartera.vencidoTotal)} vencido`
                  : formatearImporte(cartera.deudaTotal)
                : undefined
            }
            destacado
          >
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {cartera.porCobrar.map((c) => (
                <TarjetaCliente key={c.id} cliente={c} />
              ))}
            </div>
            <Paginador
              pagina={paginaDeudores}
              total={cartera.cantidadDeudores}
              porPagina={POR_PAGINA}
              params={enlaceDePaginas}
              nombre="cobrar"
              etiqueta="Páginas de por cobrar"
            />
          </GrupoListado>
          )}

          <GrupoListado
            titulo="Al día"
            cantidad={cartera.totalAlDia}
            vacio={
              <p className="px-1 text-base text-texto-2">
                Ninguno sin deuda.
              </p>
            }
          >
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {cartera.alDia.map((c) => (
                <TarjetaCliente key={c.id} cliente={c} />
              ))}
            </div>
            <Paginador
              pagina={pagina}
              total={cartera.totalAlDia}
              porPagina={POR_PAGINA}
              params={enlaceDePaginas}
              etiqueta="Páginas de al día"
            />
          </GrupoListado>
        </>
      )}
    </div>
  );
}

/** Iniciales para el avatar: "Arq. Carolina Méndez" -> "CM". */
function iniciales(nombre: string) {
  return nombre
    .replace(/^(Arq\.|Ing\.|Sr\.|Sra\.|Dr\.)\s*/i, "")
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() ?? "")
    .join("");
}

function TarjetaCliente({ cliente }: { cliente: ClienteListado }) {
  /** Cuánto está vencido y desde cuándo. Solo en los que deben. */
  const deuda = cliente.deuda
    ? { ...cliente.deuda, prioridad: cliente.deuda.prioridad as Prioridad }
    : null;
  const excedido =
    cliente.limiteCredito > 0 && cliente.saldo > cliente.limiteCredito;
  const usoLimite =
    cliente.limiteCredito > 0
      ? Math.min((cliente.saldo / cliente.limiteCredito) * 100, 100)
      : 0;

  return (
    <article className="tarjeta tarjeta-activa relative flex flex-col p-4">
      <div className="flex items-start gap-3">
        <span
          className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-base font-semibold ${
            cliente.tipo === "profesional"
              ? "bg-brand-orange/15 text-brand-orange-dark"
              : "bg-muted text-muted-foreground"
          }`}
          aria-hidden="true"
        >
          {iniciales(cliente.nombre)}
        </span>

        <div className="min-w-0 flex-1">
          {/* El nombre cubre la tarjeta entera (`after:inset-0`): la
              tarjeta se levanta al pasar por encima y parecía tocable, pero
              solo respondía el renglón del nombre. */}
          <Link
            href={`/admin/clientes/${cliente.id}`}
            className="text-base font-medium leading-snug after:absolute after:inset-0 after:rounded-[inherit] hover:text-acento-texto"
          >
            {cliente.nombre}
          </Link>
          {/* La empresa entera, sin cortar: cortada («Sim Carpinterí»,
              «RF Construcciones…») no se sabía cuál era. Por eso el estado
              baja al renglón del rubro y la columna queda para el nombre y
              la empresa. Igual al nombre, no se repite. */}
          {cliente.razonSocial && cliente.razonSocial !== cliente.nombre && (
            <p className="flex items-start gap-1 text-sm text-muted-foreground">
              <Building2 className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span className="break-words">{cliente.razonSocial}</span>
            </p>
          )}
          {/* El rubro, que es por donde se corta la lista, con el estado al
              lado. El tipo —particular o profesional— sigue estando en el
              color del círculo de las iniciales y en la ficha. */}
          <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">
            <span>{etiquetaDeRubro(cliente.rubro)}</span>
            <EtiquetaEstado estado={cliente.estado} />
          </p>
        </div>

        <span className="relative z-10 flex shrink-0 items-start">
          {/*
            Lo que se hace con un cliente sin entrar a su ficha.

            Entrar al detalle está bien cuando hay algo que mirar; está de más
            cuando uno ya sabe qué quiere hacer —llamarlo, pasarle un
            presupuesto, ver qué debe— y la tarjeta se lo está diciendo.
          */}
          <AccionesRapidas
            etiqueta={`Acciones de ${cliente.nombre}`}
            acciones={[
              {
                texto: "Ver la ficha",
                icono: <Eye className="h-4 w-4" aria-hidden="true" />,
                href: `/admin/clientes/${cliente.id}`,
              },
              {
                texto: cliente.telefono ? `Llamar al ${telefonoLegible(cliente.telefono)}` : "Llamar",
                icono: <Phone className="h-4 w-4" aria-hidden="true" />,
                href: cliente.telefono ? `tel:${telefonoParaMarcar(cliente.telefono)}` : undefined,
                deshabilitada: !cliente.telefono,
              },
              {
                texto: "Nuevo presupuesto",
                icono: <ClipboardList className="h-4 w-4" aria-hidden="true" />,
                href: `/admin/presupuestos/nuevo?cliente=${cliente.id}`,
              },
              {
                texto: "Escribirle por WhatsApp",
                icono: <MessageCircle className="h-4 w-4" aria-hidden="true" />,
                href: cliente.telefono
                  ? enlaceDeWhatsapp(
                      cliente.telefono,
                      `Hola ${nombreDeSaludo(cliente.nombre)}, te escribimos de Maderera Juan B. Justo.`,
                    )
                  : undefined,
                deshabilitada: !cliente.telefono,
              },
              // Con deuda, la gestión de cobro arranca acá con el cliente y
              // el importe puestos (mes simulado: se tipeaban a mano).
              ...(cliente.saldo > 0
                ? [
                    {
                      texto: "Seguimiento de cobro",
                      icono: <MessageSquareText className="h-4 w-4" aria-hidden="true" />,
                      href: `/admin/clientes/seguimiento?cliente=${cliente.id}`,
                    },
                  ]
                : []),
              {
                texto: "Resumen de cuenta",
                icono: <Printer className="h-4 w-4" aria-hidden="true" />,
                href: `/cuenta/${cliente.id}`,
              },
              {
                // El PDF, que es lo que se adjunta a un correo o se manda por
                // WhatsApp cuando se reclama una deuda. La pantalla imprimible
                // da una hoja; esto da un archivo.
                texto: "Bajar el resumen en PDF",
                icono: <Download className="h-4 w-4" aria-hidden="true" />,
                href: `/api/cuenta/${cliente.id}/pdf`,
              },
            ]}
          />
        </span>
      </div>

      {/* Por qué este cliente está arriba en la lista.
          «Debe $300.000» no dice nada; «$300.000 vencidos hace 120 días» es lo
          que decide si hay que llamarlo hoy. */}
      {deuda && deuda.prioridad.urgencia !== "al-dia" && (
        <p
          className="estado-problema mt-3 flex flex-wrap items-baseline gap-x-2 rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1.5 text-sm text-[var(--estado-tinta)]"
        >
          <span className="font-semibold">
            {ETIQUETA_URGENCIA[deuda.prioridad.urgencia]}
          </span>
          {deuda.vencido > 0 && (
            <span className="tabular">
              {formatearImporte(deuda.vencido)} vencidos
            </span>
          )}
          {deuda.prioridad.diasVencida > 0 && (
            <span>
              · {deuda.prioridad.diasVencida}{" "}
              {deuda.prioridad.diasVencida === 1 ? "día" : "días"} de atraso
            </span>
          )}
          {/* «Llamar hoy» con el teléfono a un toque (la tarde de la dueña):
              estaba dos pantallas más abajo, en los datos de la ficha. Por
              encima del enlace que cubre la tarjeta. */}
          {cliente.telefono && (
            <a
              href={`tel:${telefonoParaMarcar(cliente.telefono)}`}
              className="relative z-10 ml-auto inline-flex min-h-10 items-center gap-1.5 self-center rounded-lg bg-card px-3 text-base font-semibold text-foreground shadow-[var(--sombra-hoja)] hover:bg-hundida"
            >
              <Phone className="h-4 w-4" aria-hidden="true" />
              Llamar
            </a>
          )}
        </p>
      )}

      {/* Al día pero con saldo: desde cuándo debe, de la compra más vieja
          sin pagar («¿Quién nos debe plata?», casos de la dueña, 10). */}
      {deuda && deuda.prioridad.urgencia === "al-dia" && (deuda.diasDeLaMasVieja ?? 0) > 0 && (
        <p className="mt-3 text-sm text-muted-foreground">
          Debe desde hace {deuda.diasDeLaMasVieja} {deuda.diasDeLaMasVieja === 1 ? "día" : "días"}
        </p>
      )}

      {cliente.cuentaBloqueada && cliente.motivoBloqueo && (
        <p className="mt-1.5 text-sm text-muted-foreground">
          {cliente.motivoBloqueo}
        </p>
      )}

      <dl className="mt-4 grid grid-cols-2 gap-3 border-t pt-3">
        <div>
          <dt className="text-sm text-muted-foreground">Saldo</dt>
          <dd
            // «Al día» es una palabra: va en la letra del texto, no en la de las cifras.
            className={`text-base font-medium ${
              cliente.saldo > 0 ? "tabular" : cliente.saldo < -0.005 ? "text-saldo-favor" : "text-muted-foreground"
            } ${excedido ? "text-saldo-debe" : ""}`}
          >
            {/* Con plata a favor no está «al día» a secas: la constructora con
                una nota de crédito por $ 134.000 decía «Al día» acá y
                «Saldo a favor» en su ficha. */}
            {cliente.saldo > 0 ? (
              formatearMonto(cliente.saldo)
            ) : cliente.saldo < -0.005 ? (
              <>
                A favor <span className="tabular">{formatearMonto(-cliente.saldo)}</span>
              </>
            ) : (
              "Al día"
            )}
          </dd>
        </div>
        <div className="text-right">
          <dt className="text-sm text-muted-foreground">Comprado</dt>
          <dd className="tabular text-base text-muted-foreground">
            {cliente.totalComprado > 0
              ? formatearImporte(cliente.totalComprado)
              : "—"}
          </dd>
        </div>
      </dl>

      {cliente.limiteCredito > 0 && cliente.saldo > 0 && (
        <div className="mt-2.5">
          <div
            className="h-1.5 overflow-hidden rounded-full bg-muted"
            role="img"
            aria-label={`Usa el ${Math.round(usoLimite)}% de su límite`}
          >
            <div
              className={`h-full rounded-full ${
                excedido ? "bg-destructive" : "bg-brand-orange"
              }`}
              style={{ width: `${Math.max(usoLimite, 3)}%` }}
            />
          </div>
          <p className="mt-1 text-sm text-muted-foreground">
            {excedido
              ? `Excede el límite en ${formatearMonto(cliente.saldo - cliente.limiteCredito)}`
              : `Límite ${formatearImporte(cliente.limiteCredito)}`}
          </p>
        </div>
      )}

      <p className="mt-auto pt-3 text-sm text-muted-foreground">
        {/* Sin CUIT no va «— ·» delante: se leía como un dato que falta. */}
        {cliente.cuit && (
          <>
            <span className="tabular">{formatearCuit(cliente.cuit)}</span>
            {" · "}
          </>
        )}
        {cliente.ultimaCompra
          ? `compró ${haceCuanto(cliente.ultimaCompra)}`
          : "sin compras"}
      </p>
    </article>
  );
}
