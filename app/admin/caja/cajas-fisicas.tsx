"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { ChevronDown, Ellipsis, Loader2, Monitor, Plus } from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Confirmar } from "@/components/admin/confirmar";
import { crearCaja, darDeBajaCaja, type EstadoCajas } from "./actions";

interface CajaFisica {
  id: string;
  codigo: string;
  nombre: string | null;
  sucursal: string | null;
  activo: boolean;
  ultimaVezAt: Date | null;
  /** El último turno que se abrió desde esta caja. */
  ultimoTurnoAt?: Date | null;
  /**
   * «se conectó hace 2 min», escrito en el servidor: armado acá, el servidor
   * decía «hace 2 min» y el navegador, al hidratar, «hace 1 min».
   */
  cuando: string;
  pendientes: number;
}

/**
 * Las máquinas que venden en el mostrador.
 *
 * Está acá y no en una pantalla propia porque se mira en el mismo momento que
 * el cierre: cuando la caja no cierra, la primera pregunta es si alguna máquina
 * tiene ventas colgadas. Tenerlo a dos pantallas de distancia lo volvería algo
 * que nadie chequea.
 */
export function CajasFisicas({
  cajas,
  sucursales,
}: {
  cajas: CajaFisica[];
  sucursales: { id: string; nombre: string }[];
}) {
  const router = useRouter();
  const [abierto, setAbierto] = useState(false);
  const [estado, setEstado] = useState<EstadoCajas>({});
  // La baja se ve en el acto, sin esperar a que vuelva la página.
  const [dadas, setDadas] = useState<string[]>([]);
  const [enCurso, empezar] = useTransition();
  const [porDarDeBaja, setPorDarDeBaja] = useState<{
    id: string;
    codigo: string;
  } | null>(null);

  const [codigo, setCodigo] = useState("");
  const [nombre, setNombre] = useState("");
  const [branchId, setBranchId] = useState(sucursales[0]?.id ?? "");

  function guardar() {
    empezar(async () => {
      const resultado = await crearCaja({ codigo, nombre, branchId });
      setEstado(resultado);
      if (resultado.ok) {
        setCodigo("");
        setNombre("");
        setAbierto(false);
        router.refresh();
      }
    });
  }

  const todas = cajas.map((c) => (dadas.includes(c.id) ? { ...c, activo: false } : c));
  const activas = todas.filter((c) => c.activo);
  const bajas = todas.filter((c) => !c.activo);

  function renglon(c: CajaFisica) {
    return (
      <li key={c.id} className="flex items-center gap-3 px-4 py-3.5 sm:px-5">
        {/* A 375 el ícono se va: con él, «CAJA1 Mostrador — puesto 1» y la
            conexión partían en cuatro renglones (M4-108). */}
        <span
          className={`hidden h-10 w-10 shrink-0 items-center justify-center rounded-xl sm:flex ${
            c.activo
              ? "bg-hundida text-muted-foreground"
              : "bg-muted text-muted-foreground opacity-50"
          }`}
        >
          <Monitor className="h-4.5 w-4.5" />
        </span>

        <div className="min-w-0 flex-1">
          <p
            className="truncate text-base font-semibold"
            title={c.nombre ? `${c.codigo} ${c.nombre}` : c.codigo}
          >
            {c.codigo}
            {c.nombre && (
              <span className="ml-2 font-normal text-muted-foreground">
                {c.nombre}
              </span>
            )}
          </p>
          <p
            className="truncate text-sm text-muted-foreground"
            title={`${c.sucursal ?? "Sin sucursal"} · ${c.cuando}`}
          >
            {c.sucursal ?? "Sin sucursal"} ·{" "}
            {c.cuando}
          </p>
        </div>

        {c.pendientes > 0 && (
          <span className="estado-espera inline-flex shrink-0 items-center rounded-lg bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-semibold">
            {c.pendientes} sin subir
          </span>
        )}

        {/* En un menú «⋯»: a 375 el botón dejaba el código, el nombre y la
            conexión en tres o cuatro renglones (M4-108). */}
        {c.activo && (
          <DropdownMenu>
            <DropdownMenuTrigger
              aria-label={`Más acciones de ${c.codigo}`}
              disabled={enCurso}
              className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg border border-linea hover:bg-hundida disabled:opacity-60"
            >
              <Ellipsis className="h-5 w-5" aria-hidden />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuItem
                variant="destructive"
                className="h-10 text-base"
                onClick={() => {
                  // La guarda de verdad está en el servidor; esto evita ir y
                  // volver por algo que ya se ve en pantalla.
                  if (c.pendientes > 0) {
                    setEstado({
                      error: `${c.codigo} tiene ${c.pendientes} ${
                        c.pendientes === 1 ? "venta" : "ventas"
                      } sin subir. Conectá la caja y esperá a que suban.`,
                    });
                    return;
                  }
                  setPorDarDeBaja({ id: c.id, codigo: c.codigo });
                }}
              >
                Dar de baja
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </li>
    );
  }

  return (
    <section id="cajas" className="tarjeta scroll-mt-20 overflow-hidden">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-linea px-5 py-3.5">
        <div>
          <h2 className="text-base font-semibold">Cajas del mostrador</h2>
        </div>
        <button
          type="button"
          onClick={() => setAbierto((v) => !v)}
          className="inline-flex h-10 shrink-0 items-center gap-1.5 rounded-lg border border-linea px-3.5 text-sm font-medium transition-colors hover:bg-hundida"
        >
          <Plus className="h-4 w-4" />
          Agregar
        </button>
      </header>

      {abierto && (
        <div className="border-b border-linea bg-hundida px-5 py-4">
          <div className="grid gap-3 sm:grid-cols-3">
            <label className="block">
              <span className="text-sm font-medium">Código</span>
              <input
                value={codigo}
                onChange={(e) => setCodigo(e.target.value.toUpperCase())}
                placeholder="CAJA1"
                maxLength={20}
                className="mt-1 h-11 w-full rounded-lg border border-linea bg-card px-3 text-base"
              />
            </label>
            <label className="block">
              <span className="text-sm font-medium">Nombre (opcional)</span>
              <input
                value={nombre}
                onChange={(e) => setNombre(e.target.value)}
                placeholder="La del fondo"
                maxLength={80}
                className="mt-1 h-11 w-full rounded-lg border border-linea bg-card px-3 text-base"
              />
            </label>
            <label className="block">
              <span className="text-sm font-medium">Sucursal</span>
              <select
                value={branchId}
                onChange={(e) => setBranchId(e.target.value)}
                className="mt-1 h-11 w-full rounded-lg border border-linea bg-card px-3 text-base"
              >
                {sucursales.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.nombre}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <button
            type="button"
            onClick={guardar}
            disabled={enCurso}
            className="mt-3 inline-flex h-11 items-center gap-2 rounded-lg bg-accion px-4 text-base font-semibold text-white transition-opacity hover:opacity-90 disabled:opacity-60"
          >
            {enCurso && <Loader2 className="h-4 w-4 animate-spin" />}
            Crear la caja
          </button>
        </div>
      )}

      {(estado.error || estado.ok) && (
        <p
          className={`px-5 py-2.5 text-sm ${estado.error ? "text-saldo-debe" : "text-saldo-favor"}`}
        >
          {estado.error ?? estado.ok}
        </p>
      )}

      {cajas.length === 0 ? (
        // Sin caja, el mostrador puede leer sin internet pero no cobrar: la
        // venta necesita un número que el cliente se pueda llevar escrito.
        <p className="px-5 py-10 text-center text-base text-muted-foreground">
          Todavía no hay ninguna caja. Sin caja, el mostrador no puede cobrar.
        </p>
      ) : (
        <>
          <ul className="divide-y divide-linea">{activas.map(renglon)}</ul>
          {/* Las dadas de baja, juntas al final y plegadas: con cada baja la
              lista de todos los días crecía (mes simulado, M3S1-036). */}
          {bajas.length > 0 && (
            <details className="group border-t border-linea">
              <summary className="flex cursor-pointer list-none items-center gap-2 px-5 py-3 text-sm text-muted-foreground hover:text-foreground [&::-webkit-details-marker]:hidden">
                <ChevronDown className="h-4 w-4 transition-transform group-open:rotate-180" aria-hidden="true" />
                Dadas de baja <span className="tabular">{bajas.length}</span>
              </summary>
              <ul className="divide-y divide-linea opacity-70">{bajas.map(renglon)}</ul>
            </details>
          )}
        </>
      )}

      <Confirmar
        abierto={porDarDeBaja !== null}
        alCerrar={() => setPorDarDeBaja(null)}
        titulo={`Dar de baja ${porDarDeBaja?.codigo ?? ""}`}
        detalle="Deja de estar en servicio y no va a poder cobrar más. Sus ventas viejas siguen guardadas y sus tickets se pueden reimprimir."
        confirmar="Sí, darla de baja"
        peligro
        pendiente={enCurso}
        alConfirmar={() => {
          const caja = porDarDeBaja;
          if (!caja) return;
          empezar(async () => {
            const r = await darDeBajaCaja(caja.id);
            setEstado(r);
            setPorDarDeBaja(null);
            if (r.ok) {
              setDadas((d) => [...d, caja.id]);
              router.refresh();
            }
          });
        }}
      />
    </section>
  );
}
